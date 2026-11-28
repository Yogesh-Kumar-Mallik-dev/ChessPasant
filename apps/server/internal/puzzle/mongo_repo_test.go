package puzzle

import (
	"context"
	"testing"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo/integration/mtest"
)

func TestPuzzleMongoRepository(t *testing.T) {
	mt := mtest.New(t, mtest.NewOptions().ClientType(mtest.Mock))

	mt.Run("Seed", func(mt *mtest.T) {
		repo := NewMongoRepository(mt.DB)
		for range CuratedLichessPuzzles {
			mt.AddMockResponses(mtest.CreateSuccessResponse())
		}
		if err := repo.SeedInitialPuzzles(context.Background()); err != nil {
			t.Fatalf("SeedInitialPuzzles failed: %v", err)
		}
	})

	mt.Run("Queries", func(mt *mtest.T) {
		repo := NewMongoRepository(mt.DB)
		pid := primitive.NewObjectID()
		doc := bson.D{
			{Key: "_id", Value: pid},
			{Key: "fen", Value: "8/8/8/8/8/8/4K3/4k2R w - - 0 1"},
			{Key: "solution", Value: bson.A{"h1h8"}},
			{Key: "rating", Value: 1200},
			{Key: "themes", Value: bson.A{"mate"}},
		}

		// GetByID
		mt.AddMockResponses(mtest.CreateCursorResponse(1, "chess.puzzles", mtest.FirstBatch, doc))
		if got, err := repo.GetByID(context.Background(), pid); err != nil || got.ID != pid {
			t.Fatalf("GetByID failed: %+v, err=%v", got, err)
		}

		// GetRandomPuzzle (aggregate)
		mt.AddMockResponses(
			mtest.CreateCursorResponse(1, "chess.puzzles", mtest.FirstBatch, doc),
			mtest.CreateCursorResponse(0, "chess.puzzles", mtest.NextBatch),
		)
		if got, err := repo.GetRandomPuzzle(context.Background(), QueryFilter{Category: "mate", MinRating: 800, MaxRating: 1600}); err != nil || got.ID != pid {
			t.Fatalf("GetRandomPuzzle failed: %+v, err=%v", got, err)
		}

		// GetDailyPuzzle (FindOne)
		mt.AddMockResponses(mtest.CreateCursorResponse(1, "chess.puzzles", mtest.FirstBatch, doc))
		if got, err := repo.GetDailyPuzzle(context.Background()); err != nil || got.ID != pid {
			t.Fatalf("GetDailyPuzzle failed: %+v, err=%v", got, err)
		}

		// GetWeeklyPuzzles (Find)
		mt.AddMockResponses(
			mtest.CreateCursorResponse(1, "chess.puzzles", mtest.FirstBatch, doc),
			mtest.CreateCursorResponse(0, "chess.puzzles", mtest.NextBatch),
		)
		if list, err := repo.GetWeeklyPuzzles(context.Background()); err != nil || len(list) == 0 {
			t.Fatalf("GetWeeklyPuzzles failed: %d, err=%v", len(list), err)
		}
	})
}
