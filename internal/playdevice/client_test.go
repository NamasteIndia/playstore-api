package playdevice

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/ark3us/gplayapi-go/gpproto"
	"google.golang.org/protobuf/proto"
)

// fakePlay stands in for android.clients.google.com.
type fakePlay struct {
	mu           sync.Mutex
	paths        []string
	tokens       int
	expireFirst  bool // answer the first details call with 401
	detailsCalls int
	authBody     string
	badAuth      bool
}

func (f *fakePlay) RoundTrip(r *http.Request) (*http.Response, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.paths = append(f.paths, r.URL.Path)
	w := httptest.NewRecorder()
	write := func(m proto.Message) {
		b, _ := proto.Marshal(m)
		w.Write(b)
	}
	switch r.URL.Path {
	case "/checkin":
		id := uint64(0xabc)
		write(&gpproto.AndroidCheckinResponse{AndroidId: &id})
	case "/auth":
		b, _ := io.ReadAll(r.Body)
		if form, _ := url.ParseQuery(string(b)); form.Get("ACCESS_TOKEN") == "1" {
			if strings.HasPrefix(form.Get("Token"), "oauth2_4/") {
				w.Write([]byte("Token=aas_et/traded\nEmail=a@example.com\n"))
			} else {
				w.WriteHeader(http.StatusForbidden)
				w.Write([]byte("Error=BadAuthentication\n"))
			}
			break
		}
		f.authBody = string(b)
		if f.badAuth {
			w.WriteHeader(http.StatusForbidden)
			w.Write([]byte("Error=BadAuthentication\n"))
			break
		}
		f.tokens++
		w.Write([]byte("SID=x\nAuth=tok" + string(rune('0'+f.tokens)) + "\nExpiry=1\n"))
	case "/fdfe/uploadDeviceConfig":
		t := "cfg"
		write(&gpproto.ResponseWrapper{Payload: &gpproto.Payload{UploadDeviceConfigResponse: &gpproto.UploadDeviceConfigResponse{UploadDeviceConfigToken: &t}}})
	case "/fdfe/toc":
		ck := "cookie"
		write(&gpproto.ResponseWrapper{Payload: &gpproto.Payload{TocResponse: &gpproto.TocResponse{Cookie: &ck}}})
	case "/fdfe/details":
		f.detailsCalls++
		if f.expireFirst && f.detailsCalls == 1 {
			w.WriteHeader(http.StatusUnauthorized)
			break
		}
		if r.Header.Get("X-DFE-Device-Id") != "abc" || r.Header.Get("X-DFE-Device-Config-Token") != "cfg" || !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer tok") {
			w.WriteHeader(http.StatusBadRequest)
			break
		}
		if r.URL.Query().Get("doc") == "com.missing" {
			write(&gpproto.ResponseWrapper{Payload: &gpproto.Payload{DetailsResponse: &gpproto.DetailsResponse{}}})
			break
		}
		name, code := "2.24.25.78", int32(242578000)
		write(&gpproto.ResponseWrapper{Payload: &gpproto.Payload{DetailsResponse: &gpproto.DetailsResponse{
			Item: &gpproto.Item{Details: &gpproto.DocumentDetails{AppDetails: &gpproto.AppDetails{VersionString: &name, VersionCode: &code}}},
		}}})
	default:
		w.WriteHeader(http.StatusNotFound)
	}
	return w.Result(), nil
}

func TestVersionSignsInOnceAndReadsDetails(t *testing.T) {
	fp := &fakePlay{}
	c := New("spare@example.com", "aas_et/secret", "US", 0).WithTransport(fp)
	for i := 0; i < 2; i++ {
		v, err := c.Version(context.Background(), "com.whatsapp")
		if err != nil {
			t.Fatal(err)
		}
		if v.Name != "2.24.25.78" || v.Code != 242578000 {
			t.Fatalf("got %+v", v)
		}
	}
	want := "/checkin /auth /fdfe/uploadDeviceConfig /fdfe/toc /fdfe/details /fdfe/details"
	if got := strings.Join(fp.paths, " "); got != want {
		t.Errorf("calls:\n got %s\nwant %s", got, want)
	}
	form, _ := url.ParseQuery(fp.authBody)
	if form.Get("Token") != "aas_et/secret" || form.Get("device_country") != "us" || form.Get("androidId") != "abc" {
		t.Errorf("auth form: %v", form)
	}
}

func TestVersionRenewsExpiredToken(t *testing.T) {
	fp := &fakePlay{expireFirst: true}
	c := New("a@example.com", "aas", "US", 0).WithTransport(fp)
	v, err := c.Version(context.Background(), "com.whatsapp")
	if err != nil || v.Name != "2.24.25.78" {
		t.Fatalf("got %+v, %v", v, err)
	}
	if fp.tokens != 2 {
		t.Errorf("expected a second token, got %d", fp.tokens)
	}
}

func TestVersionNotFound(t *testing.T) {
	c := New("a@example.com", "aas", "US", 0).WithTransport(&fakePlay{})
	if _, err := c.Version(context.Background(), "com.missing"); err != ErrNotFound {
		t.Fatalf("got %v", err)
	}
}

func TestFailedSignInBacksOff(t *testing.T) {
	fp := &fakePlay{badAuth: true}
	c := New("a@example.com", "aas_et/SECRET123", "US", 0).WithTransport(fp)
	_, err := c.Version(context.Background(), "com.whatsapp")
	if err == nil || !strings.Contains(err.Error(), "BadAuthentication") {
		t.Fatalf("got %v", err)
	}
	if strings.Contains(err.Error(), "SECRET123") {
		t.Errorf("error leaks the token: %v", err)
	}
	n := len(fp.paths)
	if _, err := c.Version(context.Background(), "com.whatsapp"); err == nil {
		t.Fatal("expected back-off error")
	}
	if len(fp.paths) != n {
		t.Errorf("signed in again during back-off")
	}
}

func TestSignInTokenIsTradedForAAS(t *testing.T) {
	fp := &fakePlay{}
	c := New("a@example.com", "oauth2_4/once", "US", 0).WithTransport(fp)
	if _, err := c.Version(context.Background(), "com.whatsapp"); err != nil {
		t.Fatal(err)
	}
	form, _ := url.ParseQuery(fp.authBody)
	if form.Get("Token") != "aas_et/traded" {
		t.Errorf("Play token asked with %q, want the traded AAS token", form.Get("Token"))
	}
}

func TestPastedValuesAreCleaned(t *testing.T) {
	fp := &fakePlay{}
	c := New(" a@example.com\n", "\"aas_et/secret\" \n", "US", 0).WithTransport(fp)
	if _, err := c.Version(context.Background(), "com.whatsapp"); err != nil {
		t.Fatal(err)
	}
	form, _ := url.ParseQuery(fp.authBody)
	if form.Get("Token") != "aas_et/secret" || form.Get("email") != "a@example.com" {
		t.Errorf("auth form: %v", form)
	}
}

func TestParallelLookupsSignInOnce(t *testing.T) {
	fp := &fakePlay{}
	c := New("a@example.com", "aas_et/x", "US", 0).WithTransport(fp)
	var wg sync.WaitGroup
	errs := make(chan error, 20)
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := c.Version(context.Background(), "com.whatsapp"); err != nil {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	checkins := 0
	for _, p := range fp.paths {
		if p == "/checkin" {
			checkins++
		}
	}
	if checkins != 1 {
		t.Errorf("signed in %d times, want 1", checkins)
	}
}
