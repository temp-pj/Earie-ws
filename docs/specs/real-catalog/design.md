# 실제 카탈로그 출고 설계 (서버)

> **이 문서의 목표:** 안쪽을 어떻게 나누고 어떻게 만들지를, 어떤 에이전트가 읽어도 같은 구조가 나오게 정한다.
>
> **이 문서에 두지 않는 것:** 무엇을 왜 만드는지는 requirements.md, 서버와 앱이 주고받는 형식은 `docs/specs/random-matchmaking/protocol.md` v1.1, 작업 나누기와 작업 중 행동 규칙은 tasks.md에 둔다.

- 상태: 검토 대기 (미결정 없음)
- 버전: v0.2
- 기준 요구사항 버전: requirements v0.2
- 작성일: 2026-11-29

---

## 1. 기존 코드와 바꿀 부분

### 현재 동작
- `cmd/server/main.go`: `CATALOG_PATH`, `SONG_MANIFEST_PATH` 두 파일을 `music.LoadCatalog`로 읽고, 실패하면 시작하지 않는다. `:8080`에서 `/ws`를 받는다.
- `internal/music/catalog.go`: 로더와 검증. 알 수 없는 필드를 거부하고(`DisallowUnknownFields`), 모든 필드를 필수로 검사한다. 풀은 10곡 이상, 허용 조합은 들어갈 수 있는 풀이 하나 이상 있어야 한다. `ResolvePair`는 두 요청을 합친 칸에 풀이 있을 때만 매칭한다.
- `internal/matchmaking/criteria/criteria.go`: `MergeRequests`(두 요청 합치기: any+any→all, any+X→X, X+X→X, X+Y→불가), `CanJoin`.
- `internal/music/v1/catalog.go`: `Catalog`, `CatalogProjection`, `Manifest`, `ManifestSong`(isrc, mbid, title, artist, releaseDate, duration, startTime).
- `internal/room/game.go` `gameSongs`: manifest 곡을 게임 곡(`internal/music.Song`)으로 옮기며 mbid는 옮기고 startTime은 버린다. 시작점은 `internal/game/start_time.go`가 곡 길이로 계산한다.
- `internal/game/answer.go` `PrimaryTitle`: 괄호류와 ` - ` 뒤를 지우고 공백을 없앤 정답 문자열.
- `internal/music/store.go`, `cmd/populate`: 없어진 MusicBrainz 테이블을 조회하는 코드. 호출하는 곳이 없다.
- gamedb: `artists(id, name, type, gender)`, `songs(id, title, artist_id, release_date text, release_year, isrc)`, `genres(id, name)`, `song_genres(song_id, genre_id)`. 소유자 `app`.
- 서울 EC2: Postgres만 있고 서버 프로그램·서버 코드는 없다.

### 유지할 것
- 로더의 검증 규칙(엄격 디코딩, 버전 일치, 풀 10곡 하한, 허용 조합 검사), `MergeRequests`, `CanJoin`, `ResolvePair`
- wire 메시지와 `protocolVersion=1`, PRELOAD_SONG의 `startTime`
- 시작점 계산(`generateStartTime`)과 정답 규칙(`PrimaryTitle`)
- `:8080` 고정 포트, 두 환경 변수 이름

### 바꿀 것
- `ManifestSong`에서 `MBID`, `StartTime` 제거. 로더 검증, 테스트, fixture, protocol.md를 맞춘다.
- `internal/music.Song`에서 `MBID` 제거, `gameSongs` 수정
- `internal/music/store.go`, `cmd/populate` 삭제
- gamedb `songs`에 `duration_ms`, `apple_song_id` 추가
- 새로 만들기: `internal/catalogbuild`, `cmd/catalogbuild`, `cmd/wssmoke`, `db/`, `deploy/`

## 2. 기술 제약

