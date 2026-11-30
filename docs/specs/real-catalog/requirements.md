# 실제 카탈로그 출고 요구사항 (서버)

> **이 문서의 목표:** 무엇을 왜 만드는지를, 어떤 에이전트가 읽어도 같은 결과물이 나오게 정한다.
>
> **이 문서에 두지 않는 것:** 기술 선택과 내부 구조는 design.md, 작업 나누기와 작업 중 행동 규칙은 tasks.md에 둔다. 서버와 앱이 주고받는 메시지 형식은 `docs/specs/random-matchmaking/protocol.md`(이번에 문서 버전 v1.1로 고침)를 따른다.

- 상태: 검토 대기 (미결정 없음)
- 버전: v0.2
- 작성일: 2026-11-29
- 바깥 계약: `docs/specs/random-matchmaking/protocol.md` v1.1, wire `protocolVersion=1`
- 이 문서가 덮어쓰는 것: `random-matchmaking/tasks.md`의 T10(실제 카탈로그 검수 및 패키징)은 이 문서로 대체한다. `random-matchmaking/requirements.md`의 REQ-CAT-01이 말하는 "구성(솔로/그룹) 선택"은 이번 카탈로그에서 제공하지 않는다(REQ-CLS-04).

---

## 1. 목적

- 해결하려는 문제: 서버는 시작할 때 카탈로그 파일(catalog.json + manifest)을 읽어야만 뜨는데, 지금 있는 건 가짜 곡 20개짜리 test-v1뿐이다. 그래서 실제 곡으로 게임을 할 수 없고, 서울 EC2에는 서버가 떠 있지도 않다.
- 사용자가 얻어야 하는 경험: 플레이어가 로비에서 연대·성별·장르를 고르면, 같은 조건으로 여러 판을 해도 곡이 겹친다고 느끼기 어려울 만큼 큰 실제 곡 풀에서 문제가 나온다.
- 성공했다고 볼 모습: gamedb에서 만든 `2026.11.1` 카탈로그로 서울 EC2에 서버가 상시 떠 있고, Mac에서 접속한 두 연결이 매칭되어 실제 곡의 PRELOAD_SONG을 받는다. 같은 DB와 같은 버전으로 다시 만들면 한 글자도 다르지 않은 파일이 나온다.

## 2. 주요 흐름

곡 길이를 DB에 적재 → EC2에서 생성 도구 실행 → 카탈로그 파일 세 개와 보고서 생성 → 보고서의 검사 결과 확인 → 샘플 21곡을 사람이 직접 듣고 판정 → 서버를 systemd 서비스로 배포 → Mac에서 배포 확인 도구로 매칭·PRELOAD_SONG 확인 → iOS 작업에 projection 파일과 서버 주소를 넘김

## 3. 범위와 비범위

### 이번에 하는 것
- SCOPE-01: gamedb `songs`에 곡 길이와 Apple 곡 ID 칸을 추가하고 값을 채운다.
- SCOPE-02: DB를 읽어 카탈로그 파일 세 개와 보고서를 만드는 생성 도구를 서버 저장소에 만든다.
- SCOPE-03: 이 문서의 규칙대로 실제 카탈로그 `2026.11.1`을 만든다.
- SCOPE-04: manifest에서 mbid와 startTime 필드를 없애고, protocol.md를 문서 버전 v1.1로 고친다.
- SCOPE-05: 쓰이지 않는 옛 DB 코드(`internal/music/store.go`, `cmd/populate`)를 지운다.
- SCOPE-06: 서울 EC2에 서버를 배포한다(고정 IP, systemd, 8080 포트).
- SCOPE-07: 배포한 서버에 실제로 붙어 매칭과 PRELOAD_SONG을 확인하는 도구를 만든다.

### 이번에 하지 않는 것
- OUT-01: iOS 작업 전부(번들 교체, 구성 축 숨기기, 연결 예외, 서버 주소 지정, 실기기 재생 확인). iOS 저장소의 별도 스펙이 맡는다.
- OUT-02: 두 연대 이상 범위 선택. wire 계약 변경이라 별도 기능이다.
- OUT-03: 도메인, TLS 인증서, `wss://`.
- OUT-04: 구성(솔로/그룹) 축을 선택지로 여는 것.
- OUT-05: Apple 검색 실패곡 재수집, J-POP 처리, 곡명 정제 등 catalog-pipeline의 수집 작업.
- OUT-06: wire `protocolVersion` 변경, 메시지 필드 변경, 게임 규칙(정답 판정·시작점 계산·점수) 변경.
- OUT-07: catalog.json, manifest.json, 보고서를 저장소에 커밋하는 것(REQ-FILE-05).
- OUT-08: REQ-DUR-01의 두 칸 추가 외의 DB 수정.
- OUT-09: 카탈로그 자동 갱신(정기 실행, 감시).

