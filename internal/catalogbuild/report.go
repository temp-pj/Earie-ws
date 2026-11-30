package catalogbuild

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

var exclusionLabels = map[ExclusionReason]string{
	ExcludedNoISRC:         "ISRC 없음(행 단위)",
	ExcludedArtistConflict: "같은 ISRC의 artist_id가 서로 다름",
	ExcludedBadReleaseDate: "실제 날짜인 release_date가 없음",
	ExcludedNoDuration:     "곡 길이 없음",
	ExcludedShortDuration:  "곡 길이 40초 미만",
	ExcludedEmptyTitle:     "제목이 비었거나 정답 문자열이 빔",
	ExcludedEmptyArtist:    "아티스트 이름이 빔",
	ExcludedNoGenre:        "장르 없음",
}

// RenderReport renders report.md with the design.md 6장 items in order.
func RenderReport(in ReportInput) []byte {
	var w bytes.Buffer
	line := func(format string, args ...any) { fmt.Fprintf(&w, format+"\n", args...) }

	revision := in.Revision
	if revision == "" {
		revision = "unknown"
	}
	line("# 카탈로그 생성 보고서 %s", in.Version)
	line("")
	line("## 1. 실행 정보")
	line("")
	line("- 버전: %s", in.Version)
	line("- 생성 시각(UTC): %s", in.GeneratedAt.UTC().Format(time.RFC3339))
	line("- 소요 시간: %s", in.Elapsed.Round(time.Millisecond))
	line("- 도구 커밋: %s", revision)
	line("")

	withISRC := 0
	isrcs := make(map[string]bool)
	for _, r := range in.Rows {
		if r.ISRC != nil {
			withISRC++
			isrcs[*r.ISRC] = true
		}
	}
	line("## 2. 입력")
	line("")
	line("- DB 행 수: %d", len(in.Rows))
	line("- ISRC 있는 행 수: %d", withISRC)
	line("- 고유 ISRC 수: %d", len(isrcs))
	line("")

	line("## 3. 제외 사유별 수")
	line("")
	line("| 사유 | 설명 | 수 |")
	line("|---|---|---:|")
	for _, reason := range exclusionOrder {
		line("| %s | %s | %d |", reason, exclusionLabels[reason], in.Exclusions[reason])
	}
	line("")

	var before2000, otherOnly int
	byDecade := make(map[string]int)
	for _, s := range in.Songs {
		if s.Year < 2000 {
			before2000++
		}
		for _, d := range decades {
			if s.Year >= d.start && s.Year <= d.start+9 {
				byDecade[d.id]++
			}
		}
		if s.OtherGenre && len(s.GenreIDs) == 0 {
			otherOnly++
		}
	}
	line("## 4. 대상 곡")
	line("")
	line("- 대상 곡 수: %d", len(in.Songs))
	line("- 2000 미만: %d", before2000)
	for _, d := range decades {
		line("- %s: %d", d.id, byDecade[d.id])
	}
	line("- 트로트·J-POP 장르만 있어 장르 all 칸에만 들어가는 곡: %d", otherOnly)
	line("")

	line("## 5. 파일 SHA-256")
	line("")
	line("| 파일 | SHA-256 |")
	line("|---|---|")
	line("| catalog.json | %s |", sha256Hex(in.Files.Catalog))
	line("| manifest.json | %s |", sha256Hex(in.Files.Manifest))
	line("| catalog-projection.json | %s |", sha256Hex(in.Files.Projection))
	line("")

	open := 0
	for _, c := range in.Build.Cells {
		if c.Open {
			open++
		}
	}
	line("## 6. 풀 후보 칸 (%d칸, 열림 %d, 닫힘 %d)", len(in.Build.Cells), open, len(in.Build.Cells)-open)
	line("")
	line("| 연대 | 구성 | 성별 | 장르 | 곡 수 | 상태 |")
	line("|---|---|---|---|---:|---|")
	for _, c := range in.Build.Cells {
		state := "닫힘"
		if c.Open {
			state = "열림"
		}
		line("| %s | %s | %s | %s | %d | %s |", c.Category.Decade, c.Category.ArtistType, c.Category.Gender, c.Category.Genre, c.Songs, state)
	}
	line("")

	line("## 7. 허용 조합 (%d개)", len(in.Build.Catalog.AllowedRequests))
	line("")
	line("| # | 연대 | 구성 | 성별 | 장르 |")
	line("|---:|---|---|---|---|")
	for i, r := range in.Build.Catalog.AllowedRequests {
		line("| %d | %s | %s | %s | %s |", i+1, r.Decade, r.ArtistType, r.Gender, r.Genre)
	}
	line("")

	line("## 8. 검사 결과")
	line("")
	line("| 항목 | 결과 |")
	line("|---|---|")
	for _, c := range runChecks(in.Build, in.Files) {
		result := "통과"
		if c.err != nil {
			result = "실패: " + cell(c.err.Error())
		}
		line("| %s | %s |", c.name, result)
	}
	line("")

	line("## 9. 샘플 %d곡", len(in.Samples))
	line("")
	line("| 장르 | ISRC | 제목 | 아티스트 | Apple Music | 판정 |")
	line("|---|---|---|---|---|---|")
	for _, s := range in.Samples {
		line("| %s | %s | %s | %s | %s |  |", s.GenreID, s.ISRC, cell(s.Title), cell(s.Artist), appleMusicURL(s.AppleSongID))
	}
	return w.Bytes()
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// cell keeps a value inside one Markdown table cell.
func cell(s string) string {
	return strings.NewReplacer("|", `\|`, "\r", " ", "\n", " ").Replace(s)
}
