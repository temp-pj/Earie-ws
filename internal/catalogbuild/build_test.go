package catalogbuild

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"temp-ws/internal/matchmaking/criteria"
	musicv1 "temp-ws/internal/music/v1"
)

const (
	all    = musicv1.All
	any_   = musicv1.Any
	male   = musicv1.GenderMale
	female = musicv1.GenderFemale
)

// requirements.md 8장 상황별 동작 표, one test row per table row and axis.
func TestSongInCellTable8(t *testing.T) {
	base := Song{Year: 2015, Gender: "male", GenreIDs: []string{"ballad"}}
	with := func(f func(*Song)) Song {
		s := base
		s.GenreIDs = slices.Clone(base.GenreIDs)
		f(&s)
		return s
	}
	type check struct {
		cell musicv1.Category
		want bool
	}
	cases := []struct {
		name   string
		song   Song
		checks []check
	}{
		{"발매 연도 2000~2029: 해당 연대만, 연대 all 들어감", with(func(s *Song) { s.Year = 2005 }), []check{
			{cat("2000s", all, all), true}, {cat("2010s", all, all), false}, {cat("2020s", all, all), false}, {cat(all, all, all), true},
		}},
		{"연대 경계 2009/2010/2029", with(func(s *Song) { s.Year = 2009 }), []check{
			{cat("2000s", all, all), true}, {cat("2010s", all, all), false},
		}},
		{"연대 경계 2010", with(func(s *Song) { s.Year = 2010 }), []check{
			{cat("2000s", all, all), false}, {cat("2010s", all, all), true},
		}},
		{"연대 경계 2029", with(func(s *Song) { s.Year = 2029 }), []check{
			{cat("2020s", all, all), true}, {cat(all, all, all), true},
		}},
		{"발매 연도 2000 미만: 연대 칸 안 들어감, 연대 all 들어감", with(func(s *Song) { s.Year = 1999 }), []check{
			{cat("2000s", all, all), false}, {cat("2010s", all, all), false}, {cat("2020s", all, all), false}, {cat(all, all, all), true},
		}},
		{"아티스트 성별 남성", base, []check{
			{cat(all, male, all), true}, {cat(all, female, all), false}, {cat(all, all, all), true},
		}},
		{"아티스트 성별 여성", with(func(s *Song) { s.Gender = "female" }), []check{
			{cat(all, male, all), false}, {cat(all, female, all), true}, {cat(all, all, all), true},
		}},
		{"아티스트 성별 혼성/-/null", with(func(s *Song) { s.Gender = "" }), []check{
			{cat(all, male, all), false}, {cat(all, female, all), false}, {cat(all, all, all), true},
		}},
		{"장르 7개 중 하나 이상: 속한 장르 전부", with(func(s *Song) { s.GenreIDs = []string{"ballad", "rock"} }), []check{
			{cat(all, all, "ballad"), true}, {cat(all, all, "rock"), true}, {cat(all, all, "dance"), false}, {cat(all, all, all), true},
		}},
		{"장르가 트로트·J-POP뿐", with(func(s *Song) { s.GenreIDs = []string{}; s.OtherGenre = true }), []check{
			{cat(all, all, "ballad"), false}, {cat(all, all, "pop"), false}, {cat(all, all, all), true},
		}},
		{"세 축 모두 맞아야 함", base, []check{
			{cat("2010s", male, "ballad"), true}, {cat("2010s", female, "ballad"), false}, {cat("2000s", male, "ballad"), false}, {cat("2010s", male, "dance"), false},
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, c := range tc.checks {
				if got := songInCell(tc.song, c.cell); got != c.want {
					t.Errorf("songInCell(%+v, %v) = %v, want %v", tc.song, c.cell, got, c.want)
				}
			}
		})
	}
}

