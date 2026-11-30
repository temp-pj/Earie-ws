package catalogbuild

import (
	"bytes"
	"fmt"
	"slices"
	"testing"

	"temp-ws/internal/music"
	musicv1 "temp-ws/internal/music/v1"
)

const testVersion = "2026.11.1"

func ptr[T any](v T) *T { return &v }

// rowGen hands out unique song IDs, artist IDs and ISRCs for synthetic rows.
type rowGen struct{ next int }

// row returns a valid row for isrc. Options adjust single fields.
func (g *rowGen) row(isrc string, opts ...func(*SourceRow)) SourceRow {
	g.next++
	r := SourceRow{
		SongID:       g.next,
		ISRC:         ptr(isrc),
		Title:        "Song " + isrc,
		ArtistID:     g.next,
		ArtistName:   fmt.Sprintf("Artist %d", g.next),
		ArtistGender: ptr("남성"),
		ReleaseDate:  ptr("2015.06.15"),
		DurationMS:   ptr(200_000),
		AppleSongID:  ptr(fmt.Sprintf("%d", 1_000_000+g.next)),
		GenreNames:   []string{"발라드"},
	}
	for _, opt := range opts {
		opt(&r)
	}
	return r
}

// songs returns n single-row songs with ISRC KR<code><serial>. gender "" means
// a NULL artists.gender.
func (g *rowGen) songs(code string, n, year int, gender string, genreNames ...string) []SourceRow {
	if len(code) != 3 {
		panic("ISRC code must be 3 characters")
	}
	out := make([]SourceRow, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, g.row(fmt.Sprintf("KR%s%07d", code, i), func(r *SourceRow) {
			r.ReleaseDate = ptr(fmt.Sprintf("%04d.06.15", year))
			r.ArtistGender = nil
			if gender != "" {
				r.ArtistGender = ptr(gender)
			}
			r.GenreNames = slices.Clone(genreNames)
		}))
	}
	return out
}

func withGender(gender string) func(*SourceRow) {
	return func(r *SourceRow) { r.ArtistGender = ptr(gender) }
}
func withDate(date string) func(*SourceRow) { return func(r *SourceRow) { r.ReleaseDate = ptr(date) } }
func withGenres(names ...string) func(*SourceRow) {
	return func(r *SourceRow) { r.GenreNames = names }
}
func withDuration(ms int, apple string) func(*SourceRow) {
	return func(r *SourceRow) { r.DurationMS, r.AppleSongID = ptr(ms), ptr(apple) }
}
func withSongID(id int) func(*SourceRow)   { return func(r *SourceRow) { r.SongID = id } }
func withArtistID(id int) func(*SourceRow) { return func(r *SourceRow) { r.ArtistID = id } }
func withTitle(title string) func(*SourceRow) {
	return func(r *SourceRow) { r.Title = title }
}

// allGenreRows opens the {all, all, all, <genre>} pool of every genre with
// 300 male songs from 2015 per genre.
func allGenreRows(g *rowGen) []SourceRow {
	var rows []SourceRow
	for i, def := range genres {
		rows = append(rows, g.songs(fmt.Sprintf("G%02d", i), MinPoolSongs, 2015, "남성", def.dbName)...)
	}
	return rows
}

func mustSelect(t *testing.T, rows []SourceRow) ([]Song, Exclusions) {
	t.Helper()
	songs, ex, err := SelectSongs(rows)
	if err != nil {
		t.Fatalf("SelectSongs: %v", err)
	}
	return songs, ex
}

func mustBuild(t *testing.T, version string, rows []SourceRow) (Build, []Song) {
	t.Helper()
	songs, _ := mustSelect(t, rows)
	b, err := BuildCatalog(version, songs)
	if err != nil {
		t.Fatalf("BuildCatalog: %v", err)
	}
	return b, songs
}

func mustEncode(t *testing.T, b Build) Files {
	t.Helper()
	f, err := Encode(b)
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	return f
}

func mustLoad(t *testing.T, f Files) *music.CatalogStore {
	t.Helper()
	store, err := music.LoadCatalog(bytes.NewReader(f.Catalog), bytes.NewReader(f.Manifest))
	if err != nil {
		t.Fatalf("LoadCatalog: %v", err)
	}
	return store
}

func cat(decade, gender, genre string) musicv1.Category {
	return musicv1.Category{Decade: decade, ArtistType: musicv1.All, Gender: gender, Genre: genre}
}

func req(decade, gender, genre string) musicv1.Category {
	return musicv1.Category{Decade: decade, ArtistType: musicv1.Any, Gender: gender, Genre: genre}
}

func pool(b Build, c musicv1.Category) ([]string, bool) {
	for _, p := range b.Catalog.Pools {
		if p.Category == c {
			return p.SongIDs, true
		}
	}
	return nil, false
}

func cellCount(t *testing.T, b Build, c musicv1.Category) CellCount {
	t.Helper()
	for _, cc := range b.Cells {
		if cc.Category == c {
			return cc
		}
	}
	t.Fatalf("cell %v is not a pool candidate", c)
	return CellCount{}
}

// poolsWith lists the pool categories that contain isrc, in pool order.
func poolsWith(b Build, isrc string) []musicv1.Category {
	var out []musicv1.Category
	for _, p := range b.Catalog.Pools {
		if slices.Contains(p.SongIDs, isrc) {
			out = append(out, p.Category)
		}
	}
	return out
}

func inManifest(b Build, isrc string) bool {
	return slices.ContainsFunc(b.Manifest.Songs, func(s musicv1.ManifestSong) bool { return s.ISRC == isrc })
}

// syncProjection recomputes the projection from the catalog after a test mutation.
func syncProjection(b *Build) {
	b.Projection.Version = b.Catalog.Version
	b.Projection.Decades = slices.Clone(b.Catalog.Decades)
	b.Projection.Genres = slices.Clone(b.Catalog.Genres)
	b.Projection.AllowedRequests = slices.Clone(b.Catalog.AllowedRequests)
	b.Projection.Pools = nil
	for _, p := range b.Catalog.Pools {
		b.Projection.Pools = append(b.Projection.Pools, musicv1.PoolProjection{Category: p.Category, SongCount: len(p.SongIDs)})
	}
}
