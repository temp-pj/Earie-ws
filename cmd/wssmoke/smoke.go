package main

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"

	message "temp-ws/internal/message/v1"
	music "temp-ws/internal/music/v1"
)

// Stage names printed on failure (design 8 "배포 확인 도구" order).
const (
	stageConnect = "connect"
	stageMatch   = "match"
	stageWelcome = "welcome"
	stageStart   = "start"
	stagePreload = "preload"
	stageLeave   = "leave"
	stageLeft    = "room_left"
)

// timeouts are the design 11 limits. Tests shorten them.
type timeouts struct {
	Connect  time.Duration
	Welcome  time.Duration
	Preload  time.Duration
	RoomLeft time.Duration
}

var defaultTimeouts = timeouts{
	Connect:  10 * time.Second,
	Welcome:  20 * time.Second,
	Preload:  30 * time.Second,
	RoomLeft: 10 * time.Second,
}

type config struct {
	URL      string
	Version  string
	Timeouts timeouts
}

type result struct {
	RoomID string
	ISRC   string
}

type stageError struct {
	Stage string
	Err   error
}

func (e *stageError) Error() string { return e.Stage + ": " + e.Err.Error() }
func (e *stageError) Unwrap() error { return e.Err }

func fail(stage string, format string, args ...any) error {
	return &stageError{Stage: stage, Err: fmt.Errorf(format, args...)}
}

// anyCategory is the all-any request (REQ-SMOKE-01).
var anyCategory = music.Category{Decade: music.Any, ArtistType: music.Any, Gender: music.Any, Genre: music.Any}

// peer is one smoke connection. Only the goroutine running smoke touches it.
type peer struct {
	name      string
	conn      *websocket.Conn
	requestID string
	playerID  string
}

// smoke runs the deployment check: two connections match with all-any
// requests, the host starts, both receive round 1 PRELOAD_SONG with the same
// ISRC, and both leave. Both connections are closed before it returns.
func smoke(ctx context.Context, cfg config) (result, error) {
	a := &peer{name: "A"}
	b := &peer{name: "B"}
	peers := []*peer{a, b}
	ok := false
	defer func() {
		for _, p := range peers {
			if p.conn == nil {
				continue
			}
			if ok {
				_ = p.conn.Close(websocket.StatusNormalClosure, "")
			} else {
				_ = p.conn.CloseNow()
			}
		}
	}()

	for _, p := range peers {
		if err := p.dial(ctx, cfg.URL, cfg.Timeouts.Connect); err != nil {
			return result{}, err
		}
	}

	for _, p := range peers {
		p.requestID = uuid.NewString()
		req := message.MatchRequestPayload{RequestID: p.requestID, CatalogVersion: cfg.Version, Category: anyCategory}
		if err := p.send(ctx, stageMatch, message.TypeMatchRequest, req); err != nil {
			return result{}, err
		}
	}

	welcomeCtx, cancel := context.WithTimeout(ctx, cfg.Timeouts.Welcome)
	defer cancel()
	welcomes := make([]*message.WelcomePayload, len(peers))
	for i, p := range peers {
		w, err := p.awaitWelcome(welcomeCtx)
		if err != nil {
			return result{}, err
		}
		if w.CatalogVersion != cfg.Version {
			return result{}, fail(stageWelcome, "%s: WELCOME catalogVersion %q, want %q", p.name, w.CatalogVersion, cfg.Version)
		}
		welcomes[i] = w
	}
	roomID := welcomes[0].RoomID
	if welcomes[1].RoomID != roomID {
		return result{}, fail(stageWelcome, "A and B are in different rooms: %s, %s", roomID, welcomes[1].RoomID)
	}
	var host *peer
	for _, p := range peers {
		if p.playerID == welcomes[0].HostID {
			host = p
		}
	}
	if host == nil {
		return result{}, fail(stageWelcome, "host %s is neither A nor B", welcomes[0].HostID)
	}

	if err := host.send(ctx, stageStart, message.TypeStartGame, message.RoomPayload{RoomID: roomID}); err != nil {
		return result{}, err
	}

	preloadCtx, cancelPreload := context.WithTimeout(ctx, cfg.Timeouts.Preload)
	defer cancelPreload()
	isrcs := make([]string, len(peers))
	for i, p := range peers {
		isrc, err := p.awaitPreload(preloadCtx, roomID)
		if err != nil {
			return result{}, err
		}
		isrcs[i] = isrc
	}
	if isrcs[0] != isrcs[1] {
		return result{}, fail(stagePreload, "A and B received different ISRCs: %s, %s", isrcs[0], isrcs[1])
	}

	for _, p := range peers {
		if err := p.send(ctx, stageLeave, message.TypeLeaveRoom, message.RoomPayload{RoomID: roomID}); err != nil {
			return result{}, err
		}
	}
	leftCtx, cancelLeft := context.WithTimeout(ctx, cfg.Timeouts.RoomLeft)
	defer cancelLeft()
	for _, p := range peers {
		if err := p.awaitRoomLeft(leftCtx, roomID); err != nil {
			return result{}, err
		}
	}

	ok = true
	return result{RoomID: roomID, ISRC: isrcs[0]}, nil
}