- 언어 / 런타임: Go 1.24.2(go.mod 그대로), 모듈 이름 `temp-ws`. EC2는 Ubuntu, `linux/amd64`.
- 사용해야 하는 것:
  - DB 접속은 이미 의존성에 있는 `github.com/lib/pq`와 `database/sql`
  - WebSocket은 이미 의존성에 있는 `github.com/coder/websocket`, UUID는 `github.com/google/uuid`
  - JSON은 표준 `encoding/json`. `SetEscapeHTML(false)`, 들여쓰기 2칸, 파일 끝 줄바꿈 하나
  - 난수는 `math/rand/v2`의 `PCG`
  - DB 변경은 `psql` 스크립트(`db/`), 백업은 `pg_dump`
- 쓰면 안 되는 것:
  - 새 Go 의존성 추가, `go.mod`·`go.sum` 수정
  - ORM, 마이그레이션 도구
  - 생성 도구가 catalog-pipeline 파일이나 네트워크(Apple API 등)를 읽는 것
  - EC2에서 Go 설치·빌드, Docker
- 근거: `go.mod`를 아무도 고치지 않으면 병렬 작업이 `go.sum`에서 충돌하지 않는다. `cmd/populate`를 지우면 `lib/pq`를 쓰는 곳이 잠시 없어지지만, `go mod tidy`를 돌리지 않으므로 의존성은 남고 `cmd/catalogbuild`가 다시 쓴다.

## 3. 모듈 경계

| 모듈 | 맡는 일 | 맡지 않는 일 |
|---|---|---|
| `internal/catalogbuild` | DB 행 읽기, 대상 곡 선별, 분류, 풀·허용 조합 생성, JSON 인코딩, 검사, 샘플 선택, 보고서 문자열 생성 | 파일 쓰기, 플래그·환경 변수 처리, 프로세스 종료 |
| `cmd/catalogbuild` | 플래그와 `DATABASE_URL` 읽기, DB 연결, 출력 폴더 확인·임시 폴더 쓰기·이름 바꾸기, 종료 코드 | 분류·검사 규칙 |
| `cmd/wssmoke` | 배포된 서버에 두 연결로 매칭·START_GAME·PRELOAD_SONG·LEAVE_ROOM 확인 | 카탈로그 파일 읽기, 결과 판정 외 게임 진행 |
| `internal/music`, `internal/music/v1`, `internal/room` | manifest 형식 변경 반영 | 카탈로그 생성 |
| `db/` | 곡 길이 칸 추가 SQL, 곡 길이 적재 SQL | Go 코드 |
| `deploy/` | systemd 유닛, 환경 파일 예시, 배포 절차서 | 실제 비밀 값 |

- 근거: 규칙은 전부 `internal/catalogbuild`의 순수 함수에 있어서 DB 없이 단위 테스트할 수 있다. 파일 시스템과 DB 연결만 `cmd`에 둔다.
- 버린 대안: 생성 도구를 catalog-pipeline(비공개 저장소)에 두기. 서버 로더로 바로 검증할 수 없고, 서버 스펙상 이 작업 소유가 서버 저장소다.

## 4. 의존 방향

- 허용:
  - `cmd/catalogbuild` → `internal/catalogbuild`
  - `internal/catalogbuild` → `internal/music`(`LoadCatalog`), `internal/music/v1`, `internal/matchmaking/criteria`(`MergeRequests`), `internal/game`(`PrimaryTitle`), `github.com/lib/pq`
  - `cmd/wssmoke` → `internal/message/v1`, `internal/music/v1`, `github.com/coder/websocket`, `github.com/google/uuid`
- 금지:
  - `internal/catalogbuild`을 다른 `internal/*` 패키지나 `cmd/server`가 import하는 것
  - `internal/catalogbuild` → `internal/room`, `internal/session`, `internal/client`, `internal/matchmaking`(criteria 제외)
  - `cmd/wssmoke` → `internal/room`, `internal/session`, `internal/matchmaking`
- 모듈들을 조립하는 곳: `cmd/catalogbuild/main.go`
- 근거: 서버 실행 파일에 DB 드라이버와 생성 코드가 들어가지 않게 한다.

## 5. 상태 소유권

