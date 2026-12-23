package config

import (
	"testing"
	"time"
)

func TestLoadEnvDefaults(t *testing.T) {
	cfg := LoadEnv()
	if cfg.CacheTTL != 6*time.Hour {
		t.Errorf("CacheTTL default: got %s want 6h", cfg.CacheTTL)
	}
	if cfg.NegativeCacheTTL != 15*time.Minute {
		t.Errorf("NegativeCacheTTL default: got %s want 15m", cfg.NegativeCacheTTL)
	}
	if cfg.RateLimitEnabled {
		t.Error("RateLimitEnabled default with no API_KEY: got true want false")
	}
	if cfg.RateLimitGlobalRPS != 12 || cfg.RateLimitGlobalBurst != 20 {
		t.Errorf("global rate limit default: got %d/%d want 12/20",
			cfg.RateLimitGlobalRPS, cfg.RateLimitGlobalBurst)
	}
	if cfg.RateLimitIPRPS != 1 || cfg.RateLimitIPBurst != 5 {
		t.Errorf("per-IP rate limit default: got %d/%d want 1/5",
			cfg.RateLimitIPRPS, cfg.RateLimitIPBurst)
	}
}

func TestLoadEnvOverrides(t *testing.T) {
	t.Setenv("CACHE_TTL", "48h")
	t.Setenv("NEGATIVE_CACHE_TTL", "10m")
	t.Setenv("RATE_LIMIT_ENABLED", "false")
	t.Setenv("RATE_LIMIT_GLOBAL_RPS", "30")
	t.Setenv("RATE_LIMIT_GLOBAL_BURST", "60")
	t.Setenv("RATE_LIMIT_IP_RPS", "2")
	t.Setenv("RATE_LIMIT_IP_BURST", "10")

	cfg := LoadEnv()
	if cfg.CacheTTL != 48*time.Hour {
		t.Errorf("CACHE_TTL: got %s want 48h", cfg.CacheTTL)
	}
	if cfg.NegativeCacheTTL != 10*time.Minute {
		t.Errorf("NEGATIVE_CACHE_TTL: got %s want 10m", cfg.NegativeCacheTTL)
	}
	if cfg.RateLimitEnabled {
		t.Error("RATE_LIMIT_ENABLED=false: got true")
	}
	if cfg.RateLimitGlobalRPS != 30 || cfg.RateLimitGlobalBurst != 60 {
		t.Errorf("global: got %d/%d want 30/60", cfg.RateLimitGlobalRPS, cfg.RateLimitGlobalBurst)
	}
	if cfg.RateLimitIPRPS != 2 || cfg.RateLimitIPBurst != 10 {
		t.Errorf("per-IP: got %d/%d want 2/10", cfg.RateLimitIPRPS, cfg.RateLimitIPBurst)
	}
}

func TestLoadEnvInvalidValuesFallBack(t *testing.T) {
	t.Setenv("CACHE_TTL", "abc")
	t.Setenv("NEGATIVE_CACHE_TTL", "xyz")
	t.Setenv("RATE_LIMIT_ENABLED", "maybe")
	t.Setenv("RATE_LIMIT_GLOBAL_RPS", "lots")
	t.Setenv("RATE_LIMIT_GLOBAL_BURST", "-5")
	t.Setenv("RATE_LIMIT_IP_RPS", "0")

	cfg := LoadEnv()
	if cfg.CacheTTL != 6*time.Hour {
		t.Errorf("invalid CACHE_TTL: got %s want 6h fallback", cfg.CacheTTL)
	}
	if cfg.NegativeCacheTTL != 15*time.Minute {
		t.Errorf("invalid NEGATIVE_CACHE_TTL: got %s want 15m fallback", cfg.NegativeCacheTTL)
	}
	if cfg.RateLimitEnabled {
		t.Error("invalid RATE_LIMIT_ENABLED with no API_KEY: expected false fallback")
	}
	if cfg.RateLimitGlobalRPS != 12 || cfg.RateLimitGlobalBurst != 20 {
		t.Errorf("invalid global values: got %d/%d want 12/20 fallback",
			cfg.RateLimitGlobalRPS, cfg.RateLimitGlobalBurst)
	}
	if cfg.RateLimitIPRPS != 1 {
		t.Errorf("zero RATE_LIMIT_IP_RPS: got %d want 1 fallback", cfg.RateLimitIPRPS)
	}
}

func TestRateLimitOnByDefaultWithAPIKey(t *testing.T) {
	t.Setenv("API_KEY", " secret ")
	cfg := LoadEnv()
	if !cfg.RateLimitEnabled || cfg.APIKey != "secret" {
		t.Errorf("with API_KEY: enabled %t, key %q", cfg.RateLimitEnabled, cfg.APIKey)
	}
}

func TestPlayDeviceAccountsInOrder(t *testing.T) {
	t.Setenv("PLAY_DEVICE_EMAIL", "in@example.com")
	t.Setenv("PLAY_DEVICE_AAS_TOKEN", "aas_et/in")
	t.Setenv("PLAY_DEVICE_EMAIL_2", "half@example.com") // no token: skipped
	t.Setenv("PLAY_DEVICE_EMAIL_3", "us@example.com")
	t.Setenv("PLAY_DEVICE_AAS_TOKEN_3", "aas_et/us")
	got := playDeviceAccounts()
	want := []PlayDeviceAccount{{"in@example.com", "aas_et/in"}, {"us@example.com", "aas_et/us"}}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestDefaultGLIsGlobal(t *testing.T) {
	if gl := LoadEnv().DefaultGeoLocation; gl != "" {
		t.Errorf("default: %q, want global (empty)", gl)
	}
	t.Setenv("DEFAULT_GL", "global")
	if gl := LoadEnv().DefaultGeoLocation; gl != "" {
		t.Errorf("GLOBAL: %q", gl)
	}
	t.Setenv("DEFAULT_GL", "in")
	if gl := LoadEnv().DefaultGeoLocation; gl != "IN" {
		t.Errorf("in: %q", gl)
	}
}
