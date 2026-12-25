package api

import (
	"context"
	"errors"
	"net/http"
	"playstore-api/internal/config"
	"playstore-api/internal/playdevice"
	"strings"
	"testing"
	"time"
)

type fakeAPKs struct {
	calls int
	err   error
}

func (f *fakeAPKs) APKs(_ context.Context, id string) (playdevice.APKs, error) {
	f.calls++
	return playdevice.APKs{PackageID: id, Builds: []playdevice.Build{{Arch: "arm64-v8a",
		Files: []playdevice.File{{Name: "base", URL: "https://play.googleapis.com/x?a=1&b=2"}}}}}, f.err
}

func askAPKs(h *Handler, key, id string) (int, string) {
	w, c := newGET("/apks?id=" + id)
	if key != "" {
		c.Request.Header.Set("X-API-Key", key)
	}
	h.GetAPKs(c)
	return w.Code, w.Body.String()
}

func TestAPKsNeedsTheKey(t *testing.T) {
	src := &fakeAPKs{}
	h := &Handler{Config: &config.Config{APIKey: "k", PlayDownloadDailyLimit: 10}, APKs: src}
	for _, key := range []string{"", "wrong"} {
		if code, _ := askAPKs(h, key, "com.example"); code != http.StatusUnauthorized {
			t.Errorf("key %q: %d", key, code)
		}
	}
	if code, _ := askAPKs(h, "k", "bad%26id"); code != http.StatusBadRequest {
		t.Errorf("bad id: %d", code)
	}
	if src.calls != 0 {
		t.Fatal("Play was asked")
	}
	code, body := askAPKs(h, "k", "com.example")
	if code != http.StatusOK || !strings.Contains(body, "?a=1&b=2") {
		t.Errorf("%d %s", code, body)
	}
	if code, _ := askAPKs(&Handler{Config: &config.Config{}, APKs: src}, "", "com.example"); code != http.StatusServiceUnavailable {
		t.Errorf("no key configured: %d", code)
	}
	if code, _ := askAPKs(&Handler{Config: &config.Config{APIKey: "k"}}, "k", "com.example"); code != http.StatusServiceUnavailable {
		t.Errorf("no account configured: %d", code)
	}
}

func TestAPKsErrors(t *testing.T) {
	for err, want := range map[error]int{playdevice.ErrNotFree: 403, playdevice.ErrNotFound: 404, errors.New("secret detail"): 502} {
		h := &Handler{Config: &config.Config{APIKey: "k", PlayDownloadDailyLimit: 10}, APKs: &fakeAPKs{err: err}}
		if code, body := askAPKs(h, "k", "com.example"); code != want || strings.Contains(body, "secret") {
			t.Errorf("%v: %d %s", err, code, body)
		}
	}
}

func TestAPKsSaysGoogleIsLimiting(t *testing.T) {
	h := &Handler{Config: &config.Config{APIKey: "k", PlayDownloadDailyLimit: 10}, APKs: &fakeAPKs{err: playdevice.ErrLimited}}
	if code, body := askAPKs(h, "k", "com.example"); code != http.StatusBadGateway || !strings.Contains(body, "limiting") {
		t.Errorf("%d %s", code, body)
	}
}

func TestAPKsDailyLimit(t *testing.T) {
	src := &fakeAPKs{}
	h := &Handler{Config: &config.Config{APIKey: "k", PlayDownloadDailyLimit: 1}, APKs: src}
	askAPKs(h, "k", "com.example")
	if code, _ := askAPKs(h, "k", "com.example"); code != http.StatusTooManyRequests || src.calls != 1 {
		t.Errorf("%d after %d calls", code, src.calls)
	}
	if !h.apksBudget.take(1, time.Now().Add(25*time.Hour)) {
		t.Error("the limit never resets")
	}
}
