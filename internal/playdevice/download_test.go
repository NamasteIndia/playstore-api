package playdevice

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ark3us/gplayapi-go/gpproto"
	"google.golang.org/protobuf/proto"
)

// fakeStore adds the calls behind Install to fakePlay's sign-in.
type fakeStore struct {
	fakePlay
	micros     int64
	noOffer    bool
	noBuild    bool
	split      string
	brokenLink bool
	limited    bool // details answer 429
	expired    bool // answer the first purchase with 401
}

func (f *fakeStore) RoundTrip(r *http.Request) (*http.Response, error) {
	w := httptest.NewRecorder()
	write := func(p *gpproto.Payload) (*http.Response, error) {
		b, _ := proto.Marshal(&gpproto.ResponseWrapper{Payload: p})
		w.Write(b)
		return w.Result(), nil
	}
	sum := base64.RawURLEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef"))
	q := r.URL.Query()
	switch r.URL.Path {
	case "/fdfe/details":
		f.paths = append(f.paths, r.URL.Path)
		if f.limited {
			w.WriteHeader(http.StatusTooManyRequests)
			return w.Result(), nil
		}
		if f.noBuild {
			return write(&gpproto.Payload{DetailsResponse: &gpproto.DetailsResponse{}})
		}
		item := &gpproto.Item{Title: proto.String("Example"), Details: &gpproto.DocumentDetails{AppDetails: &gpproto.AppDetails{
			VersionString: proto.String("1.2"), VersionCode: proto.Int32(12)}}}
		if !f.noOffer {
			item.Offer = []*gpproto.Offer{{Micros: proto.Int64(f.micros)}}
		}
		return write(&gpproto.Payload{DetailsResponse: &gpproto.DetailsResponse{Item: item}})
	case "/fdfe/purchase":
		f.paths = append(f.paths, r.URL.Path)
		if f.expired {
			f.expired = false
			w.WriteHeader(http.StatusUnauthorized)
			return w.Result(), nil
		}
		if r.Method != http.MethodPost || q.Get("doc") != "com.example" || q.Get("vc") != "12" {
			w.WriteHeader(http.StatusBadRequest)
			return w.Result(), nil
		}
		return write(&gpproto.Payload{BuyResponse: &gpproto.BuyResponse{EncodedDeliveryToken: proto.String("dt")}})
	case "/fdfe/delivery":
		f.paths = append(f.paths, r.URL.Path)
		if q.Get("dtok") != "dt" {
			return write(&gpproto.Payload{DeliveryResponse: &gpproto.DeliveryResponse{Status: proto.Int32(3)}})
		}
		link := proto.String("https://play.googleapis.com/split")
		if f.brokenLink {
			link = nil
		}
		return write(&gpproto.Payload{DeliveryResponse: &gpproto.DeliveryResponse{AppDeliveryData: &gpproto.AndroidAppDeliveryData{
			DownloadUrl: proto.String("https://play.googleapis.com/base"), DownloadSize: proto.Int64(10), Sha256: &sum,
			DownloadAuthCookie: []*gpproto.HttpCookie{{Name: proto.String("k"), Value: proto.String("v")}},
			SplitDeliveryData:  []*gpproto.SplitDeliveryData{{Name: &f.split, DownloadUrl: link, DownloadSize: proto.Int64(5), Sha256: &sum}},
		}}})
	}
	return f.fakePlay.RoundTrip(r)
}

func downloader(arm64, armv7 http.RoundTripper) *Downloader {
	d := NewDownloader("a@example.com", "aas_et/x", "US", 0)
	d.devices[0].client.WithTransport(arm64)
	d.devices[1].client.WithTransport(armv7)
	return d
}

func TestAPKsForBothProcessors(t *testing.T) {
	a, b := &fakeStore{split: "config.arm64_v8a", expired: true}, &fakeStore{split: "config.armeabi_v7a"}
	got, err := downloader(a, b).APKs(context.Background(), "com.example")
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "Example" || len(got.Builds) != 2 || got.Missing != nil {
		t.Fatalf("got %+v", got)
	}
	for i, arch := range []string{"arm64-v8a", "armeabi-v7a"} {
		bl := got.Builds[i]
		if bl.Arch != arch || bl.Version != "1.2" || bl.VersionCode != 12 || len(bl.Files) != 2 {
			t.Fatalf("build %d: %+v", i, bl)
		}
		if f := bl.Files[0]; f.Name != "base" || f.SHA256 != hex.EncodeToString([]byte("0123456789abcdef0123456789abcdef")) || f.Cookie["k"] != "v" {
			t.Errorf("base: %+v", f)
		}
	}
	if got.Builds[1].Files[1].Name != "config.armeabi_v7a" {
		t.Errorf("split: %+v", got.Builds[1].Files[1])
	}
}

func TestPaidAppIsNeverRequested(t *testing.T) {
	for name, f := range map[string]*fakeStore{"priced": {micros: 990000}, "no offer listed": {noOffer: true}} {
		_, err := downloader(f, f2(f)).APKs(context.Background(), "com.example")
		if !errors.Is(err, ErrNotFree) {
			t.Errorf("%s: got %v", name, err)
		}
		if p := strings.Join(f.paths, " "); strings.Contains(p, "purchase") || strings.Contains(p, "delivery") {
			t.Errorf("%s: asked Play for it: %s", name, p)
		}
	}
}

func f2(f *fakeStore) *fakeStore { return &fakeStore{micros: f.micros, noOffer: f.noOffer} }

func TestOneProcessorMissing(t *testing.T) {
	got, err := downloader(&fakeStore{split: "config.arm64_v8a"}, &fakeStore{noBuild: true}).APKs(context.Background(), "com.example")
	if err != nil || len(got.Builds) != 1 || got.Missing["armeabi-v7a"] == "" {
		t.Fatalf("got %+v, %v", got, err)
	}
	if _, err = downloader(&fakeStore{noBuild: true}, &fakeStore{noBuild: true}).APKs(context.Background(), "com.example"); !errors.Is(err, ErrNotFound) {
		t.Errorf("got %v", err)
	}
}

func TestRateLimitIsReported(t *testing.T) {
	_, err := downloader(&fakeStore{limited: true}, &fakeStore{limited: true}).APKs(context.Background(), "com.example")
	if !errors.Is(err, ErrLimited) {
		t.Fatalf("got %v", err)
	}
}

func TestIncompleteAppIsNotHandedOut(t *testing.T) {
	broken := func() *fakeStore { return &fakeStore{split: "config.x", brokenLink: true} }
	if got, err := downloader(broken(), broken()).APKs(context.Background(), "com.example"); err == nil {
		t.Fatalf("got %+v", got)
	}
}

// The armv7 phone must not mention a 64-bit processor anywhere, or Play sends it the arm64 build.
func TestArm32ReportsNo64Bit(t *testing.T) {
	d := arm32(16)
	if ua := userAgent(d); strings.Contains(ua, "arm64") || !strings.Contains(ua, "supportedAbis=armeabi-v7a;armeabi") {
		t.Error(ua)
	}
	if p := d.GetDeviceConfigProto().GetNativePlatform(); strings.Join(p, " ") != "armeabi-v7a armeabi" {
		t.Error(p)
	}
	if len(pixel8(16).Platforms) != 3 {
		t.Error("the arm64 profile changed")
	}
}
