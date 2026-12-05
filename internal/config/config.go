package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Supported values for APP_ENV.
const (
	EnvDevelopment = "development"
	EnvTest        = "test"
	EnvProduction  = "production"
)

// Supported values for TARGET_POLICY.
const (
	// TargetPolicyStrict: runs may only reach public addresses on hosts the
	// project has verified ownership of. Required in production.
	TargetPolicyStrict = "strict"
	// TargetPolicyPermissive: any http(s) target, including localhost and
	// private networks, without verification. Local development only.
	TargetPolicyPermissive = "permissive"
)

type Config struct {
	AppEnv         string
	Port           string
	DatabaseURL    string
	AutoMigrate    bool
	CORSOrigins    []string
	ClerkSecretKey string
	TargetPolicy   string
	// RunTimeout caps how long one test run may execute.
	RunTimeout time.Duration
	// MaxConcurrentRuns is how many runs execute at the same time.
	MaxConcurrentRuns int
}

// StrictTargets reports whether test targets must be public and verified.
func (c Config) StrictTargets() bool {
	return c.TargetPolicy == TargetPolicyStrict
}

// IsProduction reports whether the app runs with APP_ENV=production.
func (c Config) IsProduction() bool {
	return c.AppEnv == EnvProduction
}

// readEnvFile parses an optional .env file in dir into a map. It never mutates
// the process environment, so tests and multiple Load calls stay isolated.
func readEnvFile(dir string) map[string]string {
	vals := map[string]string{}
	data, err := os.ReadFile(filepath.Join(dir, ".env"))
	if err != nil {
		return vals
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		vals[strings.TrimSpace(key)] = strings.Trim(strings.TrimSpace(val), `"'`)
	}
	return vals
}

// Load reads configuration from the process environment, falling back to an
// optional .env file in dir, then to defaults. Real environment variables
// always take precedence over the .env file. The result is validated.
func Load(dir string) (Config, error) {
	fileVals := readEnvFile(dir)
	get := func(key, fallback string) string {
		if v, ok := os.LookupEnv(key); ok {
			return v
		}
		if v, ok := fileVals[key]; ok {
			return v
		}
		return fallback
	}

	appEnv := strings.ToLower(strings.TrimSpace(get("APP_ENV", EnvDevelopment)))
	defaultPolicy := TargetPolicyPermissive
	if appEnv == EnvProduction {
		defaultPolicy = TargetPolicyStrict
	}

	cfg := Config{
		AppEnv:         appEnv,
		Port:           strings.TrimSpace(get("PORT", "8080")),
		DatabaseURL:    strings.TrimSpace(get("DATABASE_URL", "")),
		AutoMigrate:    get("AUTO_MIGRATE", "true") == "true",
		ClerkSecretKey: strings.TrimSpace(get("CLERK_SECRET_KEY", "")),
		TargetPolicy:   strings.ToLower(strings.TrimSpace(get("TARGET_POLICY", defaultPolicy))),
	}

	var parseErrs []error
	timeout, err := time.ParseDuration(strings.TrimSpace(get("RUN_TIMEOUT", "15m")))
	if err != nil {
		parseErrs = append(parseErrs, fmt.Errorf("RUN_TIMEOUT must be a duration like 15m (got %q)", get("RUN_TIMEOUT", "")))
	}
	cfg.RunTimeout = timeout
	concurrent, err := strconv.Atoi(strings.TrimSpace(get("MAX_CONCURRENT_RUNS", "2")))
	if err != nil {
		parseErrs = append(parseErrs, fmt.Errorf("MAX_CONCURRENT_RUNS must be a number (got %q)", get("MAX_CONCURRENT_RUNS", "")))
	}
	cfg.MaxConcurrentRuns = concurrent

	for _, part := range strings.Split(get("CORS_ORIGINS", "http://localhost:3000"), ",") {
		if part = strings.TrimSpace(part); part != "" {
			cfg.CORSOrigins = append(cfg.CORSOrigins, part)
		}
	}

	if err := cfg.Validate(); err != nil {
		return Config{}, errors.Join(append(parseErrs, err)...)
	}
	if len(parseErrs) > 0 {
		return Config{}, fmt.Errorf("invalid configuration: %w", errors.Join(parseErrs...))
	}
	return cfg, nil
}

// Validate checks the configuration and returns all problems at once.
// Production gets stricter rules so a misconfigured deploy fails fast at boot
// instead of silently running with auth disabled or permissive CORS.
func (c Config) Validate() error {
	var errs []error

	switch c.AppEnv {
	case EnvDevelopment, EnvTest, EnvProduction:
	default:
		errs = append(errs, fmt.Errorf("APP_ENV must be one of %q, %q, %q (got %q)", EnvDevelopment, EnvTest, EnvProduction, c.AppEnv))
	}

	if port, err := strconv.Atoi(c.Port); err != nil || port < 1 || port > 65535 {
		errs = append(errs, fmt.Errorf("PORT must be a number between 1 and 65535 (got %q)", c.Port))
	}

	switch c.TargetPolicy {
	case TargetPolicyStrict, TargetPolicyPermissive:
	default:
		errs = append(errs, fmt.Errorf("TARGET_POLICY must be %q or %q (got %q)", TargetPolicyStrict, TargetPolicyPermissive, c.TargetPolicy))
	}

	if c.RunTimeout < time.Minute || c.RunTimeout > 2*time.Hour {
		errs = append(errs, fmt.Errorf("RUN_TIMEOUT must be between 1m and 2h (got %s)", c.RunTimeout))
	}
	if c.MaxConcurrentRuns < 1 || c.MaxConcurrentRuns > 20 {
		errs = append(errs, fmt.Errorf("MAX_CONCURRENT_RUNS must be between 1 and 20 (got %d)", c.MaxConcurrentRuns))
	}

	if c.DatabaseURL == "" {
		errs = append(errs, errors.New("DATABASE_URL is required"))
	}

	for _, origin := range c.CORSOrigins {
		u, err := url.Parse(origin)
		if err != nil || u.Scheme == "" || u.Host == "" {
			errs = append(errs, fmt.Errorf("CORS_ORIGINS entry %q is not a valid origin", origin))
			continue
		}
		if c.IsProduction() && u.Scheme != "https" {
			errs = append(errs, fmt.Errorf("CORS_ORIGINS entry %q must use https in production", origin))
		}
	}

	if c.IsProduction() {
		if c.ClerkSecretKey == "" {
			errs = append(errs, errors.New("CLERK_SECRET_KEY is required in production"))
		}
		if len(c.CORSOrigins) == 0 {
			errs = append(errs, errors.New("CORS_ORIGINS is required in production"))
		}
		if c.TargetPolicy != TargetPolicyStrict {
			errs = append(errs, errors.New("TARGET_POLICY must be strict in production"))
		}
	}

	if len(errs) > 0 {
		return fmt.Errorf("invalid configuration: %w", errors.Join(errs...))
	}
	return nil
}
