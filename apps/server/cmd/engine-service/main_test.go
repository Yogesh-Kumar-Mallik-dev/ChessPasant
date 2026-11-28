package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"chess-platform/server/internal/engine"
	"chess-platform/server/internal/review"
)

func TestEngineServiceGetEnvAndMux(t *testing.T) {
	const key = "CHESSPASANT_ENGINE_TEST_ENV"
	_ = os.Unsetenv(key)
	if got := getEnv(key, "8081"); got != "8081" {
		t.Fatalf("expected 8081, got %q", got)
	}
	t.Setenv(key, "9090")
	if got := getEnv(key, "8081"); got != "9090" {
		t.Fatalf("expected 9090, got %q", got)
	}

	eng := engine.NewStockfishEngine()
	defer eng.Close()
	revSrv := review.NewReviewService(eng)
	mux := buildEngineMux("sec-xyz", eng, revSrv)

	do := func(method, path string, body []byte, hdrKey, hdrVal string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, bytes.NewReader(body))
		if hdrKey != "" {
			req.Header.Set(hdrKey, hdrVal)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		return w
	}

	if w := do("GET", "/health", nil, "", ""); w.Code != http.StatusOK {
		t.Fatalf("/health expected 200, got %d", w.Code)
	}
	if w := do("POST", "/evaluate", []byte(`{}`), "", ""); w.Code != http.StatusUnauthorized {
		t.Fatalf("unauthorized /evaluate expected 401, got %d", w.Code)
	}
	if w := do("POST", "/evaluate", []byte(`bad-json`), "X-Engine-Secret", "sec-xyz"); w.Code != http.StatusBadRequest {
		t.Fatalf("bad json expected 400, got %d", w.Code)
	}
	if w := do("POST", "/evaluate", []byte(`{"fen":"rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1","depth":0}`), "Authorization", "Bearer sec-xyz"); w.Code != http.StatusOK {
		t.Fatalf("/evaluate expected 200, got %d %s", w.Code, w.Body.String())
	}
	if w := do("POST", "/bot-move", []byte(`bad-json`), "X-Engine-Secret", "sec-xyz"); w.Code != http.StatusBadRequest {
		t.Fatalf("bad json bot-move expected 400, got %d", w.Code)
	}
	if w := do("POST", "/bot-move", []byte(`{"fen":"rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1","level":0}`), "X-Engine-Secret", "sec-xyz"); w.Code != http.StatusOK {
		t.Fatalf("/bot-move expected 200, got %d %s", w.Code, w.Body.String())
	}
	if w := do("POST", "/review", []byte(`bad-json`), "X-Engine-Secret", "sec-xyz"); w.Code != http.StatusBadRequest {
		t.Fatalf("bad json review expected 400, got %d", w.Code)
	}
	if w := do("POST", "/review", []byte(`{}`), "X-Engine-Secret", "sec-xyz"); w.Code != http.StatusBadRequest {
		t.Fatalf("empty review expected 400, got %d", w.Code)
	}
	if w := do("POST", "/review", []byte(`{"pgn":"1. e4 e5"}`), "X-Engine-Secret", "sec-xyz"); w.Code != http.StatusOK {
		t.Fatalf("pgn review expected 200, got %d %s", w.Code, w.Body.String())
	}
	if w := do("POST", "/review", []byte(`{"moves":[{"fen":"rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1","move":"e2e4"}]}`), "X-Engine-Secret", "sec-xyz"); w.Code != http.StatusOK {
		t.Fatalf("moves review expected 200, got %d %s", w.Code, w.Body.String())
	}
}
