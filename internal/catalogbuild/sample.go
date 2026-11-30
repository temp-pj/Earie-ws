package catalogbuild

import (
	"fmt"
	"hash/fnv"
	"math/rand/v2"
	"slices"

	musicv1 "temp-ws/internal/music/v1"
)

// PickSamples picks 3 songs per genre, in REQ-CLS-05 order, from each
// {all, all, all, <genre>} pool (REQ-CHK-04). One PCG seeded with the FNV-1a
// 64-bit hash of version is shared by all genres, so equal input gives equal samples.
func PickSamples(version string, b Build, songs []Song) ([]Sample, error) {
	h := fnv.New64a()
	_, _ = h.Write([]byte(version)) // hash.Hash.Write never fails.
	seed := h.Sum64()
	r := rand.New(rand.NewPCG(seed, seed))

	bySong := make(map[string]Song, len(songs))
	for _, s := range songs {
		bySong[s.ISRC] = s
	}
	samples := make([]Sample, 0, len(genres)*samplesPerGenre)
	for _, g := range genres {
		cell := musicv1.Category{Decade: musicv1.All, ArtistType: musicv1.All, Gender: musicv1.All, Genre: g.id}
		idx := slices.IndexFunc(b.Catalog.Pools, func(p musicv1.Pool) bool { return p.Category == cell })
		if idx < 0 {
			return nil, fmt.Errorf("genre %s has no %s pool to sample (EDGE-07)", g.id, categoryString(cell))
		}
		ids := slices.Clone(b.Catalog.Pools[idx].SongIDs)
		n := len(ids)
		if n < samplesPerGenre {
			return nil, fmt.Errorf("genre %s pool has %d songs, fewer than %d samples", g.id, n, samplesPerGenre)
		}
		for i := 0; i < samplesPerGenre; i++ {
			j := i + r.IntN(n-i)
			ids[i], ids[j] = ids[j], ids[i]
		}
		for _, id := range ids[:samplesPerGenre] {
			s, ok := bySong[id]
			if !ok {
				return nil, fmt.Errorf("sample ISRC %s is not a target song", id)
			}
			samples = append(samples, Sample{GenreID: g.id, ISRC: s.ISRC, Title: s.Title, Artist: s.Artist, AppleSongID: s.AppleSongID})
		}
	}
	return samples, nil
}

// appleMusicURL is the REQ-CHK-04 listening link of a sample.
func appleMusicURL(appleSongID string) string {
	return "https://music.apple.com/kr/song/" + appleSongID
}
