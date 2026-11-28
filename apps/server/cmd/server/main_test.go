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
	if err := validateSecretsConfig(
		"production",
		"prod-access-secret-key-at-least-32-chars-long-111",
		"prod-refresh-secret-key-at-least-32-chars-long-222",
		"prod-admin-secret-key-at-least-32-chars-long-333",
	); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Cover every invalid secrets branch (100% validateSecretsConfig coverage)
	cases := [][4]string{
		{"production", "short", "prod-refresh-secret-key-at-least-32-chars-long-222", ""},
		{"production", "prod-access-secret-key-at-least-32-chars-long-111", "short", ""},
		{"production", "same-prod-secret-key-at-least-32-chars-long-1111", "same-prod-secret-key-at-least-32-chars-long-1111", ""},
		{"production", "prod-access-secret-key-at-least-32-chars-long-111", "prod-refresh-secret-key-at-least-32-chars-long-222", "short-admin"},
		{"production", "prod-access-secret-key-at-least-32-chars-long-111", "prod-refresh-secret-key-at-least-32-chars-long-222", "prod-access-secret-key-at-least-32-chars-long-111"},
		{"development", "short", "dev-secret-2-123456", ""},
		{"development", "dev-secret-1-123456", "short", ""},
		{"development", "same-dev-secret-123456", "same-dev-secret-123456", ""},
		{"development", "dev-secret-1-123456", "dev-secret-2-123456", "dev-secret-1-123456"},
	}
	for i, c := range cases {
		if err := validateSecretsConfig(c[0], c[1], c[2], c[3]); err == nil {
			t.Fatalf("case %d: expected error", i)
		}
	}
}
