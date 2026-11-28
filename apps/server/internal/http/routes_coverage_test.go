package http

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"chess-platform/server/internal/auth"
	"chess-platform/server/internal/email"
	"chess-platform/server/internal/engine"
	"chess-platform/server/internal/external"
	"chess-platform/server/internal/friend"
	"chess-platform/server/internal/game"
	"chess-platform/server/internal/matchmaking"
	"chess-platform/server/internal/puzzle"
	"chess-platform/server/internal/rating"
	"chess-platform/server/internal/review"
	"chess-platform/server/internal/storage"
	"chess-platform/server/internal/websocket"

	gorillaWs "github.com/gorilla/websocket"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

type covMailer struct{ lastOTP string }

func (m *covMailer) SendVerificationOTP(_ context.Context, _, _, otp string) error {
	m.lastOTP = otp
	return nil
}
func (m *covMailer) IsConfigured() bool { return true }

type covRatingRepo struct {
	ratings map[string]*rating.UserRating
}

func newCovRatingRepo() *covRatingRepo {
	return &covRatingRepo{ratings: make(map[string]*rating.UserRating)}
}
func (r *covRatingRepo) GetRating(_ context.Context, uid primitive.ObjectID, cat rating.Category) (*rating.UserRating, error) {
	if ur, ok := r.ratings[uid.Hex()+":"+string(cat)]; ok {
		return ur, nil
	}
	return &rating.UserRating{UserID: uid, Category: cat, Rating: rating.DefaultRating}, nil
}
func (r *covRatingRepo) UpsertRating(_ context.Context, ur *rating.UserRating) error {
	r.ratings[ur.UserID.Hex()+":"+string(ur.Category)] = ur
	return nil
}
func (r *covRatingRepo) GetLeaderboard(_ context.Context, cat rating.Category, _ int) ([]rating.UserRating, error) {
	var out []rating.UserRating
	for _, ur := range r.ratings {
		if ur.Category == cat {
			out = append(out, *ur)
		}
	}
	return out, nil
}
func (r *covRatingRepo) EnsureIndexes(_ context.Context) error { return nil }

type covPuzzleRepo struct{ p *puzzle.Puzzle }

func (r *covPuzzleRepo) GetRandomPuzzle(_ context.Context, _ puzzle.QueryFilter) (*puzzle.Puzzle, error) {
	return r.p, nil
}
func (r *covPuzzleRepo) GetDailyPuzzle(_ context.Context) (*puzzle.Puzzle, error) { return r.p, nil }
func (r *covPuzzleRepo) GetWeeklyPuzzles(_ context.Context) ([]puzzle.Puzzle, error) {
	return []puzzle.Puzzle{*r.p}, nil
}
func (r *covPuzzleRepo) GetByID(_ context.Context, _ primitive.ObjectID) (*puzzle.Puzzle, error) {
	return r.p, nil
}
func (r *covPuzzleRepo) EnsureIndexes(_ context.Context) error      { return nil }
func (r *covPuzzleRepo) SeedInitialPuzzles(_ context.Context) error { return nil }

type covFriendRepo struct {
	friendships map[string]*friend.Friendship
	challenges  map[string]*friend.Challenge
}

