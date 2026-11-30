package catalogbuild

import (
	"maps"
	"slices"
	"strings"
	"testing"
)

const isrcX = "KRXXX0000001"

func TestSelectSongsExclusionReasons(t *testing.T) {
	cases := []struct {
		name   string
		rows   func(g *rowGen) []SourceRow
		reason ExclusionReason
		count  int
	}{
		{"no_isrc counts rows", func(g *rowGen) []SourceRow {
			a, b := g.row(isrcX), g.row(isrcX)
			a.ISRC, b.ISRC = nil, nil
			return []SourceRow{a, b}
		}, ExcludedNoISRC, 2},
		{"artist_conflict", func(g *rowGen) []SourceRow {
			return []SourceRow{g.row(isrcX, withArtistID(1)), g.row(isrcX, withArtistID(2))}
		}, ExcludedArtistConflict, 1},
		{"no_duration", func(g *rowGen) []SourceRow {
			return []SourceRow{g.row(isrcX, func(r *SourceRow) { r.DurationMS, r.AppleSongID = nil, nil })}
		}, ExcludedNoDuration, 1},
		{"short_duration EDGE-02 39999ms", func(g *rowGen) []SourceRow {
			return []SourceRow{g.row(isrcX, withDuration(39_999, "1"))}
		}, ExcludedShortDuration, 1},
		{"short_duration uses the shortest row", func(g *rowGen) []SourceRow {
			return []SourceRow{g.row(isrcX, withDuration(300_000, "1"), withArtistID(9)), g.row(isrcX, withDuration(30_000, "2"), withArtistID(9))}
		}, ExcludedShortDuration, 1},
		{"empty_title blank", func(g *rowGen) []SourceRow { return []SourceRow{g.row(isrcX, withTitle(""))} }, ExcludedEmptyTitle, 1},
		{"empty_title spaces", func(g *rowGen) []SourceRow { return []SourceRow{g.row(isrcX, withTitle("   "))} }, ExcludedEmptyTitle, 1},
		{"empty_title PrimaryTitle brackets", func(g *rowGen) []SourceRow {
			return []SourceRow{g.row(isrcX, withTitle("(Inst.) [MV]"))}
		}, ExcludedEmptyTitle, 1},
		{"empty_title PrimaryTitle dash", func(g *rowGen) []SourceRow {
			return []SourceRow{g.row(isrcX, withTitle(" - Remix"))}
		}, ExcludedEmptyTitle, 1},
		{"empty_artist blank", func(g *rowGen) []SourceRow {
			return []SourceRow{g.row(isrcX, func(r *SourceRow) { r.ArtistName = "" })}
		}, ExcludedEmptyArtist, 1},
		{"empty_artist spaces", func(g *rowGen) []SourceRow {
			return []SourceRow{g.row(isrcX, func(r *SourceRow) { r.ArtistName = " \t " })}
		}, ExcludedEmptyArtist, 1},
		// 11장 REQ-SRC-03 예시 "장르가 OST뿐": OST is not one of the 9 DB genres,
		// so the song has no genre row among them.
		{"no_genre", func(g *rowGen) []SourceRow {
			return []SourceRow{g.row(isrcX, withGenres()), g.row(isrcX, withGenres(), withArtistID(0))}
		}, ExcludedNoGenre, 1},
	}
	for _, d := range []string{"2005.00.00", "2005.02.30", "2005.03", "2005", "2005-03-01", "2005.3.01", "", " 2005.03.01"} {
		cases = append(cases, struct {
			name   string
			rows   func(g *rowGen) []SourceRow
			reason ExclusionReason
			count  int
		}{"bad_release_date EDGE-03 " + d, func(g *rowGen) []SourceRow {
			return []SourceRow{g.row(isrcX, withDate(d))}
		}, ExcludedBadReleaseDate, 1})
	}
	cases = append(cases, struct {
		name   string
		rows   func(g *rowGen) []SourceRow
		reason ExclusionReason
		count  int
	}{"bad_release_date null", func(g *rowGen) []SourceRow {
		return []SourceRow{g.row(isrcX, func(r *SourceRow) { r.ReleaseDate = nil })}
	}, ExcludedBadReleaseDate, 1})

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := &rowGen{}
			rows := tc.rows(g)
			// Align artist IDs inside the ISRC group unless the case is about them.
			if tc.reason != ExcludedArtistConflict {
				for i := range rows {
					rows[i].ArtistID = 77
				}
			}
			songs, ex := mustSelect(t, rows)
			if len(songs) != 0 {
				t.Fatalf("songs = %+v, want none", songs)
			}
			want := zeroExclusions()
			want[tc.reason] = tc.count
			if !maps.Equal(ex, want) {
				t.Fatalf("exclusions = %v, want %v", ex, want)
			}
		})
	}
}