## 4. 다음 작업이 기대하는 것

| 다음 작업 | 그 작업이 기대하는 동작 | 이번 작업이 보장할 것 |
|---|---|---|
| iOS 실제 카탈로그 반영 | 앱 번들의 projection이 서버 카탈로그와 같은 버전이라 매칭이 INVALID_CRITERIA 없이 된다 | `2026.11.1`의 `catalog-projection.json`과 그 SHA-256을 넘긴다 |
| iOS 실제 카탈로그 반영 | 앱이 고정 주소로 서버에 붙는다 | `ws://<Elastic IP>:8080/ws?protocolVersion=1`이 외부에서 접속된다 |
| iOS 실제 카탈로그 반영 | protocol.md 사본을 최신으로 바꾼다 | protocol.md v1.1과 그 커밋 SHA를 넘긴다 |
| 다음 카탈로그 버전 | DB가 바뀌면 같은 도구로 새 버전을 만든다 | 버전 문자열만 바꿔 다시 실행하면 새 파일 세트가 나온다 |

## 5. 용어 정의

| 용어 | 정의 | 아닌 것 |
|---|---|---|
| 카탈로그 파일 세트 | 같은 버전의 `catalog.json`, `manifest.json`, `catalog-projection.json` 세 파일 | 보고서 |
| 대상 곡 | REQ-SRC-03의 제외 조건에 하나도 걸리지 않은 ISRC 하나 | DB의 곡 행 하나 |
| 칸 | 확정 Category 하나(any 없음). 예: `{2010s, all, female, ballad}` | 요청 조건 |
| 풀 | 칸 하나와 그 칸 조건을 만족하는 대상 곡 ISRC 목록 | 한 판에 나오는 10곡 |
| 닫힌 칸 | 후보 칸 중 대상 곡이 300곡 미만이라 풀을 만들지 않은 칸 | 성별 통합 장르의 성별 칸(후보에서 처음부터 빠짐) |
| 허용 조합 | catalog.json `allowedRequests`에 든 요청 Category. 로비에서 고를 수 있는 조합 | 풀 |
| 자기 결합 칸 | 요청 Category의 any를 모두 all로 바꾼 칸 | 다른 요청과 합친 칸 |
| 성별 통합 장르 | 성별을 나누지 않는 장르: 힙합(`hiphop`), 락(`rock`), 인디(`indie`) | 장르 상관없음 |
| 곡 길이 | 곡의 재생 시간. DB에는 밀리초, manifest에는 초 | 게임 라운드 제한 시간 |
| 대표 행 | 같은 ISRC를 가진 DB 곡 행 중 제목·발매일을 가져올 행 | |

## 6. 우선순위

1. 서버 로더가 받아들이는 정확한 파일 (계약 준수)
2. 분류 정확성: 근거 없는 분류를 하지 않는다
3. 재현성: 같은 입력이면 같은 파일
4. 풀 크기 기준(300곡) 준수
5. 선택지 수

- 충돌 예시와 그때의 선택: 여성 칸이 300곡에 조금 모자라도 성별 미상·혼성 곡을 여성으로 넣어 채우지 않는다(2가 4·5보다 앞섬). 대신 그 칸을 닫는다.

## 7. 규칙

