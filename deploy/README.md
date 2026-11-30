# 서버 배포 절차 (실제 카탈로그 `2026.11.1`)

EC2(서울, Ubuntu, `linux/amd64`)에 카탈로그를 만들고 서버를 systemd 서비스 `earie-server`로 띄운 뒤, Mac에서 `wssmoke`로 확인하는 절차다. 명령은 `docs/specs/real-catalog/tasks.md` 8장 "T5", "T6"과 같고 그 순서대로다.

## 시작 전 확인

- H1이 끝나 있다: Elastic IP 연결, 보안 그룹 TCP 8080 인바운드, EC2 `/etc/earie/db.env`(권한 600), `uname -m`이 `x86_64`.
- `<Elastic IP>`는 상위 이슈(#48) 댓글에 H1이 남긴 값을 쓴다. 접속이 안 되면 다른 방법을 찾지 말고 멈춰서 보고한다.
- Mac 명령은 저장소 루트의 `feature/real-catalog` 최신 커밋에서 실행한다. T5와 T6은 같은 커밋에서 빌드하고, 그 커밋 SHA를 보고에 적는다.
- DB 접속 정보는 EC2에서 `set -a; . /etc/earie/db.env; set +a`로만 불러온다. 값을 출력하거나 로그·이슈에 남기지 않는다.
- zsh에서는 `?`가 들어간 URL을 작은따옴표로 감싼다.
- 곡 제목, 풀 내용, `manifest.json`·`catalog.json` 파일은 PR·이슈·커밋에 넣지 않는다. 수치와 SHA-256만 쓴다.

## 이 폴더의 파일

| 파일 | EC2 위치 | 설명 |
|---|---|---|
| `earie-server.service` | `/etc/systemd/system/earie-server.service` | systemd 유닛. 부팅 때 켜지고, 비정상 종료되면 3초 뒤 다시 켜진다 |
| `server.env.example` | `/etc/earie/server.env` | 그대로 복사한다. 서버는 `/opt/earie/catalog/current`의 파일을 읽는다 |
| `db.env.example` | `/etc/earie/db.env` | 사람(H1)이 값을 채워 둔다. `ubuntu` 소유, 권한 600. 저장소에 실제 값을 넣지 않는다 |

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

`/opt/earie`와 그 아래는 `ubuntu` 소유다.

## 1. 카탈로그 생성 (T5)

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

- 두 번 만든 세 파일의 SHA-256이 같아야 한다(DONE-09).
- `/opt/earie/catalog/2026.11.1/`에 네 파일이 있고, `report.md` 8번 항목의 검사가 모두 통과이며, 소요 시간이 2분 이내여야 한다(DONE-10).
- 보고서 검사가 하나라도 실패하면 멈춘다. 2번 이후를 진행하지 않는다.

## 2. 사람 청취 (H2)

`report.md`의 샘플 21곡을 사람이 직접 듣고 판정한다. 한 곡이라도 실패하면 3번을 시작하지 않는다.

## 3. 서버 배포 (T6)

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

## 4. 확인 (T6)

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

기대 결과:

- DONE-12: `enabled`, `active`, `600`. 재부팅 뒤에도 8080에서 대기한다.
- DONE-13: `wssmoke`가 `OK room=<roomID> isrc=<ISRC>` 한 줄을 내고, `grep -c` 결과가 `1`이다.
- DONE-14: 서버 시작 10초 이내, RSS 200MB(204800KB) 이하, `wssmoke` 60초 이내.

## `wssmoke`

```
wssmoke -url 'ws://<주소>:8080/ws?protocolVersion=1' -version <버전>
```

두 연결을 열어 둘 다 전부 `any`인 MATCH_REQUEST를 보내고, 같은 방의 WELCOME → 방장의 START_GAME → 두 연결 모두 라운드 1 PRELOAD_SONG(같은 ISRC) → 둘 다 LEAVE_ROOM·ROOM_LEFT까지 확인한다.

- 성공: 표준 출력에 `OK room=<roomID> isrc=<ISRC>`, 종료 코드 0.
- 실패: 표준 오류에 `FAIL <단계>: <이유>`, 종료 코드 1. 단계는 `connect`, `match`, `welcome`, `start`, `preload`, `leave`, `room_left`.
- 대기 시간: 연결 10초, WELCOME 20초, PRELOAD_SONG 30초, ROOM_LEFT 10초.
- 카탈로그 파일은 읽지 않는다. 받은 ISRC가 manifest에 있는지는 위 `grep -c`로 확인한다.

로컬 확인(합성 카탈로그 `test-v1`, `isrc=ZZTST…`가 나온다):

```sh
# 터미널 1
CATALOG_PATH=docs/specs/random-matchmaking/fixtures/catalog.json \
SONG_MANIFEST_PATH=docs/specs/random-matchmaking/fixtures/manifest.json \
go run ./cmd/server
# 터미널 2
go run ./cmd/wssmoke -url 'ws://localhost:8080/ws?protocolVersion=1' -version test-v1
```

## 카탈로그 버전 바꾸기

서버는 `/opt/earie/catalog/current`가 가리키는 버전 폴더를 읽는다(REQ-DEP-07). 새 버전 폴더를 만든 뒤 링크만 바꾸고 서비스를 재시작한다. 이전 버전 폴더는 지우지 않는다.

```sh
# EC2
ln -sfn /opt/earie/catalog/<새 버전> /opt/earie/catalog/current
sudo systemctl restart earie-server
```