| 상태 | 소유 | 바꿀 수 있는 경로 | 읽기만 하는 쪽 |
|---|---|---|---|
| `songs.duration_ms`, `songs.apple_song_id` | T2 | `db/load_song_duration.sql` 실행 | `internal/catalogbuild` |
| `/opt/earie/catalog/<버전>/` | 생성 도구 실행 | `catalogbuild` 한 번(덮어쓰기 없음) | 서버, 사람 |
| `/opt/earie/catalog/current` 링크 | T6 | `ln -sfn` 후 서비스 재시작 | 서버 |
| `/etc/earie/db.env` | 사람(H1) | 직접 편집 | 생성 도구 실행, T2 |
| `/etc/earie/server.env`, systemd 유닛 | T6 | `deploy/`의 파일 복사 | systemd |

## 6. 핵심 데이터 구조

### 패키지 `internal/catalogbuild`의 타입

```go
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
	ReleaseDate string   // YYYY-MM-DD
	Year        int
	Duration    int      // 초
	Gender      string   // "male", "female", 그 외는 ""
	GenreIDs    []string // REQ-CLS-05 순서, 중복 없음
	OtherGenre  bool     // 트로트·J-POP 장르가 있음
	AppleSongID string
}

type ExclusionReason string

const (
	ExcludedNoISRC         ExclusionReason = "no_isrc"          // 행 단위로 셈
	ExcludedArtistConflict ExclusionReason = "artist_conflict"
	ExcludedBadReleaseDate ExclusionReason = "bad_release_date"
	ExcludedNoDuration     ExclusionReason = "no_duration"
	ExcludedShortDuration  ExclusionReason = "short_duration"
	ExcludedEmptyTitle     ExclusionReason = "empty_title"
	ExcludedEmptyArtist    ExclusionReason = "empty_artist"
	ExcludedNoGenre        ExclusionReason = "no_genre"
)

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
```

| 데이터 | 키 | 구분 기준 |
|---|---|---|
| `SourceRow` | `SongID` | 곡 ID가 같으면 같은 행 |
| `Song` | `ISRC` | ISRC가 같으면 같은 곡 |
| 칸·풀·허용 조합 | `musicv1.Category` | 네 축 값이 모두 같으면 같은 칸 |

### DB 읽기 쿼리 (`LoadRows`가 그대로 쓴다)

```sql
SELECT s.id, s.isrc, s.title, s.artist_id, a.name, a.gender, s.release_date,
       s.duration_ms, s.apple_song_id,
       COALESCE(array_agg(g.name ORDER BY g.name) FILTER (WHERE g.name IS NOT NULL), '{}')
FROM songs s
JOIN artists a ON a.id = s.artist_id
LEFT JOIN song_genres sg ON sg.song_id = s.id
LEFT JOIN genres g ON g.id = sg.genre_id
GROUP BY s.id, a.id
ORDER BY s.id
```

### 대상 곡 선별 (`SelectSongs`)

1. `ISRC`가 null인 행은 행마다 `no_isrc`로 센다.
2. 나머지 행을 ISRC로 묶는다. 묶음마다 아래를 순서대로 검사하고, 처음 걸린 사유 하나로만 센다.
   1. 행들의 `ArtistID`가 서로 다름 → `artist_conflict`
   2. `ReleaseDate`가 `^\d{4}\.\d{2}\.\d{2}$`이고 `time.Parse("2006.01.02")` 결과를 다시 같은 형식으로 썼을 때 원문과 같은 행이 하나도 없음 → `bad_release_date`
   3. 모든 행의 `DurationMS`가 null → `no_duration`
   4. null이 아닌 `DurationMS` 중 최솟값을 1000으로 나눈 몫이 40 미만 → `short_duration`
   5. 대표 행 제목이 비었거나 `game.PrimaryTitle(제목) == ""` → `empty_title`
   6. 아티스트 이름이 공백뿐 → `empty_artist`
   7. 묶음 모든 행의 `GenreNames`가 비어 있음 → `no_genre`
3. 대표 행: 2-2를 통과한 행 중 발매일이 가장 이르고, 같으면 `SongID`가 가장 작은 행
4. `Duration`: 묶음의 null 아닌 `DurationMS` 최솟값 ÷ 1000(버림). `AppleSongID`: 그 최솟값을 가진 행들의 `AppleSongID` 중 사전순 최소
5. `Gender`: `남성`→`male`, `여성`→`female`, 그 외 `""`
6. 장르: 묶음 모든 행의 `GenreNames` 합집합을 REQ-CLS-05 표로 바꾼다. `트로트`, `J-POP`이면 `OtherGenre=true`. 표에도 없고 트로트·J-POP도 아닌 이름이 있으면 오류로 멈춘다.
7. 결과는 ISRC 오름차순(바이트 순)