// requirements.md 8장 마지막 행: REQ-SRC-03 제외 대상은 어느 칸에도 없다.
func TestExcludedSongIsInNoCell(t *testing.T) {
	g := &rowGen{}
	rows := g.songs("BAL", MinPoolSongs, 2015, "남성", "발라드")
	excluded := []SourceRow{
		g.row("KRZZZ0000001", withDuration(39_999, "1")),
		g.row("KRZZZ0000002", withDate("2015.02.30")),
		g.row("KRZZZ0000003", withGenres()),
		g.row("KRZZZ0000004", withTitle("")),
	}
	b, _ := mustBuild(t, testVersion, append(rows, excluded...))
	for _, r := range excluded {
		if got := poolsWith(b, *r.ISRC); len(got) != 0 || inManifest(b, *r.ISRC) {
			t.Fatalf("excluded %s is in pools %v or manifest", *r.ISRC, got)
		}
	}
	if c := cellCount(t, b, cat(all, all, all)); c.Songs != MinPoolSongs {
		t.Fatalf("all cell = %+v, want %d songs", c, MinPoolSongs)
	}
}

// EDGE-01, REQ-POOL-01, DONE-07: 299 closes, 300 opens.
func TestPoolBoundary299And300(t *testing.T) {
	for _, tc := range []struct {
		dance int
		open  bool
	}{{299, false}, {300, true}} {
		g := &rowGen{}
		rows := append(g.songs("BAL", MinPoolSongs, 2015, "남성", "발라드"), g.songs("DAN", tc.dance, 2015, "여성", "댄스")...)
		b, _ := mustBuild(t, testVersion, rows)
		for _, c := range []musicv1.Category{cat(all, all, "dance"), cat("2010s", female, "dance"), cat(all, female, "dance")} {
			cc := cellCount(t, b, c)
			_, hasPool := pool(b, c)
			if cc.Songs != tc.dance || cc.Open != tc.open || hasPool != tc.open {
				t.Fatalf("dance=%d cell %v = %+v, pool %v; want open %v", tc.dance, c, cc, hasPool, tc.open)
			}
		}
		allowed := slices.Contains(b.Catalog.AllowedRequests, req(any_, any_, "dance"))
		if allowed != tc.open {
			t.Fatalf("dance=%d: {any,any,any,dance} allowed = %v, want %v", tc.dance, allowed, tc.open)
		}
	}
}

// REQ-POOL-06, EDGE-13.
func TestBuildCatalogFailsWithoutAllAnyRequest(t *testing.T) {
	g := &rowGen{}
	for name, rows := range map[string][]SourceRow{
		"zero rows":          nil,
		"all rows excluded":  {g.row(isrcX, withGenres())},
		"299 target songs":   g.songs("BAL", MinPoolSongs-1, 2015, "남성", "발라드"),
		"299 with other 299": append(g.songs("ONE", 150, 2015, "남성", "발라드"), g.songs("TWO", 149, 2015, "여성", "댄스")...),
	} {
		songs, _ := mustSelect(t, rows)
		if _, err := BuildCatalog(testVersion, songs); !errors.Is(err, ErrNoAnyRequest) {
			t.Fatalf("%s: err = %v, want ErrNoAnyRequest", name, err)
		}
	}
}

func TestBuildCatalogVersion(t *testing.T) {
	g := &rowGen{}
	songs, _ := mustSelect(t, g.songs("BAL", MinPoolSongs, 2015, "남성", "발라드"))
	for _, v := range []string{"", "..", ".", "test-v1", "2026.11", "2026.13.1", "2026.0.1", "2026.11.0", "2026.11.1/x", "../2026.11.1", "2026.11.01x"} {
		if _, err := BuildCatalog(v, songs); err == nil {
			t.Fatalf("version %q accepted", v)
		}
	}
	for _, v := range []string{"2026.11.1", "2026.1.2", "2027.01.10"} {
		b, err := BuildCatalog(v, songs)
		if err != nil || b.Catalog.Version != v || b.Manifest.CatalogVersion != v || b.Projection.Version != v {
			t.Fatalf("version %q: %v", v, err)
		}
	}
}

func TestBuildCatalogRejectsDuplicateISRC(t *testing.T) {
	g := &rowGen{}
	songs, _ := mustSelect(t, g.songs("BAL", MinPoolSongs, 2015, "남성", "발라드"))
	if _, err := BuildCatalog(testVersion, append(songs, songs[0])); err == nil {
		t.Fatal("duplicate ISRC accepted")
	}
}

