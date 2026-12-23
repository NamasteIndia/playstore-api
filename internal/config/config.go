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
	defaultCacheTTL = 6 * time.Hour
	// Requests a minute per address for callers without the API key.
	defaultRateLimit = 30
)

type Config struct {
	RedisAddress       string
	ServerPort         string
	MetricsPort        string
	GinMode            string
	DefaultGeoLocation string
	CacheTTL           time.Duration

	// APIKey, when set, turns on the rate limit: callers that send it (header
	// X-API-Key) are not limited, everyone else gets RateLimit requests a minute.
	APIKey    string
	RateLimit int
	// BehindCloudflare: CF-Connecting-IP can be trusted (always true on Koyeb).
	BehindCloudflare bool

	// Spare Google accounts for Play's device API, which then supplies every
	// app's version. The first is PLAY_DEVICE_EMAIL / PLAY_DEVICE_AAS_TOKEN;
	// backups, asked only when the ones before find nothing, are the same
	// names with _2 up to _5. None set: versions come from the web page.
	PlayDeviceAccounts []PlayDeviceAccount
	// Android version the device reports: 16 (default) or 14.
	PlayDeviceAndroid int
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

	defaultGL := os.Getenv("DEFAULT_GL")
	if defaultGL == "" {
		defaultGL = "US"
	}

	cacheTTL := defaultCacheTTL
	if raw := os.Getenv("CACHE_TTL"); raw != "" {
		parsed, err := time.ParseDuration(raw)
		if err != nil {
			log.Printf("invalid CACHE_TTL %q, falling back to %s: %v", raw, defaultCacheTTL, err)
		} else {
			cacheTTL = parsed
		}
	}

	rateLimit := defaultRateLimit
	if raw := os.Getenv("RATE_LIMIT_PER_MINUTE"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			rateLimit = n
		} else {
			log.Printf("invalid RATE_LIMIT_PER_MINUTE %q, falling back to %d", raw, defaultRateLimit)
		}
	}

	return &Config{
		APIKey:             strings.TrimSpace(os.Getenv("API_KEY")),
		RateLimit:          rateLimit,
		BehindCloudflare:   os.Getenv("KOYEB_APP_NAME") != "",
		GinMode:            os.Getenv("GIN_MODE"),
		RedisAddress:       redisAddress(),
		ServerPort:         serverPort,
		MetricsPort:        metricsPort,
		DefaultGeoLocation: defaultGL,
		CacheTTL:           cacheTTL,
		PlayDeviceAccounts: playDeviceAccounts(),
		PlayDeviceAndroid:  playDeviceAndroid(),
	}
}

// redisAddress returns REDIS_URL (a redis:// or rediss:// URL, e.g. Upstash)
// or REDIS_ADDRESS (host:port). Empty means no Redis: an in-memory cache is used.
func redisAddress() string {
	if u := os.Getenv("REDIS_URL"); u != "" {
		return u
	}
	return os.Getenv("REDIS_ADDRESS")
}
