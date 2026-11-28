package review

import (
	"context"
	"testing"

	"chess-platform/server/internal/engine"
)

func TestReviewTacticsAndSacrificeCoverage(t *testing.T) {
	eng := engine.NewStockfishEngine()
	defer eng.Close()
	svc := NewReviewService(eng)

	// Run full review on a tactical game with captures/blunders/sacrifices
	pgn := "1. e4 e5 2. Nf3 Nc6 3. Bc4 Nf6 4. Ng5 d5 5. exd5 Nxd5 6. Nxf7 Kxf7 7. Qf3+ Ke6 8. Nc3 Nb4 9. Qe4 c6 10. a3 Na6"
	res, err := svc.AnalyzePGN(context.Background(), pgn)
	if err != nil {
		t.Fatalf("AnalyzePGN failed: %v", err)
	}
	if len(res.Moves) < 10 || res.WhiteAccuracy <= 0 {
		t.Fatalf("unexpected review result: moves=%d wAcc=%.1f", len(res.Moves), res.WhiteAccuracy)
	}
}
