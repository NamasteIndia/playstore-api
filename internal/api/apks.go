package api

import (
	"context"
	"errors"
	"log"
	"net/http"
	"playstore-api/internal/playdevice"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

// A first call signs in two devices, four round trips each. Stays below the
// server's 60 s write timeout.
const apksTimeout = 50 * time.Second

// APKSource returns download links for a free app's original APKs.
type APKSource interface {
	APKs(ctx context.Context, packageID string) (playdevice.APKs, error)
}

// dailyBudget counts uses in the last 24 hours. It starts empty on a restart.
type dailyBudget struct {
	mu   sync.Mutex
	used []time.Time
}

func (b *dailyBudget) take(limit int, now time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	for len(b.used) > 0 && now.Sub(b.used[0]) >= 24*time.Hour {
		b.used = b.used[1:]
	}
	if len(b.used) >= limit {
		return false
	}
	b.used = append(b.used, now)
	return true
}

// GetAPKs answers GET /apks?id=<pkg>. Every call spends a spare Google
// account's goodwill, so unlike the other routes it always needs the API key.
// The links expire and are bound to the account, so nothing is cached.
func (h *Handler) GetAPKs(c *gin.Context) {
	if h.APKs == nil || h.Config.APIKey == "" {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "apk links are off on this server"})
		return
	}
	if !sameKey(c.GetHeader("X-API-Key"), h.Config.APIKey) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "missing or wrong X-API-Key"})
		return
	}
	packageID := c.Query("id")
	if !packageIDPattern.MatchString(packageID) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "'id' must be a package name"})
		return
	}
	if !h.apksBudget.take(h.Config.PlayDownloadDailyLimit, time.Now()) {
		c.JSON(http.StatusTooManyRequests, gin.H{"error": "daily download limit reached"})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), apksTimeout)
	defer cancel()
	res, err := h.APKs.APKs(ctx, packageID)
	switch {
	case errors.Is(err, playdevice.ErrNotFree):
		c.JSON(http.StatusForbidden, gin.H{"error": "not a free app"})
	case errors.Is(err, playdevice.ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "Google Play has no such app for this account"})
	case errors.Is(err, playdevice.ErrLimited):
		log.Printf("apk links for %q: %s", packageID, err)
		c.JSON(http.StatusBadGateway, gin.H{"error": "Google is limiting the download account, try again in a few hours"})
	case err != nil:
		log.Printf("apk links for %q: %s", packageID, err)
		c.JSON(http.StatusBadGateway, gin.H{"error": "Google Play lookup failed, see the server log"})
	default:
		c.Header("Cache-Control", "no-store")
		c.Render(http.StatusOK, verbatimJSON{res})
	}
}