### 원본 데이터
- REQ-SRC-01: 원본은 EC2 gamedb의 `artists`, `songs`, `genres`, `song_genres` 네 테이블뿐이다. catalog-pipeline 파일은 REQ-DUR-02의 적재에만 쓰고, 생성 도구는 DB만 읽는다.
- REQ-SRC-02: 카탈로그의 곡 단위는 ISRC다. 한 ISRC는 manifest에 한 번만 나온다.
- REQ-SRC-03: 다음 중 하나라도 걸리는 ISRC는 대상 곡에서 뺀다. 생성 도구는 사유별로 뺀 수를 보고서에 적는다.
  - `songs.isrc`가 없음
  - 곡 길이가 없음(`duration_ms`가 null. Apple 조회에서 빠진 곡)
  - 곡 길이가 40초 미만(REQ-SRC-05로 바꾼 초 기준)
  - 대표 행의 `release_date`가 `YYYY.MM.DD` 형식의 실제 날짜가 아님
  - 대표 행의 제목이 비었거나, 서버 정답 규칙(`internal/game.PrimaryTitle`)을 적용하면 빈 문자열이 됨
  - 아티스트 이름이 비었음
  - 같은 ISRC를 가진 행들의 `artist_id`가 서로 다름
  - 장르가 하나도 없음(행들을 합쳐도 9개 DB 장르 중 어디에도 속하지 않음)
  - 근거: 마지막 조건은 같은 ISRC가 서로 다른 아티스트 곡에 붙은 경우로, 수집 단계의 오매칭일 가능성이 높다.
- REQ-SRC-04: 같은 ISRC를 가진 행이 여럿이면 대표 행은 `release_date`가 가장 이른 행, 같으면 곡 ID가 가장 작은 행이다. 제목·발매일은 대표 행에서 가져오고, 장르는 모든 행의 장르를 합친다. 발매일 비교는 형식이 맞는 행끼리만 하며, 형식이 맞는 행이 없으면 그 ISRC는 REQ-SRC-03으로 빠진다.
- REQ-SRC-05: manifest의 곡 길이(초)는 `duration_ms`를 1000으로 나눈 몫(버림)이다.
  - 근거: 반올림하면 실제보다 길어질 수 있다. 서버는 이 값으로 시작점을 고르므로 실제보다 길면 시작점이 곡 끝을 넘을 수 있다.

### DB 곡 길이
- REQ-DUR-01: `songs`에 `duration_ms`(정수, null 허용)와 `apple_song_id`(문자열, null 허용) 두 칸을 추가한다. 다른 칸과 다른 테이블은 바꾸지 않는다.
- REQ-DUR-02: 값은 catalog-pipeline의 `data/song_duration.txt`(곡ID / ISRC / Apple곡ID / 길이ms)에서 가져온다. 곡 ID마다 가장 짧은 길이와 그 길이의 Apple 곡 ID를 넣는다. 가장 짧은 길이를 가진 Apple 곡 ID가 여럿이면 문자열 사전순으로 가장 작은 것을 넣는다. 파일의 ISRC가 DB `songs.isrc`와 다른 행은 넣지 않고 수를 보고한다.
  - 근거: 한 ISRC에 앨범별 Apple 곡이 여럿 있고 길이가 조금씩 다르다. 앱이 어느 버전을 틀든 시작점이 곡 안에 들어오도록 가장 짧은 값을 쓴다.
- REQ-DUR-03: 칸을 추가하기 전에 gamedb 전체 백업을 새로 뜬다.
- REQ-DUR-04: `song_duration.txt`에 없는 곡은 두 칸 모두 null로 둔다.

### 분류
- REQ-CLS-01: 연대는 대표 행 발매일의 연도로 정한다. `2000s`는 2000~2009년, `2010s`는 2010~2019년, `2020s`는 2020~2029년이다. catalog.json `decades`는 `["2000s","2010s","2020s"]`이고 이 순서로 표시한다.
- REQ-CLS-02: 연대 `all` 칸은 연도와 관계없이 대상 곡 전부다. 1990년대 이전 곡도 들어간다.
- REQ-CLS-03: 성별은 `artists.gender`로 정한다. `남성`은 `male`, `여성`은 `female`이다. `혼성`, `-`, null은 `male`·`female` 칸에 넣지 않고 성별 `all` 칸에만 넣는다.
- REQ-CLS-04: 구성은 나누지 않는다. 모든 칸과 풀의 `artistType`은 `all`이고, 모든 허용 조합의 `artistType`은 `any`다. `solo`·`group` 칸은 만들지 않는다. `artists.type`이 무엇이든(`-` 포함) 모든 칸에 들어갈 수 있다.
- REQ-CLS-05: 장르는 아래 7개이며 이 순서로 표시한다. DB 장르 이름과 ID·표시 이름의 대응은 이 표가 유일한 기준이다.

  | 순서 | DB `genres.name` | ID | 표시 이름(label) |
  |---|---|---|---|
  | 1 | 발라드 | `ballad` | 발라드 |
  | 2 | 댄스 | `dance` | 댄스 |
  | 3 | 힙합 | `hiphop` | 힙합 |
  | 4 | R&B | `rnb` | R&B |
  | 5 | 락 | `rock` | 락 |
  | 6 | 인디 | `indie` | 인디 |
  | 7 | POP | `pop` | 팝송 |

