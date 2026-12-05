package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLoad_Defaults(t *testing.T) {
	dir := t.TempDir()
	writeEnv(t, dir, "DATABASE_URL=postgres://test:test@localhost/test")

	cfg, err := Load(dir)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.AppEnv != "development" {
		t.Fatalf("AppEnv = %q, want %q", cfg.AppEnv, "development")
	}
	if cfg.Port != "8080" {
		t.Fatalf("Port = %q, want %q", cfg.Port, "8080")
	}
	if !cfg.AutoMigrate {
		t.Fatal("AutoMigrate = false, want true")
	}
	if cfg.DatabaseURL != "postgres://test:test@localhost/test" {
		t.Fatalf("DatabaseURL = %q, want postgres://test:test@localhost/test", cfg.DatabaseURL)
	}
}

func TestLoad_EnvOverride(t *testing.T) {
	dir := t.TempDir()
	writeEnv(t, dir, "DATABASE_URL=postgres://test:test@localhost/test\nPORT=9090\nAPP_ENV=production\nAUTO_MIGRATE=false\nCLERK_SECRET_KEY=sk_test_x\nCORS_ORIGINS=https://testbud.me")

	cfg, err := Load(dir)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Port != "9090" {
		t.Fatalf("Port = %q, want %q", cfg.Port, "9090")
	}
	if cfg.AppEnv != "production" {
		t.Fatalf("AppEnv = %q, want %q", cfg.AppEnv, "production")
	}
	if cfg.AutoMigrate {
		t.Fatal("AutoMigrate = true, want false")
	}
}

func TestLoad_MissingDatabaseURL(t *testing.T) {
	dir := t.TempDir()
	// Write an env file without DATABASE_URL.
	writeEnv(t, dir, "PORT=8080")

	// Clear environment variable in case the test runner has it set.
	t.Setenv("DATABASE_URL", "")

	_, err := Load(dir)
	if err == nil {
		t.Fatal("expected error for missing DATABASE_URL, got nil")
	}
}

func TestLoad_NoConfigFile(t *testing.T) {
	dir := t.TempDir()
	// No .env file at all — should still use defaults and fail on missing DATABASE_URL.
	t.Setenv("DATABASE_URL", "")

	_, err := Load(dir)
	if err == nil {
		t.Fatal("expected error for missing DATABASE_URL, got nil")
	}
}

func TestLoad_NoConfigFile_WithEnvVar(t *testing.T) {
	dir := t.TempDir()
	// No .env file, but DATABASE_URL is set via environment.
	t.Setenv("DATABASE_URL", "postgres://env:env@localhost/envdb")

	cfg, err := Load(dir)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.DatabaseURL != "postgres://env:env@localhost/envdb" {
		t.Fatalf("DatabaseURL = %q, want postgres://env:env@localhost/envdb", cfg.DatabaseURL)
	}
}

func TestLoad_ProcessEnvBeatsFile(t *testing.T) {
	dir := t.TempDir()
	writeEnv(t, dir, "DATABASE_URL=postgres://file/db\nPORT=7000")
	t.Setenv("PORT", "9191")

	cfg, err := Load(dir)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Port != "9191" {
		t.Fatalf("Port = %q, want process env value 9191", cfg.Port)
	}
	if cfg.DatabaseURL != "postgres://file/db" {
		t.Fatalf("DatabaseURL = %q, want value from .env file", cfg.DatabaseURL)
	}
}

func TestLoad_DoesNotMutateProcessEnv(t *testing.T) {
	dir := t.TempDir()
	writeEnv(t, dir, "DATABASE_URL=postgres://file/db\nTESTBUD_CONFIG_PROBE=leaked")

	if _, err := Load(dir); err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if _, ok := os.LookupEnv("TESTBUD_CONFIG_PROBE"); ok {
		t.Fatal(".env values must not be written into the process environment")
	}
}

