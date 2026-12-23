package api

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

func limitedRouter(key string, limit int, cloudflare bool) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/json", RateLimitMiddleware(key, limit, cloudflare), func(c *gin.Context) { c.Status(http.StatusOK) })
	return r
}

func call(r *gin.Engine, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/json", nil)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestNoKeyConfiguredMeansNoLimit(t *testing.T) {
	r := limitedRouter("", 1, false)
	for i := 0; i < 5; i++ {
		assert.Equal(t, http.StatusOK, call(r, nil).Code)
	}
}

func TestCallersWithoutTheKeyAreLimited(t *testing.T) {
	r := limitedRouter("secret", 2, false)
	assert.Equal(t, http.StatusOK, call(r, nil).Code)
	assert.Equal(t, http.StatusOK, call(r, map[string]string{"X-API-Key": "wrong"}).Code)
	w := call(r, nil)
	assert.Equal(t, http.StatusTooManyRequests, w.Code)
	assert.NotEmpty(t, w.Header().Get("Retry-After"))
	for i := 0; i < 5; i++ {
		assert.Equal(t, http.StatusOK, call(r, map[string]string{"X-API-Key": "secret"}).Code)
	}
}

func TestMadeUpAddressesDoNotGetAroundTheLimit(t *testing.T) {
	r := limitedRouter("secret", 1, false)
	assert.Equal(t, http.StatusOK, call(r, map[string]string{"X-Forwarded-For": "1.1.1.1, 9.9.9.9"}).Code)
	assert.Equal(t, http.StatusTooManyRequests,
		call(r, map[string]string{"X-Forwarded-For": "2.2.2.2, 9.9.9.9", "CF-Connecting-IP": "3.3.3.3"}).Code)
	assert.Equal(t, http.StatusOK, call(r, map[string]string{"X-Forwarded-For": "8.8.8.8"}).Code)

	cf := limitedRouter("secret", 1, true)
	assert.Equal(t, http.StatusOK, call(cf, map[string]string{"CF-Connecting-IP": "3.3.3.3"}).Code)
	assert.Equal(t, http.StatusOK, call(cf, map[string]string{"CF-Connecting-IP": "4.4.4.4"}).Code)
}

func TestLimitStartsOverEachMinuteAndStaysBounded(t *testing.T) {
	now := time.Now()
	l := newRateLimiter(1)
	l.now = func() time.Time { return now }
	ok, _ := l.allow("a")
	assert.True(t, ok)
	ok, wait := l.allow("a")
	assert.False(t, ok)
	assert.Equal(t, rateWindow, wait)
	now = now.Add(rateWindow)
	ok, _ = l.allow("a")
	assert.True(t, ok)
	for i := 0; i < maxRateClients+100; i++ {
		l.allow(time.Duration(i).String())
	}
	assert.LessOrEqual(t, len(l.counts), maxRateClients+1)
}

// Many callers waiting for one app share its scrape and use one slot, so other apps can still be looked up.
func TestDuplicateRequestsUseOneScrapeSlot(t *testing.T) {
	release := make(chan struct{})
	h, _, origin := newTestHandler(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("id") == "com.popular" {
			<-release
		}
		w.Write([]byte(pageHTML()))
	})
	var wg sync.WaitGroup
	for i := 0; i < maxConcurrentScrapes*2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			w, c := newGET("/json?id=com.popular&gl=US")
			h.GetAllData(c)
			assert.Equal(t, http.StatusOK, w.Code)
		}()
	}
	time.Sleep(100 * time.Millisecond) // let them all queue up
	w, c := newGET("/json?id=com.other&gl=US")
	h.GetAllData(c)
	assert.Equal(t, http.StatusOK, w.Code)
	close(release)
	wg.Wait()
	assert.Equal(t, 2, origin.count())
}
