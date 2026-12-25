package config

import (
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

const (
	// Long enough to keep the number of Google lookups low, short enough that a new version shows up the same day.
	defaultCacheTTL             = 6 * time.Hour
	defaultNegativeCacheTTL     = 15 * time.Minute
	defaultRateLimitGlobalRPS   = 12
	defaultRateLimitGlobalBurst = 20
	defaultRateLimitIPRPS       = 1
	defaultRateLimitIPBurst     = 5
	defaultDownloadDailyLimit   = 10
)

type Config struct {
	RedisAddress         string
	ServerPort           string
	MetricsPort          string
	GinMode              string
	DefaultGeoLocation   string
	CacheTTL             time.Duration
	NegativeCacheTTL     time.Duration
	RateLimitEnabled     bool
	RateLimitGlobalRPS   int
	RateLimitGlobalBurst int
	RateLimitIPRPS       int
	RateLimitIPBurst     int
	StatsTokenHash       string

	// APIKey: callers that send it (header X-API-Key) skip the per-IP limit.
	// The rate limit is on by default only when a key is set, so an open
	// instance stays open (RATE_LIMIT_ENABLED overrides either way).
	APIKey string
	// BehindCloudflare: CF-Connecting-IP can be trusted (always true on Koyeb).
	BehindCloudflare bool

	// Spare Google accounts for Play's device API, asked when no store page
	// gives a version number. The first is PLAY_DEVICE_EMAIL /
	// PLAY_DEVICE_AAS_TOKEN; backups, asked only when the ones before find
	// nothing, are the same names with _2 up to _5.
	PlayDeviceAccounts []PlayDeviceAccount
	// Android version the device reports: 16 (default) or 14.
	PlayDeviceAndroid int

	// The account GET /apks downloads with (PLAY_DOWNLOAD_EMAIL /
	// PLAY_DOWNLOAD_AAS_TOKEN). Kept apart from the ones above, and never
	// filled in from them, so a ban for downloading can't stop version checks.
	PlayDownloadAccount *PlayDeviceAccount
	// Most GET /apks lookups in 24 hours, so a bug or a leaked key can't
	// make that account look like a scraper.
	PlayDownloadDailyLimit int
}

// PlayDeviceAccount is one spare Google account: its email and AAS token.
type PlayDeviceAccount struct {
	Email, AASToken string
}

const maxPlayDeviceAccounts = 5

func playDeviceAndroid() int {
	switch v := os.Getenv("PLAY_DEVICE_ANDROID"); v {
	case "", "16":
		return 16
	case "14":
		return 14
	default:
		log.Printf("PLAY_DEVICE_ANDROID=%q is not 14 or 16; using 16", v)
		return 16
	}
}

func playDeviceAccounts() []PlayDeviceAccount {
	var out []PlayDeviceAccount
	for i := 1; i <= maxPlayDeviceAccounts; i++ {
		suffix := ""
		if i > 1 {
			suffix = "_" + strconv.Itoa(i)
		}
		email, token := os.Getenv("PLAY_DEVICE_EMAIL"+suffix), os.Getenv("PLAY_DEVICE_AAS_TOKEN"+suffix)
		if email == "" && token == "" {
			continue
		}
		if email == "" || token == "" {
			log.Printf("PLAY_DEVICE_EMAIL%[1]s and PLAY_DEVICE_AAS_TOKEN%[1]s must both be set; skipping that account", suffix)
			continue
		}
		out = append(out, PlayDeviceAccount{Email: email, AASToken: token})
	}
	return out
}

func playDownloadAccount() *PlayDeviceAccount {
	email, token := os.Getenv("PLAY_DOWNLOAD_EMAIL"), os.Getenv("PLAY_DOWNLOAD_AAS_TOKEN")
	if email == "" && token == "" {
		return nil
	}
	if email == "" || token == "" {
		log.Printf("PLAY_DOWNLOAD_EMAIL and PLAY_DOWNLOAD_AAS_TOKEN must both be set; /apks stays off")
		return nil
	}
	return &PlayDeviceAccount{Email: email, AASToken: token}
}

// redisAddress returns REDIS_URL (a redis:// or rediss:// URL, e.g. Upstash)
// or REDIS_ADDRESS (host:port). Empty means no Redis: an in-memory cache is used.
func redisAddress() string {
	if u := os.Getenv("REDIS_URL"); u != "" {
		return u
	}
	return os.Getenv("REDIS_ADDRESS")
}

// envDuration reads a Go duration string from the environment, falling back
// to def on absence or a parse error.
func envDuration(name string, def time.Duration) time.Duration {
	raw := os.Getenv(name)
	if raw == "" {
		return def
	}
	parsed, err := time.ParseDuration(raw)
	if err != nil {
		log.Printf("invalid %s %q, falling back to %s: %v", name, raw, def, err)
		return def
	}
	return parsed
}

// envInt reads a positive integer from the environment, falling back to def
// on absence, a parse error, or a non-positive value.
func envInt(name string, def int) int {
	raw := os.Getenv(name)
	if raw == "" {
		return def
	}
	parsed, err := strconv.Atoi(raw)
	if err != nil || parsed <= 0 {
		log.Printf("invalid %s %q, falling back to %d", name, raw, def)
		return def
	}
	return parsed
}

// envBool reads a boolean from the environment, falling back to def on
// absence or a parse error.
func envBool(name string, def bool) bool {
	raw := os.Getenv(name)
	if raw == "" {
		return def
	}
	parsed, err := strconv.ParseBool(raw)
	if err != nil {
		log.Printf("invalid %s %q, falling back to %t", name, raw, def)
		return def
	}
	return parsed
}

func LoadEnv() *Config {
	_ = godotenv.Load()

	// PORT is what Koyeb (and most PaaS hosts) inject; SERVER_PORT wins when both are set.
	serverPort := os.Getenv("SERVER_PORT")
	if serverPort == "" {
		serverPort = os.Getenv("PORT")
	}
	if serverPort == "" {
		serverPort = "5003"
	}

	// METRICS_PORT=off disables the Prometheus listener (a PaaS exposes one port only).
	metricsPort := os.Getenv("METRICS_PORT")
	if metricsPort == "" {
		metricsPort = "5004"
	}

	// Empty (the default) or GLOBAL: ask the store page with no country.
	defaultGL := strings.ToUpper(strings.TrimSpace(os.Getenv("DEFAULT_GL")))
	if defaultGL == "GLOBAL" {
		defaultGL = ""
	}

	apiKey := strings.TrimSpace(os.Getenv("API_KEY"))

	return &Config{
		APIKey:                 apiKey,
		BehindCloudflare:       os.Getenv("KOYEB_APP_NAME") != "",
		PlayDeviceAccounts:     playDeviceAccounts(),
		PlayDeviceAndroid:      playDeviceAndroid(),
		PlayDownloadAccount:    playDownloadAccount(),
		PlayDownloadDailyLimit: envInt("PLAY_DOWNLOAD_DAILY_LIMIT", defaultDownloadDailyLimit),
		GinMode:                os.Getenv("GIN_MODE"),
		RedisAddress:           redisAddress(),
		ServerPort:             serverPort,
		MetricsPort:            metricsPort,
		DefaultGeoLocation:     defaultGL,
		CacheTTL:               envDuration("CACHE_TTL", defaultCacheTTL),
		NegativeCacheTTL:       envDuration("NEGATIVE_CACHE_TTL", defaultNegativeCacheTTL),
		RateLimitEnabled:       envBool("RATE_LIMIT_ENABLED", apiKey != ""),
		RateLimitGlobalRPS:     envInt("RATE_LIMIT_GLOBAL_RPS", defaultRateLimitGlobalRPS),
		RateLimitGlobalBurst:   envInt("RATE_LIMIT_GLOBAL_BURST", defaultRateLimitGlobalBurst),
		RateLimitIPRPS:         envInt("RATE_LIMIT_IP_RPS", defaultRateLimitIPRPS),
		RateLimitIPBurst:       envInt("RATE_LIMIT_IP_BURST", defaultRateLimitIPBurst),
		StatsTokenHash:         os.Getenv("STATS_TOKEN_HASH"),
	}
}