### 칸 조건 판정
곡이 칸에 들어가는 조건(세 축 모두 참):
- 연대: 칸이 `all`이면 참, `YYYYs`면 `Year`가 YYYY~YYYY+9
- 성별: 칸이 `all`이면 참, 아니면 `Gender`가 칸 값과 같음
- 장르: 칸이 `all`이면 참, 아니면 `GenreIDs`에 칸 값이 있음

### 배열 순서 (재현성)
- 연대: 요청 `any`, `all`, `2000s`, `2010s`, `2020s` / 칸 `all`, `2000s`, `2010s`, `2020s`
- 성별: `any`(요청)·`all`(칸), `male`, `female`
- 장르: `any`(요청)·`all`(칸), 그다음 REQ-CLS-05 순서
- `Cells`, `pools`, `allowedRequests`는 연대 → 성별 → 장르 순 중첩 순서(바깥이 연대)
- `songIDs`와 manifest `songs`는 ISRC 오름차순

### 보고서 `report.md` 항목 (이 순서)
1. 버전, 생성 시각(UTC, RFC 3339), 소요 시간, 도구 커밋(`debug.ReadBuildInfo`의 `vcs.revision`, 없으면 `unknown`)
2. 입력: DB 행 수, ISRC 있는 행 수, 고유 ISRC 수
3. 제외 사유별 수(위 8개 사유 전부, 0도 적음)
4. 대상 곡 수, 연도 구간별 수(2000 미만, 2000s, 2010s, 2020s), 트로트·J-POP 장르만 있어 장르 `all` 칸에만 들어가는 곡 수
5. 세 파일의 SHA-256
6. 풀 후보 칸 표: 칸, 곡 수, 열림/닫힘
7. 허용 조합 수와 목록
8. 검사 결과: REQ-CHK-01, 02 항목마다 통과 여부
9. 샘플 21곡 표: 장르, ISRC, 제목, 아티스트, Apple Music 링크, 판정(빈칸. 사람이 채움)

## 7. 모듈 간 내부 계약

함수 이름과 시그니처는 아래로 고정한다.

| 보내는 쪽 → 받는 쪽 | 함수 | 입력 | 결과 |
|---|---|---|---|
| cmd → catalogbuild | `LoadRows(ctx context.Context, db *sql.DB) ([]SourceRow, error)` | DB | 6장 쿼리 결과 / 쿼리·스캔 오류 |
| cmd → catalogbuild | `SelectSongs(rows []SourceRow) ([]Song, Exclusions, error)` | 행 | 대상 곡, 사유별 수 / 표에 없는 장르 이름, EDGE-06 위반 |
| cmd → catalogbuild | `BuildCatalog(version string, songs []Song) (Build, error)` | 버전, 대상 곡 | 세 파일의 값과 칸 표 / 버전 형식 오류, 전부 any 미허용(REQ-POOL-06) |
| cmd → catalogbuild | `Encode(b Build) (Files, error)` | Build | 세 파일 바이트 |
| cmd → catalogbuild | `Verify(b Build, f Files) error` | Build, 바이트 | 통과 nil / 첫 위반 항목을 담은 오류 |
| cmd → catalogbuild | `PickSamples(version string, b Build, songs []Song) ([]Sample, error)` | 버전, Build, 대상 곡 | 21곡 / 장르 풀 없음(EDGE-07) |
| cmd → catalogbuild | `RenderReport(in ReportInput) []byte` | 아래 구조 | report.md 바이트 |
| catalogbuild → music | `music.LoadCatalog(catalog, manifest io.Reader)` | catalog.json, manifest.json 바이트 | 서버 로더 결과 |
| catalogbuild → criteria | `criteria.MergeRequests(r, r)` | 허용 조합 후보 | 자기 결합 칸 |

```go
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
```