func newCovFriendRepo() *covFriendRepo {
	return &covFriendRepo{
		friendships: make(map[string]*friend.Friendship),
		challenges:  make(map[string]*friend.Challenge),
	}
}
func (m *covFriendRepo) SendFriendRequest(_ context.Context, f *friend.Friendship) error {
	f.ID = primitive.NewObjectID()
	f.Status = friend.FriendshipPending
	m.friendships[f.ID.Hex()] = f
	return nil
}
func (m *covFriendRepo) RespondFriendRequest(_ context.Context, id, addresseeID primitive.ObjectID, accept bool) (*friend.Friendship, error) {
	f, ok := m.friendships[id.Hex()]
	if !ok {
		return nil, primitive.ErrInvalidHex
	}
	if accept {
		f.Status = friend.FriendshipAccepted
	} else {
		f.Status = friend.FriendshipDeclined
	}
	return f, nil
}
func (m *covFriendRepo) RemoveFriend(_ context.Context, userA, userB primitive.ObjectID) error {
	for k, f := range m.friendships {
		if (f.RequesterID == userA && f.AddresseeID == userB) || (f.RequesterID == userB && f.AddresseeID == userA) {
			delete(m.friendships, k)
		}
	}
	return nil
}
func (m *covFriendRepo) ListFriends(_ context.Context, uid primitive.ObjectID) ([]friend.Friendship, error) {
	var out []friend.Friendship
	for _, f := range m.friendships {
		if f.Status == friend.FriendshipAccepted && (f.RequesterID == uid || f.AddresseeID == uid) {
			out = append(out, *f)
		}
	}
	return out, nil
}
func (m *covFriendRepo) ListPendingRequests(_ context.Context, uid primitive.ObjectID) ([]friend.Friendship, []friend.Friendship, error) {
	return nil, nil, nil
}
func (m *covFriendRepo) GetFriendship(_ context.Context, _, _ primitive.ObjectID) (*friend.Friendship, error) {
	return nil, nil
}
func (m *covFriendRepo) CreateChallenge(_ context.Context, c *friend.Challenge) error {
	c.ID = primitive.NewObjectID()
	c.Status = friend.ChallengePending
	m.challenges[c.ID.Hex()] = c
	return nil
}
func (m *covFriendRepo) GetChallenge(_ context.Context, id primitive.ObjectID) (*friend.Challenge, error) {
	c, ok := m.challenges[id.Hex()]
	if !ok {
		return nil, primitive.ErrInvalidHex
	}
	return c, nil
}
func (m *covFriendRepo) UpdateChallenge(_ context.Context, id primitive.ObjectID, status friend.ChallengeStatus, gameID string) error {
	if c, ok := m.challenges[id.Hex()]; ok {
		c.Status = status
		c.GameID = gameID
	}
	return nil
}
func (m *covFriendRepo) ListPendingChallenges(_ context.Context, _ primitive.ObjectID) ([]*friend.Challenge, []*friend.Challenge, error) {
	return nil, nil, nil
}
func (m *covFriendRepo) EnsureIndexes(_ context.Context) error { return nil }

func doReq(rt *Router, method, path string, body interface{}, token string) *httptest.ResponseRecorder {
	var rBody *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rBody = bytes.NewReader(b)
	} else {
		rBody = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, rBody)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	rt.ServeHTTP(w, req)
	return w
}

