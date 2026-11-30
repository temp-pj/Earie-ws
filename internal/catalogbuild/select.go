package catalogbuild

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"temp-ws/internal/game"
)

var releaseDatePattern = regexp.MustCompile(`^\d{4}\.\d{2}\.\d{2}$`)

const (
	dbDateLayout = "2006.01.02"
	minDuration  = 40 // 초, REQ-SRC-03
)

// SelectSongs applies REQ-SRC-02~05 and the design.md 6장 selection order.
// Each excluded ISRC is counted once, under the first reason it hits; rows
// without an ISRC are counted per row. The result is sorted by ISRC (byte order)
// and does not depend on the order of rows.
func SelectSongs(rows []SourceRow) ([]Song, Exclusions, error) {
	for _, r := range rows {
		if r.DurationMS != nil && r.AppleSongID == nil {
			return nil, nil, fmt.Errorf("song %d has duration_ms without apple_song_id (EDGE-06)", r.SongID)
		}
	}

	ex := make(Exclusions, len(exclusionOrder))
	for _, reason := range exclusionOrder {
		ex[reason] = 0
	}
	groups := make(map[string][]SourceRow)
	for _, r := range rows {
		if r.ISRC == nil {
			ex[ExcludedNoISRC]++
			continue
		}
		groups[*r.ISRC] = append(groups[*r.ISRC], r)
	}

	isrcs := make([]string, 0, len(groups))
	for isrc := range groups {
		isrcs = append(isrcs, isrc)
	}
	slices.Sort(isrcs)

	songs := make([]Song, 0, len(isrcs))
	for _, isrc := range isrcs {
		song, reason, err := selectGroup(isrc, groups[isrc])
		if err != nil {
			return nil, nil, err
		}
		if reason != "" {
			ex[reason]++
			continue
		}
		songs = append(songs, song)
	}
	return songs, ex, nil
}

// selectGroup turns the rows sharing one ISRC into a Song, or returns the first
// exclusion reason in design.md 6장 order.
func selectGroup(isrc string, rows []SourceRow) (Song, ExclusionReason, error) {
	// 2-1
	for _, r := range rows[1:] {
		if r.ArtistID != rows[0].ArtistID {
			return Song{}, ExcludedArtistConflict, nil
		}
	}

	// 2-2, 3: representative row is the earliest valid date, then the smallest SongID.
	var rep *SourceRow
	var repDate time.Time
	for i := range rows {
		date, ok := parseReleaseDate(rows[i].ReleaseDate)
		if !ok {
			continue
		}
		if rep == nil || date.Before(repDate) || (date.Equal(repDate) && rows[i].SongID < rep.SongID) {
			rep, repDate = &rows[i], date
		}
	}
	if rep == nil {
		return Song{}, ExcludedBadReleaseDate, nil
	}

	// 2-3, 2-4
	var minMS *int
	for _, r := range rows {
		if r.DurationMS != nil && (minMS == nil || *r.DurationMS < *minMS) {
			minMS = r.DurationMS
		}
	}
	if minMS == nil {
		return Song{}, ExcludedNoDuration, nil
	}
	duration := *minMS / 1000
	if duration < minDuration {
		return Song{}, ExcludedShortDuration, nil
	}

	// 2-5, 2-6
	if rep.Title == "" || game.PrimaryTitle(rep.Title) == "" {
		return Song{}, ExcludedEmptyTitle, nil
	}
	if strings.TrimSpace(rep.ArtistName) == "" {
		return Song{}, ExcludedEmptyArtist, nil
	}

	// 2-7
	names := make(map[string]bool)
	for _, r := range rows {
		for _, name := range r.GenreNames {
			names[name] = true
		}
	}
	if len(names) == 0 {
		return Song{}, ExcludedNoGenre, nil
	}

	// 4: Apple song ID of the shortest duration, smallest string on ties.
	appleSongID := ""
	found := false
	for _, r := range rows {
		if r.DurationMS == nil || *r.DurationMS != *minMS {
			continue
		}
		if !found || *r.AppleSongID < appleSongID {
			appleSongID, found = *r.AppleSongID, true
		}
	}

	// 6
	song := Song{
		ISRC:        isrc,
		Title:       rep.Title,
		Artist:      rep.ArtistName,
		ReleaseDate: repDate.Format(time.DateOnly),
		Year:        repDate.Year(),
		Duration:    duration,
		Gender:      genderID(rep.ArtistGender),
		GenreIDs:    []string{},
		AppleSongID: appleSongID,
	}
	known := make(map[string]bool, len(genres))
	for _, g := range genres {
		known[g.dbName] = true
	}
	for name := range names {
		switch {
		case otherGenreNames[name]:
			song.OtherGenre = true
		case !known[name]:
			return Song{}, "", fmt.Errorf("ISRC %s has genre %q outside the REQ-CLS-05 table", isrc, name)
		}
	}
	for _, g := range genres {
		if names[g.dbName] {
			song.GenreIDs = append(song.GenreIDs, g.id)
		}
	}
	return song, "", nil
}

// parseReleaseDate accepts only a real YYYY.MM.DD date (EDGE-03).
func parseReleaseDate(value *string) (time.Time, bool) {
	if value == nil || !releaseDatePattern.MatchString(*value) {
		return time.Time{}, false
	}
	date, err := time.Parse(dbDateLayout, *value)
	if err != nil || date.Format(dbDateLayout) != *value {
		return time.Time{}, false
	}
	return date, true
}

func genderID(gender *string) string {
	if gender == nil {
		return ""
	}
	switch *gender {
	case "남성":
		return "male"
	case "여성":
		return "female"
	default:
		return ""
	}
}