### `PickSamples` 규칙
- 시드: 버전 문자열의 FNV-1a 64비트 해시 `h`. `rand.New(rand.NewPCG(h, h))` 하나를 7개 장르에 차례로 쓴다.
- 장르마다 `{all, all, all, <장르>}` 풀의 `songIDs`(ISRC 오름차순)에서 앞에서부터 부분 Fisher–Yates로 3곡을 고른다(`i`번째 자리를 `i + IntN(n-i)`와 바꿈, i=0,1,2).

### `cmd/catalogbuild` 사용법

```
catalogbuild -version <버전> -out <상위 폴더>
```
- `-version` 필수. `-out` 기본값 `/opt/earie/catalog`
- 환경 변수 `DATABASE_URL` 필수. 값은 로그에 쓰지 않는다.
- 결과: `<상위 폴더>/<버전>/` 아래 `catalog.json`, `manifest.json`, `catalog-projection.json`, `report.md`
- 종료 코드: 성공 0, 그 외 1. 실패하면 표준 오류에 한 줄로 이유를 쓴다.

### `cmd/wssmoke` 사용법

```
wssmoke -url ws://<주소>:8080/ws?protocolVersion=1 -version <버전>
```
- 성공하면 표준 출력에 `OK room=<roomID> isrc=<ISRC>` 한 줄, 종료 코드 0. 실패하면 단계 이름과 이유, 종료 코드 1.
- 메시지는 `internal/message/v1`의 `Encode`/`Decode`로만 만든다.

### protocol.md v1.1에서 바꿀 문단 (이 문장으로 교체)
- 제목: `# 랜덤 매칭 WebSocket 계약 v1 (문서 v1.1)`
- "배포 카탈로그" 절의 manifest 설명 두 문장(“풀은 동일 버전의 서버 song manifest에 연결된다. …”와 “manifest JSON 최상위는 …”)을 아래로 바꾼다.

  > 풀은 동일 버전의 서버 song manifest에 연결된다. manifest는 ISRC를 key로 곡 조회에 필요한 title/artist/releaseDate/duration을 제공한다. 정답/곡 목록은 iOS에 보내지 않는다. iOS 카탈로그 번들에는 pools의 각 원소를 {category:Category,songCount:integer>=10}로 바꾼 projection을 배포해 정답 풀 노출을 줄인다. version/decades/genres/allowedRequests는 동일하고 서버는 원본을 사용한다.
  > manifest JSON 최상위는 {catalogVersion:string,songs:[...]}다. song 항목은 isrc:string(12자리 표준 ISRC, 대문자), title:string, artist:string, releaseDate:YYYY-MM-DD, duration:integer 초다. title/artist는 비어 있지 않아야 하고 duration>=40을 만족한다. 다른 필드가 있으면 서버는 manifest를 거부한다. 게임 시작점은 서버가 duration으로 라운드마다 계산해 PRELOAD_SONG.startTime으로 보낸다. 각 ISRC는 한 번만 존재한다. 양쪽 카탈로그와 manifest의 catalogVersion/version은 일치해야 한다.

- 문서 끝에 추가:

  > ## 변경 이력
  >
  > - v1.1 (2026-11-29): manifest 곡 항목에서 mbid와 startTime을 제거했다. 서버와 앱이 주고받는 메시지는 바뀌지 않았고 protocolVersion은 1 그대로다.

### AGENTS.md에서 바꿀 줄 (T1이 한 번에 바꾼다)
- `- internal/music: 음악 조건·PostgreSQL 조회.` → `- internal/music: 카탈로그 파일 로드·검증과 게임용 곡 타입. DB를 조회하지 않는다.`
- `- cmd/populate: 데이터 적재. 일반 구현 검증 목적으로 실행하지 않는다.` → 아래 네 줄로 교체
  - `- cmd/catalogbuild: gamedb를 읽어 카탈로그 파일 세트를 만드는 생성 도구. 실행에는 DATABASE_URL이 필요하다. 명세: docs/specs/real-catalog/.`
  - `- cmd/wssmoke: 배포된 서버에 붙어 매칭과 PRELOAD_SONG을 확인하는 도구.`
  - `- db/: gamedb 변경 SQL. deploy/: EC2 배포 파일과 절차서.`
  - `- internal/catalogbuild: 생성 도구의 규칙. 서버 패키지에서 import하지 않는다.`