- REQ-CLS-06: 트로트와 J-POP은 장르 선택지에 없다. 이 장르 곡은 장르 `all` 칸에만 들어간다.
- REQ-CLS-07: 곡이 장르 여러 개에 속하면 그 장르 칸 전부에 들어간다.
- REQ-CLS-08: 장르 `all` 칸은 장르와 관계없이 대상 곡 전부다(트로트·J-POP 포함). 장르가 하나도 없는 곡은 REQ-SRC-03으로 대상 곡에서 빠지므로 어느 칸에도 들어가지 않는다.
- REQ-CLS-09: 성별 통합 장르(`hiphop`, `rock`, `indie`)는 성별 `male`·`female`인 허용 조합을 만들지 않는다. 그래도 이 장르의 `male`·`female` 칸은 다른 칸과 똑같이 풀 후보이고, 300곡 이상이면 풀을 만든다.
  - 근거: 로비에서 직접 고를 수는 없지만, "남성·장르 상관없음"과 "힙합·성별 상관없음" 두 요청을 합치면 "힙합·남성"이 된다. 곡이 충분하면 이 두 사람을 매칭한다.

### 풀과 허용 조합
- REQ-POOL-01: 풀은 서로 다른 ISRC가 300곡 이상인 칸에만 만든다. 300곡 미만인 칸은 닫는다.
  - 근거: 한 판 10곡이면 같은 풀로 두 판 했을 때 평균 겹침은 `100 ÷ 풀 크기`곡이다. 300곡이면 약 0.33곡이다.
- REQ-POOL-02: 풀 후보 칸은 연대 {`all`, `2000s`, `2010s`, `2020s`} × 구성 {`all`} × 성별 {`all`, `male`, `female`} × 장르 {`all`, 7개 장르}다(성별 통합 장르의 `male`·`female` 칸 포함). 후보 중 300곡 이상인 칸은 전부 풀로 만든다.
- REQ-POOL-03: 풀의 곡 목록은 그 칸 조건을 만족하는 대상 곡 전부다. 인기도·무작위 선별로 줄이지 않는다.
- REQ-POOL-04: 허용 조합 후보는 연대 {`any`, `all`, `2000s`, `2010s`, `2020s`} × 구성 {`any`} × 성별 {`any`, `male`, `female`} × 장르 {`any`, 7개 장르}에서 REQ-CLS-09를 뺀 것이다. 후보마다 자기 결합 칸에 풀이 있을 때만 허용 조합에 넣는다.
- REQ-POOL-05: 두 요청을 합친 칸에 풀이 없으면 그 두 사람은 매칭되지 않는다. 서버의 기존 동작(`ResolvePair`)이 이미 이렇게 하므로, 카탈로그는 닫힌 칸에 풀을 만들지 않는 것으로 이 규칙을 지킨다.
- REQ-POOL-06: 전부 `any`인 요청이 허용 조합에 없으면 생성 도구는 실패한다.
  - 근거: 서버는 이 조합이 없으면 서비스 이용 불가로 본다.

### 파일과 버전
- REQ-FILE-01: 카탈로그 파일 세트는 `catalog.json`, `manifest.json`, `catalog-projection.json`이다. 형식은 protocol.md v1.1을 따른다.
- REQ-FILE-02: 이번 버전 문자열은 `2026.11.1`이다. 형식은 `연도.월.일련번호`이고, 내용을 다시 만들면 일련번호를 올린다. 세 파일의 버전은 같다.
- REQ-FILE-03: 같은 DB 상태와 같은 버전 문자열이면 세 파일이 바이트 단위로 같다.
- REQ-FILE-04: manifest의 `title`은 대표 행의 DB 제목을 바꾸지 않고 그대로, `artist`는 `artists.name`을 그대로 쓴다.
  - 근거: 서버 정답 규칙(괄호·` - ` 뒤 제거)은 DB 제목을 기준으로 맞춰져 왔다. Apple 제목은 영문 표기나 `feat.` 위치가 달라 정답이 바뀐다.
