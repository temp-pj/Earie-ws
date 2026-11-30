# 실제 카탈로그 출고 작업 분해 (서버)

> **이 문서의 목표:** 누가 어떤 순서로 만들지를, 여러 에이전트가 나눠 맡아도 겹치거나 빠지지 않게 정한다.
>
> **작업 크기 기준:** 작업 하나는 PR 하나(운영 작업은 이슈 보고 하나)를 한 번에 검토할 수 있는 크기다.
>
> **이 문서에 두지 않는 것:** 무엇을 왜 만드는지는 requirements.md, 안쪽 구조는 design.md, 바깥 형식은 `docs/specs/random-matchmaking/protocol.md`. 모든 기능에 공통인 규칙은 AGENTS.md / CLAUDE.md. 진행 상황은 GitHub 이슈.

- 상태: 검토 대기 (미결정 없음)
- 버전: v0.2
- 기준 문서 버전: requirements v0.2 / design v0.2 / protocol v1.1(T1에서 반영)
- 작성일: 2026-11-29

---

## 1. 작업 목록

작업 ID 앞의 `H`는 사람이 하는 작업, `T`는 에이전트 작업이다. T0와 T7은 이 채팅과 사람이 한다.

| ID | 맡는 범위 | 참조할 문서 섹션 | 이슈 |
|---|---|---|---|
| T0 | develop에서 `feature/real-catalog`를 만들고 `docs/specs/real-catalog/` 세 문서를 커밋. 상위 이슈와 T1~T6·H1·H2 하위 이슈 생성 | - | [#48](https://github.com/temp-pj/Earie-ws/issues/48) |
| H1 | AWS 콘솔에서 Elastic IP 할당·연결, 보안 그룹 TCP 8080 인바운드(0.0.0.0/0) 추가. EC2에 `/etc/earie/db.env`(권한 600) 작성. EC2 `uname -m`이 `x86_64`인지 확인. Elastic IP를 상위 이슈 댓글에 기록 | requirements 7(REQ-DEP-01, 03, 08) / design 7(`deploy/` 파일 내용) | [#49](https://github.com/temp-pj/Earie-ws/issues/49) |
| T1 | manifest 계약 정리: `ManifestSong`·`music.Song`에서 mbid·startTime 제거, 로더·테스트·fixture 수정, protocol.md v1.1, `store.go`·`cmd/populate` 삭제, AGENTS.md 수정, 통합 검증 문서의 지난 실패 안내 삭제 | requirements 7(REQ-CON-01~05, REQ-CLEAN-01), 12(DONE-03~05) / design 1, 7(protocol.md 문단, AGENTS.md 줄) | [#50](https://github.com/temp-pj/Earie-ws/issues/50) |
| T2 | `db/` 두 SQL 파일 작성 후 EC2에서 백업·칸 추가·곡 길이 적재 실행 | requirements 7(REQ-DUR-01~04), 9(EDGE-12), 12(DONE-01, 02) / design 5, 7(`db/` 파일 내용) | [#51](https://github.com/temp-pj/Earie-ws/issues/51) |
| T3 | 생성 도구 `internal/catalogbuild`, `cmd/catalogbuild`와 단위 테스트 | requirements 7(REQ-SRC, REQ-CLS, REQ-POOL, REQ-FILE-01~04·06, REQ-CHK-01~04), 8, 9, 11, 12(DONE-06~08) / design 2~4, 6~13 | [#52](https://github.com/temp-pj/Earie-ws/issues/52) |
| T4 | `deploy/` 파일 3개와 절차서, `cmd/wssmoke`, `.gitignore`에 `dist/` 추가 | requirements 7(REQ-DEP-02, 04, 07, REQ-SMOKE-01~02) / design 3, 4, 7(`cmd/wssmoke` 사용법, `deploy/` 파일 내용), 8(배포 확인 도구), 11 | [#53](https://github.com/temp-pj/Earie-ws/issues/53) |
| T5 | 운영: 생성 도구를 빌드해 EC2에 복사하고 `2026.11.1` 생성, 재현성 확인, 보고서 검사 확인 | requirements 7(REQ-FILE-02~06, REQ-CHK-01~04, REQ-DEP-05, 06), 10, 12(DONE-09, 10) / design 6(보고서 항목), 7(빌드 명령, EC2 배치) | [#54](https://github.com/temp-pj/Earie-ws/issues/54) |
| H2 | 보고서의 샘플 21곡을 링크로 직접 듣고 판정, 결과 수를 이슈에 기록 | requirements 7(REQ-CHK-05), 12(DONE-11) | [#55](https://github.com/temp-pj/Earie-ws/issues/55) |
| T6 | 운영: 서버를 빌드해 EC2에 배포, systemd 등록, 재부팅 확인, Mac에서 `wssmoke`, 품질 기준 측정 | requirements 7(REQ-DEP-02~07, REQ-SMOKE-01~02), 10, 12(DONE-12~14) / design 7(`deploy/` 파일 내용, 빌드 명령), 8(배포) | [#56](https://github.com/temp-pj/Earie-ws/issues/56) |
| T7 | `feature/real-catalog` → develop 최종 PR. 넘겨줄 것 기록 | requirements 4, 12(DONE-15) | 상위 이슈에서 진행 |

- 근거: T5·T6을 코드 작업과 떼어 놓은 이유는, 코드 PR은 되돌릴 수 있지만 EC2 생성·배포는 실제 환경을 바꾸므로 코드가 다 합쳐진 뒤 한 번에 하기 위해서다.

## 2. 의존성

| 작업 | 먼저 끝나야 하는 작업 | 병렬로 같이 할 수 있는 작업 |
|---|---|---|
| T0 | 없음 | 없음 |
| H1 | 없음 | T0, T1, T3, T4 |
| T1 | T0 | H1, T2, T4 |
| T2 | T0, H1 | T1, T3, T4 |
| T3 | T1 병합 | T2, T4 |
| T4 | T0 | H1, T1, T2, T3 |
| T5 | T2, T3, T4 병합, H1 | 없음 |
| H2 | T5 | 없음 |
| T6 | T5, H2 | 없음 |
| T7 | T6 | 없음 |

```mermaid
flowchart TD
  T0 --> T1
  T0 --> T2
  T0 --> T4
  H1 --> T2
  T1 --> T3
  T2 --> T5
  T3 --> T5
  T4 --> T5
  H1 --> T5
  T5 --> H2
  H2 --> T6
  T6 --> T7
```

- 근거: T3은 새 `ManifestSong` 형식(T1)으로 파일을 만들고 서버 로더로 검사하므로 T1 병합 뒤에 시작한다.

## 3. 공유 계약 선행 작업

- 선행 작업: T1
- 그 작업이 확정하는 것: `internal/music/v1.ManifestSong`의 필드(`ISRC`, `Title`, `Artist`, `ReleaseDate`, `Duration`)와 `music.LoadCatalog`의 검증 규칙
- 병렬 작업 중 공유 계약을 바꿔야 할 때: 바꾸지 않고 멈춰서 보고한다. design.md 7장의 함수 시그니처, `db/`·`deploy/` 파일 내용, EC2 경로도 같다.

## 4. 파일 소유권

| 작업 | 수정할 수 있는 파일 | 수정하면 안 되는 파일 |
|---|---|---|
| T1 | `internal/music/catalog.go`, `internal/music/catalog_test.go`, `internal/music/catalog.md`, `internal/music/song.go`, `internal/music/store.go`(삭제), `internal/music/v1/catalog.go`, `internal/music/v1/contract_test.go`, `internal/room/game.go`, `internal/room/game_test.go`, `cmd/populate/`(삭제), `docs/specs/random-matchmaking/protocol.md`, `docs/specs/random-matchmaking/fixtures/manifest.json`, `docs/specs/random-matchmaking/fixtures/catalog-invalid.json`, `docs/specs/random-matchmaking/fixtures/README.md`, `docs/testing/random-matchmaking-integration.md`, `AGENTS.md` | 나머지 전부. 특히 `go.mod`, `go.sum`, `docs/specs/real-catalog/`, `internal/message/`, `internal/game/` |
| T2 | `db/migrations/20261129_songs_duration.sql`, `db/load_song_duration.sql` (새 파일) | 나머지 전부 |
| T3 | `internal/catalogbuild/`(새 폴더), `cmd/catalogbuild/`(새 폴더) | 나머지 전부. 특히 `go.mod`, `go.sum`, `internal/music/` |
| T4 | `cmd/wssmoke/`(새 폴더), `deploy/earie-server.service`, `deploy/server.env.example`, `deploy/db.env.example`, `deploy/README.md`(새 파일), `.gitignore` | 나머지 전부. 특히 `go.mod`, `go.sum`, `internal/message/` |
| T5 | 저장소 파일 없음. EC2 `/opt/earie/bin/catalogbuild`, `/opt/earie/catalog/2026.11.1/`, `/tmp/catalog-check/` | 저장소 전체, EC2 `/opt/earie/catalog/current`, `/etc/earie/`, DB |
| T6 | 저장소 파일 없음. EC2 `/opt/earie/bin/earie-server`, `/opt/earie/catalog/current`, `/etc/earie/server.env`, `/etc/systemd/system/earie-server.service` | 저장소 전체, `/opt/earie/catalog/<버전>/` 안의 파일, `/etc/earie/db.env`, DB |

- `docs/specs/real-catalog/`는 이 채팅(명세 작성자)만 고친다.

## 5. 작업이 넘겨줄 것

| 작업 | 넘겨줄 것 | 받는 작업 | 넘기는 방법 |
|---|---|---|---|
| H1 | Elastic IP 주소, `db.env` 준비 완료 | T2, T5, T6 | 상위 이슈 댓글 |
| T1 | 새 `ManifestSong` 형식, protocol.md v1.1 커밋 SHA | T3, T7 | PR 본문 |
| T2 | 적재 결과 수치(design 7 `db/load_song_duration.sql`의 출력 전부), 백업 파일 이름 | T5 | T2 이슈 댓글 |
| T3 | `cmd/catalogbuild` 사용법이 design 7과 같다는 확인 | T5 | PR 본문 |
| T4 | `wssmoke` 로컬 실행 결과, 절차서 경로 | T6 | PR 본문 |
| T5 | 세 파일 SHA-256, 보고서 1~8 항목의 수치, 보고서 경로 | H2, T6, T7 | T5 이슈 댓글(곡 제목·풀 내용은 쓰지 않음) |
| H2 | 21곡 중 통과 수, 실패한 곡의 ISRC | T6 | H2 이슈 댓글 |
| T6 | `wssmoke` 출력 한 줄, 품질 기준 측정값 | T7 | T6 이슈 댓글 |

## 6. 합치는 순서

- 작업 결과를 합칠 브랜치: `feature/real-catalog`
- 순서: T1 → T3 (T2, T4는 준비되는 대로, 순서 무관)
- 최종적으로 합칠 곳: develop (T7)
- 근거: 운영 작업(T5, T6)은 합쳐진 `feature/real-catalog`의 같은 커밋에서 빌드해야 한다. 빌드한 커밋 SHA를 T5·T6 보고에 적는다.

## 7. 요구사항 배정 확인

| 요구사항 / 완료 조건 ID | 맡는 작업 |
|---|---|
| REQ-SRC-01~05 | T3 |
| REQ-DUR-01~04 | T2 |
| REQ-CLS-01~09 | T3 |
| REQ-POOL-01~06 | T3 |
| REQ-FILE-01~04 | T3 |
| REQ-FILE-05 | 전 작업 |
| REQ-FILE-06 | T3(덮어쓰기 금지), T5(경로) |
| REQ-CHK-01~04 | T3(구현), T5(실데이터 실행) |
| REQ-CHK-05 | H2 |
| REQ-CHK-06 | T2 |
| REQ-CON-01~05 | T1 |
| REQ-CLEAN-01 | T1 |
| REQ-DEP-01, 03 | H1 |
| REQ-DEP-02, 04, 07 | T4(파일), T6(설치) |
| REQ-DEP-05 | T5, T6 |
| REQ-DEP-06 | T5 |
| REQ-DEP-08 | H1(작성), 전 작업(노출 금지) |
| REQ-SMOKE-01~02 | T4(도구), T6(실행) |
| DONE-01, 02 | T2 |
| DONE-03~05 | T1 |
| DONE-06~08 | T3 |
| DONE-09, 10 | T5 |
| DONE-11 | H2 |
| DONE-12~14 | T6 |
| DONE-15 | T7 |

## 8. 작업별 검증

모든 코드 작업 공통(저장소 루트, `GOTOOLCHAIN=go1.24.2`):
```sh
go build ./...
go vet ./...
go test -count=1 ./...
go test -race -count=1 ./...
golangci-lint run
```
모든 명령이 실패 없이 끝나야 통과다. 예전에 실패하던 `internal/game` 테스트 4개는 develop에 이미 고쳐져 있다(`c7e052d`, `39b45d9`).

T1은 `docs/testing/random-matchmaking-integration.md` "알려진 사항"의 첫 항목(위 4개 테스트가 실패한다는 문장)을 지운다. 지금 사실과 다르기 때문이다.

표 안에 쓰면 `|`가 깨지는 명령이 있어 작업별로 코드 블록에 적는다.

### T1
- DONE-03: 다섯 필드 manifest는 통과하고, `mbid`나 `startTime`이 있는 manifest는 실패하는 로더 테스트를 추가한다.
- DONE-04: 메시지 fixture 테스트와 소켓 통합 테스트가 통과한다.
- DONE-05: 옛 코드가 없다.

```sh
go test -count=1 -v ./internal/music/...
go test -race -count=1 ./internal/message/... ./cmd/server/
test ! -e internal/music/store.go && test ! -d cmd/populate && ! grep -rni mbid --include='*.go' .
```

### T2
- DONE-01: 백업 파일이 있다.
- DONE-02: 적재 전·후 해시가 같고(다른 칸 무변경), `load_song_duration.sql` 출력이 `unknown_song_rows`=0, `isrc_mismatch_rows`=0, `isrcs_with_duration`=22910, `raw_rows`=Mac에서 센 줄 수다.

실행 순서(이 순서를 바꾸지 않는다):

```sh
# 1. Mac: 줄 수를 세고 EC2로 올린다
wc -l < /Users/eric/Desktop/Backend/catalog-pipeline/data/song_duration.txt
scp -i ~/Downloads/server-key.pem /Users/eric/Desktop/Backend/catalog-pipeline/data/song_duration.txt ubuntu@<Elastic IP>:/tmp/song_duration.txt
scp -i ~/Downloads/server-key.pem db/migrations/20261129_songs_duration.sql db/load_song_duration.sql ubuntu@<Elastic IP>:/tmp/

# 2. EC2: 접속 정보 불러오기, 적재 전 해시, 백업
set -a; . /etc/earie/db.env; set +a
psql "$DATABASE_URL" -Atc "SELECT md5(string_agg(concat_ws('|', id, title, artist_id, release_date, release_year, isrc), E'\n' ORDER BY id)) FROM songs"
pg_dump "$DATABASE_URL" -f ~/gamedb_backup_$(date +%Y%m%d%H%M).sql
ls -l ~/gamedb_backup_*.sql

# 3. EC2: 칸 추가와 적재
psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -f /tmp/20261129_songs_duration.sql
psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -f /tmp/load_song_duration.sql

# 4. EC2: 적재 후 해시(2번과 같아야 함), 임시 파일 삭제
psql "$DATABASE_URL" -Atc "SELECT md5(string_agg(concat_ws('|', id, title, artist_id, release_date, release_year, isrc), E'\n' ORDER BY id)) FROM songs"
rm /tmp/song_duration.txt /tmp/20261129_songs_duration.sql /tmp/load_song_duration.sql
```

4번 전에 하나라도 기대와 다르면 지우지 말고 멈춰서 보고한다.

### T3
- DONE-06~08: 합성 데이터 단위 테스트. requirements 8장 표의 모든 행, 11장 예시, EDGE-01~09·13, 299/300 경계, 같은 입력 두 번의 `Encode` 결과 동일을 덮는다.
- 의존 방향: 서버 실행 파일에 생성 도구와 DB 드라이버가 없고, 생성 도구가 room·session·client를 쓰지 않는다. 아래 두 `grep`은 아무것도 출력하지 않아야 한다.

```sh
go test -count=1 -v ./internal/catalogbuild/
go list -deps ./cmd/server | grep -E 'catalogbuild|lib/pq'
go list -deps ./internal/catalogbuild | grep -E 'internal/(room|session|client)'
```

### T4
- 로컬 서버(test-v1)에 `wssmoke`를 실행하면 `OK room=… isrc=ZZTST…`가 나온다.

```sh
# 터미널 1
CATALOG_PATH=docs/specs/random-matchmaking/fixtures/catalog.json \
SONG_MANIFEST_PATH=docs/specs/random-matchmaking/fixtures/manifest.json \
go run ./cmd/server
# 터미널 2
go run ./cmd/wssmoke -url 'ws://localhost:8080/ws?protocolVersion=1' -version test-v1
```

### T5
- DONE-09: 같은 버전으로 두 번 만든 세 파일의 SHA-256이 같다.
- DONE-10: `/opt/earie/catalog/2026.11.1/`에 네 파일이 있고, `report.md` 8번 항목의 모든 검사가 통과이며, 소요 시간이 2분 이내다.

```sh
# Mac: feature/real-catalog 최신 커밋에서 빌드하고 올린다
git rev-parse HEAD
GOTOOLCHAIN=go1.24.2 CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o dist/catalogbuild ./cmd/catalogbuild
ssh -i ~/Downloads/server-key.pem ubuntu@<Elastic IP> 'sudo mkdir -p /opt/earie/bin /opt/earie/catalog && sudo chown -R ubuntu:ubuntu /opt/earie'
scp -i ~/Downloads/server-key.pem dist/catalogbuild ubuntu@<Elastic IP>:/opt/earie/bin/catalogbuild

# EC2
set -a; . /etc/earie/db.env; set +a
mkdir -p /tmp/catalog-check
/opt/earie/bin/catalogbuild -version 2026.11.1 -out /tmp/catalog-check
/opt/earie/bin/catalogbuild -version 2026.11.1 -out /opt/earie/catalog
cd /opt/earie/catalog/2026.11.1 && sha256sum catalog.json manifest.json catalog-projection.json
cd /tmp/catalog-check/2026.11.1 && sha256sum catalog.json manifest.json catalog-projection.json
rm -rf /tmp/catalog-check
```

### T6
- DONE-12: 서비스가 enabled·active이고, 재부팅 뒤에도 8080에서 대기하며, `db.env` 권한이 600이다.
- DONE-13: Mac에서 `wssmoke`가 `OK`를 내고, 받은 ISRC가 manifest에 한 번 있다.
- DONE-14: 서버 시작 10초 이내, RSS 200MB(204800KB) 이하, `wssmoke` 60초 이내.

설치 순서는 T4가 만든 `deploy/README.md`를 따른다. 그 절차서는 아래 설치 명령과 같은 내용이어야 한다.

```sh
# Mac: T5와 같은 커밋에서 빌드하고 올린다
git rev-parse HEAD
GOTOOLCHAIN=go1.24.2 CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o dist/earie-server ./cmd/server
GOTOOLCHAIN=go1.24.2 go build -o dist/wssmoke ./cmd/wssmoke
scp -i ~/Downloads/server-key.pem dist/earie-server deploy/earie-server.service deploy/server.env.example ubuntu@<Elastic IP>:/tmp/

# EC2: 설치
mv /tmp/earie-server /opt/earie/bin/earie-server && chmod 755 /opt/earie/bin/earie-server
ln -sfn /opt/earie/catalog/2026.11.1 /opt/earie/catalog/current
sudo install -m 644 /tmp/server.env.example /etc/earie/server.env
sudo install -m 644 /tmp/earie-server.service /etc/systemd/system/earie-server.service
sudo systemctl daemon-reload
sudo systemctl enable --now earie-server
rm /tmp/earie-server.service /tmp/server.env.example
```

확인:

```sh
# EC2
systemctl is-enabled earie-server
systemctl is-active earie-server
stat -c %a /etc/earie/db.env
sudo systemctl restart earie-server; time (until ss -ltn | grep -q ':8080 '; do sleep 0.5; done)
ps -o rss= -C earie-server
sudo reboot
# 다시 접속한 뒤
ss -ltn | grep ':8080 '
# Mac
time dist/wssmoke -url 'ws://<Elastic IP>:8080/ws?protocolVersion=1' -version 2026.11.1
# EC2 (<ISRC>는 wssmoke 출력 값)
grep -c '"<ISRC>"' /opt/earie/catalog/current/manifest.json
```

## 9. 마지막 통합 검증

- 검증하는 시나리오: 실제 카탈로그 `2026.11.1`로 떠 있는 EC2 서버에 외부 두 연결이 붙어 매칭되고, 실제 곡 ISRC의 PRELOAD_SONG을 받는다(T6의 DONE-13).
- 실행 환경: 서울 EC2(Ubuntu, systemd), Mac(배포 확인 도구)
- 실행 명령: 8장 T6 행
- 이번에 검증하지 않는 것: iOS 앱 연동과 실제 재생, 여러 방 동시 부하

## 10. 이 기능에서만 다른 규칙

- 브랜치: 작업 브랜치 이름은 작업하는 에이전트 이름을 접두사로 쓴다. `claude/real-catalog-t<번호>` 또는 `codex/real-catalog-t<번호>`. 시작할 때 `feature/real-catalog` 최신 커밋에서 만들고, PR 대상은 `feature/real-catalog`다.
- CI는 develop·main 대상 PR에서만 돈다. 작업 PR에서는 8장 명령을 로컬에서 돌리고 결과를 PR 본문에 붙인다.
- EC2 접속: `ssh -i ~/Downloads/server-key.pem ubuntu@<Elastic IP>`. Elastic IP는 H1이 상위 이슈 댓글에 남긴 값을 쓴다. 접속이 안 되면 다른 방법을 찾지 말고 멈춰서 보고한다.
- T2, T5, T6은 이 작업에 한해 실제 DB 수정·생성 도구 실행·EC2 배포가 허용된다(AGENTS.md "명시적으로 포함된 경우"). 그 밖의 DB 수정, `/etc/earie/db.env` 읽기·출력, 보안 그룹·Elastic IP 변경은 하지 않는다.
- DB 접속 정보는 EC2에서 `set -a; . /etc/earie/db.env; set +a`로만 불러온다. 값을 출력하거나 로그·이슈에 남기지 않는다.
- 곡 길이 원본 파일: Mac `/Users/eric/Desktop/Backend/catalog-pipeline/data/song_duration.txt`. T2가 `scp`로 EC2 `/tmp/song_duration.txt`에 올리고, 적재 확인 직후 지운다. 저장소에 복사하지 않는다.
- zsh에서는 `?`가 들어간 URL을 반드시 작은따옴표로 감싼다.
- REQ-FILE-05: 곡 제목, 풀 내용, manifest·catalog.json 파일은 PR·이슈·커밋에 넣지 않는다. 수치와 SHA-256만 쓴다.
- 운영 작업(T5, T6)은 브랜치와 PR이 없다. 결과는 해당 이슈 댓글로 보고하고, 빌드한 `feature/real-catalog` 커밋 SHA를 적는다.
- T5에서 보고서 검사가 하나라도 실패하거나, H2에서 한 곡이라도 실패하면 T6을 시작하지 않는다.

## 11. 미결정

없음.
