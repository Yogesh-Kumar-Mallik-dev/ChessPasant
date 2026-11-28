package puzzle

import (
	"context"
	"errors"
	"testing"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

type mockPuzzleRepo struct {
	p   *Puzzle
	err error
}

func (m *mockPuzzleRepo) GetRandomPuzzle(ctx context.Context, filter QueryFilter) (*Puzzle, error) {
	return m.p, m.err
}
func (m *mockPuzzleRepo) GetDailyPuzzle(ctx context.Context) (*Puzzle, error) {
	return m.p, m.err
}
func (m *mockPuzzleRepo) GetWeeklyPuzzles(ctx context.Context) ([]Puzzle, error) {
	if m.err != nil {
		return nil, m.err
	}
	return []Puzzle{*m.p}, nil
}
func (m *mockPuzzleRepo) GetByID(ctx context.Context, id primitive.ObjectID) (*Puzzle, error) {
	return m.p, m.err
}
func (m *mockPuzzleRepo) EnsureIndexes(ctx context.Context) error      { return m.err }
func (m *mockPuzzleRepo) SeedInitialPuzzles(ctx context.Context) error { return m.err }

func TestPuzzleServiceCoverage(t *testing.T) {
	pid := primitive.NewObjectID()
	puz := &Puzzle{
		ID:       pid,
		FEN:      "r1bqkb1r/pppp1Qpp/2n2n2/4p3/2B1P3/8/PPPP1PPP/RNB1K1NR b KQkq - 0 4",
		Solution: []string{"e2e4", "e7e5"},
		Rating:   1200,
		Themes:   []string{"fork"},
	}
	repo := &mockPuzzleRepo{p: puz}
	svc := NewService(repo)
	ctx := context.Background()

	if pub, err := svc.GetRandom(ctx, QueryFilter{}); err != nil || pub.ID != pid {
		t.Fatalf("GetRandom failed: %+v, err=%v", pub, err)
	}
	if pub, err := svc.GetDaily(ctx); err != nil || !pub.IsDaily {
		t.Fatalf("GetDaily failed: %+v, err=%v", pub, err)
	}
	if list, err := svc.GetWeekly(ctx); err != nil || len(list) != 1 {
		t.Fatalf("GetWeekly failed: %d, err=%v", len(list), err)
	}
	if pub, err := svc.GetByID(ctx, pid); err != nil || pub.ID != pid {
		t.Fatalf("GetByID failed: %+v, err=%v", pub, err)
	}
	from, to, hint, err := svc.GetHint(ctx, pid, 99)
	if err != nil || from != "e2" || to != "e4" || hint == "" {
		t.Fatalf("GetHint failed: %s->%s (%s) err=%v", from, to, hint, err)
	}
	if got, err := svc.GetSolution(ctx, pid); err != nil || len(got.Solution) != 2 {
		t.Fatalf("GetSolution failed: %+v, err=%v", got, err)
	}

	// Error paths
	repo.err = errors.New("db error")
	if _, err := svc.GetRandom(ctx, QueryFilter{}); err == nil {
		t.Fatal("expected GetRandom error")
	}
	if _, err := svc.GetDaily(ctx); err == nil {
		t.Fatal("expected GetDaily error")
	}
	if _, err := svc.GetWeekly(ctx); err == nil {
		t.Fatal("expected GetWeekly error")
	}
	if _, err := svc.GetByID(ctx, pid); err == nil {
		t.Fatal("expected GetByID error")
	}
	if _, _, _, err := svc.GetHint(ctx, pid, 0); err == nil {
		t.Fatal("expected GetHint error")
	}
}
