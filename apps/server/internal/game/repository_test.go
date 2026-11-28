package game

import (
	"context"
	"testing"

	"chess-platform/server/internal/review"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/integration/mtest"
)

func TestGameMongoRepository(t *testing.T) {
	mt := mtest.New(t, mtest.NewOptions().ClientType(mtest.Mock))

	mt.Run("EnsureIndexes", func(mt *mtest.T) {
		repo := NewMongoRepository(mt.DB)
		mt.AddMockResponses(mtest.CreateSuccessResponse())
		if err := repo.EnsureIndexes(context.Background()); err != nil {
			t.Fatalf("EnsureIndexes failed: %v", err)
		}
	})

	mt.Run("Save_SaveReview_FindByID", func(mt *mtest.T) {
		repo := NewMongoRepository(mt.DB)
		ctx := context.Background()

		mt.AddMockResponses(mtest.CreateSuccessResponse())
		if err := repo.Save(ctx, &GameDocument{ID: "g1", Status: "finished"}); err != nil {
			t.Fatalf("Save failed: %v", err)
		}

		mt.AddMockResponses(mtest.CreateSuccessResponse())
		if err := repo.SaveReview(ctx, "g1", &review.ReviewResult{WhiteAccuracy: 92.5}); err != nil {
			t.Fatalf("SaveReview failed: %v", err)
		}

		mt.AddMockResponses(mtest.CreateCursorResponse(1, "chess.games", mtest.FirstBatch, bson.D{
			{Key: "_id", Value: "g1"},
			{Key: "status", Value: "finished"},
		}))
		if got, err := repo.FindByID(ctx, "g1"); err != nil || got.ID != "g1" {
			t.Fatalf("FindByID failed: %+v, err=%v", got, err)
		}

		mt.AddMockResponses(mtest.CreateCursorResponse(0, "chess.games", mtest.FirstBatch))
		if _, err := repo.FindByID(ctx, "missing"); err == nil {
			t.Fatal("expected not found error")
		}
	})

	mt.Run("FindUserGames_Recent_Unreviewed", func(mt *mtest.T) {
		repo := NewMongoRepository(mt.DB)
		ctx := context.Background()
		doc := bson.D{{Key: "_id", Value: "g1"}, {Key: "status", Value: "finished"}}

		mt.AddMockResponses(
			mtest.CreateCursorResponse(1, "chess.games", mtest.FirstBatch, doc),
			mtest.CreateCursorResponse(0, "chess.games", mtest.NextBatch),
		)
		if list, err := repo.FindUserGames(ctx, "u1", 0, 0); err != nil || len(list) != 1 {
			t.Fatalf("FindUserGames failed: %d, err=%v", len(list), err)
		}

		mt.AddMockResponses(
			mtest.CreateCursorResponse(1, "chess.games", mtest.FirstBatch, doc),
			mtest.CreateCursorResponse(0, "chess.games", mtest.NextBatch),
		)
		if list, err := repo.FindRecentGames(ctx, 0); err != nil || len(list) != 1 {
			t.Fatalf("FindRecentGames failed: %d, err=%v", len(list), err)
		}

		mt.AddMockResponses(
			mtest.CreateCursorResponse(1, "chess.games", mtest.FirstBatch, doc),
			mtest.CreateCursorResponse(0, "chess.games", mtest.NextBatch),
		)
		if list, err := repo.FindUnreviewedGames(ctx, 0); err != nil || len(list) != 1 {
			t.Fatalf("FindUnreviewedGames failed: %d, err=%v", len(list), err)
		}
	})
}
