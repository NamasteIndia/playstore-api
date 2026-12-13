package main

import (
	"context"
	"log"
	"playstore-api/internal/api"
	"playstore-api/internal/cache"
	"playstore-api/internal/config"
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
	if err := api.Serve(cfg, h); err != nil {
		log.Fatalf("server exited: %v", err)
	}
}