// REQ-POOL-02, 04, REQ-CLS-01, 04, 05, 09, design.md 6장 배열 순서.
func TestBuildCatalogShapeAndOrder(t *testing.T) {
	g := &rowGen{}
	rows := allGenreRows(g)
	rows = append(rows, g.songs("FEM", MinPoolSongs, 2005, "여성", "힙합")...)
	b, _ := mustBuild(t, testVersion, rows)

	if !slices.Equal(b.Catalog.Decades, []string{"2000s", "2010s", "2020s"}) {
		t.Fatalf("decades = %v", b.Catalog.Decades)
	}
	wantGenres := []musicv1.Genre{{ID: "ballad", Label: "발라드"}, {ID: "dance", Label: "댄스"}, {ID: "hiphop", Label: "힙합"}, {ID: "rnb", Label: "R&B"}, {ID: "rock", Label: "락"}, {ID: "indie", Label: "인디"}, {ID: "pop", Label: "팝송"}}
	if !slices.Equal(b.Catalog.Genres, wantGenres) {
		t.Fatalf("genres = %v", b.Catalog.Genres)
	}

	// Cells: decade → gender → genre, 4 × 3 × 8, artistType all.
	var wantCells []musicv1.Category
	for _, d := range []string{all, "2000s", "2010s", "2020s"} {
		for _, gd := range []string{all, male, female} {
			for _, gn := range []string{all, "ballad", "dance", "hiphop", "rnb", "rock", "indie", "pop"} {
				wantCells = append(wantCells, cat(d, gd, gn))
			}
		}
	}
	var gotCells []musicv1.Category
	for _, c := range b.Cells {
		gotCells = append(gotCells, c.Category)
	}
	if !slices.Equal(gotCells, wantCells) {
		t.Fatalf("cells order differs:\n got %v\nwant %v", gotCells, wantCells)
	}

	// Pools: open cells in cell order. songIDs in ISRC order.
	var openCells []musicv1.Category
	for _, c := range b.Cells {
		if c.Open {
			openCells = append(openCells, c.Category)
		}
	}
	var poolCats []musicv1.Category
	for _, p := range b.Catalog.Pools {
		poolCats = append(poolCats, p.Category)
		if !slices.IsSorted(p.SongIDs) {
			t.Fatalf("pool %v songIDs not sorted", p.Category)
		}
		if p.Category.ArtistType != all { // INV-02
			t.Fatalf("pool %v artistType", p.Category)
		}
	}
	if !slices.Equal(poolCats, openCells) {
		t.Fatalf("pools %v != open cells %v", poolCats, openCells)
	}
	// REQ-CLS-09, REQ-POOL-02: the gender-merged genre still gets a female pool.
	if _, ok := pool(b, cat(all, female, "hiphop")); !ok {
		t.Fatal("{all,all,female,hiphop} pool missing")
	}

	// Allowed requests: candidate order, artistType any, no gender with merged genres.
	var candidates []musicv1.Category
	for _, d := range []string{any_, all, "2000s", "2010s", "2020s"} {
		for _, gd := range []string{any_, male, female} {
			for _, gn := range []string{any_, "ballad", "dance", "hiphop", "rnb", "rock", "indie", "pop"} {
				if gd != any_ && (gn == "hiphop" || gn == "rock" || gn == "indie") {
					continue
				}
				candidates = append(candidates, req(d, gd, gn))
			}
		}
	}
	if got := requestCandidates(); !slices.Equal(got, candidates) || len(got) != 90 {
		t.Fatalf("request candidates = %d, want 90 in order", len(got))
	}
	var want []musicv1.Category
	poolSet := map[musicv1.Category]bool{}
	for _, p := range b.Catalog.Pools {
		poolSet[p.Category] = true
	}
	for _, r := range candidates {
		self, _ := criteria.MergeRequests(r, r)
		if poolSet[self] {
			want = append(want, r)
		}
	}
	if !slices.Equal(b.Catalog.AllowedRequests, want) {
		t.Fatalf("allowedRequests = %v, want %v", b.Catalog.AllowedRequests, want)
	}
	for _, r := range b.Catalog.AllowedRequests {
		if r.ArtistType != any_ || (genderMergedGenres[r.Genre] && r.Gender != any_) { // INV-02, INV-03
			t.Fatalf("bad allowed request %v", r)
		}
	}
	if slices.Contains(b.Catalog.AllowedRequests, req(any_, female, "hiphop")) {
		t.Fatal("REQ-CLS-09 request allowed")
	}
	if b.Catalog.AllowedRequests[0] != allAnyRequest {
		t.Fatalf("first allowed request = %v", b.Catalog.AllowedRequests[0])
	}
}

