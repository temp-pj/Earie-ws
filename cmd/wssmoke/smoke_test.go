package main

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"

	message "temp-ws/internal/message/v1"
	music "temp-ws/internal/music/v1"
)

const testISRC = "ZZTST0000001"

var roomCategory = music.Category{Decade: music.All, ArtistType: music.All, Gender: music.All, Genre: music.All}

// startMode selects how the scripted server answers START_GAME.
type startMode int

const (
	startOK startMode = iota
	startRejected
	startSilent
	startDifferentISRC
)

// fakeServer is a scripted v1 server: it pairs the first two MATCH_REQUESTs
// into one room and answers START_GAME/LEAVE_ROOM. All state is guarded by mu;
// handlers write while holding it so frames stay in order per connection.
type fakeServer struct {
	t       *testing.T
	start   startMode
	version string
	mu      sync.Mutex
	waiting []*fakeConn
	members []*fakeConn
	roomID  string
}

type fakeConn struct {
	conn      *websocket.Conn
	playerID  string
	requestID string
}

func newFakeServer(t *testing.T, mode startMode) string {
	t.Helper()
	s := &fakeServer{t: t, start: mode, version: "test-v1", roomID: uuid.NewString()}
	srv := httptest.NewServer(http.HandlerFunc(s.handle))
	t.Cleanup(srv.Close)
	return "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws?protocolVersion=1"
}

func (s *fakeServer) handle(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer func() { _ = conn.CloseNow() }()
	c := &fakeConn{conn: conn, playerID: uuid.NewString()}
	for {
		_, data, err := conn.Read(r.Context())
		if err != nil {
			return
		}
		msg, err := message.Decode(data, message.ClientToServer)
		if err != nil {
			s.t.Errorf("server: client sent invalid frame %s: %v", data, err)
			return
		}
		s.receive(r.Context(), c, msg)
	}
}

func (s *fakeServer) receive(ctx context.Context, c *fakeConn, msg message.Message) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch p := msg.Payload.(type) {
	case *message.MatchRequestPayload:
		if p.Category != anyCategory || p.CatalogVersion != s.version {
			s.t.Errorf("server: MATCH_REQUEST %+v", p)
		}
		c.requestID = p.RequestID
		s.send(ctx, c, message.TypeMatchWaiting, message.RequestPayload{RequestID: p.RequestID})
		s.waiting = append(s.waiting, c)
		if len(s.waiting) < 2 {
			return
		}
		s.members, s.waiting = s.waiting, nil
		players := []string{s.members[0].playerID, s.members[1].playerID}
		for _, m := range s.members {
			s.send(ctx, m, message.TypeWelcome, message.WelcomePayload{
				RequestID: m.requestID, RoomID: s.roomID, PlayerID: m.playerID, HostID: players[0],
				Players: players, RoomState: "waiting", MaxPlayers: message.MaxPlayers,
				Category: roomCategory, CatalogVersion: s.version,
			})
		}
		s.send(ctx, s.members[0], message.TypePlayerJoined, message.PlayerPayload{RoomID: s.roomID, PlayerID: players[1]})
	case *message.RoomPayload:
		if p.RoomID != s.roomID {
			s.t.Errorf("server: %s for room %s, want %s", msg.Type, p.RoomID, s.roomID)
		}
		switch msg.Type {
		case message.TypeStartGame:
			if c != s.members[0] {
				s.t.Error("server: START_GAME from non-host")
			}
			s.startGame(ctx, c)
		case message.TypeLeaveRoom:
			s.send(ctx, c, message.TypeRoomLeft, message.RoomPayload{RoomID: s.roomID})
		}
	default:
		s.t.Errorf("server: unexpected %s", msg.Type)
	}
}

func (s *fakeServer) startGame(ctx context.Context, host *fakeConn) {
	switch s.start {
	case startRejected:
		s.send(ctx, host, message.TypeRoomCommandFailed, message.RoomCommandFailedPayload{RoomID: s.roomID, Command: message.TypeStartGame, Code: message.InvalidState})
		return
	case startSilent:
		return
	}
	for i, m := range s.members {
		isrc := testISRC
		if s.start == startDifferentISRC && i == 1 {
			isrc = "ZZTST0000002"
		}
		s.send(ctx, m, message.TypeGameStarted, message.RoomPayload{RoomID: s.roomID})
		s.send(ctx, m, message.TypePreloadSong, message.PreloadSongPayload{RoomID: s.roomID, ISRC: isrc, StartTime: 30, RoundNumber: 1})
	}
}

func (s *fakeServer) send(ctx context.Context, c *fakeConn, kind string, payload any) {
	now := time.Now().UnixMilli()
	data, err := message.Encode(message.Message{Type: kind, Payload: payload, Timestamp: &now}, message.ServerToClient)
	if err != nil {
		s.t.Errorf("server: encode %s: %v", kind, err)
		return
	}
	if err := c.conn.Write(ctx, websocket.MessageText, data); err != nil {
		s.t.Logf("server: write %s: %v", kind, err)
	}
}

func testConfig(url string) config {
	return config{URL: url, Version: "test-v1", Timeouts: timeouts{
		Connect: 5 * time.Second, Welcome: 5 * time.Second, Preload: 5 * time.Second, RoomLeft: 5 * time.Second,
	}}
}

func TestSmokeSuccess(t *testing.T) {
	url := newFakeServer(t, startOK)
	var stdout, stderr bytes.Buffer
	code := run(context.Background(), []string{"-url", url, "-version", "test-v1"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr.String())
	}
	out := stdout.String()
	if !strings.HasPrefix(out, "OK room=") || !strings.HasSuffix(out, " isrc="+testISRC+"\n") || strings.Count(out, "\n") != 1 {
		t.Fatalf("stdout %q", out)
	}
}

func TestSmokeFailures(t *testing.T) {
	cases := []struct {
		name  string
		mode  startMode
		short bool
		stage string
	}{
		{"start rejected", startRejected, false, stagePreload},
		{"preload timeout", startSilent, true, stagePreload},
		{"different isrc", startDifferentISRC, false, stagePreload},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := testConfig(newFakeServer(t, tc.mode))
			if tc.short {
				cfg.Timeouts.Preload = 100 * time.Millisecond
			}
			_, err := smoke(context.Background(), cfg)
			var se *stageError
			if !errors.As(err, &se) || se.Stage != tc.stage {
				t.Fatalf("err %v, want stage %s", err, tc.stage)
			}
		})
	}
}

func TestSmokeConnectFailure(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws?protocolVersion=1"
	srv.Close()
	var stdout, stderr bytes.Buffer
	if code := run(context.Background(), []string{"-url", url, "-version", "test-v1"}, &stdout, &stderr); code != 1 {
		t.Fatalf("exit %d", code)
	}
	if stdout.Len() != 0 || !strings.HasPrefix(stderr.String(), "FAIL "+stageConnect+": ") {
		t.Fatalf("stdout %q stderr %q", stdout.String(), stderr.String())
	}
}

func TestParseFlags(t *testing.T) {
	for _, args := range [][]string{
		{},
		{"-url", "ws://x/ws"},
		{"-version", "test-v1"},
		{"-url", "ws://x/ws", "-version", "bad version"},
		{"-url", "ws://x/ws", "-version", "v1", "extra"},
	} {
		var stdout, stderr bytes.Buffer
		if code := run(context.Background(), args, &stdout, &stderr); code != 1 || stdout.Len() != 0 {
			t.Errorf("%v: exit %d stdout %q", args, code, stdout.String())
		}
	}
}
