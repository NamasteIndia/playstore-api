package config

import (
	"log"
	"os"
	"time"

	"github.com/joho/godotenv"
)

const defaultCacheTTL = 24 * time.Hour

type Config struct {
	RedisAddress       string
	ServerPort         string
	MetricsPort        string
	GinMode            string
	DefaultGeoLocation string
	CacheTTL           time.Duration

	// A spare Google account for Play's device API, used only when the web
	// page says "Varies with device". Both empty: the fallback is off.
	PlayDeviceEmail    string
	PlayDeviceAASToken string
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

	return &Config{
		GinMode:            os.Getenv("GIN_MODE"),
		RedisAddress:       redisAddress(),
		ServerPort:         serverPort,
		MetricsPort:        metricsPort,
		DefaultGeoLocation: defaultGL,
		CacheTTL:           cacheTTL,
		PlayDeviceEmail:    os.Getenv("PLAY_DEVICE_EMAIL"),
		PlayDeviceAASToken: os.Getenv("PLAY_DEVICE_AAS_TOKEN"),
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
