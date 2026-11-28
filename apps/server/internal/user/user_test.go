package user

import (
	"context"
	"testing"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo/integration/mtest"
)

func TestMongoRepository(t *testing.T) {
	mt := mtest.New(t, mtest.NewOptions().ClientType(mtest.Mock))

	mt.Run("EnsureIndexes", func(mt *mtest.T) {
		repo := NewMongoRepository(mt.DB)
		mt.AddMockResponses(mtest.CreateSuccessResponse())
		if err := repo.EnsureIndexes(context.Background()); err != nil {
			t.Fatalf("EnsureIndexes failed: %v", err)
		}
	})

	mt.Run("Create_SuccessAndError", func(mt *mtest.T) {
		repo := NewMongoRepository(mt.DB)
		mt.AddMockResponses(mtest.CreateSuccessResponse())
		u := &User{Username: "alex", Email: "alex@example.com", PasswordHash: "hash", Bio: "hi", Country: "IN"}
		pub := u.ToPublic()
		if pub.Username != "alex" || pub.Country != "IN" {
			t.Fatalf("ToPublic mismatch: %+v", pub)
		}
		if err := repo.Create(context.Background(), u); err != nil {
			t.Fatalf("Create failed: %v", err)
		}
		if u.ID.IsZero() {
			t.Fatal("expected generated ObjectID")
		}

		mt.AddMockResponses(mtest.CreateWriteErrorsResponse(mtest.WriteError{Index: 0, Code: 11000, Message: "dup"}))
		if err := repo.Create(context.Background(), u); err == nil {
			t.Fatal("expected duplicate error")
		}
	})

	mt.Run("FindByID_Username_Email", func(mt *mtest.T) {
		repo := NewMongoRepository(mt.DB)
		id := primitive.NewObjectID()
		doc := bson.D{
			{Key: "_id", Value: id},
			{Key: "username", Value: "alex"},
			{Key: "email", Value: "alex@example.com"},
		}

		mt.AddMockResponses(mtest.CreateCursorResponse(1, "chess.users", mtest.FirstBatch, doc))
		if got, err := repo.FindByID(context.Background(), id); err != nil || got.Username != "alex" {
			t.Fatalf("FindByID failed: %v, %+v", err, got)
		}
		mt.AddMockResponses(mtest.CreateCursorResponse(0, "chess.users", mtest.FirstBatch))
		if _, err := repo.FindByID(context.Background(), id); err == nil {
			t.Fatal("expected not found error")
		}

		mt.AddMockResponses(mtest.CreateCursorResponse(1, "chess.users", mtest.FirstBatch, doc))
		if got, err := repo.FindByUsername(context.Background(), "alex"); err != nil || got.Email != "alex@example.com" {
			t.Fatalf("FindByUsername failed: %v, %+v", err, got)
		}
		mt.AddMockResponses(mtest.CreateCursorResponse(0, "chess.users", mtest.FirstBatch))
		if _, err := repo.FindByUsername(context.Background(), "missing"); err == nil {
			t.Fatal("expected not found error")
		}

		mt.AddMockResponses(mtest.CreateCursorResponse(1, "chess.users", mtest.FirstBatch, doc))
		if got, err := repo.FindByEmail(context.Background(), "alex@example.com"); err != nil || got.ID != id {
			t.Fatalf("FindByEmail failed: %v, %+v", err, got)
		}
		mt.AddMockResponses(mtest.CreateCursorResponse(0, "chess.users", mtest.FirstBatch))
		if _, err := repo.FindByEmail(context.Background(), "none@example.com"); err == nil {
			t.Fatal("expected not found error")
		}
	})

	mt.Run("Updates_Search_DeleteAll", func(mt *mtest.T) {
		repo := NewMongoRepository(mt.DB)
		id := primitive.NewObjectID()

		mt.AddMockResponses(mtest.CreateSuccessResponse())
		if err := repo.UpdateProfile(context.Background(), id, "bio", "IN"); err != nil {
			t.Fatalf("UpdateProfile failed: %v", err)
		}

		mt.AddMockResponses(mtest.CreateSuccessResponse())
		if err := repo.UpdateAvatar(context.Background(), id, "/uploads/a.png"); err != nil {
			t.Fatalf("UpdateAvatar failed: %v", err)
		}

		mt.AddMockResponses(mtest.CreateSuccessResponse())
		if err := repo.UpdateLinkedAccounts(context.Background(), id, "cc_user", "li_user"); err != nil {
			t.Fatalf("UpdateLinkedAccounts failed: %v", err)
		}

		mt.AddMockResponses(mtest.CreateSuccessResponse())
		if err := repo.DeleteAllUsers(context.Background()); err != nil {
			t.Fatalf("DeleteAllUsers failed: %v", err)
		}

		first := mtest.CreateCursorResponse(1, "chess.users", mtest.FirstBatch, bson.D{
			{Key: "_id", Value: id},
			{Key: "username", Value: "alex"},
		})
		kill := mtest.CreateCursorResponse(0, "chess.users", mtest.NextBatch)
		mt.AddMockResponses(first, kill)
		list, err := repo.SearchUsers(context.Background(), "al", 0)
		if err != nil || len(list) != 1 || list[0].Username != "alex" {
			t.Fatalf("SearchUsers failed: %v, %+v", err, list)
		}

		mt.AddMockResponses(mtest.CreateCursorResponse(0, "chess.users", mtest.FirstBatch))
		empty, err := repo.SearchUsers(context.Background(), "", 10)
		if err != nil || len(empty) != 0 {
			t.Fatalf("SearchUsers empty failed: %v, %+v", err, empty)
		}

		mt.AddMockResponses(mtest.CreateCommandErrorResponse(mtest.CommandError{Code: 1, Message: "fail"}))
		if _, err := repo.SearchUsers(context.Background(), "al", 10); err == nil {
			t.Fatal("expected SearchUsers error")
		}
	})
}
