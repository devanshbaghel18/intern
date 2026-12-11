package config

import (
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds all runtime configuration loaded from environment variables.
type Config struct {
	AppEnv string

	HTTPAddr        string
	RequestTimeout  time.Duration
	ShutdownTimeout time.Duration
	CORSOrigins     []string

	DatabaseURL string

	RedisAddr     string
	RedisPassword string
	RedisDB       int

	AuthBootstrapEmail    string
	AuthBootstrapPassword string
	AuthSessionTTL        time.Duration
	AuthCookieSecure      bool
	AuthLoginRatePerMin   int
	APIRatePerMin         int

	ResumeStorageDir      string
	MaxResumeSizeBytes    int64
	ObjectStorageProvider string
	S3Endpoint            string
	S3Bucket              string
	S3AccessKey           string
	S3SecretKey           string
	S3UseSSL              bool

	LLMProvider   string
	LLMAPIKey     string
	LLMModel      string
	LLMBaseURL    string
	LLMTimeout    time.Duration
	LLMMaxRetries int

	BrowserWorkerURL       string
	BrowserWorkerSecret    string
	BrowserWorkerTimeout   time.Duration
	AllowLocalTestFixtures bool

	WorkerConcurrency int
	LogLevel          string
}

// LogValue redacts sensitive fields when Config is logged via slog.
func (c Config) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("app_env", c.AppEnv),
		slog.String("http_addr", c.HTTPAddr),
		slog.Duration("request_timeout", c.RequestTimeout),
		slog.Duration("shutdown_timeout", c.ShutdownTimeout),
		slog.String("redis_addr", c.RedisAddr),
		slog.Int("redis_db", c.RedisDB),
		slog.String("database_url", redactBool(c.DatabaseURL != "")),
		slog.String("auth_bootstrap_email", c.AuthBootstrapEmail),
		slog.String("auth_bootstrap_password", redactBool(c.AuthBootstrapPassword != "")),
		slog.Duration("auth_session_ttl", c.AuthSessionTTL),
		slog.Bool("auth_cookie_secure", c.AuthCookieSecure),
		slog.String("resume_storage_dir", c.ResumeStorageDir),
		slog.Int64("max_resume_size_bytes", c.MaxResumeSizeBytes),
		slog.String("object_storage_provider", c.ObjectStorageProvider),
		slog.String("s3_endpoint", c.S3Endpoint),
		slog.String("s3_bucket", c.S3Bucket),
		slog.String("s3_secret_key", redactBool(c.S3SecretKey != "")),
		slog.String("llm_provider", c.LLMProvider),
		slog.String("llm_model", c.LLMModel),
		slog.String("llm_api_key", redactBool(c.LLMAPIKey != "")),
		slog.String("browser_worker_url", c.BrowserWorkerURL),
		slog.String("browser_worker_secret", redactBool(c.BrowserWorkerSecret != "")),
		slog.Bool("allow_local_test_fixtures", c.AllowLocalTestFixtures),
		slog.Int("worker_concurrency", c.WorkerConcurrency),
		slog.String("log_level", c.LogLevel),
	)
}

func redactBool(set bool) string {
	if set {
		return "[REDACTED]"
	}
	return "[UNSET]"
}

// Load reads configuration from process environment variables.
func Load() (Config, error) {
	return LoadFromLookup(os.LookupEnv)
}

