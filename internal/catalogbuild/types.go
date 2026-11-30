// Package catalogbuild holds the rules of the catalog generation tool
// (docs/specs/real-catalog/design.md). Every function except LoadRows is pure:
// it never writes files, reads flags or environment variables, or exits the
// process. The server must not import this package.
package catalogbuild

import (
	"time"

	musicv1 "temp-ws/internal/music/v1"
)

// SourceRow는 DB 곡 행 하나와 그 아티스트·장르다.
type SourceRow struct {
	SongID       int
	ISRC         *string // songs.isrc
	Title        string
	ArtistID     int
	ArtistName   string
	ArtistGender *string  // artists.gender
	ReleaseDate  *string  // songs.release_date
	DurationMS   *int     // songs.duration_ms
	AppleSongID  *string  // songs.apple_song_id
	GenreNames   []string // genres.name, 이름순, 없으면 빈 slice
}

// Song은 대상 곡 하나(ISRC 단위)다.
type Song struct {
	ISRC        string
	Title       string
	Artist      string
	ReleaseDate string // YYYY-MM-DD
	Year        int
	Duration    int      // 초
	Gender      string   // "male", "female", 그 외는 ""
	GenreIDs    []string // REQ-CLS-05 순서, 중복 없음
	OtherGenre  bool     // 트로트·J-POP 장르가 있음
	AppleSongID string
}

type ExclusionReason string

const (
	ExcludedNoISRC         ExclusionReason = "no_isrc" // 행 단위로 셈
	ExcludedArtistConflict ExclusionReason = "artist_conflict"
	ExcludedBadReleaseDate ExclusionReason = "bad_release_date"
	ExcludedNoDuration     ExclusionReason = "no_duration"
	ExcludedShortDuration  ExclusionReason = "short_duration"
	ExcludedEmptyTitle     ExclusionReason = "empty_title"
	ExcludedEmptyArtist    ExclusionReason = "empty_artist"
	ExcludedNoGenre        ExclusionReason = "no_genre"
)

// exclusionOrder is the report order of every exclusion reason.
var exclusionOrder = []ExclusionReason{
	ExcludedNoISRC,
	ExcludedArtistConflict,
	ExcludedBadReleaseDate,
	ExcludedNoDuration,
	ExcludedShortDuration,
	ExcludedEmptyTitle,
	ExcludedEmptyArtist,
	ExcludedNoGenre,
}

type Exclusions map[ExclusionReason]int

type CellCount struct {
	Category musicv1.Category
	Songs    int
	Open     bool
}

type Build struct {
	Catalog    musicv1.Catalog
	Manifest   musicv1.Manifest
	Projection musicv1.CatalogProjection
	Cells      []CellCount // 풀 후보 칸 전부, 열림·닫힘 포함

	// genders maps every target song ISRC to Song.Gender. Verify needs it for
	// the REQ-CLS-03 check because the encoded files carry no artist gender.
	genders map[string]string
}

type Files struct {
	Catalog    []byte
	Manifest   []byte
	Projection []byte
}

type Sample struct {
	GenreID     string
	ISRC        string
	Title       string
	Artist      string
	AppleSongID string
}

type ReportInput struct {
	Version     string
	GeneratedAt time.Time
	Elapsed     time.Duration
	Revision    string
	Rows        []SourceRow
	Songs       []Song
	Exclusions  Exclusions
	Build       Build
	Files       Files
	Samples     []Sample
}

// MinPoolSongs is the REQ-POOL-01 lower bound of distinct ISRCs per pool.
const MinPoolSongs = 300

// samplesPerGenre is the REQ-CHK-04 number of samples per genre.
const samplesPerGenre = 3

type genreDef struct {
	dbName string
	id     string
	label  string
}

// genres is the REQ-CLS-05 table, in display order. It is the only mapping
// from DB genre names to catalog genre IDs and labels.
var genres = []genreDef{
	{dbName: "발라드", id: "ballad", label: "발라드"},
	{dbName: "댄스", id: "dance", label: "댄스"},
	{dbName: "힙합", id: "hiphop", label: "힙합"},
	{dbName: "R&B", id: "rnb", label: "R&B"},
	{dbName: "락", id: "rock", label: "락"},
	{dbName: "인디", id: "indie", label: "인디"},
	{dbName: "POP", id: "pop", label: "팝송"},
}

// otherGenreNames are DB genres that only reach genre-all cells (REQ-CLS-06).
var otherGenreNames = map[string]bool{"트로트": true, "J-POP": true}

// genderMergedGenres never get male/female allowed requests (REQ-CLS-09).
var genderMergedGenres = map[string]bool{"hiphop": true, "rock": true, "indie": true}

// decades lists each catalog decade (REQ-CLS-01, display order) with its first year.
var decades = []struct {
	id    string
	start int
}{
	{id: "2000s", start: 2000},
	{id: "2010s", start: 2010},
	{id: "2020s", start: 2020},
}