- REQ-FILE-05: catalog.json, manifest.json, 보고서는 저장소에 커밋하지 않는다. PR·이슈에는 수치와 SHA-256만 적는다.
  - 근거: 서버 저장소는 공개 저장소다. manifest와 catalog.json의 풀은 곧 정답 목록이다.
- REQ-FILE-06: 생성한 파일은 EC2 `/opt/earie/catalog/<버전>/`에 둔다. 이전 버전 폴더는 지우지 않는다. 같은 버전 폴더가 이미 있으면 생성 도구는 덮어쓰지 않고 실패한다.

### 검사와 검수
- REQ-CHK-01: 생성 도구는 만든 catalog.json과 manifest.json을 서버의 실제 로더(`music.LoadCatalog`)로 읽어 성공해야 한다. 실패하면 출력 폴더를 남기지 않는다.
- REQ-CHK-02: 생성 도구는 추가로 다음을 검사하고, 하나라도 어기면 출력 폴더를 남기지 않는다.
  - 모든 풀이 서로 다른 ISRC 300곡 이상
  - 모든 허용 조합의 자기 결합 칸에 풀이 있음
  - projection의 버전·decades·genres·allowedRequests가 catalog.json과 같고, 풀마다 `songCount`가 catalog.json의 곡 수와 같음
  - projection에 ISRC·제목·아티스트가 없음
  - `male`·`female` 풀에 REQ-CLS-03 위반 곡이 없음
  - REQ-CLS-09 위반 허용 조합이 없음
- REQ-CHK-03: 생성 도구는 `report.md`를 만든다. 내용은 design.md 6장의 보고서 항목을 따른다.
- REQ-CHK-04: 보고서에 샘플 21곡을 적는다. 7개 장르마다 그 장르의 연대 `all`·성별 `all` 풀에서 3곡씩 고른다. 고르는 순서는 버전 문자열로 고정해, 같은 입력이면 같은 21곡이 나온다. 곡마다 Apple Music 링크(`https://music.apple.com/kr/song/<apple_song_id>`)를 붙인다.
- REQ-CHK-05: 사람이 21곡을 링크로 직접 듣고, 곡마다 "재생됨"과 "제목·아티스트가 맞음"을 판정한다. 하나라도 아니면 배포하지 않고 그 곡을 보고한다.
- REQ-CHK-06: Apple 조회에서 빠진 곡은 REQ-SRC-03으로 이미 빠지므로, 자동 재생 가능 확인은 곡 길이 적재로 끝난 것으로 본다.

### manifest 계약 정리
- REQ-CON-01: manifest의 곡 항목 필드는 `isrc`, `title`, `artist`, `releaseDate`, `duration` 다섯 개다. `mbid`와 `startTime`은 없앤다.
  - 근거: mbid는 예전 MusicBrainz 기반 DB의 흔적이고 지금 DB에 없다. startTime은 서버가 읽고 버린다. 게임 시작점은 서버가 곡 길이로 매 라운드 직접 계산한다(`internal/game/start_time.go`).
- REQ-CON-02: PRELOAD_SONG 메시지의 `startTime`(서버가 계산한 시작점)은 그대로 둔다. 이번 변경은 manifest 파일에만 해당한다.
- REQ-CON-03: protocol.md 문서 버전을 v1.1로 올린다. wire `protocolVersion=1`은 그대로 둔다.
  - 근거: manifest는 서버만 읽는 파일이라 앱과 주고받는 메시지는 바뀌지 않는다. protocolVersion을 올리면 앱 접속 코드까지 바꿔야 한다.
- REQ-CON-04: 서버 로더는 `mbid`나 `startTime`이 있는 manifest를 알 수 없는 필드로 거부한다(로더의 기존 엄격 검사 그대로).
- REQ-CON-05: test-v1 fixture(`manifest.json`, `catalog-invalid.json`, `README.md`)를 새 형식에 맞춘다. test-v1의 버전 문자열은 바꾸지 않는다.

### 옛 코드 정리
- REQ-CLEAN-01: `internal/music/store.go`와 `cmd/populate`를 지운다. 게임용 곡 타입(`internal/music.Song`)의 `MBID` 필드도 지운다. AGENTS.md의 해당 설명을 지금 구조에 맞게 고친다.

