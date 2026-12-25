package api

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"playstore-api/internal/cache"
	"playstore-api/internal/config"
	"playstore-api/internal/models"
	"playstore-api/internal/playdevice"
	"playstore-api/internal/scraper"
	"regexp"
	"strings"
	"text/template"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/sync/singleflight"
)

const (
	// How long to allow a scrape, once it is no longer tied to the request.
	scrapeTimeout = 15 * time.Second
	// How long to allow a cache write, once it is no longer tied to the request.
	cacheWriteTimeout = 5 * time.Second
	// How long the device-API lookup may take within a scrape. A cold
	// start signs the device in first (four round trips), so it needs more
	// than a single lookup; a failure only leaves "Varies with device".
	deviceVersionTimeout = 10 * time.Second
	// How long the highest version seen for an app is remembered.
	highestTTL = 30 * 24 * time.Hour
	// How long an app neither the page nor the device API has is remembered
	// as missing.
	goneTTL = 6 * time.Hour
	// How long a result whose device lookup failed stays cached.
	deviceRetryTTL = 10 * time.Minute
	// How many scrapes may run at once. The scrape is detached from the
	// caller, so without this bound one client spraying unique ids commits
	// unbounded upstream fetches, buffers and goroutines to the process.
	maxConcurrentScrapes = 8
	// How long a caller waits for a scrape slot before being asked back.
	upstreamWaitTimeout = 2 * time.Second
	// Prefix for failure markers kept alongside cached successes.
	negativeCachePrefix = "neg:"
)

// Accepted shapes for the upstream selectors. Without these, attacker-chosen
// characters ('&', '#', '?') could reshape the outbound request to
// play.google.com. Anything else falls back to the configured default locale
// (gl) or a 400 (id).
var (
	packageIDPattern   = regexp.MustCompile(`^[A-Za-z0-9._-]{1,200}$`)
	geoLocationPattern = regexp.MustCompile(`^[A-Za-z]{2}$`)
)

// cacheKey composes an unambiguous Redis key for a (packageID, gl) selector
// pair. Length-prefixing each component removes the delimiter ambiguity of a
// plain hyphen join, and the namespace keeps our entries separate from any
// other consumer of the shared Redis database.
func cacheKey(packageID, gl string) string {
	// v3: a device version older than the page's no longer wins, and the
	// device reports Android 16; v2 entries may hold such older versions.
	return fmt.Sprintf("playstore:v3:%d:%s:%d:%s", len(packageID), packageID, len(gl), gl)
}

type Handler struct {
	Scraper *scraper.PlaystoreScraper
	Cache   cache.Cache
	Config  *config.Config

	// Deduplicates in-flight scrapes by cache key.
	scrapes singleflight.Group

	// Caps concurrently running scrapes (see maxConcurrentScrapes).
	scrapeSem chan struct{}

	// Per-IP admission + the global uncached-request budget (ratelimit.go).
	lim *rateLimiter

	// Public aggregate stats snapshot (GET/POST /stats).
	stats *statsStore

	// Rendered landing page — configured rate-limit values stamped in at
	// startup (see renderLanding).
	readme []byte

	// Optional: Play's device API, asked for every app's version, so the
	// answer is what a phone gets rather than the web page's text (which says
	// "Varies with device" for many apps). Nil means the page's version.
	Device VersionSource

	// Optional: the original APKs of free apps (GET /apks, apks.go). Nil
	// means the route is off.
	APKs APKSource
	// Spent by GET /apks lookups.
	apksBudget dailyBudget
}

// VersionSource returns the version Play would install on a phone.
type VersionSource interface {
	Version(ctx context.Context, packageID string) (playdevice.Version, error)
}

// scrapeResult carries the status code alongside the payload, since
// singleflight only propagates a single value and an error.
type scrapeResult struct {
	data *models.PlaystoreData
	code int
}

func NewHandler(s *scraper.PlaystoreScraper, c cache.Cache, cfg *config.Config) *Handler {
	h := &Handler{
		Scraper:   s,
		Cache:     c,
		Config:    cfg,
		scrapeSem: make(chan struct{}, maxConcurrentScrapes),
		lim:       newRateLimiter(cfg),
		stats:     newStatsStore(cfg),
	}
	h.readme = renderLanding(cfg)
	return h
}

//go:embed static/landing.html
var landingHTML string

