package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func resolveCleanUsersConfig(args []string, getenv func(string) string) (string, string) {
	mongoURI := "mongodb://127.0.0.1:27017"
	if len(args) > 1 && args[1] != "" {
		mongoURI = args[1]
	} else if env := getenv("MONGODB_URI"); env != "" {
		mongoURI = env
	}

	dbName := "chess"
	if env := getenv("MONGODB_DATABASE"); env != "" {
		dbName = env
	}
	return mongoURI, dbName
}

func purgeUsers(ctx context.Context, usersCol *mongo.Collection) (int64, int64, error) {
	countBefore, err := usersCol.CountDocuments(ctx, bson.M{})
	if err != nil {
		return 0, 0, fmt.Errorf("failed to count users: %w", err)
	}
	res, err := usersCol.DeleteMany(ctx, bson.M{})
	if err != nil {
		return countBefore, 0, fmt.Errorf("failed to delete users: %w", err)
	}
	return countBefore, res.DeletedCount, nil
}

func main() {
	mongoURI, dbName := resolveCleanUsersConfig(os.Args, os.Getenv)

	log.Printf("Connecting to MongoDB at %s (db: %s)...", mongoURI, dbName)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	client, err := mongo.Connect(ctx, options.Client().ApplyURI(mongoURI))
	if err != nil {
		log.Fatalf("Failed to connect to MongoDB: %v", err)
	}
	defer func() {
		_ = client.Disconnect(context.Background())
	}()

	if err := client.Ping(ctx, nil); err != nil {
		log.Fatalf("MongoDB ping failed: %v", err)
	}

	usersCol := client.Database(dbName).Collection("users")
	countBefore, deleted, err := purgeUsers(ctx, usersCol)
	if err != nil {
		log.Fatalf("%v", err)
	}

	fmt.Printf("Successfully purged 'users' collection! (Found: %d, Deleted: %d)\n", countBefore, deleted)
}
