package rating

import (
	"context"
	"testing"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo/integration/mtest"
)

func TestRatingMongoRepository(t *testing.T) {
	mt := mtest.New(t, mtest.NewOptions().ClientType(mtest.Mock))

	mt.Run("EnsureIndexes", func(mt *mtest.T) {
		repo := NewMongoRepository(mt.DB)
		mt.AddMockResponses(mtest.CreateSuccessResponse())
		if err := repo.EnsureIndexes(context.Background()); err != nil {
			t.Fatalf("EnsureIndexes failed: %v", err)
		}
	})

	mt.Run("GetRating_Upsert_Leaderboard", func(mt *mtest.T) {
		repo := NewMongoRepository(mt.DB)
		ctx := context.Background()
		uid := primitive.NewObjectID()

		// Found rating below MinRating -> clamped
		mt.AddMockResponses(mtest.CreateCursorResponse(1, "chess.ratings", mtest.FirstBatch, bson.D{
			{Key: "userId", Value: uid},
			{Key: "username", Value: "alex"},
			{Key: "category", Value: Blitz},
			{Key: "rating", Value: 50},
		}))
		ur, err := repo.GetRating(ctx, uid, Blitz)
		if err != nil || ur.Rating != MinRating {
			t.Fatalf("expected clamped MinRating %d, got %+v, err=%v", MinRating, ur, err)
		}

		// Not found -> returns DefaultRating
		mt.AddMockResponses(mtest.CreateCursorResponse(0, "chess.ratings", mtest.FirstBatch))
		urDef, err := repo.GetRating(ctx, uid, Rapid)
		if err != nil || urDef.Rating != DefaultRating {
			t.Fatalf("expected DefaultRating %d, got %+v, err=%v", DefaultRating, urDef, err)
		}

		// UpsertRating
		mt.AddMockResponses(mtest.CreateSuccessResponse())
		if err := repo.UpsertRating(ctx, &UserRating{UserID: uid, Username: "alex", Category: Blitz, Rating: 50}); err != nil {
			t.Fatalf("UpsertRating failed: %v", err)
		}

		// GetLeaderboard
		mt.AddMockResponses(
			mtest.CreateCursorResponse(1, "chess.ratings", mtest.FirstBatch, bson.D{
				{Key: "userId", Value: uid},
				{Key: "username", Value: "alex"},
				{Key: "category", Value: Blitz},
				{Key: "rating", Value: 1200},
			}),
			mtest.CreateCursorResponse(0, "chess.ratings", mtest.NextBatch),
		)
		lb, err := repo.GetLeaderboard(ctx, Blitz, 0)
		if err != nil || len(lb) != 1 || lb[0].Rating != 1200 {
			t.Fatalf("GetLeaderboard failed: %+v, err=%v", lb, err)
		}
	})
}