// renderLanding stamps the instance's configured rate-limit values into the
// landing page once, at startup: the page is served by the same binary that
// enforces the limits, so it states the real values rather than the code
// defaults. A template failure degrades to the raw page rather than taking
// the endpoint down.
func renderLanding(cfg *config.Config) []byte {
	tpl, err := template.New("landing").Parse(landingHTML)
	if err != nil {
		log.Printf("landing template parse failed, serving raw page: %v", err)
		return []byte(landingHTML)
	}
	var buf bytes.Buffer
	if err := tpl.Execute(&buf, cfg); err != nil {
		log.Printf("landing template execute failed, serving raw page: %v", err)
		return []byte(landingHTML)
	}
	return buf.Bytes()
}

func (h *Handler) GetREADME(c *gin.Context) {
	c.Data(http.StatusOK, "text/html; charset=utf-8", h.readme)
}

//go:embed static/favicon.ico
var favicon string

func (h *Handler) GetFavicon(c *gin.Context) {
	c.Data(http.StatusOK, "image/x-icon", []byte(favicon))
}

//go:embed static/favicon.svg
var faviconSVG string

func (h *Handler) GetFaviconSVG(c *gin.Context) {
	c.Data(http.StatusOK, "image/svg+xml", []byte(faviconSVG))
}

//go:embed static/apple-touch-icon.png
var appleTouchIcon []byte

func (h *Handler) GetAppleTouchIcon(c *gin.Context) {
	c.Data(http.StatusOK, "image/png", appleTouchIcon)
}

//go:embed static/og-cover.png
var ogCover []byte

func (h *Handler) GetOGCover(c *gin.Context) {
	c.Data(http.StatusOK, "image/png", ogCover)
}

func (h *Handler) GetAllData(c *gin.Context) {
	data, code, err := h.getData(c)
	if err != nil {
		log.Printf("failed to get all data: %s", err.Error())
		c.JSON(code, gin.H{"error": "failed to get data"})
		return
	}
	c.Render(http.StatusOK, verbatimJSON{data})
}

func (h *Handler) GetDataByKey(c *gin.Context) {
	key := c.Params.ByName("key")
	data, code, err := h.getData(c)
	if err != nil {
		log.Printf("failed to get data by key: %s", err.Error())
		c.JSON(code, gin.H{"error": "failed to get data by key"})
		return
	}
	label, message := data.GetField(key)
	if label == "" && message == "" {
		c.JSON(http.StatusNotFound, gin.H{"error": fmt.Sprintf("no data found for key '%s'", key)})
		return
	}

	// shields.io format
	c.Render(http.StatusOK, verbatimJSON{gin.H{"schemaVersion": 1, "label": label, "message": message}})
}

func (h *Handler) getData(c *gin.Context) (*models.PlaystoreData, int, error) {
	packageID := c.Query("id")
	if !packageIDPattern.MatchString(packageID) {
		return nil, http.StatusBadRequest, fmt.Errorf("'id' must be a non-empty package identifier ([A-Za-z0-9._-], max 200)")
	}

	gl := strings.ToUpper(c.Query("gl"))
	if !geoLocationPattern.MatchString(gl) {
		gl = strings.ToUpper(h.Config.DefaultGeoLocation)
	}

	// Length-prefixed and namespaced so the (packageID, gl) -> key mapping is
	// injective: with a plain "id-gl" join, (id="com.foo", gl="bar-US") and
	// (id="com.foo-bar", gl="US") collide on one key and can serve one
	// selector's cached entry to the other.
	cacheID := cacheKey(packageID, gl)
	// This probe is internal bookkeeping, not a package-data lookup: use the
	// raw read so its miss (or a negative-cache hit) never distorts the
	// user-facing cache-hit-rate counters. A counted Get here added a phantom
	// miss to every request, halving the reported hit rate.
	if _, err := h.Cache.GetRaw(c.Request.Context(), negativeCachePrefix+cacheID); err == nil {
		return nil, http.StatusBadGateway, fmt.Errorf("recent upstream failure for this package; retry shortly")
	}
	cachedData, err := h.Cache.Get(c.Request.Context(), cacheID)
	if err == nil {
		var data models.PlaystoreData
		unmarshalErr := json.Unmarshal([]byte(cachedData), &data)
		if unmarshalErr != nil {
			return nil, http.StatusInternalServerError, fmt.Errorf("failed to unmarshal data from cache: %w", unmarshalErr)
		}
		return &data, http.StatusOK, nil
	}

	// Collapse concurrent misses for the same key into one scrape. A popular
	// package requested by many clients at once, or any traffic arriving
	// against a cold cache, would otherwise fetch and parse the same page
	// once per caller.
	res, err, _ := h.scrapes.Do(cacheID, func() (interface{}, error) {
		// Spend the global uncached-request budget inside the flight: the
		// concurrent callers above share one scrape — and one unit of budget.
		if !h.lim.acquireGlobal() {
			return scrapeResult{code: http.StatusTooManyRequests}, errGlobalBudget
		}
		// Bound concurrent scrapes: the work below is detached from the caller,
		// so a saturated service sheds new fetch work instead of accumulating it.
		// The slot is taken here, once per scrape: callers waiting for the same
		// app must not use up the slots other apps need.
		select {
		case h.scrapeSem <- struct{}{}:
			defer func() { <-h.scrapeSem }()
		case <-time.After(upstreamWaitTimeout):
			return scrapeResult{code: http.StatusTooManyRequests}, fmt.Errorf("upstream busy, retry shortly")
		}

		// Detached for the same reason as the cache write in scrape: work already
		// in flight should finish and populate the cache even if the caller has
		// gone away. Bounded so a slow upstream cannot pin the goroutine, and its
		// multi-megabyte buffers, indefinitely.
		scrapeCtx, cancelScrape := context.WithTimeout(context.WithoutCancel(c.Request.Context()), scrapeTimeout)
		defer cancelScrape()
		data, code, err := h.scrape(scrapeCtx, packageID, gl, cacheID)
		return scrapeResult{data: data, code: code}, err
	})

	result := res.(scrapeResult)
	if err != nil {
		return nil, result.code, err
	}

	return result.data, http.StatusOK, nil
}

