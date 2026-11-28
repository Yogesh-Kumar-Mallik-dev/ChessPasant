package main

import (
	"os"
	"testing"
)

func TestEngineServiceGetEnv(t *testing.T) {
	const key = "CHESSPASANT_ENGINE_TEST_ENV"
	_ = os.Unsetenv(key)
	if got := getEnv(key, "8081"); got != "8081" {
		t.Fatalf("expected 8081, got %q", got)
	}
	t.Setenv(key, "9090")
	if got := getEnv(key, "8081"); got != "9090" {
		t.Fatalf("expected 9090, got %q", got)
	}
}
