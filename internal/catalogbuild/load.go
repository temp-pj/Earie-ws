package catalogbuild

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/lib/pq"
)

// loadRowsQuery is the design.md 6장 query, unchanged.
const loadRowsQuery = `SELECT s.id, s.isrc, s.title, s.artist_id, a.name, a.gender, s.release_date,
       s.duration_ms, s.apple_song_id,
       COALESCE(array_agg(g.name ORDER BY g.name) FILTER (WHERE g.name IS NOT NULL), '{}')
FROM songs s
JOIN artists a ON a.id = s.artist_id
LEFT JOIN song_genres sg ON sg.song_id = s.id
LEFT JOIN genres g ON g.id = sg.genre_id
GROUP BY s.id, a.id
ORDER BY s.id`

// LoadRows reads every song row with its artist and genres. A NULL title or
// artist name becomes "" so SelectSongs excludes it instead of failing the scan.
func LoadRows(ctx context.Context, db *sql.DB) ([]SourceRow, error) {
	rows, err := db.QueryContext(ctx, loadRowsQuery)
	if err != nil {
		return nil, fmt.Errorf("query songs: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var result []SourceRow
	for rows.Next() {
		var (
			r                         SourceRow
			isrc, title, name, gender sql.NullString
			releaseDate, appleSongID  sql.NullString
			durationMS                sql.NullInt64
			genreNames                pq.StringArray
		)
		if err := rows.Scan(&r.SongID, &isrc, &title, &r.ArtistID, &name, &gender, &releaseDate,
			&durationMS, &appleSongID, &genreNames); err != nil {
			return nil, fmt.Errorf("scan song row: %w", err)
		}
		r.ISRC = nullString(isrc)
		r.Title = title.String
		r.ArtistName = name.String
		r.ArtistGender = nullString(gender)
		r.ReleaseDate = nullString(releaseDate)
		r.AppleSongID = nullString(appleSongID)
		if durationMS.Valid {
			v := int(durationMS.Int64)
			r.DurationMS = &v
		}
		r.GenreNames = []string(genreNames)
		if r.GenreNames == nil {
			r.GenreNames = []string{}
		}
		result = append(result, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read song rows: %w", err)
	}
	return result, nil
}

func nullString(v sql.NullString) *string {
	if !v.Valid {
		return nil
	}
	s := v.String
	return &s
}
