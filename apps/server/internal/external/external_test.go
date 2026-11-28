package external

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestExternalService_FullCoverage(t *testing.T) {
	var baseURL string
	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/pub/player/magnuscarlsen/stats":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"chess_rapid": {"last": {"rating": 2820}},
				"chess_blitz": {"last": {"rating": 2880}},
				"chess_bullet": {"last": {"rating": 2900}},
				"chess_daily": {"last": {"rating": 2500}},
				"tactics": {"highest": {"rating": 3100}}
			}`))
		case "/pub/player/badjson/stats":
			_, _ = w.Write([]byte(`{not-json`))
		case "/pub/player/servererr/stats":
			w.WriteHeader(http.StatusInternalServerError)
		case "/api/user/magnuscarlsen":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"id": "magnuscarlsen",
				"perfs": {
					"rapid": {"rating": 2850},
					"blitz": {"rating": 2910},
					"bullet": {"rating": 2940},
					"classical": {"rating": 2800},
					"puzzle": {"rating": 3050}
				}
			}`))
		case "/api/user/badjson":
			_, _ = w.Write([]byte(`{not-json`))
		case "/api/user/servererr":
			w.WriteHeader(http.StatusBadGateway)
		case "/api/games/user/magnuscarlsen":
			_, _ = w.Write([]byte(
				`{"id":"g1","speed":"blitz","status":"mate","createdAt":1700000000000,"winner":"white","players":{"white":{"user":{"name":"magnuscarlsen"},"rating":2910},"black":{"user":{"name":"hikaru"},"rating":2900}},"pgn":"1. e4 e5"}` + "\n" +
					`{"id":"g2","speed":"rapid","status":"draw","createdAt":0,"winner":"","players":{"white":{"user":{"name":""},"rating":1500},"black":{"user":{"name":"magnuscarlsen"},"rating":2850}},"pgn":"1. d4 d5"}` + "\n" +
					`{malformed-ndjson` + "\n" +
					`{"id":"g3","speed":"bullet","status":"resign","createdAt":1700000100000,"winner":"black","players":{"white":{"user":{"name":"other"},"rating":2000},"black":{"user":{"name":""},"rating":2100}},"pgn":"1. c4 e5"}` + "\n",
			))
		case "/api/games/user/servererr":
			w.WriteHeader(http.StatusTooManyRequests)
		case "/pub/player/magnuscarlsen/games/archives":
			_, _ = fmt.Fprintf(w, `{"archives":["%s/pub/player/magnuscarlsen/games/2026/09","%s/pub/player/magnuscarlsen/games/2026/10"]}`, baseURL, baseURL)
		case "/pub/player/magnuscarlsen/games/2026/10":
			_, _ = w.Write([]byte(`{
				"games": [
					{"url":"https://www.chess.com/game/live/101","pgn":"1. e4 e5","time_control":"180","end_time":1700000200,"white":{"username":"magnuscarlsen","rating":2880,"result":"win"},"black":{"username":"foe1","rating":2700,"result":"checkmated"}},
					{"url":"https://www.chess.com/game/live/102","pgn":"1. d4 d5","time_control":"600","end_time":1700000100,"white":{"username":"foe2","rating":2750,"result":"resigned"},"black":{"username":"magnuscarlsen","rating":2820,"result":"win"}}
				]
			}`))
		case "/pub/player/magnuscarlsen/games/2026/09":
			_, _ = w.Write([]byte(`{
				"games": [
					{"url":"https://www.chess.com/game/live/100","pgn":"1. c4 c5","time_control":"300","end_time":1700000050,"white":{"username":"magnuscarlsen","rating":2880,"result":"agreed"},"black":{"username":"foe3","rating":2700,"result":"agreed"}}
				]
			}`))
		case "/pub/player/noarchives/games/archives":
			w.WriteHeader(http.StatusNotFound)
		default:
			http.NotFound(w, r)
		}
	}))
	defer mockServer.Close()
	baseURL = mockServer.URL

	svc := NewService()
	svc.client = mockServer.Client()
	svc.chessComBaseURL = mockServer.URL
	svc.lichessBaseURL = mockServer.URL

	ctx := context.Background()

	// Empty usernames
	if s, err := svc.FetchChessComStats(ctx, ""); err != nil || s != nil {
		t.Fatalf("expected nil, got %v, %v", s, err)
	}
	if s, err := svc.FetchLichessStats(ctx, ""); err != nil || s != nil {
		t.Fatalf("expected nil, got %v, %v", s, err)
	}
	if g, err := svc.FetchLichessRecentGames(ctx, "", 10); err != nil || g != nil {
		t.Fatalf("expected nil, got %v, %v", g, err)
	}
	if g, err := svc.FetchChessComRecentGames(ctx, "", 10); err != nil || g != nil {
		t.Fatalf("expected nil, got %v, %v", g, err)
	}

	// Invalid usernames
	if _, err := svc.FetchChessComStats(ctx, "bad user!"); err == nil {
		t.Fatal("expected invalid username error")
	}
	if _, err := svc.FetchLichessStats(ctx, "bad user!"); err == nil {
		t.Fatal("expected invalid username error")
	}
	if _, err := svc.FetchLichessRecentGames(ctx, "bad user!", 10); err == nil {
		t.Fatal("expected invalid username error")
	}
	if _, err := svc.FetchChessComRecentGames(ctx, "bad user!", 10); err == nil {
		t.Fatal("expected invalid username error")
	}

	// Chess.com stats success, 404, 500, badjson
	cc, err := svc.FetchChessComStats(ctx, "magnuscarlsen")
	if err != nil || cc.Rapid != 2820 || cc.Blitz != 2880 || cc.Bullet != 2900 || cc.Classical != 2500 || cc.Puzzle != 3100 {
		t.Fatalf("unexpected chess.com stats: %+v, err=%v", cc, err)
	}
	if _, err := svc.FetchChessComStats(ctx, "unknown"); err == nil {
		t.Fatal("expected 404 error")
	}
	if _, err := svc.FetchChessComStats(ctx, "servererr"); err == nil {
		t.Fatal("expected 500 error")
	}
	if _, err := svc.FetchChessComStats(ctx, "badjson"); err == nil {
		t.Fatal("expected json error")
	}

	// Lichess stats success, 404, 502, badjson
	li, err := svc.FetchLichessStats(ctx, "magnuscarlsen")
	if err != nil || li.Rapid != 2850 || li.Blitz != 2910 || li.Bullet != 2940 || li.Classical != 2800 || li.Puzzle != 3050 {
		t.Fatalf("unexpected lichess stats: %+v, err=%v", li, err)
	}
	if _, err := svc.FetchLichessStats(ctx, "unknown"); err == nil {
		t.Fatal("expected 404 error")
	}
	if _, err := svc.FetchLichessStats(ctx, "servererr"); err == nil {
		t.Fatal("expected 502 error")
	}
	if _, err := svc.FetchLichessStats(ctx, "badjson"); err == nil {
		t.Fatal("expected json error")
	}

	// Lichess recent games (default limit, >100 limit, error status)
	lg, err := svc.FetchLichessRecentGames(ctx, "magnuscarlsen", 0)
	if err != nil || len(lg) != 3 {
		t.Fatalf("expected 3 lichess games, got %d, err=%v", len(lg), err)
	}
	if lg[0].Result != "1-0" || lg[0].UserRating != 2910 || lg[1].White != "Anonymous" || lg[2].Result != "0-1" {
		t.Fatalf("unexpected parsed lichess games: %+v", lg)
	}
	if _, err := svc.FetchLichessRecentGames(ctx, "magnuscarlsen", 500); err != nil {
		t.Fatalf("unexpected err with >100 limit: %v", err)
	}
	if _, err := svc.FetchLichessRecentGames(ctx, "servererr", 10); err == nil {
		t.Fatal("expected error for 429")
	}

	// Chess.com recent games (limit clamping, sorting, fallback)
	cg, err := svc.FetchChessComRecentGames(ctx, "magnuscarlsen", 2)
	if err != nil || len(cg) != 2 || cg[0].ID != "101" {
		t.Fatalf("expected 2 sorted chess.com games starting with 101, got %+v, err=%v", cg, err)
	}
	cgAll, err := svc.FetchChessComRecentGames(ctx, "magnuscarlsen", 500)
	if err != nil || len(cgAll) != 3 || cgAll[2].Result != "1/2-1/2" {
		t.Fatalf("expected 3 chess.com games, got %+v, err=%v", cgAll, err)
	}
	cgFallback, err := svc.FetchChessComRecentGames(ctx, "noarchives", 0)
	if err != nil || len(cgFallback) != 0 {
		t.Fatalf("expected 0 fallback games, got %d, err=%v", len(cgFallback), err)
	}

	// IP helper check
	if !isPrivateOrLoopbackIP(net.ParseIP("127.0.0.1")) || !isPrivateOrLoopbackIP(net.ParseIP("10.0.0.1")) {
		t.Fatal("expected loopback and private IPs to be flagged")
	}
	if isPrivateOrLoopbackIP(net.ParseIP("8.8.8.8")) {
		t.Fatal("public IP should not be flagged")
	}

	// NewService initialization check
	realSvc := NewService()
	if realSvc == nil || realSvc.client == nil {
		t.Fatal("expected initialized NewService")
	}
}
