package main

import (
	"os"
	"testing"
)

func TestGetEnvAndValidateSecretsConfig(t *testing.T) {
	const key = "CHESSPASANT_TEST_ENV_VAR"
	_ = os.Unsetenv(key)
	if got := getEnv(key, "fallback"); got != "fallback" {
		t.Fatalf("expected fallback, got %q", got)
	}
	t.Setenv(key, "custom")
	if got := getEnv(key, "fallback"); got != "custom" {
		t.Fatalf("expected custom, got %q", got)
	}

	// Dev mode should allow default secrets without fatal exit
	validateSecretsConfig("development", "dev-secret-1", "dev-secret-2", "admin-sec")
	// Production mode with strong distinct secrets should pass
	validateSecretsConfig(
		"production",
		"prod-access-secret-key-at-least-32-chars-long-111",
		"prod-refresh-secret-key-at-least-32-chars-long-222",
		"prod-admin-secret-key-at-least-32-chars-long-333",
	)
}