### 배포
- REQ-DEP-01: 서울 EC2 인스턴스에 Elastic IP를 붙여 주소를 고정한다.
- REQ-DEP-02: 서버는 systemd 서비스 `earie-server`로 띄운다. 부팅 때 자동으로 켜지고, 비정상 종료되면 다시 켜진다.
- REQ-DEP-03: 서버는 8080 포트로 받는다. EC2 보안 그룹에서 8080 인바운드를 연다.
- REQ-DEP-04: 이번 연결은 암호화 없는 `ws://`다.
- REQ-DEP-05: 서버와 생성 도구는 Mac에서 `linux/amd64` 실행 파일로 빌드해 EC2에 복사한다. EC2에 Go를 설치하거나 EC2에서 빌드하지 않는다.
- REQ-DEP-06: 생성 도구는 EC2에서 실행한다.
- REQ-DEP-07: 서버는 `/opt/earie/catalog/current`가 가리키는 버전 폴더의 파일을 읽는다. 버전을 바꿀 때는 이 링크만 바꾸고 서비스를 재시작한다.
- REQ-DEP-08: DB 접속 정보는 EC2의 `/etc/earie/db.env`(권한 600)에만 둔다. 문서·로그·커밋·PR에 적지 않는다.

### 배포 확인
- REQ-SMOKE-01: Mac에서 배포 확인 도구로 서버에 두 연결을 열고, 둘 다 전부 `any` 요청을 버전 `2026.11.1`로 보낸다. 두 연결이 같은 방의 WELCOME을 받아야 한다.
- REQ-SMOKE-02: 방장이 START_GAME을 보내면 두 연결 모두 PRELOAD_SONG(라운드 1)을 받아야 하고, 그 ISRC는 `2026.11.1` manifest에 있어야 한다. 확인 뒤 두 연결 모두 LEAVE_ROOM으로 나간다.

## 8. 상황별 동작 표

곡 하나가 어느 칸에 들어가는지 정한다. 칸은 연대·성별·장르 세 축이 모두 맞아야 들어간다(구성은 항상 `all`).

| 곡의 상태 \ 칸의 축 값 | 연대 `2000s`·`2010s`·`2020s` | 연대 `all` | 성별 `male`·`female` | 성별 `all` | 장르 7개 중 하나 | 장르 `all` |
|---|---|---|---|---|---|---|
| 발매 연도 2000~2029 | 해당 연대만 | 들어감 | - | - | - | - |
| 발매 연도 2000 미만 | 안 들어감 | 들어감 | - | - | - | - |
| 아티스트 성별 남성/여성 | - | - | 해당 성별만 | 들어감 | - | - |
| 아티스트 성별 혼성/`-`/null | - | - | 안 들어감 | 들어감 | - | - |
| 장르 7개 중 하나 이상 | - | - | - | - | 속한 장르 전부 | 들어감 |
| 장르가 트로트·J-POP뿐 | - | - | - | - | 안 들어감 | 들어감 |
| REQ-SRC-03 제외 대상 | 안 들어감 | 안 들어감 | 안 들어감 | 안 들어감 | 안 들어감 | 안 들어감 |

- 칸에 쓴 값: 들어감 / 안 들어감 / 해당 값만 / `-`(그 축과 무관)

## 9. 경계와 예외

