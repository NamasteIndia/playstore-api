package api

import (
	"fmt"
	"log"
	"playstore-api/internal/config"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"

	"github.com/prometheus/client_golang/prometheus/promhttp"
)

func NewRouter(h *Handler) *gin.Engine {
	gin.SetMode(h.Config.GinMode)
	router := gin.Default()
	router.Use(cors.Default())
	router.Use(GinMetricsMiddleware())

	if p := h.Config.MetricsPort; p != "" && p != "off" && p != "0" {
		metricsRouter := gin.New()
		metricsRouter.GET("/metrics", gin.WrapH(promhttp.Handler()))
		log.Printf("metrics server starting at :%s", p)
		go metricsRouter.Run(fmt.Sprintf(":%s", p))
	}

	router.GET("/", h.GetREADME)
	router.GET("/favicon.ico", h.GetFavicon)
	router.GET("/favicon.svg", h.GetFaviconSVG)
	router.GET("/apple-touch-icon.png", h.GetAppleTouchIcon)
	router.GET("/og-cover.png", h.GetOGCover)
	// Liveness probe for Koyeb / load balancers: answers without touching
	// the cache or Play Store. Registered before /:key so it is not a field lookup.
	router.GET("/healthz", func(c *gin.Context) { c.JSON(200, gin.H{"status": "ok"}) })
	router.GET("/json", h.GetAllData)
	router.GET("/:key", h.GetDataByKey)

	return router
}

func Serve(cfg *config.Config, h *Handler) error {
	router := NewRouter(h)
	log.Printf("server starting at :%s", cfg.ServerPort)
	return router.Run(fmt.Sprintf(":%s", cfg.ServerPort))
}