func zeroExclusions() Exclusions {
	ex := Exclusions{}
	for _, r := range exclusionOrder {
		ex[r] = 0
	}
	return ex
}

// Each ISRC is counted once, under the first reason in design.md 6장 order.
func TestSelectSongsFirstReasonOnly(t *testing.T) {
	cases := []struct {
		name string
		opts []func(*SourceRow)
		want ExclusionReason
	}{
		{"bad date over no duration", []func(*SourceRow){withDate("2005"), func(r *SourceRow) { r.DurationMS, r.AppleSongID = nil, nil }}, ExcludedBadReleaseDate},
		{"no duration over empty title", []func(*SourceRow){withTitle(""), func(r *SourceRow) { r.DurationMS, r.AppleSongID = nil, nil }}, ExcludedNoDuration},
		{"short over empty title", []func(*SourceRow){withTitle(""), withDuration(1_000, "1")}, ExcludedShortDuration},
		{"empty title over empty artist", []func(*SourceRow){withTitle(""), func(r *SourceRow) { r.ArtistName = "" }}, ExcludedEmptyTitle},
		{"empty artist over no genre", []func(*SourceRow){withGenres(), func(r *SourceRow) { r.ArtistName = "" }}, ExcludedEmptyArtist},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := &rowGen{}
			_, ex := mustSelect(t, []SourceRow{g.row(isrcX, tc.opts...)})
			want := zeroExclusions()
			want[tc.want] = 1
			if !maps.Equal(ex, want) {
				t.Fatalf("exclusions = %v, want %v", ex, want)
			}
		})
	}
	t.Run("artist conflict over bad date", func(t *testing.T) {
		g := &rowGen{}
		_, ex := mustSelect(t, []SourceRow{g.row(isrcX, withDate("x")), g.row(isrcX, withDate("y"))})
		if ex[ExcludedArtistConflict] != 1 || ex[ExcludedBadReleaseDate] != 0 {
			t.Fatalf("exclusions = %v", ex)
		}
	})
}

// EDGE-02, REQ-SRC-05 (11장: 215,999ms → 215).
func TestSelectSongsDuration(t *testing.T) {
	for _, tc := range []struct {
		ms   int
		want int
	}{{40_000, 40}, {40_999, 40}, {215_999, 215}} {
		g := &rowGen{}
		songs, _ := mustSelect(t, []SourceRow{g.row(isrcX, withDuration(tc.ms, "1"))})
		if len(songs) != 1 || songs[0].Duration != tc.want {
			t.Fatalf("duration_ms %d: songs = %+v, want duration %d", tc.ms, songs, tc.want)
		}
	}
}

// design.md 6장 4: shortest duration, then the smallest Apple song ID among its rows.
func TestSelectSongsShortestDurationAndAppleID(t *testing.T) {
	g := &rowGen{}
	rows := []SourceRow{
		g.row(isrcX, withArtistID(5), withDuration(200_500, "100")),
		g.row(isrcX, withArtistID(5), withDuration(199_999, "500")),
		g.row(isrcX, withArtistID(5), withDuration(199_999, "300")),
		g.row(isrcX, withArtistID(5), func(r *SourceRow) { r.DurationMS, r.AppleSongID = nil, nil }),
	}
	songs, _ := mustSelect(t, rows)
	if len(songs) != 1 || songs[0].Duration != 199 || songs[0].AppleSongID != "300" {
		t.Fatalf("songs = %+v, want duration 199 apple 300", songs)
	}
}

// 11장 REQ-SRC-04 예시, EDGE-04.
func TestSelectSongsRepresentativeRow(t *testing.T) {
	g := &rowGen{}
	rows := []SourceRow{
		g.row(isrcX, withSongID(10), withArtistID(1), withDate("2012.05.01"), withTitle("열번"), withGenres("발라드")),
		g.row(isrcX, withSongID(3), withArtistID(1), withDate("2014.01.01"), withTitle("삼번"), withGenres("댄스")),
	}
	for _, order := range [][]SourceRow{rows, {rows[1], rows[0]}} {
		songs, _ := mustSelect(t, order)
		if len(songs) != 1 {
			t.Fatalf("songs = %+v", songs)
		}
		s := songs[0]
		if s.Title != "열번" || s.ReleaseDate != "2012-05-01" || s.Year != 2012 || !slices.Equal(s.GenreIDs, []string{"ballad", "dance"}) {
			t.Fatalf("song = %+v, want row 10 with ballad+dance", s)
		}
	}

	t.Run("same date picks smallest song ID", func(t *testing.T) {
		g := &rowGen{}
		a := g.row(isrcX, withSongID(7), withArtistID(1), withTitle("칠번"))
		b := g.row(isrcX, withSongID(5), withArtistID(1), withTitle("오번"))
		for _, order := range [][]SourceRow{{a, b}, {b, a}} {
			songs, _ := mustSelect(t, order)
			if songs[0].Title != "오번" {
				t.Fatalf("title = %q, want row 5", songs[0].Title)
			}
		}
	})

	t.Run("EDGE-03 invalid date row is never representative", func(t *testing.T) {
		g := &rowGen{}
		bad := g.row(isrcX, withSongID(1), withArtistID(1), withDate("2001.02.30"), withTitle("잘못"))
		good := g.row(isrcX, withSongID(2), withArtistID(1), withDate("2010.01.01"), withTitle("정상"))
		songs, _ := mustSelect(t, []SourceRow{bad, good})
		if len(songs) != 1 || songs[0].Title != "정상" || songs[0].Year != 2010 {
			t.Fatalf("songs = %+v, want row 2", songs)
		}
	})
}

