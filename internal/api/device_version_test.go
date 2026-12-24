package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"playstore-api/internal/models"
	"playstore-api/internal/playdevice"
	"strings"
	"testing"
	"time"
)

type fakeDevice struct {
	calls int
	v     playdevice.Version
	err   error
}

func (f *fakeDevice) Version(_ context.Context, _ string) (playdevice.Version, error) {
	f.calls++
	return f.v, f.err
}

func pageWithVersion(version string) string {
	// data[1][2][140][0][0][0] is the version on the page.
	b, _ := json.Marshal(version)
	row := make([]string, 141)
	for i := range row {
		row[i] = "null"
	}
	row[0] = `["Test App"]`
	row[140] = `[[[` + string(b) + `]]]`
	data := `[null,[null,null,[`
	for i, r := range row {
		if i > 0 {
			data += ","
		}
		data += r
	}
	data += `]]]`
	return "<html><script>AF_initDataCallback({key: 'ds:5', hash: '1', data:" + data + ", sideChannel: {}});</script></html>"
}

func getJSON(t *testing.T, h *Handler) models.PlaystoreData {
	t.Helper()
	w, c := newGET("/json?id=com.example")
	h.GetAllData(c)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var d models.PlaystoreData
	if err := json.Unmarshal(w.Body.Bytes(), &d); err != nil {
		t.Fatal(err)
	}
	return d
}

func TestVariesWithDeviceUsesDeviceVersion(t *testing.T) {
	h, _, _ := newTestHandler(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(pageWithVersion("Varies with device")))
	})
	dev := &fakeDevice{v: playdevice.Version{Name: "2.24.25.78", Code: 242578000}}
	h.Device = dev
	d := getJSON(t, h)
	if d.Version != "2.24.25.78" || d.VersionCode != 242578000 {
		t.Errorf("got version %q code %d", d.Version, d.VersionCode)
	}
	// Served from cache the second time, with no second device call.
	if d := getJSON(t, h); d.Version != "2.24.25.78" || dev.calls != 1 {
		t.Errorf("cached: version %q, device calls %d", d.Version, dev.calls)
	}
}

func TestDeviceFailureKeepsPageNumber(t *testing.T) {
	h, _, _ := newTestHandler(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(pageWithVersion("15.299.7")))
	})
	h.Device = &fakeDevice{err: errors.New("boom")}
	if d := getJSON(t, h); d.Version != "15.299.7" || d.VersionCode != 0 {
		t.Errorf("got version %q code %d", d.Version, d.VersionCode)
	}
}

func TestDeviceFailureKeepsPageText(t *testing.T) {
	h, _, _ := newTestHandler(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(pageWithVersion("Varies with device")))
	})
	h.Device = &fakeDevice{err: errors.New("boom")}
	if d := getJSON(t, h); d.Version != "Varies with device" || d.VersionCode != 0 {
		t.Errorf("got version %q code %d", d.Version, d.VersionCode)
	}
}

func TestNoDeviceConfiguredKeepsPageText(t *testing.T) {
	h, _, _ := newTestHandler(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(pageWithVersion("Varies with device")))
	})
	if d := getJSON(t, h); d.Version != "Varies with device" {
		t.Errorf("got version %q", d.Version)
	}
}

// ttlCache records each key's TTL.
type ttlCache struct {
	*fakeCache
	ttls map[string]time.Duration
}

func (c *ttlCache) Set(ctx context.Context, key, value string, ttl time.Duration) error {
	c.ttls[key] = ttl
	return c.fakeCache.Set(ctx, key, value, ttl)
}

func TestDeviceFailureIsCachedBriefly(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		want time.Duration
	}{
		{"failure", errors.New("BadAuthentication"), deviceRetryTTL},
		{"not offered to the device", playdevice.ErrNotFound, time.Hour},
		{"success", nil, time.Hour},
	} {
		h, _, _ := newTestHandler(t, func(w http.ResponseWriter, r *http.Request) {
			w.Write([]byte(pageWithVersion("Varies with device")))
		})
		tc2 := &ttlCache{fakeCache: newFakeCache(), ttls: map[string]time.Duration{}}
		h.Cache = tc2
		h.Device = &fakeDevice{v: playdevice.Version{Name: "1.2.3", Code: 123}, err: tc.err}
		getJSON(t, h)
		if got := tc2.ttls[cacheKey("com.example", "US")]; got != tc.want {
			t.Errorf("%s: cached for %s, want %s", tc.name, got, tc.want)
		}
	}
}

// A staged rollout serves the device an older build than the page lists; the
// page's newer number must stand, or the site sees Play "going back".
func TestOlderDeviceVersionKeepsPageNumber(t *testing.T) {
	h, _, _ := newTestHandler(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(pageWithVersion("2.4.7")))
	})
	h.Device = &fakeDevice{v: playdevice.Version{Name: "2.4.5", Code: 245}}
	if d := getJSON(t, h); d.Version != "2.4.7" || d.VersionCode != 0 {
		t.Errorf("got version %q code %d, want the page's 2.4.7 and no code", d.Version, d.VersionCode)
	}
}