func (p *peer) dial(ctx context.Context, url string, timeout time.Duration) error {
	dialCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	conn, resp, err := websocket.Dial(dialCtx, url, nil)
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
	if err != nil {
		return fail(stageConnect, "%s: %v", p.name, err)
	}
	if resp != nil && resp.StatusCode != http.StatusSwitchingProtocols {
		_ = conn.CloseNow()
		return fail(stageConnect, "%s: HTTP status %d", p.name, resp.StatusCode)
	}
	conn.SetReadLimit(message.MaxFrameBytes)
	p.conn = conn
	return nil
}

func (p *peer) send(ctx context.Context, stage, kind string, payload any) error {
	data, err := message.Encode(message.Message{Type: kind, Payload: payload}, message.ClientToServer)
	if err != nil {
		return fail(stage, "%s: encode %s: %v", p.name, kind, err)
	}
	if err := p.conn.Write(ctx, websocket.MessageText, data); err != nil {
		return fail(stage, "%s: write %s: %v", p.name, kind, err)
	}
	return nil
}

// next reads one server frame through the v1 decoder. A context deadline
// is reported as a timeout of the waiting stage.
func (p *peer) next(ctx context.Context, stage, waiting string) (message.Message, error) {
	kind, data, err := p.conn.Read(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return message.Message{}, fail(stage, "%s: timed out waiting for %s", p.name, waiting)
		}
		return message.Message{}, fail(stage, "%s: read: %v", p.name, err)
	}
	if kind != websocket.MessageText {
		return message.Message{}, fail(stage, "%s: non-text frame", p.name)
	}
	msg, err := message.Decode(data, message.ServerToClient)
	if err != nil {
		return message.Message{}, fail(stage, "%s: %v", p.name, err)
	}
	return msg, nil
}

func (p *peer) awaitWelcome(ctx context.Context) (*message.WelcomePayload, error) {
	for {
		msg, err := p.next(ctx, stageWelcome, message.TypeWelcome)
		if err != nil {
			return nil, err
		}
		switch pl := msg.Payload.(type) {
		case *message.WelcomePayload:
			if pl.RequestID != p.requestID {
				continue
			}
			p.playerID = pl.PlayerID
			return pl, nil
		case *message.MatchFailedPayload:
			if pl.RequestID == p.requestID {
				return nil, fail(stageWelcome, "%s: MATCH_FAILED %s", p.name, pl.Code)
			}
		}
	}
}

func (p *peer) awaitPreload(ctx context.Context, roomID string) (string, error) {
	for {
		msg, err := p.next(ctx, stagePreload, message.TypePreloadSong)
		if err != nil {
			return "", err
		}
		switch pl := msg.Payload.(type) {
		case *message.PreloadSongPayload:
			if pl.RoomID == roomID && pl.RoundNumber == 1 {
				return pl.ISRC, nil
			}
		case *message.RoomCommandFailedPayload:
			if pl.RoomID == roomID {
				return "", fail(stagePreload, "%s: ROOM_COMMAND_FAILED %s", p.name, pl.Code)
			}
		case *message.GameAbortedPayload:
			if pl.RoomID == roomID {
				return "", fail(stagePreload, "%s: GAME_ABORTED %s", p.name, pl.Reason)
			}
		}
	}
}

func (p *peer) awaitRoomLeft(ctx context.Context, roomID string) error {
	for {
		msg, err := p.next(ctx, stageLeft, message.TypeRoomLeft)
		if err != nil {
			return err
		}
		if msg.Type != message.TypeRoomLeft {
			continue
		}
		if pl := msg.Payload.(*message.RoomPayload); pl.RoomID == roomID {
			return nil
		}
	}
}
