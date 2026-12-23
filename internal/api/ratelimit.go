package api

import (
	"crypto/sha256"
	"crypto/subtle"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	rateWindow = time.Minute
	// Upper bound on remembered addresses, so a flood of them can't grow the map without end.
	maxRateClients = 10000
)

// rateLimiter counts requests per client in fixed one-minute windows.
type rateLimiter struct {
	mu      sync.Mutex
	limit   int
	started time.Time
	counts  map[string]int
	now     func() time.Time
}

func newRateLimiter(limit int) *rateLimiter {
	return &rateLimiter{limit: limit, counts: map[string]int{}, now: time.Now}
}

// allow counts one request. When it is over the limit it also returns how long until the next window.
func (l *rateLimiter) allow(client string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if now.Sub(l.started) >= rateWindow {
		l.started, l.counts = now, map[string]int{}
	}
	if _, known := l.counts[client]; !known && len(l.counts) >= maxRateClients {
		client = "other" // everyone who no longer fits shares one count
	}
	l.counts[client]++
	return l.counts[client] <= l.limit, rateWindow - now.Sub(l.started)
}

func sameKey(got, want string) bool {
	a, b := sha256.Sum256([]byte(got)), sha256.Sum256([]byte(want))
	return subtle.ConstantTimeCompare(a[:], b[:]) == 1
}

// clientAddress is the caller's address as our own proxy saw it. Callers can send any X-Forwarded-For, so only the
// last entry (added by the nearest proxy) counts. CF-Connecting-IP is used only where Cloudflare always sets it.
func clientAddress(c *gin.Context, behindCloudflare bool) string {
	if behindCloudflare {
		if ip := strings.TrimSpace(c.GetHeader("CF-Connecting-IP")); ip != "" {
			return ip
		}
	}
	if entries := strings.Split(strings.Join(c.Request.Header.Values("X-Forwarded-For"), ","), ","); len(entries) > 0 {
		if ip := strings.TrimSpace(entries[len(entries)-1]); ip != "" {
			return ip
		}
	}
	return c.RemoteIP()
}

// RateLimitMiddleware lets callers with the key (header X-API-Key) through and limits everyone else per address.
// With no key configured it does nothing: the API stays open, as before.
func RateLimitMiddleware(key string, limit int, behindCloudflare bool) gin.HandlerFunc {
	limiter := newRateLimiter(limit)
	return func(c *gin.Context) {
		if key == "" || sameKey(c.GetHeader("X-API-Key"), key) {
			return
		}
		ok, wait := limiter.allow(clientAddress(c, behindCloudflare))
		if ok {
			return
		}
		c.Header("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
		c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"error": "too many requests, slow down"})
	}
}
