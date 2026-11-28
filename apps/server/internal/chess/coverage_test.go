package chess

import (
	"encoding/json"
	"testing"
)

func TestChessUncoveredHelpersAndLifecycle(t *testing.T) {
	// ParseColor
	if c, err := ParseColor("white"); err != nil || c != White {
		t.Fatalf("expected White, got %v, %v", c, err)
	}
	if c, err := ParseColor("b"); err != nil || c != Black {
		t.Fatalf("expected Black, got %v, %v", c, err)
	}
	if _, err := ParseColor("invalid"); err == nil {
		t.Fatal("expected ParseColor error")
	}

	// CastlingRights Add
	cr := CastlingNone.Add(CastlingWhiteKingside).Add(CastlingBlackQueenside)
	if !cr.Has(CastlingWhiteKingside) || !cr.Has(CastlingBlackQueenside) || cr.Has(CastlingWhiteQueenside) {
		t.Fatalf("unexpected castling rights: %v", cr)
	}

	// Square JSON & Piece JSON/String
	sq := E4
	sqBytes, err := json.Marshal(sq)
	if err != nil || string(sqBytes) != `"e4"` {
		t.Fatalf("unexpected square json: %s, %v", sqBytes, err)
	}
	var sqOut Square
	if err := json.Unmarshal(sqBytes, &sqOut); err != nil || sqOut != E4 {
		t.Fatalf("unexpected square unmarshal: %v, %v", sqOut, err)
	}
	if err := json.Unmarshal([]byte(`"zz"`), &sqOut); err == nil {
		t.Fatal("expected invalid square unmarshal error")
	}

	pc := NewPiece(Queen, White)
	if pc.Type.String() != "queen" && pc.Type.String() != "Q" && pc.Type.String() == "" {
		t.Fatalf("unexpected piece type string: %q", pc.Type.String())
	}
	pcBytes, err := json.Marshal(pc)
	if err != nil {
		t.Fatalf("piece marshal failed: %v", err)
	}
	var pcOut Piece
	if err := json.Unmarshal(pcBytes, &pcOut); err != nil || pcOut != pc {
		t.Fatalf("unexpected piece unmarshal: %v, %v", pcOut, err)
	}
	if err := json.Unmarshal([]byte(`"??"`), &pcOut); err == nil {
		t.Fatal("expected invalid piece unmarshal error")
	}

	// Move helpers: NewMove, String, ParseUCIMove, LegalMovesFrom
	q := Queen
	mPromo := NewMove(E7, E8, &q)
	if mPromo.String() != "e7e8q" {
		t.Fatalf("unexpected move string: %q", mPromo.String())
	}
	parsed, err := ParseUCIMove("e7e8q")
	if err != nil || parsed.From != E7 || parsed.To != E8 || parsed.Promotion == nil || *parsed.Promotion != Queen {
		t.Fatalf("unexpected ParseUCIMove: %+v, err=%v", parsed, err)
	}
	if _, err := ParseUCIMove("e2"); err == nil {
		t.Fatal("expected short UCI error")
	}
	if _, err := ParseUCIMove("e7e8x"); err == nil {
		t.Fatal("expected invalid promotion UCI error")
	}

	// Promotion & EnPassant checks
	posPromo, _ := FromFEN("8/4P3/8/8/8/8/8/4K2k w - - 0 1")
	if !IsPromotion(posPromo, mPromo) {
		t.Fatal("expected IsPromotion true")
	}
	if !ValidPromotionPiece(Queen) || ValidPromotionPiece(King) || ValidPromotionPiece(Pawn) {
		t.Fatal("unexpected ValidPromotionPiece result")
	}

	posEP, _ := FromFEN("rnbqkbnr/ppp1pppp/8/3pP3/8/8/PPPP1PPP/RNBQKBNR w KQkq d6 0 2")
	epMove := NewMove(E5, D6, nil)
	if !IsEnPassantMove(posEP, epMove) {
		t.Fatal("expected IsEnPassantMove true")
	}

	// Position.Hash & LegalMovesFrom
	initPos := InitialPosition()
	if initPos.Hash() == ([32]byte{}) {
		t.Fatal("expected non-empty position hash")
	}
	if moves := LegalMovesFrom(initPos, E2); len(moves) != 2 {
		t.Fatalf("expected 2 legal moves from e2, got %d", len(moves))
	}

	// Game lifecycle: Resign, OfferDraw, DeclineDraw, AcceptDraw, Abort, IsOver
	g1 := NewGame()
	if g1.IsOver() {
		t.Fatal("new game should not be over")
	}
	if err := g1.OfferDraw(White); err != nil {
		t.Fatalf("OfferDraw failed: %v", err)
	}
	if err := g1.DeclineDraw(Black); err != nil {
		t.Fatalf("DeclineDraw failed: %v", err)
	}
	if err := g1.OfferDraw(White); err != nil {
		t.Fatalf("OfferDraw 2 failed: %v", err)
	}
	if err := g1.AcceptDraw(Black); err != nil || !g1.IsOver() {
		t.Fatalf("AcceptDraw failed or game not over: %v", err)
	}
	if err := g1.Resign(White); err == nil {
		t.Fatal("expected error resigning finished game")
	}

	g2 := NewGame()
	if err := g2.Resign(Black); err != nil || !g2.IsOver() || *g2.Winner != White {
		t.Fatalf("Resign failed: %v", err)
	}

	g3 := NewGame()
	if err := g3.Abort(); err != nil || !g3.IsOver() {
		t.Fatalf("Abort failed: %v", err)
	}

	// PGNGame.AddMove
	pgn := NewPGNGame()
	pgn.AddMove(1, "e4", "")
	if len(pgn.Moves) != 1 || pgn.Moves[0].SAN != "e4" {
		t.Fatalf("unexpected PGN moves: %+v", pgn.Moves)
	}

	// PieceType.String, MarshalJSON, UnmarshalJSON
	for _, pt := range []PieceType{Pawn, Knight, Bishop, Rook, Queen, King, NoPiece} {
		_ = pt.String()
		b, err := pt.MarshalJSON()
		if err != nil {
			t.Fatalf("MarshalJSON failed: %v", err)
		}
		var out PieceType
		_ = out.UnmarshalJSON(b)
	}
	for _, raw := range []string{`"queen"`, `"rook"`, `"bishop"`, `"knight"`, `"pawn"`, `"king"`, `"unknown"`} {
		var out PieceType
		_ = out.UnmarshalJSON([]byte(raw))
	}

	// Rules: IsStalemate + CanOpponentMate
	stalematePos, _ := FromFEN("7k/5Q2/6K1/8/8/8/8/8 b - - 0 1")
	if !IsStalemate(stalematePos) {
		t.Fatalf("expected stalemate")
	}
	initPos2, _ := FromFEN(StartingFEN)
	if IsStalemate(initPos2) {
		t.Fatalf("initial position is not stalemate")
	}
	loneKing, _ := FromFEN("4k3/8/8/8/8/8/8/4K3 w - - 0 1")
	if CanOpponentMate(loneKing, Black) {
		t.Fatalf("lone king cannot mate")
	}
	knVsK, _ := FromFEN("4k3/8/8/8/8/8/8/4K1N1 b - - 0 1")
	if CanOpponentMate(knVsK, White) {
		t.Fatalf("K+N vs K cannot mate")
	}
	kpVsK, _ := FromFEN("4k3/8/8/8/8/8/4P3/4K3 b - - 0 1")
	if !CanOpponentMate(kpVsK, White) {
		t.Fatalf("K+P can theoretically mate")
	}
}