// LoadFromLookup reads and validates configuration from a custom env lookup function.
func LoadFromLookup(lookup func(string) (string, bool)) (Config, error) {
	getStr := func(key, def string) string {
		if v, ok := lookup(key); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
		return def
	}
	getInt := func(key string, def int) (int, error) {
		v, ok := lookup(key)
		if !ok || strings.TrimSpace(v) == "" {
			return def, nil
		}
		n, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil {
			return 0, fmt.Errorf("invalid integer for %s: %w", key, err)
		}
		return n, nil
	}
	getInt64 := func(key string, def int64) (int64, error) {
		v, ok := lookup(key)
		if !ok || strings.TrimSpace(v) == "" {
			return def, nil
		}
		n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		if err != nil {
			return 0, fmt.Errorf("invalid int64 for %s: %w", key, err)
		}
		return n, nil
	}
	getBool := func(key string, def bool) (bool, error) {
		v, ok := lookup(key)
		if !ok || strings.TrimSpace(v) == "" {
			return def, nil
		}
		b, err := strconv.ParseBool(strings.TrimSpace(v))
		if err != nil {
			return false, fmt.Errorf("invalid boolean for %s: %w", key, err)
		}
		return b, nil
	}
	getDur := func(key string, def time.Duration) (time.Duration, error) {
		v, ok := lookup(key)
		if !ok || strings.TrimSpace(v) == "" {
			return def, nil
		}
		d, err := time.ParseDuration(strings.TrimSpace(v))
		if err != nil {
			return 0, fmt.Errorf("invalid duration for %s: %w", key, err)
		}
		return d, nil
	}

	reqTimeout, err := getDur("REQUEST_TIMEOUT", 30*time.Second)
	if err != nil {
		return Config{}, err
	}
	shutdownTimeout, err := getDur("SHUTDOWN_TIMEOUT", 15*time.Second)
	if err != nil {
		return Config{}, err
	}
	redisDB, err := getInt("REDIS_DB", 0)
	if err != nil {
		return Config{}, err
	}
	sessionTTL, err := getDur("AUTH_SESSION_TTL", 7*24*time.Hour)
	if err != nil {
		return Config{}, err
	}
	cookieSecure, err := getBool("AUTH_COOKIE_SECURE", false)
	if err != nil {
		return Config{}, err
	}
	loginRate, err := getInt("AUTH_LOGIN_RATE_PER_MIN", 15)
	if err != nil {
		return Config{}, err
	}
	apiRate, err := getInt("API_RATE_PER_MIN", 240)
	if err != nil {
		return Config{}, err
	}
	maxResumeBytes, err := getInt64("MAX_RESUME_SIZE_BYTES", 10*1024*1024)
	if err != nil {
		return Config{}, err
	}
	llmTimeout, err := getDur("LLM_TIMEOUT", 30*time.Second)
	if err != nil {
		return Config{}, err
	}
	llmRetries, err := getInt("LLM_MAX_RETRIES", 2)
	if err != nil {
		return Config{}, err
	}
	browserTimeout, err := getDur("BROWSER_WORKER_TIMEOUT", 120*time.Second)
	if err != nil {
		return Config{}, err
	}
	allowFixtures, err := getBool("ALLOW_LOCAL_TEST_FIXTURES", false)
	if err != nil {
		return Config{}, err
	}
	workerConcurrency, err := getInt("WORKER_CONCURRENCY", 10)
	if err != nil {
		return Config{}, err
	}
	s3UseSSL, err := getBool("S3_USE_SSL", false)
	if err != nil {
		return Config{}, err
	}

	rawOrigins := getStr("CORS_ALLOWED_ORIGINS", "http://localhost:5173")
	var origins []string
	for _, part := range strings.Split(rawOrigins, ",") {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			origins = append(origins, trimmed)
		}
	}

	cfg := Config{
		AppEnv:                 strings.ToLower(getStr("APP_ENV", "development")),
		HTTPAddr:               getStr("HTTP_ADDR", ":8080"),
		RequestTimeout:         reqTimeout,
		ShutdownTimeout:        shutdownTimeout,
		CORSOrigins:            origins,
		DatabaseURL:            getStr("DATABASE_URL", ""),
		RedisAddr:              getStr("REDIS_ADDR", "localhost:6379"),
		RedisPassword:          getStr("REDIS_PASSWORD", ""),
		RedisDB:                redisDB,
		AuthBootstrapEmail:     getStr("AUTH_BOOTSTRAP_EMAIL", ""),
		AuthBootstrapPassword:  getStr("AUTH_BOOTSTRAP_PASSWORD", ""),
		AuthSessionTTL:         sessionTTL,
		AuthCookieSecure:       cookieSecure,
		AuthLoginRatePerMin:    loginRate,
		APIRatePerMin:          apiRate,
		ResumeStorageDir:       getStr("RESUME_STORAGE_DIR", "./data/resumes"),
		MaxResumeSizeBytes:     maxResumeBytes,
		ObjectStorageProvider:  strings.ToLower(getStr("OBJECT_STORAGE_PROVIDER", "local")),
		S3Endpoint:             strings.TrimRight(getStr("S3_ENDPOINT", ""), "/"),
		S3Bucket:               getStr("S3_BUCKET", "internpilot-resumes"),
		S3AccessKey:            getStr("S3_ACCESS_KEY", ""),
		S3SecretKey:            getStr("S3_SECRET_KEY", ""),
		S3UseSSL:               s3UseSSL,
		LLMProvider:            strings.ToLower(getStr("LLM_PROVIDER", "mock")),
		LLMAPIKey:              getStr("LLM_API_KEY", ""),
		LLMModel:               getStr("LLM_MODEL", "gpt-4o-mini"),
		LLMBaseURL:             getStr("LLM_BASE_URL", ""),
		LLMTimeout:             llmTimeout,
		LLMMaxRetries:          llmRetries,
		BrowserWorkerURL:       strings.TrimRight(getStr("BROWSER_WORKER_URL", "http://localhost:9090"), "/"),
		BrowserWorkerSecret:    getStr("BROWSER_WORKER_SECRET", ""),
		BrowserWorkerTimeout:   browserTimeout,
		AllowLocalTestFixtures: allowFixtures,
		WorkerConcurrency:      workerConcurrency,
		LogLevel:               strings.ToLower(getStr("LOG_LEVEL", "info")),
	}

	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Validate enforces invariants across configuration fields.