// markFailed records a negative-cache entry so a persistently failing key
// is not re-scraped on every request until the TTL expires. The TTL is
// operator-tunable (NegativeCacheTTL, default 15m): a scanner retrying dead
// packages must not re-buy a full upstream fetch every minute.
func (h *Handler) markFailed(cacheID string) {
	h.markFailedFor(cacheID, h.Config.NegativeCacheTTL)
}

func (h *Handler) markFailedFor(cacheID string, ttl time.Duration) {
	ctx, cancel := context.WithTimeout(context.Background(), cacheWriteTimeout)
	defer cancel()
	_ = h.Cache.Set(ctx, negativeCachePrefix+cacheID, "1", ttl)
}

func (h *Handler) scrape(ctx context.Context, packageID, gl, cacheID string) (*models.PlaystoreData, int, error) {
	// 1. The store page, global unless the caller named a country.
	// 2. If it has no version number ("Varies with device") or can't be read
	//    at all, Play's device API with the AAS key(s), looking the app up
	//    by its package name.
	html, code, err := h.Scraper.FetchHTML(ctx, packageID, gl)
	var data *models.PlaystoreData
	if err != nil {
		err = fmt.Errorf("failed to fetch html: %w", err)
	} else if data, err = h.Scraper.Parse(packageID, html); err != nil {
		code, err = http.StatusInternalServerError, fmt.Errorf("failed to parse html: %w", err)
	}
	if err != nil {
		found, gone := h.deviceOnly(ctx, packageID)
		switch {
		case found != nil:
			log.Printf("store page for %q unreadable (%s); using the device API's listing", packageID, err)
			data = found
		case gone && code == http.StatusNotFound && h.Config.NegativeCacheTTL < goneTTL:
			// Neither the page nor any device account has it: not on Play.
			// Asking again every few minutes would spend a page fetch and a
			// device lookup each time for nothing.
			h.markFailedFor(cacheID, goneTTL)
			return nil, code, err
		default:
			h.markFailed(cacheID)
			return nil, code, err
		}
	}
	ttl := h.Config.CacheTTL
	if !h.fillDeviceVersion(ctx, data) && ttl > deviceRetryTTL {
		// The page's version stands in for the device's. Keep it only
		// briefly, so the exact version replaces it once the device lookup
		// works again (a fixed token, a Play hiccup over).
		ttl = deviceRetryTTL
	}
	h.keepHighest(ctx, data)

	b, err := json.Marshal(*data)
	if err != nil {
		h.markFailed(cacheID)
		return nil, http.StatusInternalServerError, fmt.Errorf("failed to marshal data for cache: %w", err)
	}

	// Cache on a context detached from the request. The scrape is already paid
	// for, so a client that disconnected mid-scrape - or an upstream proxy that
	// hit its read timeout - must not cost us the result. Tying this to the
	// request context means the cache cannot warm under exactly the load that
	// causes those disconnects, which keeps every subsequent request a miss.
	cacheCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cacheWriteTimeout)
	defer cancel()
	if err := h.Cache.Set(cacheCtx, cacheID, string(b), ttl); err != nil {
		// The response is still valid and worth returning without the cache write.
		log.Printf("failed to cache data for %q: %s", cacheID, err)
	}

	return data, http.StatusOK, nil
}

