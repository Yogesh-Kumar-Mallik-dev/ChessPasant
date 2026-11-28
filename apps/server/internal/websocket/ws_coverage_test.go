package websocket

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"chess-platform/server/internal/auth"
	"chess-platform/server/internal/game"
	"chess-platform/server/internal/rating"
	"chess-platform/server/internal/review"
	"chess-platform/server/internal/user"

	gorillaWs "github.com/gorilla/websocket"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

type wsCovGameRepo struct{}

func (r *wsCovGameRepo) Save(_ context.Context, _ *game.GameDocument) error                  { return nil }
func (r *wsCovGameRepo) SaveReview(_ context.Context, _ string, _ *review.ReviewResult) error { return nil }
func (r *wsCovGameRepo) FindByID(_ context.Context, _ string) (*game.GameDocument, error) {
	return nil, primitive.ErrInvalidHex
}
func (r *wsCovGameRepo) FindUserGames(_ context.Context, _ string, _, _ int) ([]game.GameDocument, error) {
	return nil, nil
}
func (r *wsCovGameRepo) FindRecentGames(_ context.Context, _ int) ([]game.GameDocument, error) {
	return nil, nil
}
func (r *wsCovGameRepo) FindUnreviewedGames(_ context.Context, _ int) ([]game.GameDocument, error) {
	return nil, nil
}
func (r *wsCovGameRepo) EnsureIndexes(_ context.Context) error { return nil }

type wsCovRatingRepo struct{}

func (r *wsCovRatingRepo) GetRating(_ context.Context, uid primitive.ObjectID, cat rating.Category) (*rating.UserRating, error) {
	return &rating.UserRating{UserID: uid, Category: cat, Rating: rating.DefaultRating}, nil
}
func (r *wsCovRatingRepo) UpsertRating(_ context.Context, _ *rating.UserRating) error { return nil }
func (r *wsCovRatingRepo) GetLeaderboard(_ context.Context, _ rating.Category, _ int) ([]rating.UserRating, error) {
	return nil, nil
}
func (r *wsCovRatingRepo) EnsureIndexes(_ context.Context) error { return nil }