- `DATABASE_URL은 cmd/populate처럼 DB를 직접 다루는 작업에만 쓴다.` → `DATABASE_URL은 cmd/catalogbuild와 db/ 스크립트처럼 DB를 직접 다루는 작업에만 쓴다.`
- `실제 DB 수정이나 populate 실행은 해당 작업에 명시적으로 포함된 경우에만 한다.` → `실제 DB 수정, 생성 도구 실행, EC2 배포는 해당 작업에 명시적으로 포함된 경우에만 한다.`

### `db/` 파일 내용

`db/migrations/20261129_songs_duration.sql` (한 번만 실행. 다시 실행하면 칸이 이미 있어 실패하는 것이 정상):
```sql
ALTER TABLE songs
  ADD COLUMN duration_ms integer,
  ADD COLUMN apple_song_id text,
  ADD CONSTRAINT songs_duration_apple_pair CHECK ((duration_ms IS NULL) = (apple_song_id IS NULL));
```

`db/load_song_duration.sql` (EC2 `/tmp/song_duration.txt`를 읽는다. 다시 실행해도 결과가 같다):
```sql
\set ON_ERROR_STOP on
BEGIN;
CREATE TEMP TABLE song_duration_raw (song_id integer, isrc text, apple_song_id text, duration_ms integer) ON COMMIT DROP;
\copy song_duration_raw FROM '/tmp/song_duration.txt'
SELECT count(*) AS raw_rows, count(DISTINCT song_id) AS raw_songs, count(DISTINCT isrc) AS raw_isrcs FROM song_duration_raw;
SELECT count(*) AS unknown_song_rows FROM song_duration_raw r LEFT JOIN songs s ON s.id = r.song_id WHERE s.id IS NULL;
SELECT count(*) AS isrc_mismatch_rows FROM song_duration_raw r JOIN songs s ON s.id = r.song_id WHERE s.isrc IS DISTINCT FROM r.isrc;
UPDATE songs s
SET duration_ms = d.duration_ms, apple_song_id = d.apple_song_id
FROM (
  SELECT DISTINCT ON (r.song_id) r.song_id, r.duration_ms, r.apple_song_id
  FROM song_duration_raw r
  JOIN songs s2 ON s2.id = r.song_id AND s2.isrc = r.isrc
  ORDER BY r.song_id, r.duration_ms, r.apple_song_id
) d
WHERE s.id = d.song_id;
SELECT count(*) AS songs_with_duration, count(DISTINCT isrc) AS isrcs_with_duration FROM songs WHERE duration_ms IS NOT NULL;
COMMIT;
```

### `deploy/` 파일 내용

`deploy/earie-server.service`:
```ini
[Unit]
Description=Earie WebSocket game server
After=network-online.target
Wants=network-online.target

[Service]
User=ubuntu
EnvironmentFile=/etc/earie/server.env
ExecStart=/opt/earie/bin/earie-server
Restart=always
RestartSec=3

[Install]
WantedBy=multi-user.target
```

`deploy/server.env.example` (그대로 `/etc/earie/server.env`로 복사):
```
CATALOG_PATH=/opt/earie/catalog/current/catalog.json
SONG_MANIFEST_PATH=/opt/earie/catalog/current/manifest.json
```

`deploy/db.env.example` (사람이 값을 채워 `/etc/earie/db.env`로 둠, 권한 600):
```
DATABASE_URL=postgres://app:<비밀번호>@localhost:5432/gamedb?sslmode=disable
```

EC2 배치:
```
/opt/earie/bin/earie-server
/opt/earie/bin/catalogbuild
/opt/earie/catalog/<버전>/{catalog.json,manifest.json,catalog-projection.json,report.md}
/opt/earie/catalog/current -> /opt/earie/catalog/<버전>
/etc/earie/server.env
/etc/earie/db.env
/etc/systemd/system/earie-server.service
```
`/opt/earie`와 그 아래는 `ubuntu` 소유. `/etc/earie/db.env`는 `ubuntu` 소유, 권한 600.