// REQ-POOL-03, INV-01, INV-04~06.
func TestBuildCatalogInvariants(t *testing.T) {
	g := &rowGen{}
	rows := allGenreRows(g)
	rows = append(rows, g.songs("MIX", 400, 1990, "혼성", "발라드", "댄스")...)
	rows = append(rows, g.songs("FEM", 350, 2025, "여성", "POP")...)
	rows = append(rows, g.songs("TRO", 120, 2012, "-", "트로트")...)
	b, songs := mustBuild(t, testVersion, rows)

	bySong := map[string]Song{}
	for _, s := range songs {
		bySong[s.ISRC] = s
	}
	union := map[string]bool{}
	for _, p := range b.Catalog.Pools {
		if len(p.SongIDs) < MinPoolSongs {
			t.Fatalf("INV-01: pool %v has %d", p.Category, len(p.SongIDs))
		}
		// REQ-POOL-03: every matching target song, nothing else.
		var want []string
		for _, s := range songs {
			if songInCell(s, p.Category) {
				want = append(want, s.ISRC)
			}
		}
		if !slices.Equal(p.SongIDs, want) {
			t.Fatalf("pool %v is not every matching song", p.Category)
		}
		for _, id := range p.SongIDs {
			union[id] = true
			if gd := p.Category.Gender; gd != all && bySong[id].Gender != gd {
				t.Fatalf("INV-04: %s in %v", id, p.Category)
			}
		}
	}
	if c := cellCount(t, b, cat(all, all, all)); c.Songs != len(songs) || len(songs) != 7*300+400+350+120 {
		t.Fatalf("all cell = %+v, target songs %d", c, len(songs))
	}
	// INV-05: manifest = union of pools, in ISRC order, copied from Song.
	if len(b.Manifest.Songs) != len(union) {
		t.Fatalf("manifest %d songs, pool union %d", len(b.Manifest.Songs), len(union))
	}
	for i, m := range b.Manifest.Songs {
		s := bySong[m.ISRC]
		if !union[m.ISRC] || (i > 0 && b.Manifest.Songs[i-1].ISRC >= m.ISRC) {
			t.Fatalf("manifest[%d] = %s out of order or not pooled", i, m.ISRC)
		}
		if m != (musicv1.ManifestSong{ISRC: s.ISRC, Title: s.Title, Artist: s.Artist, ReleaseDate: s.ReleaseDate, Duration: s.Duration}) {
			t.Fatalf("manifest song %+v differs from %+v", m, s)
		}
	}
	// INV-06.
	if len(b.Projection.Pools) != len(b.Catalog.Pools) {
		t.Fatal("projection pool count")
	}
	for i, p := range b.Catalog.Pools {
		if b.Projection.Pools[i] != (musicv1.PoolProjection{Category: p.Category, SongCount: len(p.SongIDs)}) {
			t.Fatalf("projection pool %d differs", i)
		}
	}
	if !slices.Equal(b.Projection.AllowedRequests, b.Catalog.AllowedRequests) || !slices.Equal(b.Projection.Genres, b.Catalog.Genres) || !slices.Equal(b.Projection.Decades, b.Catalog.Decades) {
		t.Fatal("projection metadata differs")
	}
	// Song order of input does not matter.
	shuffled := slices.Clone(songs)
	slices.Reverse(shuffled)
	b2, err := BuildCatalog(testVersion, shuffled)
	if err != nil {
		t.Fatal(err)
	}
	if f1, f2 := mustEncode(t, b), mustEncode(t, b2); string(f1.Catalog) != string(f2.Catalog) || string(f1.Manifest) != string(f2.Manifest) {
		t.Fatal("BuildCatalog depends on song order")
	}
}