func TestWebSocketTicketsAndHandlers(t *testing.T) {
	gSvc := game.NewService(&wsCovGameRepo{}, &wsCovRatingRepo{})
	defer gSvc.Close()
	hub := NewHub(gSvc, nil)

	// Tickets
	ticket := hub.CreateTicket("u1", "alice")
	if ticket == "" {
		t.Fatal("expected non-empty ticket")
	}
	uid, uname, ok := hub.ConsumeTicket(ticket)
	if !ok || uid != "u1" || uname != "alice" {
		t.Fatalf("ConsumeTicket failed: uid=%s uname=%s ok=%v", uid, uname, ok)
	}
	if _, _, ok := hub.ConsumeTicket(ticket); ok {
		t.Fatal("expected ticket to be single-use")
	}

	// Create active game and test handleMessage branches directly
	p1 := game.PlayerInfo{UserID: "u1", Username: "alice", Rating: 1000}
	p2 := game.PlayerInfo{UserID: "u2", Username: "bob", Rating: 1000}
	ag, err := gSvc.CreateGame(p1, p2, game.TimeControl{InitialSeconds: 300, Increment: 0}, false)
	if err != nil {
		t.Fatalf("CreateGame failed: %v", err)
	}

	c1 := &Client{
		hub:      hub,
		gameID:   ag.ID,
		userID:   "u1",
		username: "alice",
		send:     make(chan []byte, 16),
	}
	c2 := &Client{
		hub:      hub,
		gameID:   ag.ID,
		userID:   "u2",
		username: "bob",
		send:     make(chan []byte, 16),
	}

	// ping
	c1.handleMessage(ClientMessage{Type: "ping"})
	select {
	case out := <-c1.send:
		if len(out) == 0 {
			t.Fatal("expected pong payload")
		}
	default:
		t.Fatal("expected pong on c1.send")
	}

	// move (legal + illegal error) & unknown message & claim_draw
	c1.handleMessage(ClientMessage{Type: "move", From: "e2", To: "e4"})
	c1.handleMessage(ClientMessage{Type: "move", From: "e2", To: "e5"})
	c1.handleMessage(ClientMessage{Type: "unknown_type"})
	c1.handleMessage(ClientMessage{Type: "claim_draw"})

	// offer_draw + decline_draw
	c1.handleMessage(ClientMessage{Type: "offer_draw"})
	c2.handleMessage(ClientMessage{Type: "decline_draw"})

	// offer_draw + accept_draw
	c1.handleMessage(ClientMessage{Type: "offer_draw"})
	c2.handleMessage(ClientMessage{Type: "accept_draw"})

	// resign on fresh game
	ag2, _ := gSvc.CreateGame(p1, p2, game.TimeControl{InitialSeconds: 300, Increment: 0}, false)
	c1b := &Client{hub: hub, gameID: ag2.ID, userID: "u1", username: "alice", send: make(chan []byte, 16)}
	c1b.handleMessage(ClientMessage{Type: "resign"})

	// handlePlayerDisconnect on both finished and active games
	hub.handlePlayerDisconnect(ag2.ID, "u1", "alice")
	agActive, _ := gSvc.CreateGame(p1, p2, game.TimeControl{InitialSeconds: 300, Increment: 0}, false)
	hub.handlePlayerDisconnect(agActive.ID, "u1", "alice")

	// Live WebSocket upgrade via httptest.NewServer (covers HandleWebSocket, readPump, writePump)
	uRepo := &wsMockUserRepo{users: make(map[string]*user.User)}
	authSvc := auth.NewService(uRepo, "ws-access-secret-123456789012345", "ws-refresh-secret-123456789012345")
	u1, pair1, err := authSvc.Register(context.Background(), "wsalice", "wsalice@example.com", "password123")
	if err != nil {
		t.Fatalf("register failed: %v", err)
	}
	ag3, _ := gSvc.CreateGame(
		game.PlayerInfo{UserID: u1.ID.Hex(), Username: "wsalice", Rating: 1000},
		game.PlayerInfo{UserID: "u2", Username: "wsbob", Rating: 1000},
		game.TimeControl{InitialSeconds: 300, Increment: 0},
		false,
	)
	liveHub := NewHub(gSvc, authSvc, HubConfig{AllowMissingOrigin: true, AllowDevLocalhost: true})
	tkt := liveHub.CreateTicket(u1.ID.Hex(), "wsalice")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		liveHub.HandleWebSocket(w, r, ag3.ID)
	}))
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "?ticket=" + tkt
	conn, _, err := gorillaWs.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("ws dial failed: %v", err)
	}
	_ = conn.WriteJSON(ClientMessage{Type: "ping"})
	_ = conn.WriteMessage(gorillaWs.TextMessage, []byte(`{bad-json`))
	_ = conn.WriteJSON(ClientMessage{Type: "move", From: "e2", To: "e4"})
	time.Sleep(80 * time.Millisecond)
	_ = conn.Close()
	_ = pair1
}

type wsMockUserRepo struct{ users map[string]*user.User }

func (m *wsMockUserRepo) Create(_ context.Context, u *user.User) error {
	u.ID = primitive.NewObjectID()
	m.users[u.Username] = u
	return nil
}
func (m *wsMockUserRepo) FindByID(_ context.Context, id primitive.ObjectID) (*user.User, error) {
	for _, u := range m.users {
		if u.ID == id {
			return u, nil
		}
	}
	return nil, errors.New("not found")
}
func (m *wsMockUserRepo) FindByUsername(_ context.Context, name string) (*user.User, error) {
	if u, ok := m.users[name]; ok {
		return u, nil
	}
	return nil, errors.New("not found")
}
func (m *wsMockUserRepo) FindByEmail(_ context.Context, _ string) (*user.User, error) {
	return nil, errors.New("not found")
}
func (m *wsMockUserRepo) UpdateProfile(_ context.Context, _ primitive.ObjectID, _, _ string) error {
	return nil
}
func (m *wsMockUserRepo) UpdateAvatar(_ context.Context, _ primitive.ObjectID, _ string) error {
	return nil
}
func (m *wsMockUserRepo) SearchUsers(_ context.Context, _ string, _ int) ([]*user.User, error) {
	return nil, nil
}
func (m *wsMockUserRepo) DeleteAllUsers(_ context.Context) error { return nil }
func (m *wsMockUserRepo) UpdateLinkedAccounts(_ context.Context, _ primitive.ObjectID, _, _ string) error {
	return nil
}
func (m *wsMockUserRepo) EnsureIndexes(_ context.Context) error { return nil }
