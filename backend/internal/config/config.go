package config

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	AppEnv                string
	HTTPPort              string
	CORSAllowedOrigins    []string
	DatabaseURL           string
	SessionTTL            time.Duration
	CookieSecure          bool
	PublicRateLimitPerMin int
	LoginRateLimitPerMin  int
	LogLevel              string

	// Public & Duitku Sandbox / Production
	PublicBaseURL       string
	FrontendBaseURL     string
	DuitkuEnv           string
	DuitkuMockMode      bool
	DuitkuMerchantCode  string
	DuitkuAPIKey        string
	DuitkuPaymentMethod string
	DuitkuCallbackURL   string
	DuitkuReturnURL     string
}

func Load() Config {
	loadDotEnv(".env")
	loadDotEnv("backend/.env")

	originsRaw := getEnv("CORS_ALLOWED_ORIGINS", "http://localhost:5173,http://127.0.0.1:5173")
	var origins []string
	for _, o := range strings.Split(originsRaw, ",") {
		if trimmed := strings.TrimSpace(o); trimmed != "" {
			origins = append(origins, trimmed)
		}
	}

	publicBase := strings.TrimRight(getEnv("PUBLIC_BASE_URL", "http://localhost:8080"), "/")
	frontendBase := strings.TrimRight(getEnv("FRONTEND_BASE_URL", "http://localhost:5173"), "/")
	callbackURL := getEnv("DUITKU_CALLBACK_URL", "")
	if callbackURL == "" {
		callbackURL = publicBase + "/api/v1/webhooks/duitku"
	}
	returnURL := getEnv("DUITKU_RETURN_URL", "")
	if returnURL == "" {
		returnURL = frontendBase
	}

	merchantCode := getEnv("DUITKU_MERCHANT_CODE", "")
	apiKey := getEnv("DUITKU_API_KEY", "")
	// Default to mock mode in sandbox if credentials are not configured yet
	mockDefault := merchantCode == "" || apiKey == ""

	return Config{
		AppEnv:                getEnv("APP_ENV", "development"),
		HTTPPort:              getEnv("PORT", getEnv("HTTP_PORT", "8080")),
		CORSAllowedOrigins:    origins,
		DatabaseURL:           getEnv("DATABASE_URL", "postgres://postgres:postgres@localhost:5432/warkoporder?sslmode=disable"),
		SessionTTL:            time.Duration(getEnvInt("SESSION_TTL_HOURS", 12)) * time.Hour,
		CookieSecure:          getEnvBool("COOKIE_SECURE", false),
		PublicRateLimitPerMin: getEnvInt("PUBLIC_RATE_LIMIT_PER_MIN", 60),
		LoginRateLimitPerMin:  getEnvInt("LOGIN_RATE_LIMIT_PER_MIN", 10),
		LogLevel:              getEnv("LOG_LEVEL", "info"),
		PublicBaseURL:         publicBase,
		FrontendBaseURL:       frontendBase,
		DuitkuEnv:             strings.ToLower(getEnv("DUITKU_ENV", "sandbox")),
		DuitkuMockMode:        getEnvBool("DUITKU_MOCK_MODE", mockDefault),
		DuitkuMerchantCode:    merchantCode,
		DuitkuAPIKey:          apiKey,
		DuitkuPaymentMethod:   getEnv("DUITKU_PAYMENT_METHOD", "SP"),
		DuitkuCallbackURL:     callbackURL,
		DuitkuReturnURL:       returnURL,
	}
}

func loadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.Trim(strings.TrimSpace(v), `"'`)
		if _, exists := os.LookupEnv(k); !exists {
			_ = os.Setenv(k, v)
		}
	}
}

func getEnv(key, fallback string) string {
	if val, ok := os.LookupEnv(key); ok && strings.TrimSpace(val) != "" {
		return strings.TrimSpace(val)
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	val, ok := os.LookupEnv(key)
	if !ok {
		return fallback
	}
	parsed, err := strconv.Atoi(strings.TrimSpace(val))
	if err != nil {
		return fallback
	}
	return parsed
}

func getEnvBool(key string, fallback bool) bool {
	val, ok := os.LookupEnv(key)
	if !ok {
		return fallback
	}
	parsed, err := strconv.ParseBool(strings.TrimSpace(val))
	if err != nil {
		return fallback
	}
	return parsed
}
