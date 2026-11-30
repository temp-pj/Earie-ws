package catalogbuild

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestRenderReport(t *testing.T) {
	g := &rowGen{}
	rows := fullRows(g)
	noISRC := g.row(isrcX)
	noISRC.ISRC = nil
	rows = append(rows, noISRC, g.row("KRSHT0000001", withDuration(1_000, "1")), g.row("KRTRT0000001", withGenres("트로트"), withDate("2021.01.01")))
	rows = append(rows, g.row("KROLD0000001", withDate("1999.12.31"), withTitle("A|B")))
	songs, ex := mustSelect(t, rows)
	b, err := BuildCatalog(testVersion, songs)
	if err != nil {
		t.Fatal(err)
	}
	f := mustEncode(t, b)
	samples, err := PickSamples(testVersion, b, songs)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 11, 30, 9, 30, 0, 0, time.FixedZone("KST", 9*3600))
	report := string(RenderReport(ReportInput{
		Version: testVersion, GeneratedAt: at, Elapsed: 1234567 * time.Microsecond,
		Rows: rows, Songs: songs, Exclusions: ex, Build: b, Files: f, Samples: samples,
	}))

	// design.md 6장 보고서 항목 순서.
	headings := []string{"## 1. 실행 정보", "## 2. 입력", "## 3. 제외 사유별 수", "## 4. 대상 곡", "## 5. 파일 SHA-256", "## 6. 풀 후보 칸", "## 7. 허용 조합", "## 8. 검사 결과", "## 9. 샘플 21곡"}
	last := -1
	for _, h := range headings {
		i := strings.Index(report, h)
		if i <= last {
			t.Fatalf("heading %q missing or out of order", h)
		}
		last = i
	}

	hash := func(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }
	wantLines := []string{
		"- 버전: 2026.11.1",
		"- 생성 시각(UTC): 2026-11-30T00:30:00Z",
		"- 소요 시간: 1.235s",
		"- 도구 커밋: unknown",
		fmt.Sprintf("- DB 행 수: %d", len(rows)),
		fmt.Sprintf("- ISRC 있는 행 수: %d", len(rows)-1),
		fmt.Sprintf("- 고유 ISRC 수: %d", len(rows)-1),
		fmt.Sprintf("- 대상 곡 수: %d", len(songs)),
		"- 2000 미만: 51",
		"- 2000s: 300",
		fmt.Sprintf("- 2010s: %d", 7*300),
		"- 2020s: 1",
		"- 트로트·J-POP 장르만 있어 장르 all 칸에만 들어가는 곡: 1",
		"| catalog.json | " + hash(f.Catalog) + " |",
		"| manifest.json | " + hash(f.Manifest) + " |",
		"| catalog-projection.json | " + hash(f.Projection) + " |",
		fmt.Sprintf("## 6. 풀 후보 칸 (96칸, 열림 %d, 닫힘 %d)", len(b.Catalog.Pools), 96-len(b.Catalog.Pools)),
		fmt.Sprintf("## 7. 허용 조합 (%d개)", len(b.Catalog.AllowedRequests)),
		"| all | all | all | all | " + fmt.Sprint(len(songs)) + " | 열림 |",
		"| 2020s | all | all | rock | 0 | 닫힘 |",
		"| 1 | any | any | any | any |",
		"| no_isrc | ISRC 없음(행 단위) | 1 |",
		"| short_duration | 곡 길이 40초 미만 | 1 |",
		"| artist_conflict | 같은 ISRC의 artist_id가 서로 다름 | 0 |",
		"| empty_artist | 아티스트 이름이 빔 | 0 |",
		"| no_genre | 장르 없음 | 0 |",
	}
	for _, l := range wantLines {
		if !strings.Contains(report, l+"\n") {
			t.Errorf("report missing line %q", l)
		}
	}
	for _, reason := range exclusionOrder {
		if !strings.Contains(report, "| "+string(reason)+" |") {
			t.Errorf("exclusion %s missing", reason)
		}
	}
	if n := strings.Count(report, " | 통과 |"); n != 7 {
		t.Errorf("%d passed checks, want 7", n)
	}
	for _, s := range samples {
		if !strings.Contains(report, "| "+s.GenreID+" | "+s.ISRC+" | ") || !strings.Contains(report, "https://music.apple.com/kr/song/"+s.AppleSongID+" |  |") {
			t.Errorf("sample %+v missing", s)
		}
	}
	if !strings.Contains(RenderReportString(ReportInput{Revision: "abc123"}), "- 도구 커밋: abc123\n") {
		t.Error("revision not rendered")
	}
	if strings.Contains(report, "A|B") {
		t.Error("table cell not escaped")
	}
}

func RenderReportString(in ReportInput) string { return string(RenderReport(in)) }

func TestRenderReportShowsFailedCheck(t *testing.T) {
	g := &rowGen{}
	b, _ := mustBuild(t, testVersion, fullRows(g))
	f := mustEncode(t, b)
	b.genders = nil
	report := string(RenderReport(ReportInput{Build: b, Files: f}))
	if !strings.Contains(report, "REQ-CLS-03 위반 곡이 없음 | 실패: ") {
		t.Fatal("failed check not rendered")
	}
}