- EDGE-01: 칸의 곡 수가 정확히 300이면 연다(300 이상).
- EDGE-02: `duration_ms`가 39,999면 39초로 빠지고, 40,000이면 40초로 들어간다.
- EDGE-03: `release_date`가 `2005.00.00`, `2005.02.30`, `2005.03`, `2005`처럼 실제 날짜가 아니거나 형식이 다르면 그 행은 대표 행이 될 수 없다.
- EDGE-04: 같은 ISRC 행들의 발매일과 곡 ID가 다르면 REQ-SRC-04로 대표 행이 하나로 정해진다. 실행할 때마다 다른 행이 뽑히지 않는다.
- EDGE-05: 같은 ISRC 행들 중 한 행만 장르가 있어도, 합친 장르로 분류한다.
- EDGE-06: `apple_song_id`가 null인데 `duration_ms`가 있는 곡은 없어야 한다. 있으면 생성 도구는 실패한다(두 칸은 항상 같이 채워진다).
- EDGE-07: 장르 하나의 연대 `all`·성별 `all` 풀이 없으면 그 장르 샘플을 고를 수 없으므로 생성 도구는 실패한다.
- EDGE-08: 출력 폴더가 이미 있거나 DB에 접속하지 못하면 생성 도구는 파일을 하나도 남기지 않고 실패한다.
- EDGE-09: 생성 도구가 중간에 실패하면 반쯤 만든 출력 폴더를 남기지 않는다.
- EDGE-10: 같은 버전 문자열로 DB 내용이 다른 파일을 만들 수 없다(REQ-FILE-06의 덮어쓰기 금지로 막힘).
- EDGE-11: 서비스 재시작 중에는 접속이 끊긴다. 이번 배포는 첫 배포라 영향받는 사용자가 없다.
- EDGE-12: `song_duration.txt`의 곡 ID가 DB에 없으면 넣지 않고 수를 보고한다.
- EDGE-13: 대상 곡이 0곡이거나 풀이 하나도 없으면 REQ-POOL-06에 걸려 실패한다.

## 10. 품질 기준

| 항목 | 기준 | 측정 방법 |
|---|---|---|
| 풀 크기 | 모든 풀 300곡 이상 | 생성 도구 검사(REQ-CHK-02) |
| 재현성 | 같은 입력으로 두 번 만들면 세 파일 SHA-256이 같음 | 다른 출력 폴더로 두 번 실행해 비교 |
| 생성 시간 | EC2(t3.micro)에서 2분 이내 | 보고서의 소요 시간 |
| 서버 시작 | `systemctl start` 후 10초 안에 8080 포트에서 대기 | `ss -ltn`으로 확인 |
| 서버 메모리 | 시작 직후 RSS 200MB 이하 | `ps -o rss` |
| 배포 확인 | 배포 확인 도구가 60초 안에 끝남 | 도구 실행 시간 |

## 11. 예시

수치는 2026-11-29에 잰 값(ISRC 있는 곡, Apple 조회 결과 반영 전)이라 실제 생성 결과와 조금 다를 수 있다.

| 관련 규칙 | 입력 / 상황 | 기대 결과 |
|---|---|---|
| REQ-POOL-01, 04 | 팝송·2020년대·여성 (약 108곡) | 칸 닫힘. 요청 `{2020s, any, female, pop}`은 허용 조합에 없음 |
| REQ-POOL-04 | 팝송·연대 상관없음·여성 | 자기 결합 칸 `{all, all, female, pop}`이 300곡 이상이면 허용 |
| REQ-POOL-05 | A `{any, any, female, pop}` + B `{2020s, any, any, any}` | 합친 칸 `{2020s, all, female, pop}`이 닫혀 있으므로 매칭 안 됨. 둘 다 계속 대기 |
| REQ-CLS-09 | 힙합·2010년대·여성 요청 | 허용 조합 후보에서 처음부터 빠짐 |
| REQ-CLS-09, REQ-POOL-02 | A `{any, any, male, any}` + B `{any, any, any, hiphop}` | 합친 칸 `{all, all, male, hiphop}`이 300곡 이상이면 풀이 있어 매칭됨 |
| REQ-SRC-03 | 9개 장르 어디에도 없는 곡(예: 장르가 OST뿐) | 대상 곡에서 빠짐. 장르 `all` 칸에도 없음 |
| REQ-CLS-03 | 혼성 그룹의 2010년대 댄스곡 | `{2010s, all, all, dance}`, `{all, all, all, dance}`, 장르 `all` 칸들에 들어가고, `male`·`female` 칸에는 안 들어감 |
| REQ-CLS-02 | 1988년 발라드 | 연대 `all` 칸에만 들어가고 `2000s` 등 연대 칸에는 안 들어감 |
| REQ-CLS-08 | 2015년 트로트 곡 | `{2010s, all, all, all}`, `{all, all, all, all}` 등 장르 `all` 칸에만 들어감 |
| REQ-SRC-04 | ISRC X를 가진 곡 ID 10(2012.05.01, 발라드)과 곡 ID 3(2014.01.01, 댄스), 같은 아티스트 | 대표 행은 곡 ID 10(더 이른 발매일). 제목·발매일은 10번 것, 장르는 발라드+댄스 |
| REQ-SRC-05 | `duration_ms` 215,999 | manifest `duration` 215 |
| REQ-FILE-02 | DB에 곡을 추가하고 다시 생성 | 버전 `2026.11.2`로 새 폴더 |