func (c Config) Validate() error {
	switch c.AppEnv {
	case "development", "production", "test":
	default:
		return fmt.Errorf("unsupported APP_ENV %q", c.AppEnv)
	}
	if c.RequestTimeout <= 0 || c.ShutdownTimeout <= 0 {
		return fmt.Errorf("timeouts must be positive")
	}
	if c.AuthSessionTTL <= 0 {
		return fmt.Errorf("AUTH_SESSION_TTL must be positive")
	}
	if c.MaxResumeSizeBytes <= 0 || c.MaxResumeSizeBytes > 50*1024*1024 {
		return fmt.Errorf("MAX_RESUME_SIZE_BYTES must be between 1 and 50MiB")
	}
	switch c.LLMProvider {
	case "mock", "openai", "gemini":
	default:
		return fmt.Errorf("unsupported LLM_PROVIDER %q", c.LLMProvider)
	}
	if c.LLMProvider != "mock" && c.LLMAPIKey == "" {
		return fmt.Errorf("LLM_API_KEY is required when LLM_PROVIDER=%s", c.LLMProvider)
	}
	if c.LLMTimeout <= 0 {
		return fmt.Errorf("LLM_TIMEOUT must be positive")
	}
	if c.LLMMaxRetries < 0 || c.LLMMaxRetries > 5 {
		return fmt.Errorf("LLM_MAX_RETRIES must be between 0 and 5")
	}
	if c.BrowserWorkerTimeout <= 0 {
		return fmt.Errorf("BROWSER_WORKER_TIMEOUT must be positive")
	}
	if c.WorkerConcurrency <= 0 {
		return fmt.Errorf("WORKER_CONCURRENCY must be positive")
	}
	if c.AuthLoginRatePerMin <= 0 || c.APIRatePerMin <= 0 {
		return fmt.Errorf("rate limits must be positive")
	}
	return nil
}
