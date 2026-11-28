package game

import (
	"context"
	"testing"
	"time"

	"chess-platform/server/internal/chess"
	"chess-platform/server/internal/rating"
	"chess-platform/server/internal/review"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

type covGameRepo struct {
	docs map[string]*GameDocument
}

func (r *covGameRepo) Save(_ context.Context, doc *GameDocument) error {
	r.docs[doc.ID] = doc
	return nil
}
func (r *covGameRepo) SaveReview(_ context.Context, _ string, _ *review.ReviewResult) error {
	return nil
}
func (r *covGameRepo) FindByID(_ context.Context, id string) (*GameDocument, error) {
	if d, ok := r.docs[id]; ok {
		return d, nil
	}
	return nil, primitive.ErrInvalidHex
}
func (r *covGameRepo) FindUserGames(_ context.Context, _ string, _, _ int) ([]GameDocument, error) {
	return nil, nil
}
func (r *covGameRepo) FindRecentGames(_ context.Context, _ int) ([]GameDocument, error) {
	return nil, nil
}
func (r *covGameRepo) FindUnreviewedGames(_ context.Context, _ int) ([]GameDocument, error) {
	return nil, nil
}
func (r *covGameRepo) EnsureIndexes(_ context.Context) error { return nil }

type covRatingRepo struct{}

func (r *covRatingRepo) GetRating(_ context.Context, uid primitive.ObjectID, cat rating.Category) (*rating.UserRating, error) {
	return &rating.UserRating{UserID: uid, Category: cat, Rating: rating.DefaultRating}, nil
}
func (r *covRatingRepo) UpsertRating(_ context.Context, _ *rating.UserRating) error { return nil }
func (r *covRatingRepo) GetLeaderboard(_ context.Context, _ rating.Category, _ int) ([]rating.UserRating, error) {
	return nil, nil
}
func (r *covRatingRepo) EnsureIndexes(_ context.Context) error { return nil }

func TestGameServiceUncoveredMethods(t *testing.T) {
	gRepo := &covGameRepo{docs: make(map[string]*GameDocument)}
	svc := NewService(gRepo, &covRatingRepo{})
	defer svc.Close()
	ctx := context.Background()

	// ParsePlayerObjectID
	oid := primitive.NewObjectID()
	if got, err := ParsePlayerObjectID(oid.Hex()); err != nil || got != oid {
		t.Fatalf("expected valid ObjectID, got %v, %v", got, err)
	}
	if _, err := ParsePlayerObjectID("guest-1"); err == nil {
		t.Fatal("expected error for non-ObjectID")
	}

	// SetOnGameFinish & AddOnGameFinish
	called1, called2 := false, false
	svc.SetOnGameFinish(func(_ *GameDocument) { called1 = true })
	svc.AddOnGameFinish(func(_ *GameDocument) { called2 = true })

	p1 := PlayerInfo{UserID: oid.Hex(), Username: "white", Rating: 1000}
	p2 := PlayerInfo{UserID: primitive.NewObjectID().Hex(), Username: "black", Rating: 1000}
	tc := TimeControl{InitialSeconds: 300, Increment: 0}
	ag, err := svc.CreateGame(p1, PlayerInfo{}, tc, false)
	if err != nil {
		t.Fatalf("CreateGame failed: %v", err)
	}

	// JoinGame
	if _, err := svc.JoinGame(ag.ID, p2); err != nil {
		t.Fatalf("JoinGame failed: %v", err)
	}

	// OfferDraw + DeclineDraw
	if _, err := svc.OfferDraw(ag.ID, p1.UserID); err != nil {
		t.Fatalf("OfferDraw failed: %v", err)
	}
	if err := svc.DeclineDraw(ag.ID, p2.UserID); err != nil {
		t.Fatalf("DeclineDraw failed: %v", err)
	}

	// ClaimDraw (should fail on starting position)
	if _, err := svc.ClaimDraw(ctx, ag.ID, p1.UserID); err == nil {
		t.Fatal("expected ClaimDraw error when no 3-fold/50-move condition exists")
	}

	// DetectSuspiciousTiming
	if DetectSuspiciousTiming(nil) {
		t.Fatal("nil slice should not be suspicious")
	}
	_ = DetectSuspiciousTiming([]int64{45, 44, 43, 46, 42, 41, 45, 44, 43, 42, 45, 44})

	// ApplyRemoteMove & ApplyRemoteFinish + Resign triggers callbacks
	ag2, _ := svc.CreateGame(p1, p2, tc, false)
	svc.ApplyRemoteMove(ag2.ID, "e2", "e4", "e4", chess.StartingFEN, "b", 299000, 300000, StatusPlaying)
	svc.ApplyRemoteFinish(ag2.ID, StatusFinished)

	ag3, _ := svc.CreateGame(p1, p2, TimeControl{InitialSeconds: 1, Increment: 0}, false)
	if _, err := svc.Resign(ctx, ag3.ID, p1.UserID); err != nil {
		t.Fatalf("Resign failed: %v", err)
	}
	if !called1 || !called2 {
		t.Fatalf("expected finish callbacks to fire: %v, %v", called1, called2)
	}

	// checkAllTimeouts
	ag4, _ := svc.CreateGame(p1, p2, TimeControl{InitialSeconds: 1, Increment: 0}, false)
	ag4.Clock.LastMoveAt = time.Now().Add(-5 * time.Second)
	svc.checkAllTimeouts()

	// GetActiveGame / GetActiveGameForUser / Resign / Abandon edge cases
	if _, err := svc.GetActiveGame("nonexistent"); err == nil {
		t.Fatalf("expected error for missing game")
	}
	ag5, _ := svc.CreateGame(p1, PlayerInfo{}, TimeControl{InitialSeconds: 60, Increment: 2}, false)
	if got, err := svc.GetActiveGame(ag5.ID); err != nil || got.ID != ag5.ID {
		t.Fatalf("expected active game %s, got %v", ag5.ID, err)
	}
	if got := svc.GetActiveGameForUser(p1.UserID); got == nil {
		t.Fatalf("expected active game for user %s", p1.UserID)
	}
	_, _ = svc.JoinGame(ag5.ID, p2)
	_, _, _ = ag5.Clock.CurrentTimes(StatusPlaying)
	_, _ = svc.Resign(context.Background(), ag5.ID, p1.UserID)
}
