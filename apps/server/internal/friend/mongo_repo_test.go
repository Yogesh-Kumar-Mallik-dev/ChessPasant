package friend

import (
	"context"
	"testing"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo/integration/mtest"
)

func TestFriendMongoRepository(t *testing.T) {
	mt := mtest.New(t, mtest.NewOptions().ClientType(mtest.Mock))

	mt.Run("EnsureIndexes", func(mt *mtest.T) {
		repo := NewMongoRepository(mt.DB)
		mt.AddMockResponses(mtest.CreateSuccessResponse(), mtest.CreateSuccessResponse())
		if err := repo.EnsureIndexes(context.Background()); err != nil {
			t.Fatalf("EnsureIndexes failed: %v", err)
		}
	})

	mt.Run("FriendshipsCRUD", func(mt *mtest.T) {
		repo := NewMongoRepository(mt.DB)
		u1 := primitive.NewObjectID()
		u2 := primitive.NewObjectID()
		fid := primitive.NewObjectID()

		mt.AddMockResponses(
			mtest.CreateCursorResponse(0, "chess.friendships", mtest.FirstBatch),
			mtest.CreateSuccessResponse(),
		)
		f := &Friendship{RequesterID: u1, AddresseeID: u2}
		if err := repo.SendFriendRequest(context.Background(), f); err != nil {
			t.Fatalf("SendFriendRequest failed: %v", err)
		}

		// Already friends
		mt.AddMockResponses(mtest.CreateCursorResponse(1, "chess.friendships", mtest.FirstBatch, bson.D{
			{Key: "_id", Value: fid},
			{Key: "requesterId", Value: u1},
			{Key: "addresseeId", Value: u2},
			{Key: "status", Value: FriendshipAccepted},
		}))
		if err := repo.SendFriendRequest(context.Background(), f); err == nil {
			t.Fatal("expected already friends error")
		}

		// Declined -> re-open (FindOne uses cursor ID 0 when single-batch, or 1+kill)
		mt.AddMockResponses(
			mtest.CreateCursorResponse(0, "chess.friendships", mtest.FirstBatch, bson.D{
				{Key: "_id", Value: fid},
				{Key: "requesterId", Value: u1},
				{Key: "addresseeId", Value: u2},
				{Key: "status", Value: FriendshipDeclined},
			}),
			mtest.CreateSuccessResponse(),
		)
		if err := repo.SendFriendRequest(context.Background(), f); err != nil {
			t.Fatalf("expected declined reopen to succeed, got %v", err)
		}

		// RespondFriendRequest uses FindOneAndUpdate -> returns { ok: 1, value: doc }
		mt.AddMockResponses(bson.D{
			{Key: "ok", Value: 1},
			{Key: "value", Value: bson.D{
				{Key: "_id", Value: fid},
				{Key: "requesterId", Value: u1},
				{Key: "addresseeId", Value: u2},
				{Key: "status", Value: FriendshipAccepted},
			}},
		})
		if got, err := repo.RespondFriendRequest(context.Background(), fid, u2, true); err != nil || got.Status != FriendshipAccepted {
			t.Fatalf("RespondFriendRequest accept failed: %+v, err=%v", got, err)
		}

		mt.AddMockResponses(bson.D{
			{Key: "ok", Value: 1},
			{Key: "value", Value: bson.D{
				{Key: "_id", Value: fid},
				{Key: "status", Value: FriendshipDeclined},
			}},
		})
		if got, err := repo.RespondFriendRequest(context.Background(), fid, u2, false); err != nil || got.Status != FriendshipDeclined {
			t.Fatalf("RespondFriendRequest decline failed: %+v, err=%v", got, err)
		}

		mt.AddMockResponses(mtest.CreateSuccessResponse())
		if err := repo.RemoveFriend(context.Background(), u1, u2); err != nil {
			t.Fatalf("RemoveFriend failed: %v", err)
		}

		// GetFriendship
		mt.AddMockResponses(mtest.CreateCursorResponse(1, "chess.friendships", mtest.FirstBatch, bson.D{
			{Key: "_id", Value: fid},
			{Key: "requesterId", Value: u1},
			{Key: "addresseeId", Value: u2},
			{Key: "status", Value: FriendshipAccepted},
		}))
		if got, err := repo.GetFriendship(context.Background(), u1, u2); err != nil || got == nil {
			t.Fatalf("GetFriendship failed: %+v, err=%v", got, err)
		}

		// ListFriends
		first := mtest.CreateCursorResponse(1, "chess.friendships", mtest.FirstBatch, bson.D{
			{Key: "_id", Value: fid},
			{Key: "requesterId", Value: u1},
			{Key: "addresseeId", Value: u2},
			{Key: "status", Value: FriendshipAccepted},
		})
		kill := mtest.CreateCursorResponse(0, "chess.friendships", mtest.NextBatch)
		mt.AddMockResponses(first, kill)
		if friends, err := repo.ListFriends(context.Background(), u1); err != nil || len(friends) != 1 {
			t.Fatalf("ListFriends failed: %d, err=%v", len(friends), err)
		}

		// ListPendingRequests
		inBatch := mtest.CreateCursorResponse(1, "chess.friendships", mtest.FirstBatch, bson.D{
			{Key: "_id", Value: fid},
			{Key: "requesterId", Value: u2},
			{Key: "addresseeId", Value: u1},
			{Key: "status", Value: FriendshipPending},
		})
		inKill := mtest.CreateCursorResponse(0, "chess.friendships", mtest.NextBatch)
		outBatch := mtest.CreateCursorResponse(0, "chess.friendships", mtest.FirstBatch)
		mt.AddMockResponses(inBatch, inKill, outBatch)
		inList, outList, err := repo.ListPendingRequests(context.Background(), u1)
		if err != nil || len(inList) != 1 || len(outList) != 0 {
			t.Fatalf("ListPendingRequests failed: in=%d out=%d err=%v", len(inList), len(outList), err)
		}
	})

	mt.Run("ChallengesCRUD", func(mt *mtest.T) {
		repo := NewMongoRepository(mt.DB)
		u1 := primitive.NewObjectID()
		u2 := primitive.NewObjectID()
		cid := primitive.NewObjectID()

		mt.AddMockResponses(mtest.CreateSuccessResponse())
		c := &Challenge{ChallengerID: u1, ChallengedID: u2, InitialSeconds: 300, Increment: 3}
		if err := repo.CreateChallenge(context.Background(), c); err != nil {
			t.Fatalf("CreateChallenge failed: %v", err)
		}

		mt.AddMockResponses(mtest.CreateCursorResponse(1, "chess.challenges", mtest.FirstBatch, bson.D{
			{Key: "_id", Value: cid},
			{Key: "challengerId", Value: u1},
			{Key: "challengedId", Value: u2},
			{Key: "status", Value: ChallengePending},
		}))
		if got, err := repo.GetChallenge(context.Background(), cid); err != nil || got.ID != cid {
			t.Fatalf("GetChallenge failed: %+v, err=%v", got, err)
		}

		mt.AddMockResponses(mtest.CreateSuccessResponse())
		if err := repo.UpdateChallenge(context.Background(), cid, ChallengeAccepted, "game123"); err != nil {
			t.Fatalf("UpdateChallenge failed: %v", err)
		}

		inBatch := mtest.CreateCursorResponse(1, "chess.challenges", mtest.FirstBatch, bson.D{
			{Key: "_id", Value: cid},
			{Key: "challengerId", Value: u2},
			{Key: "challengedId", Value: u1},
			{Key: "status", Value: ChallengePending},
		})
		inKill := mtest.CreateCursorResponse(0, "chess.challenges", mtest.NextBatch)
		outBatch := mtest.CreateCursorResponse(0, "chess.challenges", mtest.FirstBatch)
		mt.AddMockResponses(inBatch, inKill, outBatch)
		inC, outC, err := repo.ListPendingChallenges(context.Background(), u1)
		if err != nil || len(inC) != 1 || len(outC) != 0 {
			t.Fatalf("ListPendingChallenges failed: in=%d out=%d err=%v", len(inC), len(outC), err)
		}
	})
}