Mac에서 빌드(저장소 루트, 결과는 `dist/`. `dist/`는 `.gitignore`에 추가):
```sh
GOTOOLCHAIN=go1.24.2 CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o dist/earie-server ./cmd/server
GOTOOLCHAIN=go1.24.2 CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o dist/catalogbuild ./cmd/catalogbuild
GOTOOLCHAIN=go1.24.2 go build -o dist/wssmoke ./cmd/wssmoke
```

## 8. 내부 처리 흐름

생성 도구: 플래그·환경 변수 확인 → `<out>/<버전>`이 없는지 확인 → DB 연결(10초) → `LoadRows`(60초) → `SelectSongs` → `BuildCatalog` → `Encode` → `Verify` → `PickSamples` → `RenderReport` → `<out>/.<버전>.tmp-<pid>`에 네 파일 쓰기 → 같은 상위 폴더 안에서 `<out>/<버전>`으로 이름 바꾸기

`BuildCatalog` 안쪽: 풀 후보 칸 생성(REQ-POOL-02, 성별 통합 장르의 `male`·`female` 칸 포함) → 칸마다 곡 수 계산 → 300 이상이면 풀 → 허용 조합 후보 생성(REQ-POOL-04) → 후보마다 `MergeRequests(r, r)` 칸에 풀이 있으면 허용 → 전부 any 확인 → manifest(모든 풀에 든 곡의 합집합, ISRC 순) → projection

배포 확인 도구: A·B 연결 → A·B가 각각 새 UUID v4 requestID로 MATCH_REQUEST(전부 any) → 둘 다 같은 roomID의 WELCOME 수신(20초) → WELCOME.hostID인 쪽이 START_GAME → 둘 다 PRELOAD_SONG(roundNumber 1) 수신(30초), 그사이 다른 메시지는 무시 → 두 ISRC가 같은지 확인 → 둘 다 LEAVE_ROOM → 둘 다 ROOM_LEFT 수신(10초) → 연결 종료

배포: Mac 빌드 → `scp`로 `/opt/earie/bin`에 복사 → EC2에서 생성 도구 실행 → 보고서 검사 확인 → 사람 청취(H2) → `current` 링크 → 환경 파일·유닛 설치 → `systemctl enable --now earie-server` → Mac에서 `wssmoke`

## 9. 내부 상황별 동작 표

| 생성 도구 단계 \ 일어난 일 | 정상 | 오류 |
|---|---|---|
| 출력 폴더 확인 | 다음 단계 | 이미 있음: 아무것도 쓰지 않고 종료 1 |
| DB 연결·읽기 | 다음 단계 | 시간 초과·오류: 아무것도 쓰지 않고 종료 1 |
| 선별·생성 | 다음 단계 | 표에 없는 장르, EDGE-06, REQ-POOL-06: 종료 1 |
| 검사 | 다음 단계 | 위반: 종료 1, 임시 폴더 없음 |
| 임시 폴더 쓰기 | 이름 바꾸기 | 쓰기 오류: 임시 폴더 지우고 종료 1 |
| 이름 바꾸기 | 종료 0 | 오류: 임시 폴더 지우고 종료 1 |

- 칸에 쓴 값: 다음 내부 상태와 하는 일

## 10. 불변식

- INV-01: `catalog.json`의 모든 풀은 서로 다른 ISRC 300곡 이상이다.
- INV-02: 모든 풀의 `artistType`은 `all`, 모든 허용 조합의 `artistType`은 `any`다.
- INV-03: `hiphop`, `rock`, `indie` 허용 조합의 `gender`는 `any`뿐이다. 이 장르의 `male`·`female` 풀은 있을 수 있다.
- INV-04: `male`·`female` 풀의 모든 곡은 아티스트 성별이 각각 `남성`·`여성`이다.
- INV-05: manifest의 ISRC 집합은 모든 풀 `songIDs`의 합집합과 같다.
- INV-06: projection의 풀 순서·칸은 catalog.json과 같고 `songCount`는 곡 수와 같다.
- INV-07: 같은 `[]SourceRow`와 같은 버전이면 `Encode` 결과가 바이트 단위로 같다.
- INV-08: 출력 폴더 `<out>/<버전>`은 네 파일이 모두 있거나 아예 없다.
- INV-09: 서버 실행 파일은 `internal/catalogbuild`과 `lib/pq`를 포함하지 않는다(`go version -m dist/earie-server`로 확인).