func TestValidate(t *testing.T) {
	valid := func() Config {
		return Config{
			AppEnv:                 EnvProduction,
			Port:                   "8080",
			DatabaseURL:            "postgres://x/y",
			CORSOrigins:            []string{"https://testbud.me"},
			ClerkSecretKey:         "sk_live_x",
			TargetPolicy:           TargetPolicyStrict,
			RunTimeout:             15 * time.Minute,
			MaxConcurrentRuns:      2,
			SentryTracesSampleRate: 0.1,
		}
	}

	tests := []struct {
		name    string
		mutate  func(*Config)
		wantErr string
	}{
		{name: "valid production", mutate: func(*Config) {}},
		{name: "valid development without clerk", mutate: func(c *Config) {
			c.AppEnv = EnvDevelopment
			c.ClerkSecretKey = ""
			c.CORSOrigins = []string{"http://localhost:3000"}
			c.TargetPolicy = TargetPolicyPermissive
		}},
		{name: "sample rate above 1", mutate: func(c *Config) { c.SentryTracesSampleRate = 1.5 }, wantErr: "SENTRY_TRACES_SAMPLE_RATE"},
		{name: "malformed sentry dsn", mutate: func(c *Config) { c.SentryDSN = "not-a-dsn" }, wantErr: "SENTRY_DSN"},
		{name: "valid sentry dsn", mutate: func(c *Config) { c.SentryDSN = "https://abc@o1.ingest.us.sentry.io/2" }},
		{name: "run timeout too short", mutate: func(c *Config) { c.RunTimeout = time.Second }, wantErr: "RUN_TIMEOUT"},
		{name: "too many concurrent runs", mutate: func(c *Config) { c.MaxConcurrentRuns = 50 }, wantErr: "MAX_CONCURRENT_RUNS"},
		{name: "unknown target policy", mutate: func(c *Config) { c.TargetPolicy = "open" }, wantErr: "TARGET_POLICY"},
		{name: "production requires strict targets", mutate: func(c *Config) { c.TargetPolicy = TargetPolicyPermissive }, wantErr: "must be strict in production"},
		{name: "unknown app env", mutate: func(c *Config) { c.AppEnv = "prod" }, wantErr: "APP_ENV"},
		{name: "bad port", mutate: func(c *Config) { c.Port = "abc" }, wantErr: "PORT"},
		{name: "port out of range", mutate: func(c *Config) { c.Port = "70000" }, wantErr: "PORT"},
		{name: "missing database url", mutate: func(c *Config) { c.DatabaseURL = "" }, wantErr: "DATABASE_URL"},
		{name: "production requires clerk", mutate: func(c *Config) { c.ClerkSecretKey = "" }, wantErr: "CLERK_SECRET_KEY"},
		{name: "production requires https origins", mutate: func(c *Config) {
			c.CORSOrigins = []string{"https://testbud.me", "http://localhost:3000"}
		}, wantErr: "must use https"},
		{name: "production requires cors origins", mutate: func(c *Config) { c.CORSOrigins = nil }, wantErr: "CORS_ORIGINS is required"},
		{name: "malformed origin", mutate: func(c *Config) { c.CORSOrigins = []string{"testbud.me"} }, wantErr: "not a valid origin"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := valid()
			tt.mutate(&cfg)
			err := cfg.Validate()
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("Validate() unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("Validate() error = %v, want it to mention %q", err, tt.wantErr)
			}
		})
	}
}

func TestLoad_TargetPolicyDefaults(t *testing.T) {
	dir := t.TempDir()
	writeEnv(t, dir, "DATABASE_URL=postgres://x/y")
	cfg, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.TargetPolicy != TargetPolicyPermissive || cfg.StrictTargets() {
		t.Fatalf("development default TargetPolicy = %q, want permissive", cfg.TargetPolicy)
	}

	writeEnv(t, dir, "DATABASE_URL=postgres://x/y\nAPP_ENV=production\nCLERK_SECRET_KEY=sk\nCORS_ORIGINS=https://a.example")
	cfg, err = Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.StrictTargets() {
		t.Fatalf("production default TargetPolicy = %q, want strict", cfg.TargetPolicy)
	}
}

func TestLoad_RunSettings(t *testing.T) {
	dir := t.TempDir()
	writeEnv(t, dir, "DATABASE_URL=postgres://x/y")
	cfg, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.RunTimeout != 15*time.Minute || cfg.MaxConcurrentRuns != 2 {
		t.Fatalf("defaults = %s / %d", cfg.RunTimeout, cfg.MaxConcurrentRuns)
	}
	writeEnv(t, dir, "DATABASE_URL=postgres://x/y\nRUN_TIMEOUT=forever")
	if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), "RUN_TIMEOUT") {
		t.Fatalf("invalid RUN_TIMEOUT: err = %v", err)
	}
}

func TestLoad_SentryDefaults(t *testing.T) {
	dir := t.TempDir()
	writeEnv(t, dir, "DATABASE_URL=postgres://x/y\nRENDER_GIT_COMMIT=abc123")
	cfg, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.SentryDSN != "" || cfg.SentryTracesSampleRate != 1.0 || cfg.SentryEnvironment != EnvDevelopment || cfg.SentryRelease != "abc123" {
		t.Fatalf("dev sentry defaults = %+v", cfg)
	}
	writeEnv(t, dir, "DATABASE_URL=postgres://x/y\nAPP_ENV=production\nCLERK_SECRET_KEY=sk\nCORS_ORIGINS=https://a.example\nSENTRY_RELEASE=v1")
	cfg, err = Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.SentryTracesSampleRate != 0.1 || cfg.SentryRelease != "v1" || cfg.SentryEnvironment != EnvProduction {
		t.Fatalf("production sentry defaults = %+v", cfg)
	}
}

func writeEnv(t *testing.T, dir, content string) {
	t.Helper()
	path := filepath.Join(dir, ".env")
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("write .env: %v", err)
	}
}