// EDGE-05, REQ-CLS-07, REQ-CLS-05 순서.
func TestSelectSongsGenres(t *testing.T) {
	g := &rowGen{}
	rows := []SourceRow{
		g.row(isrcX, withArtistID(1), withGenres()),
		g.row(isrcX, withArtistID(1), withGenres("POP", "R&B", "락")),
		g.row(isrcX, withArtistID(1), withGenres("댄스", "발라드", "인디", "힙합", "POP")),
	}
	songs, _ := mustSelect(t, rows)
	want := []string{"ballad", "dance", "hiphop", "rnb", "rock", "indie", "pop"}
	if len(songs) != 1 || !slices.Equal(songs[0].GenreIDs, want) || songs[0].OtherGenre {
		t.Fatalf("songs = %+v, want genres %v", songs, want)
	}

	for _, tc := range []struct {
		names     []string
		wantIDs   []string
		wantOther bool
	}{
		{[]string{"트로트"}, []string{}, true},
		{[]string{"J-POP"}, []string{}, true},
		{[]string{"J-POP", "발라드"}, []string{"ballad"}, true},
	} {
		g := &rowGen{}
		songs, _ := mustSelect(t, []SourceRow{g.row(isrcX, withGenres(tc.names...))})
		if len(songs) != 1 || !slices.Equal(songs[0].GenreIDs, tc.wantIDs) || songs[0].OtherGenre != tc.wantOther {
			t.Fatalf("%v: songs = %+v", tc.names, songs)
		}
	}
}

func TestSelectSongsGender(t *testing.T) {
	for _, tc := range []struct {
		gender *string
		want   string
	}{{ptr("남성"), "male"}, {ptr("여성"), "female"}, {ptr("혼성"), ""}, {ptr("-"), ""}, {nil, ""}} {
		g := &rowGen{}
		songs, _ := mustSelect(t, []SourceRow{g.row(isrcX, func(r *SourceRow) { r.ArtistGender = tc.gender })})
		if songs[0].Gender != tc.want {
			t.Fatalf("gender %v: got %q, want %q", tc.gender, songs[0].Gender, tc.want)
		}
	}
}

// REQ-FILE-04 and design.md 6장 7: raw DB title/artist, ISRC byte order.
func TestSelectSongsOutput(t *testing.T) {
	g := &rowGen{}
	rows := []SourceRow{
		g.row("KRB000000002", withTitle("사랑 (feat. 누군가) - Remix")),
		g.row("KRA000000001", func(r *SourceRow) { r.ArtistName = " 원래 이름 " }),
		g.row("KRA000000003"),
	}
	songs, _ := mustSelect(t, rows)
	var isrcs []string
	for _, s := range songs {
		isrcs = append(isrcs, s.ISRC)
	}
	if !slices.Equal(isrcs, []string{"KRA000000001", "KRA000000003", "KRB000000002"}) {
		t.Fatalf("order = %v", isrcs)
	}
	if songs[0].Artist != " 원래 이름 " || songs[2].Title != "사랑 (feat. 누군가) - Remix" {
		t.Fatalf("title/artist changed: %+v", songs)
	}
}

// EDGE-06: duration_ms without apple_song_id fails, on any row.
func TestSelectSongsDurationWithoutAppleID(t *testing.T) {
	g := &rowGen{}
	for _, r := range []SourceRow{
		g.row(isrcX, func(r *SourceRow) { r.AppleSongID = nil }),
		g.row(isrcX, func(r *SourceRow) { r.AppleSongID, r.ISRC = nil, nil }),
	} {
		if _, _, err := SelectSongs([]SourceRow{r}); err == nil || !strings.Contains(err.Error(), "EDGE-06") {
			t.Fatalf("err = %v, want EDGE-06 failure", err)
		}
	}
}

func TestSelectSongsUnknownGenreFails(t *testing.T) {
	g := &rowGen{}
	if _, _, err := SelectSongs([]SourceRow{g.row(isrcX, withGenres("OST"))}); err == nil {
		t.Fatal("SelectSongs accepted a genre outside the REQ-CLS-05 table")
	}
}
