package catalogbuild

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"temp-ws/internal/matchmaking/criteria"
	musicv1 "temp-ws/internal/music/v1"
)

// ErrNoAnyRequest is the REQ-POOL-06 failure: the all-any request is not allowed.
var ErrNoAnyRequest = errors.New("all-any request is not allowed (REQ-POOL-06)")

// versionFormat is the REQ-FILE-02 연도.월.일련번호 form, e.g. 2026.11.1.
var versionFormat = regexp.MustCompile(`^[0-9]{4}\.(0?[1-9]|1[0-2])\.[1-9][0-9]*$`)

var allAnyRequest = musicv1.Category{Decade: musicv1.Any, ArtistType: musicv1.Any, Gender: musicv1.Any, Genre: musicv1.Any}

// ValidateVersion checks the REQ-FILE-02 version format. The version is also the
// output folder name, so it must never contain path separators or "..".
func ValidateVersion(version string) error {
	if !versionFormat.MatchString(version) || !musicv1.ValidCatalogVersion(version) {
		return fmt.Errorf("invalid version %q: want 연도.월.일련번호 such as 2026.11.1", version)
	}
	return nil
}

// BuildCatalog creates the pools, allowed requests, manifest and projection
// (design.md 8장 BuildCatalog 안쪽). Songs are taken in ISRC order regardless of
// the input order.
func BuildCatalog(version string, songs []Song) (Build, error) {
	if err := ValidateVersion(version); err != nil {
		return Build{}, err
	}
	sorted := slices.Clone(songs)
	slices.SortFunc(sorted, func(a, b Song) int { return strings.Compare(a.ISRC, b.ISRC) })
	genders := make(map[string]string, len(sorted))
	for i, s := range sorted {
		if i > 0 && sorted[i-1].ISRC == s.ISRC {
			return Build{}, fmt.Errorf("duplicate song ISRC %s", s.ISRC)
		}
		genders[s.ISRC] = s.Gender
	}

	cells := make([]CellCount, 0, len(cellDecades())*len(cellGenders())*len(cellGenres()))
	pools := []musicv1.Pool{}
	hasPool := make(map[musicv1.Category]bool)
	inPool := make(map[string]bool)
	for _, decade := range cellDecades() {
		for _, gender := range cellGenders() {
			for _, genre := range cellGenres() {
				cell := musicv1.Category{Decade: decade, ArtistType: musicv1.All, Gender: gender, Genre: genre}
				ids := []string{}
				for _, s := range sorted {
					if songInCell(s, cell) {
						ids = append(ids, s.ISRC)
					}
				}
				open := len(ids) >= MinPoolSongs
				cells = append(cells, CellCount{Category: cell, Songs: len(ids), Open: open})
				if !open {
					continue
				}
				pools = append(pools, musicv1.Pool{Category: cell, SongIDs: ids})
				hasPool[cell] = true
				for _, id := range ids {
					inPool[id] = true
				}
			}
		}
	}

	allowed := []musicv1.Category{}
	for _, request := range requestCandidates() {
		self, ok := criteria.MergeRequests(request, request)
		if ok && hasPool[self] {
			allowed = append(allowed, request)
		}
	}
	if !slices.Contains(allowed, allAnyRequest) {
		return Build{}, ErrNoAnyRequest
	}

	manifestSongs := []musicv1.ManifestSong{}
	for _, s := range sorted {
		if inPool[s.ISRC] {
			manifestSongs = append(manifestSongs, musicv1.ManifestSong{
				ISRC: s.ISRC, Title: s.Title, Artist: s.Artist, ReleaseDate: s.ReleaseDate, Duration: s.Duration,
			})
		}
	}

	catalog := musicv1.Catalog{
		Version:         version,
		Decades:         catalogDecades(),
		Genres:          catalogGenres(),
		AllowedRequests: allowed,
		Pools:           pools,
	}
	projection := musicv1.CatalogProjection{
		Version:         version,
		Decades:         catalogDecades(),
		Genres:          catalogGenres(),
		AllowedRequests: slices.Clone(allowed),
		Pools:           make([]musicv1.PoolProjection, 0, len(pools)),
	}
	for _, p := range pools {
		projection.Pools = append(projection.Pools, musicv1.PoolProjection{Category: p.Category, SongCount: len(p.SongIDs)})
	}
	return Build{
		Catalog:    catalog,
		Manifest:   musicv1.Manifest{CatalogVersion: version, Songs: manifestSongs},
		Projection: projection,
		Cells:      cells,
		genders:    genders,
	}, nil
}

// songInCell is the design.md 6장 칸 조건 판정: all three axes must hold.
func songInCell(s Song, cell musicv1.Category) bool {
	if cell.Decade != musicv1.All {
		start, ok := decadeStart(cell.Decade)
		if !ok || s.Year < start || s.Year > start+9 {
			return false
		}
	}
	if cell.Gender != musicv1.All && s.Gender != cell.Gender {
		return false
	}
	if cell.Genre != musicv1.All && !slices.Contains(s.GenreIDs, cell.Genre) {
		return false
	}
	return true
}

func decadeStart(id string) (int, bool) {
	for _, d := range decades {
		if d.id == id {
			return d.start, true
		}
	}
	return 0, false
}

// requestCandidates is REQ-POOL-04 minus REQ-CLS-09, in decade → gender → genre order.
func requestCandidates() []musicv1.Category {
	var out []musicv1.Category
	for _, decade := range requestDecades() {
		for _, gender := range requestGenders() {
			for _, genre := range requestGenres() {
				if genderMergedGenres[genre] && gender != musicv1.Any {
					continue
				}
				out = append(out, musicv1.Category{Decade: decade, ArtistType: musicv1.Any, Gender: gender, Genre: genre})
			}
		}
	}
	return out
}

func catalogDecades() []string {
	out := make([]string, 0, len(decades))
	for _, d := range decades {
		out = append(out, d.id)
	}
	return out
}

func catalogGenres() []musicv1.Genre {
	out := make([]musicv1.Genre, 0, len(genres))
	for _, g := range genres {
		out = append(out, musicv1.Genre{ID: g.id, Label: g.label})
	}
	return out
}

func cellDecades() []string { return append([]string{musicv1.All}, catalogDecades()...) }
func requestDecades() []string {
	return append([]string{musicv1.Any, musicv1.All}, catalogDecades()...)
}
func cellGenders() []string { return []string{musicv1.All, musicv1.GenderMale, musicv1.GenderFemale} }
func requestGenders() []string {
	return []string{musicv1.Any, musicv1.GenderMale, musicv1.GenderFemale}
}
func cellGenres() []string    { return append([]string{musicv1.All}, genreIDs()...) }
func requestGenres() []string { return append([]string{musicv1.Any}, genreIDs()...) }

func genreIDs() []string {
	out := make([]string, 0, len(genres))
	for _, g := range genres {
		out = append(out, g.id)
	}
	return out
}