## 11. 실패와 타임아웃 처리

| 실패 상황 | 기다리는 시간 | 처리 |
|---|---|---|
| 생성 도구 DB 연결 | 10초 | 종료 1 |
| 생성 도구 DB 읽기 | 60초 | 종료 1 |
| wssmoke 연결 | 10초 | 실패 출력, 종료 1 |
| wssmoke WELCOME 대기 | 20초 | 실패 출력, 종료 1 |
| wssmoke PRELOAD_SONG 대기 | 30초 | 실패 출력, 종료 1 |
| wssmoke ROOM_LEFT 대기 | 10초 | 실패 출력, 종료 1 |
| 서버 비정상 종료 | 3초 뒤 | systemd가 재시작 |

## 12. 자원 정리

| 자원 | 정리하는 시점 | 상한 |
|---|---|---|
| 생성 도구 임시 폴더 | 실패 즉시 | 동시에 하나 |
| EC2 `/tmp/song_duration.txt` | 적재 확인 직후 삭제 | - |
| Mac `dist/` | 남겨 둠(커밋 안 함) | - |
| 이전 카탈로그 버전 폴더 | 지우지 않음 | - |
| wssmoke 연결 | 성공·실패 모두 종료 전 닫음 | 2개 |

## 13. 주입 지점

| 의존성 | 실제 구현 | 테스트용 구현 | 주입하는 곳 |
|---|---|---|---|
| DB | `LoadRows`(lib/pq) | 테스트가 만든 `[]SourceRow` | `SelectSongs`의 입력 |
| 시각 | `time.Now()` | 고정 시각 | `ReportInput.GeneratedAt` |
| 난수 | 버전 해시 시드 PCG | 같음(버전으로 고정) | `PickSamples` 내부 |
| 서버 로더 | `music.LoadCatalog` | 같음(실제 로더로 검사) | `Verify` 내부 |

- `LoadRows` 자체는 DB 없이 테스트하지 않는다. 쿼리 문자열은 6장과 같아야 한다.

## 14. 요구사항 연결

| 요구사항 ID | 다루는 설계 섹션 |
|---|---|
| REQ-SRC-01~05 | 6(DB 읽기 쿼리, 대상 곡 선별) |
| REQ-DUR-01~04 | 7(`db/` 파일 내용) |
| REQ-CLS-01~09 | 6(대상 곡 선별, 칸 조건 판정) |
| REQ-POOL-01~06 | 8(`BuildCatalog` 안쪽), 10(INV-01~03) |
| REQ-FILE-01~06 | 6(배열 순서), 7(사용법), 8, 10(INV-07, 08) |
| REQ-CHK-01~06 | 6(보고서 항목), 7(`Verify`, `PickSamples`) |
| REQ-CON-01~05 | 1(바꿀 것), 7(protocol.md v1.1 문단) |
| REQ-CLEAN-01 | 1(바꿀 것), 7(AGENTS.md 줄) |
| REQ-DEP-01~08 | 7(`deploy/` 파일 내용), 8(배포) |
| REQ-SMOKE-01~02 | 7(`cmd/wssmoke` 사용법), 8 |

## 15. 고정할 것과 구현자 재량

### 고정할 것
- 3장 모듈 경계와 4장 의존 방향
- 6장 타입 이름·필드, DB 쿼리, 선별 순서, 배열 순서, 보고서 항목 순서
- 7장 함수 이름·시그니처, 명령 사용법, protocol.md 문단, AGENTS.md 줄, `db/`·`deploy/` 파일 내용, EC2 경로, 빌드 명령
- 11장 시간 값

### 구현자 재량
- 비공개 함수 구조와 이름, 파일을 나누는 방식(`internal/catalogbuild` 안에서)
- 오류 메시지 문구(단 비밀 값은 넣지 않음)
- 보고서의 Markdown 표 모양(항목과 순서는 고정)
- 테스트 이름과 합성 데이터 모양

## 16. 미결정

없음.
