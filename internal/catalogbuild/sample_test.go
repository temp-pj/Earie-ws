package catalogbuild

import (
	"hash/fnv"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

// REQ-CHK-04, design.md 7장 PickSamples 규칙, recomputed independently.
func TestPickSamples(t *testing.T) {
	g := &rowGen{}
	b, songs := mustBuild(t, testVersion, fullRows(g))
	got, err := PickSamples(testVersion, b, songs)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 21 {
		t.Fatalf("%d samples", len(got))
	}

	h := fnv.New64a()
	_, _ = h.Write([]byte(testVersion))
	r := rand.New(rand.NewPCG(h.Sum64(), h.Sum64()))
	bySong := map[string]Song{}
	for _, s := range songs {
		bySong[s.ISRC] = s
	}
	var want []Sample
	for _, id := range []string{"ballad", "dance", "hiphop", "rnb", "rock", "indie", "pop"} {
		ids, ok := pool(b, cat(all, all, id))
		if !ok {
			t.Fatalf("no %s pool", id)
		}
		ids = slices.Clone(ids)
		for i := 0; i < 3; i++ {
			j := i + r.IntN(len(ids)-i)
			ids[i], ids[j] = ids[j], ids[i]
		}
		for _, isrc := range ids[:3] {
			s := bySong[isrc]
			want = append(want, Sample{GenreID: id, ISRC: isrc, Title: s.Title, Artist: s.Artist, AppleSongID: s.AppleSongID})
		}
	}
	if !slices.Equal(got, want) {
		t.Fatalf("samples differ:\n got %+v\nwant %+v", got, want)
	}

	again, err := PickSamples(testVersion, b, songs)
	if err != nil || !slices.Equal(got, again) {
		t.Fatal("PickSamples is not deterministic")
	}
	for i := 0; i < len(got); i += 3 {
		if got[i].ISRC == got[i+1].ISRC || got[i].ISRC == got[i+2].ISRC || got[i+1].ISRC == got[i+2].ISRC {
			t.Fatalf("duplicate sample in genre %s", got[i].GenreID)
		}
	}
}

// EDGE-07.
func TestPickSamplesFailsWithoutGenrePool(t *testing.T) {
	g := &rowGen{}
	var rows []SourceRow
	for i, def := range genres {
		n := MinPoolSongs
		if def.id == "rock" {
			n = MinPoolSongs - 1
		}
		rows = append(rows, g.songs("G0"+string(rune('0'+i)), n, 2015, "남성", def.dbName)...)
	}
	b, songs := mustBuild(t, testVersion, rows)
	if _, err := PickSamples(testVersion, b, songs); err == nil || !strings.Contains(err.Error(), "rock") {
		t.Fatalf("err = %v, want rock pool failure", err)
	}
}
