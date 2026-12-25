package api

import (
	"fmt"
	"log"
	"net/http"
	"playstore-api/internal/config"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"

	"github.com/prometheus/client_golang/prometheus/promhttp"
)

func NewRouter(h *Handler) *gin.Engine {
	gin.SetMode(h.Config.GinMode)
	router := gin.Default()
	router.Use(cors.Default())
	router.Use(GinMetricsMiddleware())
	router.Use(RateLimitMiddleware(h.lim))

	if p := h.Config.MetricsPort; p != "" && p != "off" && p != "0" {
		metricsRouter := gin.New()
		metricsRouter.GET("/metrics", gin.WrapH(promhttp.Handler()))
		log.Printf("metrics server starting at :%s", p)
		go func() {
			if err := newServer(p, metricsRouter).ListenAndServe(); err != nil {
				log.Printf("metrics server stopped: %v", err)
			}
		}()
	}

	router.GET("/", h.GetREADME)
	router.GET("/favicon.ico", h.GetFavicon)
	router.GET("/favicon.svg", h.GetFaviconSVG)
	router.GET("/apple-touch-icon.png", h.GetAppleTouchIcon)
	router.GET("/og-cover.png", h.GetOGCover)
	// Liveness probe for Koyeb / load balancers: answers without touching
	// the cache or Play Store. Registered before /:key so it is not a field lookup.
	router.GET("/healthz", func(c *gin.Context) { c.JSON(200, gin.H{"status": "ok"}) })
	router.GET("/stats", h.GetStats)
	router.POST("/stats", h.PostStats)
	router.GET("/stats/badge/:metric", h.GetStatsBadge)
	router.GET("/json", h.GetAllData)
	router.GET("/apks", h.GetAPKs)
	router.GET("/:key", h.GetDataByKey)

	return router
}

// newServer sets the timeouts net/http leaves off, so slow or silent clients can't hold connections open for ever.
// Writing gets the longest: a cold lookup waits for Google Play first.
func newServer(port string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              fmt.Sprintf(":%s", port),
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    64 << 10,
	}
}

func Serve(cfg *config.Config, h *Handler) error {
	router := NewRouter(h)
	log.Printf("server starting at :%s", cfg.ServerPort)
	return newServer(cfg.ServerPort, router).ListenAndServe()
}