func TestHTTPRoutes_ComprehensiveCoverage(t *testing.T) {
	uRepo := newTestUserRepo()
	gRepo := &testGameRepo{games: make(map[string]*game.GameDocument)}
	rRepo := newCovRatingRepo()
	pid := primitive.NewObjectID()
	pRepo := &covPuzzleRepo{p: &puzzle.Puzzle{
		ID:       pid,
		FEN:      "r1bqkb1r/pppp1Qpp/2n2n2/4p3/2B1P3/8/PPPP1PPP/RNB1K1NR b KQkq - 0 4",
		Solution: []string{"e2e4", "e7e5"},
		Rating:   1200,
		Themes:   []string{"fork"},
	}}
	fRepo := newCovFriendRepo()

	authSvc := auth.NewService(uRepo, "access-secret-12345678901234567890", "refresh-secret-12345678901234567890")
	mailer := &covMailer{}
	authSvc.SetMailer(email.Mailer(mailer))

	eng := engine.NewStockfishEngine()
	defer eng.Close()
	revSvc := review.NewReviewService(eng)
	gSvc := game.NewService(gRepo, rRepo)
	mmSvc := matchmaking.NewService(nil, gSvc)
	puzSvc := puzzle.NewService(pRepo)
	storSvc := storage.NewStorageService(storage.Config{LocalFallbackDir: t.TempDir()})
	extSvc := external.NewService()
	wsHub := websocket.NewHub(gSvc, authSvc)

	rt := NewRouter(authSvc, uRepo, gSvc, gRepo, rRepo, mmSvc, puzSvc, eng, revSvc, storSvc, extSvc, wsHub, "*", fRepo)
	rt.SetAdminSecret("admin-secret-xyz")
	rt.SetFriendRepository(fRepo)

	// Metrics & Logs
	if w := doReq(rt, "GET", "/metrics", nil, ""); w.Code != http.StatusOK {
		t.Fatalf("/metrics failed: %d", w.Code)
	}
	if w := doReq(rt, "GET", "/api/v1/metrics", nil, ""); w.Code != http.StatusOK {
		t.Fatalf("/api/v1/metrics failed: %d", w.Code)
	}
	reqLogs := httptest.NewRequest("GET", "/api/v1/logs", nil)
	reqLogs.Header.Set("X-Admin-Secret", "admin-secret-xyz")
	wLogs := httptest.NewRecorder()
	rt.ServeHTTP(wLogs, reqLogs)
	if wLogs.Code != http.StatusOK {
		t.Fatalf("/api/v1/logs failed: %d", wLogs.Code)
	}

	// OTP Auth flow + Login + Refresh + Logout
	wOTP := doReq(rt, "POST", "/api/v1/auth/register/send-otp", map[string]string{
		"username": "alice", "email": "alice@example.com", "password": "password123",
	}, "")
	if wOTP.Code != http.StatusOK || mailer.lastOTP == "" {
		t.Fatalf("send-otp failed: %d %s", wOTP.Code, wOTP.Body.String())
	}
	wVerify := doReq(rt, "POST", "/api/v1/auth/register/verify-otp", map[string]string{
		"email": "alice@example.com", "otp": mailer.lastOTP,
	}, "")
	if wVerify.Code != http.StatusCreated {
		t.Fatalf("verify-otp failed: %d %s", wVerify.Code, wVerify.Body.String())
	}

	// Register bob directly for 2-player interactions
	uBob, pairBob, err := authSvc.Register(context.Background(), "bob", "bob@example.com", "password123")
	if err != nil {
		t.Fatalf("register bob failed: %v", err)
	}

	wLogin := doReq(rt, "POST", "/api/v1/auth/login", map[string]string{
		"username": "alice", "password": "password123",
	}, "")
	if wLogin.Code != http.StatusOK {
		t.Fatalf("login failed: %d", wLogin.Code)
	}
	var loginResp map[string]interface{}
	_ = json.Unmarshal(wLogin.Body.Bytes(), &loginResp)
	tokensMap := loginResp["tokens"].(map[string]interface{})
	aliceTok := tokensMap["accessToken"].(string)
	aliceRef := tokensMap["refreshToken"].(string)

	wRef := doReq(rt, "POST", "/api/v1/auth/refresh", map[string]string{"refreshToken": aliceRef}, "")
	if wRef.Code != http.StatusOK {
		t.Fatalf("refresh failed: %d", wRef.Code)
	}

	// User Profile + Avatar upload/serve + Link accounts
	if w := doReq(rt, "GET", "/api/v1/users/me", nil, aliceTok); w.Code != http.StatusOK {
		t.Fatalf("/users/me failed: %d", w.Code)
	}
	if w := doReq(rt, "GET", "/api/v1/users/alice", nil, ""); w.Code != http.StatusOK {
		t.Fatalf("/users/alice failed: %d", w.Code)
	}
	if w := doReq(rt, "PUT", "/api/v1/users/profile", map[string]string{"bio": "hi", "country": "IN"}, aliceTok); w.Code != http.StatusOK {
		t.Fatalf("PUT profile failed: %d", w.Code)
	}
	if w := doReq(rt, "POST", "/api/v1/users/link-accounts", map[string]string{"chessComUsername": "", "lichessUsername": ""}, aliceTok); w.Code != http.StatusOK {
		t.Fatalf("link-accounts failed: %d", w.Code)
	}

	// Upload & serve PNG avatar
	var imgBuf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{0, 255, 0, 255})
	_ = png.Encode(&imgBuf, img)
	var mp bytes.Buffer
	mw := multipart.NewWriter(&mp)
	part, _ := mw.CreateFormFile("avatar", "a.png")
	_, _ = part.Write(imgBuf.Bytes())
	_ = mw.Close()
	avReq := httptest.NewRequest("POST", "/api/v1/users/avatar", &mp)
	avReq.Header.Set("Content-Type", mw.FormDataContentType())
	avReq.Header.Set("Authorization", "Bearer "+aliceTok)
	avW := httptest.NewRecorder()
	rt.ServeHTTP(avW, avReq)
	if avW.Code != http.StatusOK {
		t.Fatalf("avatar upload failed: %d %s", avW.Code, avW.Body.String())
	}

	// Matchmaking join/status/leave
	if w := doReq(rt, "POST", "/api/v1/matchmaking/join", map[string]int{"initial": 300, "increment": 0}, aliceTok); w.Code != http.StatusOK {
		t.Fatalf("matchmaking join failed: %d", w.Code)
	}
	if w := doReq(rt, "GET", "/api/v1/matchmaking/status", nil, aliceTok); w.Code != http.StatusOK {
		t.Fatalf("matchmaking status failed: %d", w.Code)
	}
	if w := doReq(rt, "POST", "/api/v1/matchmaking/leave", nil, aliceTok); w.Code != http.StatusOK {
		t.Fatalf("matchmaking leave failed: %d", w.Code)
	}

	// Games create/list/active/get/pgn/move/draw/resign
	wCreate := doReq(rt, "POST", "/api/v1/games", map[string]interface{}{
		"initial": 300, "increment": 0, "rated": false, "color": "white",
	}, aliceTok)
	if wCreate.Code != http.StatusCreated {
		t.Fatalf("create game failed: %d %s", wCreate.Code, wCreate.Body.String())
	}
	var gCreated map[string]interface{}
	_ = json.Unmarshal(wCreate.Body.Bytes(), &gCreated)
	gameID := gCreated["id"].(string)

	if w := doReq(rt, "POST", "/api/v1/games/"+gameID+"/join", nil, pairBob.AccessToken); w.Code != http.StatusOK {
		t.Fatalf("join game failed: %d %s", w.Code, w.Body.String())
	}
	if w := doReq(rt, "GET", "/api/v1/games", nil, ""); w.Code != http.StatusOK {
		t.Fatalf("list games failed: %d", w.Code)
	}
	if w := doReq(rt, "GET", "/api/v1/games/active", nil, aliceTok); w.Code != http.StatusOK {
		t.Fatalf("active game failed: %d", w.Code)
	}
	if w := doReq(rt, "GET", "/api/v1/games/"+gameID, nil, ""); w.Code != http.StatusOK {
		t.Fatalf("get game failed: %d", w.Code)
	}
	if w := doReq(rt, "POST", "/api/v1/games/"+gameID+"/moves", map[string]string{"from": "e2", "to": "e4"}, aliceTok); w.Code != http.StatusOK {
		t.Fatalf("make move failed: %d %s", w.Code, w.Body.String())
	}
	if w := doReq(rt, "POST", "/api/v1/games/"+gameID+"/draw-offer", nil, aliceTok); w.Code != http.StatusOK {
		t.Fatalf("draw-offer failed: %d", w.Code)
	}
	if w := doReq(rt, "POST", "/api/v1/games/"+gameID+"/draw-decline", nil, pairBob.AccessToken); w.Code != http.StatusOK {
		t.Fatalf("draw-decline failed: %d", w.Code)
	}
	if w := doReq(rt, "POST", "/api/v1/games/"+gameID+"/resign", nil, aliceTok); w.Code != http.StatusOK {
		t.Fatalf("resign failed: %d", w.Code)
	}
	// PGN after game finishes
	_ = doReq(rt, "GET", "/api/v1/games/"+gameID+"/pgn", nil, "")

	// Leaderboard & Puzzles
	if w := doReq(rt, "GET", "/api/v1/leaderboard?category=blitz", nil, ""); w.Code != http.StatusOK {
		t.Fatalf("leaderboard failed: %d", w.Code)
	}
	if w := doReq(rt, "GET", "/api/v1/puzzles/random", nil, ""); w.Code != http.StatusOK {
		t.Fatalf("random puzzle failed: %d", w.Code)
	}
	if w := doReq(rt, "GET", "/api/v1/puzzles/daily", nil, ""); w.Code != http.StatusOK {
		t.Fatalf("daily puzzle failed: %d", w.Code)
	}
	if w := doReq(rt, "GET", "/api/v1/puzzles/weekly", nil, ""); w.Code != http.StatusOK {
		t.Fatalf("weekly puzzles failed: %d", w.Code)
	}
	if w := doReq(rt, "GET", "/api/v1/puzzles/"+pid.Hex(), nil, ""); w.Code != http.StatusOK {
		t.Fatalf("puzzle by id failed: %d", w.Code)
	}
	if w := doReq(rt, "GET", "/api/v1/puzzles/"+pid.Hex()+"/hint?plyIndex=0", nil, ""); w.Code != http.StatusOK {
		t.Fatalf("puzzle hint failed: %d", w.Code)
	}
	if w := doReq(rt, "GET", "/api/v1/puzzles/"+pid.Hex()+"/solution", nil, aliceTok); w.Code != http.StatusOK {
		t.Fatalf("puzzle solution failed: %d", w.Code)
	}
	if w := doReq(rt, "POST", "/api/v1/puzzles/"+pid.Hex()+"/solve", map[string]interface{}{"move": "e2e4", "plyIndex": 0}, aliceTok); w.Code != http.StatusOK {
		t.Fatalf("puzzle solve failed: %d", w.Code)
	}

	// Friends & Challenges
	wFReq := doReq(rt, "POST", "/api/v1/friends/request", map[string]string{"username": "bob"}, aliceTok)
	if wFReq.Code != http.StatusOK && wFReq.Code != http.StatusCreated {
		t.Fatalf("friend request failed: %d %s", wFReq.Code, wFReq.Body.String())
	}
	if w := doReq(rt, "GET", "/api/v1/friends", nil, aliceTok); w.Code != http.StatusOK {
		t.Fatalf("list friends failed: %d", w.Code)
	}
	wChal := doReq(rt, "POST", "/api/v1/challenges", map[string]interface{}{
		"challengedId": uBob.ID.Hex(), "initial": 300, "increment": 0, "rated": false, "colorPref": "random",
	}, aliceTok)
	if wChal.Code != http.StatusCreated && wChal.Code != http.StatusOK {
		t.Fatalf("create challenge failed: %d %s", wChal.Code, wChal.Body.String())
	}
	if w := doReq(rt, "GET", "/api/v1/challenges", nil, aliceTok); w.Code != http.StatusOK {
		t.Fatalf("list challenges failed: %d", w.Code)
	}

	// Resend OTP path (400/429 or 200)
	_ = doReq(rt, "POST", "/api/v1/auth/register/resend-otp", map[string]string{"email": "missing@example.com"}, "")

	// Serve uploaded avatar
	var avResp map[string]interface{}
	_ = json.Unmarshal(avW.Body.Bytes(), &avResp)
	if avURL, ok := avResp["avatar"].(string); ok && avURL != "" {
		if w := doReq(rt, "GET", "/api/v1/storage/avatars/"+filepath.Base(avURL), nil, ""); w.Code != http.StatusOK {
			t.Fatalf("serve avatar failed: %d", w.Code)
		}
	}
	_ = doReq(rt, "GET", "/api/v1/storage/avatars/nonexistent.png", nil, "")

	// External stats & games (unlinked -> empty/200)
	_ = doReq(rt, "GET", "/api/v1/users/alice/external-stats", nil, "")
	_ = doReq(rt, "GET", "/api/v1/users/alice/external-games", nil, "")

	// Bot move & Analysis endpoints
	if w := doReq(rt, "POST", "/api/v1/chess/bot-move", map[string]interface{}{
		"fen": "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1", "level": 1,
	}, ""); w.Code != http.StatusOK {
		t.Fatalf("bot-move failed: %d %s", w.Code, w.Body.String())
	}
	if w := doReq(rt, "POST", "/api/v1/analysis/evaluate", map[string]interface{}{
		"fen": "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1", "depth": 8,
	}, ""); w.Code != http.StatusOK {
		t.Fatalf("evaluate failed: %d %s", w.Code, w.Body.String())
	}
	if w := doReq(rt, "POST", "/api/v1/analysis/review", map[string]interface{}{
		"pgn": "1. e4 e5 2. Nf3 Nc6",
	}, ""); w.Code != http.StatusOK {
		t.Fatalf("analysis/review failed: %d %s", w.Code, w.Body.String())
	}
	_ = doReq(rt, "POST", "/api/v1/games/"+gameID+"/review", nil, aliceTok)

	// Second game for accept-draw & claim-draw & close-all
	wCreate2 := doReq(rt, "POST", "/api/v1/games", map[string]interface{}{
		"initial": 300, "increment": 0, "rated": false, "color": "white",
	}, aliceTok)
	var gCreated2 map[string]interface{}
	_ = json.Unmarshal(wCreate2.Body.Bytes(), &gCreated2)
	gameID2 := gCreated2["id"].(string)
	_ = doReq(rt, "POST", "/api/v1/games/"+gameID2+"/join", nil, pairBob.AccessToken)
	_ = doReq(rt, "POST", "/api/v1/games/"+gameID2+"/claim-draw", nil, aliceTok)
	_ = doReq(rt, "POST", "/api/v1/games/"+gameID2+"/draw-offer", nil, aliceTok)
	if w := doReq(rt, "POST", "/api/v1/games/"+gameID2+"/draw-accept", nil, pairBob.AccessToken); w.Code != http.StatusOK {
		t.Fatalf("draw-accept failed: %d", w.Code)
	}
	closeReq := httptest.NewRequest("POST", "/api/v1/games/close-all", nil)
	closeReq.Header.Set("X-Admin-Secret", "admin-secret-xyz")
	closeW := httptest.NewRecorder()
	rt.ServeHTTP(closeW, closeReq)

	// Friend respond, list accepted friends, then remove
	for fid := range fRepo.friendships {
		_ = doReq(rt, "POST", "/api/v1/friends/respond", map[string]interface{}{"requestId": fid, "accept": true}, pairBob.AccessToken)
		_ = doReq(rt, "GET", "/api/v1/friends", nil, aliceTok)
		_ = doReq(rt, "GET", "/api/v1/friends", nil, pairBob.AccessToken)
		_ = doReq(rt, "DELETE", "/api/v1/friends/"+uBob.ID.Hex(), nil, aliceTok)
		break
	}
	// Challenge: cancel first, create second and ACCEPT it!
	for cid := range fRepo.challenges {
		_ = doReq(rt, "POST", "/api/v1/challenges/"+cid+"/cancel", nil, aliceTok)
		break
	}
	wChal2 := doReq(rt, "POST", "/api/v1/challenges", map[string]interface{}{
		"challengedId": uBob.ID.Hex(), "initial": 300, "increment": 2, "rated": true, "colorPref": "white",
	}, aliceTok)
	var chal2Resp map[string]interface{}
	_ = json.Unmarshal(wChal2.Body.Bytes(), &chal2Resp)
	if chObj, ok := chal2Resp["challenge"].(map[string]interface{}); ok {
		if cid2, ok := chObj["id"].(string); ok {
			_ = doReq(rt, "POST", "/api/v1/challenges/"+cid2+"/respond", map[string]interface{}{"accept": true}, pairBob.AccessToken)
		}
	}
	// User search, active game, and validation branches
	_ = doReq(rt, "GET", "/api/v1/users/search?q=ali", nil, aliceTok)
	_ = doReq(rt, "GET", "/api/v1/games/active", nil, aliceTok)
	_ = doReq(rt, "PUT", "/api/v1/users/profile", "bad-json", aliceTok)
	_ = doReq(rt, "POST", "/api/v1/users/link-accounts", "bad-json", aliceTok)
	_ = doReq(rt, "POST", "/api/v1/puzzles/"+pid.Hex()+"/solve", "bad-json", aliceTok)
	_ = doReq(rt, "POST", "/api/v1/auth/register", "bad-json", "")

	// WS ticket + live WebSocket upgrade check via httptest.NewServer
	wTicket := doReq(rt, "POST", "/api/v1/ws/ticket", nil, aliceTok)
	if wTicket.Code != http.StatusOK {
		t.Fatalf("ws ticket failed: %d", wTicket.Code)
	}
	var ticketResp map[string]string
	_ = json.Unmarshal(wTicket.Body.Bytes(), &ticketResp)

	wsSrv := httptest.NewServer(rt)
	defer wsSrv.Close()
	_ = doReq(rt, "GET", "/ws/game/"+gameID, nil, "")
	if tkt := ticketResp["ticket"]; tkt != "" {
		wsURL := "ws" + strings.TrimPrefix(wsSrv.URL, "http") + "/ws/game/" + gameID + "?ticket=" + tkt
		if conn, _, err := gorillaWs.DefaultDialer.Dial(wsURL, nil); err == nil {
			_ = conn.WriteJSON(map[string]string{"type": "ping"})
			time.Sleep(30 * time.Millisecond)
			_ = conn.Close()
		}
	}

	// OTP verification error branches & External stats/games missing user 404s
	_ = doReq(rt, "POST", "/api/v1/auth/register/verify-otp", "bad-json", "")
	_ = doReq(rt, "POST", "/api/v1/auth/register/verify-otp", map[string]string{"email": "missing@example.com", "otp": "000000"}, "")
	_ = doReq(rt, "GET", "/api/v1/users/does-not-exist/external-stats", nil, "")
	_ = doReq(rt, "GET", "/api/v1/users/does-not-exist/external-games?limit=5&platform=all", nil, "")
	_ = doReq(rt, "GET", "/api/v1/users/alice/external-games?limit=10&platform=chesscom", nil, "")
	_ = doReq(rt, "GET", "/api/v1/users/alice/external-games?limit=10&platform=lichess", nil, "")

	// Logout
	if w := doReq(rt, "POST", "/api/v1/auth/logout", nil, aliceTok); w.Code != http.StatusOK {
		t.Fatalf("logout failed: %d", w.Code)
	}

	// Rate limiter cleanup, X-Forwarded-For, and 429 exhaustion
	for i := 0; i < 12; i++ {
		reqRL := httptest.NewRequest("POST", "/api/v1/auth/login", bytes.NewReader([]byte(`{}`)))
		reqRL.RemoteAddr = "127.0.0.1:1234"
		reqRL.Header.Set("X-Forwarded-For", "203.0.113.5")
		wRL := httptest.NewRecorder()
		rt.ServeHTTP(wRL, reqRL)
	}
	rt.authLimiter.cleanup()

	// Error / invalid JSON branches
	_ = doReq(rt, "POST", "/api/v1/auth/login", "bad-json", "")
	_ = doReq(rt, "POST", "/api/v1/games", "bad-json", aliceTok)
	_ = doReq(rt, "GET", "/api/v1/games/does-not-exist", nil, "")
	_ = doReq(rt, "POST", "/api/v1/games/does-not-exist/moves", map[string]string{"from": "e2", "to": "e4"}, aliceTok)
	_ = doReq(rt, "POST", "/api/v1/chess/bot-move", "bad-json", "")
	_ = doReq(rt, "POST", "/api/v1/analysis/evaluate", "bad-json", "")
	_ = doReq(rt, "POST", "/api/v1/analysis/review", "bad-json", "")
	_ = doReq(rt, "GET", "/api/v1/puzzles/not-an-object-id", nil, "")
}
