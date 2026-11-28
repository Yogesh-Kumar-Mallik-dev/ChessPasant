package engine

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"chess-platform/server/internal/chess"
)

func TestEngineFallbackAndRemotePaths(t *testing.T) {
	ctx := context.Background()
	startFen := chess.StartingFEN

	ev := fallbackEval(startFen)
	if ev.BestMove == "" || ev.Depth == 0 {
		t.Fatalf("expected non-empty fallbackEval result, got %+v", ev)
	}

	// Test fallbackBotMove across difficulty levels 1..5
	for lvl := 1; lvl <= 5; lvl++ {
		m := fallbackBotMove(startFen, lvl)
		if len(m) < 4 {
			t.Fatalf("fallbackBotMove level %d failed: move=%q", lvl, m)
		}
	}

	// Mate / no-legal-moves and invalid FEN for fallbackBotMove
	mateFen := "r1bqkb1r/pppp1Qpp/2n2n2/4p3/2B1P3/8/PPPP1PPP/RNB1K1NR b KQkq - 0 4"
	if m := fallbackBotMove(mateFen, 2); m != "" {
		t.Fatalf("expected empty move for checkmate position, got %q", m)
	}
	if m := fallbackBotMove("invalid-fen", 2); m != "" {
		t.Fatalf("expected empty move for invalid FEN, got %q", m)
	}

	// Remote engine server
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Engine-Secret") != "sec123" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/evaluate":
			_, _ = w.Write([]byte(`{"scoreCp":35,"isMate":false,"mateIn":0,"bestMove":"e2e4","depth":14,"pv":["e2e4","e7e5"]}`))
		case "/bot-move":
			_, _ = w.Write([]byte(`{"move":"d2d4"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	remoteEng := &StockfishEngine{
		remoteURL:    srv.URL,
		remoteSecret: "sec123",
		httpClient:   srv.Client(),
	}
	if remoteEng.RemoteURL() != srv.URL || remoteEng.RemoteSecret() != "sec123" || remoteEng.HTTPClient() == nil {
		t.Fatal("remote getters mismatch")
	}

	remEval, err := remoteEng.EvaluateFen(ctx, startFen, 12)
	if err != nil || remEval.BestMove != "e2e4" || remEval.ScoreCp != 35 {
		t.Fatalf("EvaluateFen remote failed: %+v, err=%v", remEval, err)
	}

	remMove, err := remoteEng.GenerateBotMove(ctx, startFen, 3)
	if err != nil || len(remMove) < 4 {
		t.Fatalf("GenerateBotMove remote failed: move=%q err=%v", remMove, err)
	}
	if _, err := remoteEng.botMoveRemote(ctx, startFen, 3); err != nil {
		t.Fatalf("botMoveRemote failed: %v", err)
	}

	// Remote error fallback
	remoteEng.remoteSecret = "wrong"
	if _, err := remoteEng.evaluateRemote(ctx, startFen, 10); err == nil {
		t.Fatal("expected 401 error from evaluateRemote")
	}
	if _, err := remoteEng.botMoveRemote(ctx, startFen, 3); err == nil {
		t.Fatal("expected 401 error from botMoveRemote")
	}
}
