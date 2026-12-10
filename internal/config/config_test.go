package config

import (
	"log/slog"
	"strings"
	"testing"
	"time"
)

func TestLoadFromLookupDefaults(t *testing.T) {
	cfg, err := LoadFromLookup(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.AppEnv != "development" {
		t.Fatalf("expected development, got %s", cfg.AppEnv)
	}
	if cfg.HTTPAddr != ":8080" {
		t.Fatalf("expected :8080, got %s", cfg.HTTPAddr)
	}
	if cfg.LLMProvider != "mock" {
		t.Fatalf("expected mock LLM provider, got %s", cfg.LLMProvider)
	}
	if cfg.MaxResumeSizeBytes != 10*1024*1024 {
		t.Fatalf("expected 10MiB max resume, got %d", cfg.MaxResumeSizeBytes)
	}
}

func TestLoadFromLookupOverridesAndValidation(t *testing.T) {
	env := map[string]string{
		"APP_ENV":               "production",
		"HTTP_ADDR":             ":9000",
		"DATABASE_URL":          "postgres://user:supersecret@localhost/db",
		"LLM_PROVIDER":          "openai",
		"LLM_API_KEY":           "sk-secret-key",
		"BROWSER_WORKER_SECRET": "worker-secret",
		"AUTH_SESSION_TTL":      "48h",
		"CORS_ALLOWED_ORIGINS":  "https://app.example.com, https://admin.example.com",
	}
	cfg, err := LoadFromLookup(func(k string) (string, bool) {
		v, ok := env[k]
		return v, ok
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.AuthSessionTTL != 48*time.Hour {
		t.Fatalf("expected 48h, got %s", cfg.AuthSessionTTL)
	}
	if len(cfg.CORSOrigins) != 2 {
		t.Fatalf("expected 2 CORS origins, got %v", cfg.CORSOrigins)
	}

	lv := cfg.LogValue().Resolve()
	if lv.Kind() != slog.KindGroup {
		t.Fatalf("expected group log value")
	}
	for _, attr := range lv.Group() {
		s := attr.Value.String()
		if strings.Contains(s, "supersecret") || strings.Contains(s, "sk-secret-key") || strings.Contains(s, "worker-secret") {
			t.Fatalf("secret leaked in LogValue attr %s=%s", attr.Key, s)
		}
	}
}

func TestLoadFromLookupRejectsMissingLLMKey(t *testing.T) {
	env := map[string]string{
		"LLM_PROVIDER": "gemini",
	}
	_, err := LoadFromLookup(func(k string) (string, bool) {
		v, ok := env[k]
		return v, ok
	})
	if err == nil {
		t.Fatal("expected error when LLM_API_KEY is missing for gemini")
	}
}
