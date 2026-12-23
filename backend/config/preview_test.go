package config

import (
	"strings"
	"testing"
)

func TestPreviewNeverUsesTheProductionDatabase(t *testing.T) {
	const production, preview = "postgres://production/db", "postgres://preview/db"
	load := func(vercelEnv, previewURL string) (*Config, error) {
		env := map[string]string{
			"JWT_SECRET":           strings.Repeat("x", MinJWTSecretLength),
			"DATABASE_URL":         production,
			"DB_HOST":              "production",
			"VERCEL_ENV":           vercelEnv,
			"PREVIEW_DATABASE_URL": previewURL,
		}
		return FromEnv(func(key string) string { return env[key] })
	}

	if _, err := load("preview", ""); err == nil || !strings.Contains(err.Error(), "PREVIEW_DATABASE_URL") {
		t.Fatalf("a preview without its own database must not start, got %v", err)
	}
	for vercelEnv, want := range map[string]string{"preview": preview, "production": production, "": production} {
		cfg, err := load(vercelEnv, preview)
		if err != nil {
			t.Fatalf("VERCEL_ENV=%q: %v", vercelEnv, err)
		}
		if cfg.DatabaseURL != want {
			t.Errorf("VERCEL_ENV=%q uses %s, want %s", vercelEnv, cfg.DatabaseURL, want)
		}
	}
}