## 12. 완료 조건

| ID | 검증 내용 | 관련 규칙 | 기대 결과 |
|---|---|---|---|
| DONE-01 | 적재 전 백업 파일 존재 | REQ-DUR-03 | EC2에 적재 시각보다 이른 `gamedb_backup_*.sql`이 있음 |
| DONE-02 | 곡 길이 적재 결과 | REQ-DUR-01, 02, 04, EDGE-12 | `duration_ms`가 있는 고유 ISRC 수가 `song_duration.txt`의 고유 ISRC 수(22,910)와 같고, 모든 곡의 `duration_ms`가 그 곡 ID 행들의 최솟값과 같음. 다른 칸 해시가 적재 전과 같음 |
| DONE-03 | manifest 형식 | REQ-CON-01, 04, 05 | 로더 테스트: 다섯 필드 manifest는 통과, `mbid`나 `startTime`이 있으면 실패 |
| DONE-04 | wire 무변경 | REQ-CON-02, 03 | 기존 메시지 fixture 테스트와 소켓 통합 테스트 전부 통과, PRELOAD_SONG `startTime` 그대로 |
| DONE-05 | 옛 코드 제거 | REQ-CLEAN-01 | `internal/music/store.go`, `cmd/populate` 없음. 저장소 전체 `grep -ri mbid` 결과가 문서의 변경 이력 설명 외에는 없음 |
| DONE-06 | 분류 규칙 | REQ-SRC-03~05, REQ-CLS-01~09, EDGE-01~05 | 합성 행 데이터로 8장 표의 모든 행과 11장 예시를 확인하는 단위 테스트 통과 |
| DONE-07 | 풀·허용 조합 규칙 | REQ-POOL-01~06, EDGE-13 | 합성 데이터 단위 테스트: 299곡 칸 닫힘, 300곡 칸 열림, 자기 결합 칸 없는 요청 제외, 전부 any 없으면 실패 |
| DONE-08 | 생성 검사 | REQ-CHK-01, 02, EDGE-06, 08, 09 | 검사를 일부러 어기게 만든 입력에서 출력 폴더가 남지 않음 |
| DONE-09 | 재현성 | REQ-FILE-03 | EC2에서 같은 버전·같은 DB로 다른 폴더에 두 번 생성한 세 파일의 SHA-256이 같음 |
| DONE-10 | 실제 카탈로그 생성 | SCOPE-03, REQ-FILE-01, 02, 06 | `/opt/earie/catalog/2026.11.1/`에 세 파일과 report.md가 있고, 보고서의 모든 검사 항목이 통과 |
| DONE-11 | 샘플 청취 | REQ-CHK-04, 05 | 21곡 모두 "재생됨, 제목·아티스트 맞음"으로 판정 기록 |
| DONE-12 | 배포 | REQ-DEP-01~08 | Elastic IP 연결, `systemctl is-enabled earie-server`가 enabled, 재부팅 후에도 8080 대기, `/etc/earie/db.env` 권한 600 |
| DONE-13 | 배포 확인 | REQ-SMOKE-01, 02 | Mac에서 배포 확인 도구 실행 결과 성공, 받은 ISRC가 manifest에 있음 |
| DONE-14 | 품질 기준 | 10장 | 10장 표의 모든 항목 측정값이 기준 안 |
| DONE-15 | 넘겨줄 것 | 4장 | 최종 PR 본문에 projection SHA-256, protocol.md v1.1 커밋 SHA, 서버 주소가 있음 |

- 이번에 검증하지 않는 것: iOS 앱에서의 실제 재생과 게임 진행(iOS 스펙), 21곡 밖의 곡이 하나하나 맞는 곡인지(표본 검수로 대신함), 분류 원본(아티스트 성별·장르) 자체의 정확성.

## 13. 미결정

없음.

- v0.2 결정 기록: 장르가 하나도 없는 곡은 장르 상관없음에도 넣지 않는다(REQ-SRC-03, REQ-CLS-08). 성별 통합 장르의 성별 칸은 300곡 이상이면 풀을 만들어, 합친 요청은 매칭한다(REQ-CLS-09, REQ-POOL-02).