// requirements.md 11장 예시.
func TestRequirementExamples(t *testing.T) {
	t.Run("REQ-POOL-01,04 팝송·2020년대·여성 108곡 닫힘 / REQ-POOL-04 팝송·여성 허용", func(t *testing.T) {
		g := &rowGen{}
		rows := append(g.songs("P25", 108, 2025, "여성", "POP"), g.songs("P15", 300, 2015, "여성", "POP")...)
		b, _ := mustBuild(t, testVersion, rows)
		if c := cellCount(t, b, cat("2020s", female, "pop")); c.Open || c.Songs != 108 {
			t.Fatalf("cell = %+v", c)
		}
		if slices.Contains(b.Catalog.AllowedRequests, req("2020s", female, "pop")) {
			t.Fatal("{2020s,any,female,pop} allowed")
		}
		if _, ok := pool(b, cat(all, female, "pop")); !ok || !slices.Contains(b.Catalog.AllowedRequests, req(any_, female, "pop")) {
			t.Fatal("{any,any,female,pop} not allowed")
		}
	})

	t.Run("REQ-POOL-05 A{any,any,female,pop}+B{2020s,any,any,any} 매칭 안 됨", func(t *testing.T) {
		g := &rowGen{}
		rows := append(g.songs("P25", 108, 2025, "여성", "POP"), g.songs("P15", 300, 2015, "여성", "POP")...)
		rows = append(rows, g.songs("B25", 300, 2025, "남성", "발라드")...)
		b, _ := mustBuild(t, testVersion, rows)
		store := mustLoad(t, mustEncode(t, b))
		a, bb := req(any_, female, "pop"), req("2020s", any_, any_)
		for _, r := range []musicv1.Category{a, bb} {
			if err := store.ValidateRequest(testVersion, r); err != nil {
				t.Fatalf("%v not allowed: %v", r, err)
			}
		}
		if _, ok, err := store.ResolvePair(testVersion, a, bb); ok || err != nil {
			t.Fatalf("ResolvePair = %v, %v; want no match", ok, err)
		}
	})

	t.Run("REQ-CLS-09 힙합·2010년대·여성 요청은 후보에서 빠짐", func(t *testing.T) {
		g := &rowGen{}
		b, _ := mustBuild(t, testVersion, g.songs("HIP", 300, 2015, "여성", "힙합"))
		if _, ok := pool(b, cat("2010s", female, "hiphop")); !ok {
			t.Fatal("{2010s,all,female,hiphop} pool should exist")
		}
		if slices.Contains(b.Catalog.AllowedRequests, req("2010s", female, "hiphop")) || slices.Contains(requestCandidates(), req("2010s", female, "hiphop")) {
			t.Fatal("{2010s,any,female,hiphop} is a candidate")
		}
	})

	t.Run("REQ-CLS-09,REQ-POOL-02 A{any,any,male,any}+B{any,any,any,hiphop} 매칭됨", func(t *testing.T) {
		g := &rowGen{}
		b, _ := mustBuild(t, testVersion, g.songs("HIP", 300, 2015, "남성", "힙합"))
		store := mustLoad(t, mustEncode(t, b))
		resolved, ok, err := store.ResolvePair(testVersion, req(any_, male, any_), req(any_, any_, "hiphop"))
		if err != nil || !ok || resolved != cat(all, male, "hiphop") {
			t.Fatalf("ResolvePair = %v, %v, %v", resolved, ok, err)
		}
	})

	t.Run("REQ-SRC-03 장르 없는 곡은 장르 all 칸에도 없음", func(t *testing.T) {
		g := &rowGen{}
		probe := g.row("KRPRB0000001", withGenres())
		b, _ := mustBuild(t, testVersion, append(g.songs("BAL", 300, 2015, "남성", "발라드"), probe))
		if inManifest(b, *probe.ISRC) || len(poolsWith(b, *probe.ISRC)) != 0 {
			t.Fatal("genre-less song is pooled")
		}
	})

	t.Run("REQ-CLS-03 혼성 그룹의 2010년대 댄스곡", func(t *testing.T) {
		g := &rowGen{}
		rows := append(g.songs("DAM", 300, 2015, "남성", "댄스"), g.songs("DAF", 300, 2015, "여성", "댄스")...)
		probe := g.row("KRPRB0000001", withGender("혼성"), withGenres("댄스"), withDate("2014.03.03"))
		b, _ := mustBuild(t, testVersion, append(rows, probe))
		got := poolsWith(b, *probe.ISRC)
		want := []musicv1.Category{cat(all, all, all), cat(all, all, "dance"), cat("2010s", all, all), cat("2010s", all, "dance")}
		if !slices.Equal(got, want) {
			t.Fatalf("pools = %v, want %v", got, want)
		}
		if _, ok := pool(b, cat("2010s", male, "dance")); !ok {
			t.Fatal("male dance pool should exist for the check to mean something")
		}
	})

	t.Run("REQ-CLS-02 1988년 발라드", func(t *testing.T) {
		g := &rowGen{}
		probe := g.row("KRPRB0000001", withDate("1988.04.01"), withGender("-"))
		b, _ := mustBuild(t, testVersion, append(g.songs("BAL", 300, 2005, "남성", "발라드"), probe))
		got := poolsWith(b, *probe.ISRC)
		if want := []musicv1.Category{cat(all, all, all), cat(all, all, "ballad")}; !slices.Equal(got, want) {
			t.Fatalf("pools = %v, want %v", got, want)
		}
		if _, ok := pool(b, cat("2000s", all, "ballad")); !ok {
			t.Fatal("2000s ballad pool should exist")
		}
	})

	t.Run("REQ-CLS-08 2015년 트로트 곡", func(t *testing.T) {
		g := &rowGen{}
		probe := g.row("KRPRB0000001", withGenres("트로트"), withGender("혼성"))
		b, _ := mustBuild(t, testVersion, append(g.songs("BAL", 300, 2015, "남성", "발라드"), probe))
		got := poolsWith(b, *probe.ISRC)
		if want := []musicv1.Category{cat(all, all, all), cat("2010s", all, all)}; !slices.Equal(got, want) {
			t.Fatalf("pools = %v, want %v", got, want)
		}
	})

	t.Run("REQ-SRC-04 대표 행 10번, 장르 발라드+댄스", func(t *testing.T) {
		g := &rowGen{}
		rows := append(g.songs("BAL", 300, 2015, "남성", "발라드"), g.songs("DAN", 300, 2015, "남성", "댄스")...)
		rows = append(rows,
			g.row(isrcX, withSongID(10), withArtistID(1), withDate("2012.05.01"), withTitle("열번"), withGenres("발라드")),
			g.row(isrcX, withSongID(3), withArtistID(1), withDate("2014.01.01"), withTitle("삼번"), withGenres("댄스")),
		)
		b, _ := mustBuild(t, testVersion, rows)
		i := slices.IndexFunc(b.Manifest.Songs, func(m musicv1.ManifestSong) bool { return m.ISRC == isrcX })
		if i < 0 || b.Manifest.Songs[i].Title != "열번" || b.Manifest.Songs[i].ReleaseDate != "2012-05-01" {
			t.Fatalf("manifest entry = %+v", b.Manifest.Songs)
		}
		got := poolsWith(b, isrcX)
		if !slices.Contains(got, cat(all, all, "ballad")) || !slices.Contains(got, cat(all, all, "dance")) {
			t.Fatalf("pools = %v", got)
		}
	})

	t.Run("REQ-SRC-05 215,999ms → 215", func(t *testing.T) {
		g := &rowGen{}
		probe := g.row("KRPRB0000001", withDuration(215_999, "9"))
		b, _ := mustBuild(t, testVersion, append(g.songs("BAL", 299, 2015, "남성", "발라드"), probe))
		i := slices.IndexFunc(b.Manifest.Songs, func(m musicv1.ManifestSong) bool { return m.ISRC == *probe.ISRC })
		if i < 0 || b.Manifest.Songs[i].Duration != 215 {
			t.Fatalf("manifest = %+v", b.Manifest.Songs[i])
		}
	})

	t.Run("REQ-FILE-02 곡을 추가하고 2026.11.2로 다시 생성", func(t *testing.T) {
		g := &rowGen{}
		rows := g.songs("BAL", 300, 2015, "남성", "발라드")
		b1, _ := mustBuild(t, "2026.11.1", rows)
		b2, _ := mustBuild(t, "2026.11.2", append(rows, g.row("KRNEW0000001")))
		f1, f2 := mustEncode(t, b1), mustEncode(t, b2)
		for _, f := range [][]byte{f2.Catalog, f2.Manifest, f2.Projection} {
			if !strings.Contains(string(f), `"2026.11.2"`) || strings.Contains(string(f), `"2026.11.1"`) {
				t.Fatal("new version not in every file")
			}
		}
		if len(b2.Manifest.Songs) != len(b1.Manifest.Songs)+1 || string(f1.Catalog) == string(f2.Catalog) {
			t.Fatal("added song missing")
		}
	})
}
