package main

import (
	"context"
	"testing"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/integration/mtest"
)

func TestResolveCleanUsersConfig(t *testing.T) {
	u, d := resolveCleanUsersConfig([]string{"bin"}, func(string) string { return "" })
	if u != "mongodb://127.0.0.1:27017" || d != "chess" {
		t.Fatalf("unexpected defaults: %s %s", u, d)
	}
	u, d = resolveCleanUsersConfig([]string{"bin", "mongodb://custom:27017"}, func(k string) string {
		if k == "MONGODB_DATABASE" {
			return "custom_db"
		}
		return "ignored"
	})
	if u != "mongodb://custom:27017" || d != "custom_db" {
		t.Fatalf("unexpected args override: %s %s", u, d)
	}
	u, _ = resolveCleanUsersConfig([]string{"bin"}, func(k string) string {
		if k == "MONGODB_URI" {
			return "mongodb://env:27017"
		}
		return ""
	})
	if u != "mongodb://env:27017" {
		t.Fatalf("unexpected env uri: %s", u)
	}
}

func TestPurgeUsersWithMockMongo(t *testing.T) {
	mt := mtest.New(t, mtest.NewOptions().ClientType(mtest.Mock))
	mt.Run("success", func(mt *mtest.T) {
		mt.AddMockResponses(
			mtest.CreateCursorResponse(0, "chess.users", mtest.FirstBatch, bson.D{{Key: "n", Value: int32(5)}}),
			bson.D{{Key: "ok", Value: 1}, {Key: "n", Value: int32(5)}},
		)
		before, deleted, err := purgeUsers(context.Background(), mt.Coll)
		if err != nil || before != 5 || deleted != 5 {
			t.Fatalf("unexpected purge result: before=%d deleted=%d err=%v", before, deleted, err)
		}
	})
	mt.Run("count error", func(mt *mtest.T) {
		mt.AddMockResponses(mtest.CreateCommandErrorResponse(mtest.CommandError{Code: 1, Message: "count err"}))
		if _, _, err := purgeUsers(context.Background(), mt.Coll); err == nil {
			t.Fatal("expected count error")
		}
	})
}