// fillDeviceVersion sets the version to the one Play's device API reports,
// for every app, whatever the web page said. If the device lookup fails,
// the page's version (a number or "Varies with device") is kept and it
// reports false. With no device API configured it reports true: the page's
// version is then the answer, not a stand-in.
func (h *Handler) fillDeviceVersion(ctx context.Context, data *models.PlaystoreData) bool {
	if h.Device == nil || hasDigit(data.Version) || data.VersionCode != 0 {
		return true // the page's number stands; the device key isn't spent
	}
	ctx, cancel := context.WithTimeout(ctx, deviceVersionTimeout)
	defer cancel()
	v, err := h.Device.Version(ctx, data.PackageID)
	if err != nil {
		log.Printf("device version for %q (keeping the page's %q): %s", data.PackageID, data.Version, err)
		// Play has no build of this app for the device: a real answer,
		// cached like any other.
		return errors.Is(err, playdevice.ErrNotFound)
	}
	data.Version, data.VersionCode = v.Name, v.Code
	return true
}

// deviceOnly looks an app up through the device API alone, for when its
// store page can't be read (not offered in the server's region, removed from
// the web listing). It returns nil when there is no device API or it has no
// such app. Only the basics come back: name, developer and version. gone
// reports that the device API answered and has no such app (as opposed to
// not being configured or failing).
func (h *Handler) deviceOnly(ctx context.Context, packageID string) (data *models.PlaystoreData, gone bool) {
	if h.Device == nil {
		return nil, false
	}
	ctx, cancel := context.WithTimeout(ctx, deviceVersionTimeout)
	defer cancel()
	v, err := h.Device.Version(ctx, packageID)
	if err != nil {
		log.Printf("device lookup for %q: %s", packageID, err)
		return nil, errors.Is(err, playdevice.ErrNotFound)
	}
	return &models.PlaystoreData{PackageID: packageID, Name: v.Title, Developer: v.Developer, Version: v.Name, VersionCode: v.Code}, false
}

func hasDigit(s string) bool {
	return strings.ContainsAny(s, "0123456789")
}

// highestKey holds the highest version seen for an app, in any country and
// from either source (page or device), so answers never step backwards.
func highestKey(packageID string) string {
	return fmt.Sprintf("playstore:v3:highest:%d:%s", len(packageID), packageID)
}

type highestVersion struct {
	Version string `json:"v"`
	Code    int64  `json:"c,omitempty"`
}

// keepHighest never lets an answer go below the highest version this API has
// already reported for the app. Play never serves a lower version code than
// a release it has published, but a single lookup can see an older one: a
// staged rollout not yet reaching this device, a device lookup that timed out
// so the page's older text stood in, a page in another country lagging behind.
// Any of those used to look to the site like Play "going back".
func (h *Handler) keepHighest(ctx context.Context, data *models.PlaystoreData) {
	key := highestKey(data.PackageID)
	var best highestVersion
	if raw, err := h.Cache.Get(ctx, key); err == nil {
		_ = json.Unmarshal([]byte(raw), &best)
	}
	if hasDigit(best.Version) && models.CompareVersions(best.Version, data.Version) > 0 {
		log.Printf("version for %q is %q, below the %q already seen; keeping %q", data.PackageID, data.Version, best.Version, best.Version)
		data.Version, data.VersionCode = best.Version, best.Code
		return
	}
	if !hasDigit(data.Version) {
		return
	}
	if best.Version == data.Version && data.VersionCode == 0 {
		data.VersionCode = best.Code // same release: keep the build code a device saw
	}
	// Written on every fresh scrape (they are cached for hours), which also
	// keeps an app that has not updated for a while from expiring.
	b, _ := json.Marshal(highestVersion{Version: data.Version, Code: data.VersionCode})
	setCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cacheWriteTimeout)
	defer cancel()
	if err := h.Cache.Set(setCtx, key, string(b), highestTTL); err != nil {
		log.Printf("failed to remember the highest version for %q: %s", data.PackageID, err)
	}
}
