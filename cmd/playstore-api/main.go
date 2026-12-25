package main

import (
	"context"
	"log"
	"playstore-api/internal/api"
	"playstore-api/internal/cache"
	"playstore-api/internal/config"
	"playstore-api/internal/playdevice"
	"playstore-api/internal/scraper"
)

func main() {
	cfg := config.LoadEnv()

	// init cache: Redis when configured, otherwise an in-process cache (single
	// instance hosts such as Koyeb need no extra service).
	var c cache.Cache
	if cfg.RedisAddress != "" {
		redisCache, err := cache.NewRedisCache(context.Background(), cfg.RedisAddress)
		if err != nil {
			log.Fatalf("failed to create redis cache: %v", err)
		}
		c = redisCache
		log.Printf("cache: redis")
	} else {
		c = cache.NewMemoryCache()
		log.Printf("cache: in-memory (set REDIS_URL or REDIS_ADDRESS to use redis)")
	}
	defer c.Close()

	s := scraper.NewPlaystoreScraper()
	h := api.NewHandler(s, c, cfg)
	if n := len(cfg.PlayDeviceAccounts); n > 0 {
		var chain playdevice.Chain
		for _, a := range cfg.PlayDeviceAccounts {
			chain = append(chain, playdevice.New(a.Email, a.AASToken, cfg.DefaultGeoLocation, cfg.PlayDeviceAndroid))
		}
		h.Device = chain
		log.Printf("play device versions: on, every version is asked as a Pixel 8 on Android %d would (%d account(s), tried in order)", cfg.PlayDeviceAndroid, n)
	} else {
		log.Printf("play device versions: off, versions come from the web page (set PLAY_DEVICE_EMAIL and PLAY_DEVICE_AAS_TOKEN to turn it on)")
	}
	switch a := cfg.PlayDownloadAccount; {
	case a == nil:
		log.Printf("apk links: off (set PLAY_DOWNLOAD_EMAIL and PLAY_DOWNLOAD_AAS_TOKEN to turn GET /apks on)")
	case cfg.APIKey == "":
		log.Printf("apk links: off, GET /apks needs API_KEY to be set as well")
	default:
		h.APKs = playdevice.NewDownloader(a.Email, a.AASToken, cfg.DefaultGeoLocation, cfg.PlayDeviceAndroid)
		log.Printf("apk links: on, GET /apks answers callers with the API key")
	}
	if err := api.Serve(cfg, h); err != nil {
		log.Fatalf("server exited: %v", err)
	}
}