// The highest version is shared across countries.
func TestHighestIsSharedAcrossCountries(t *testing.T) {
	h, _, _ := newTestHandler(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("gl") == "GB" {
			w.Write([]byte(pageWithVersion("5.0.1")))
			return
		}
		w.Write([]byte(pageWithVersion("5.1.1")))
	})
	if d := getJSON(t, h); d.Version != "5.1.1" {
		t.Fatalf("US: %q", d.Version)
	}
	w, c := newGET("/json?id=com.example&gl=GB")
	h.GetAllData(c)
	if !strings.Contains(w.Body.String(), `"version":"5.1.1"`) {
		t.Errorf("GB: %s", w.Body.String())
	}
}

// A store page that shows a number is the answer: the device key isn't used.
func TestNumberedPageSkipsDevice(t *testing.T) {
	h, _, _ := newTestHandler(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(pageWithVersion("15.299.7")))
	})
	dev := &fakeDevice{v: playdevice.Version{Name: "15.300.2", Code: 1530002}}
	h.Device = dev
	d := getJSON(t, h)
	if d.Version != "15.299.7" || d.VersionCode != 0 || dev.calls != 0 {
		t.Errorf("got version %q code %d, device calls %d", d.Version, d.VersionCode, dev.calls)
	}
}

// A later lookup that sees an older release (a device timeout leaving only
// "Varies with device", a lagging page) must not step the answer back.
func TestAnswerNeverStepsBack(t *testing.T) {
	page := "Varies with device"
	h, fc, _ := newTestHandler(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(pageWithVersion(page)))
	})
	dev := &fakeDevice{v: playdevice.Version{Name: "5.7.0", Code: 570}}
	h.Device = dev
	if d := getJSON(t, h); d.Version != "5.7.0" || d.VersionCode != 570 {
		t.Fatalf("first: %q %d", d.Version, d.VersionCode)
	}
	clear := func() {
		fc.mu.Lock()
		for k := range fc.store {
			if strings.HasPrefix(k, "playstore:v3:") && !strings.Contains(k, ":highest:") {
				delete(fc.store, k)
			}
		}
		fc.mu.Unlock()
	}
	clear()
	dev.err = errors.New("timeout")
	if d := getJSON(t, h); d.Version != "5.7.0" || d.VersionCode != 570 {
		t.Errorf("after a failed lookup: %q %d, want 5.7.0 570", d.Version, d.VersionCode)
	}
	clear()
	page = "5.6.1" // a lagging page
	if d := getJSON(t, h); d.Version != "5.7.0" {
		t.Errorf("lagging page: %q, want 5.7.0", d.Version)
	}
	clear()
	page = "5.8.0"
	if d := getJSON(t, h); d.Version != "5.8.0" {
		t.Errorf("newer release: %q", d.Version)
	}
}

// When the store page can't be read, the device API looks the app up.
func TestUnreadablePageFallsBackToDeviceLookup(t *testing.T) {
	h, _, _ := newTestHandler(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})
	h.Device = &fakeDevice{v: playdevice.Version{Name: "3.1.0", Code: 310, Title: "Test App", Developer: "Dev"}}
	d := getJSON(t, h)
	if d.Version != "3.1.0" || d.VersionCode != 310 || d.Name != "Test App" || d.Developer != "Dev" {
		t.Errorf("got %+v", d)
	}
}

func TestUnreadablePageAndNoDeviceAppIsAnError(t *testing.T) {
	h, _, _ := newTestHandler(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})
	h.Device = &fakeDevice{err: playdevice.ErrNotFound}
	w, c := newGET("/json?id=com.example")
	h.GetAllData(c)
	if w.Code != http.StatusNotFound {
		t.Errorf("got %d, want 404", w.Code)
	}
	if ttl, ok := fcOf(h).ttlFor(negativeCachePrefix + cacheKey("com.example", "US")); !ok || ttl != goneTTL {
		t.Errorf("missing everywhere: negative-cached for %s, want %s", ttl, goneTTL)
	}
}

func fcOf(h *Handler) *fakeCache { return h.Cache.(*fakeCache) }

// With no DEFAULT_GL, the store page is asked with no country at all.
func TestDefaultIsTheGlobalListing(t *testing.T) {
	var gotURL string
	h, _, _ := newTestHandler(t, func(w http.ResponseWriter, r *http.Request) {
		gotURL = r.URL.String()
		w.Write([]byte(pageWithVersion("1.0")))
	})
	h.Config.DefaultGeoLocation = ""
	getJSON(t, h)
	if strings.Contains(gotURL, "gl=") {
		t.Errorf("global lookup sent a country: %s", gotURL)
	}
	w, c := newGET("/json?id=com.example&gl=jp")
	h.GetAllData(c)
	if w.Code != http.StatusOK || !strings.Contains(gotURL, "gl=JP") {
		t.Errorf("explicit gl not honoured: %d %s", w.Code, gotURL)
	}
}
