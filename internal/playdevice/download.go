package playdevice

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"

	"github.com/ark3us/gplayapi-go/gpproto"
)

// ErrNotFree means the app has a price. Nothing was requested from Play.
var ErrNotFree = errors.New("playdevice: not a free app")

// File is one APK of an app: the base, or a split that goes with it.
type File struct {
	Name   string            `json:"name"` // "base", or the split's id such as "config.arm64_v8a"
	URL    string            `json:"url"`  // on Google's servers; expires
	Size   int64             `json:"size"`
	SHA256 string            `json:"sha256,omitempty"` // hex
	SHA1   string            `json:"sha1,omitempty"`   // hex
	Cookie map[string]string `json:"cookies,omitempty"`
}

// Build is what Play installs on a phone with the given processor.
type Build struct {
	Arch        string `json:"arch"`
	Version     string `json:"version"`
	VersionCode int64  `json:"versionCode"`
	Files       []File `json:"files"`
}

// APKs is an app's latest release for each processor type.
type APKs struct {
	PackageID string            `json:"packageID"`
	Name      string            `json:"name"`
	Builds    []Build           `json:"builds"`
	Missing   map[string]string `json:"missing,omitempty"` // arch -> why it has no build
}

// Downloader finds the original APKs of free apps, for arm64 and armv7
// phones. Each processor type is a device of its own, signed in on first use.
type Downloader struct {
	devices []archDevice
}

type archDevice struct {
	arch   string
	client *Client
}

// NewDownloader takes the same values as New. The account may be banned for
// automated downloading, so it should not be one used for version checks.
func NewDownloader(email, aasToken, country string, android int) *Downloader {
	return &Downloader{devices: []archDevice{
		{"arm64-v8a", New(email, aasToken, country, android)},
		{"armeabi-v7a", newClient(cleanSecret(email), cleanSecret(aasToken), country, arm32(android))},
	}}
}

// APKs returns download links for every processor type Play has a build for.
// It fails only when there is none at all.
func (d *Downloader) APKs(ctx context.Context, packageID string) (APKs, error) {
	builds := make([]Build, len(d.devices))
	names := make([]string, len(d.devices))
	errs := make([]error, len(d.devices))
	var wg sync.WaitGroup
	for i, dev := range d.devices {
		wg.Add(1)
		go func() {
			defer wg.Done()
			builds[i], names[i], errs[i] = dev.client.build(ctx, packageID)
			builds[i].Arch = dev.arch
		}()
	}
	wg.Wait()

	out := APKs{PackageID: packageID}
	var firstErr error
	for i, err := range errs {
		arch := d.devices[i].arch
		if err == nil {
			out.Builds = append(out.Builds, builds[i])
			if out.Name == "" {
				out.Name = names[i]
			}
			continue
		}
		log.Printf("apks for %q (%s): %s", packageID, arch, err)
		if out.Missing == nil {
			out.Missing = map[string]string{}
		}
		switch {
		case errors.Is(err, ErrNotFound):
			out.Missing[arch] = "Google Play has no build for this processor"
		case errors.Is(err, ErrLimited):
			out.Missing[arch] = "Google is limiting the download account"
		default:
			out.Missing[arch] = "the lookup failed"
		}
		// A failure outranks "not found": the app may well exist.
		if firstErr == nil || (errors.Is(firstErr, ErrNotFound) && !errors.Is(err, ErrNotFound)) {
			firstErr = err
		}
	}
	if len(out.Builds) == 0 {
		return APKs{}, firstErr
	}
	return out, nil
}

func (c *Client) build(ctx context.Context, packageID string) (b Build, name string, err error) {
	err = c.withSession(ctx, func(s *session) error {
		item, v, err := c.details(ctx, s, packageID)
		if err != nil {
			return err
		}
		if !isFree(item) {
			return ErrNotFree
		}
		data, err := c.delivery(ctx, s, packageID, v.Code)
		if err != nil {
			return err
		}
		files, err := apkFiles(data)
		if err != nil {
			return err
		}
		b, name = Build{Version: v.Name, VersionCode: v.Code, Files: files}, v.Title
		return nil
	})
	return b, name, err
}

// isFree wants proof: an offer must be listed and none may have a price.
func isFree(item *gpproto.Item) bool {
	for _, o := range item.GetOffer() {
		if o.GetMicros() > 0 {
			return false
		}
	}
	return len(item.GetOffer()) > 0
}

// delivery adds a free app to the account's library, as tapping Install does,
// and then asks where its files are.
func (c *Client) delivery(ctx context.Context, s *session, packageID string, code int64) (*gpproto.AndroidAppDeliveryData, error) {
	q := url.Values{"ot": {"1"}, "doc": {packageID}, "vc": {strconv.FormatInt(code, 10)}}
	p, purchaseErr := c.fdfe(ctx, s, http.MethodPost, baseURL+"/fdfe/purchase?"+q.Encode(), nil)
	if errors.Is(purchaseErr, errUnauthorized) {
		return nil, purchaseErr
	}
	if t := p.GetBuyResponse().GetEncodedDeliveryToken(); t != "" {
		q.Set("dtok", t)
	}
	p, err := c.fdfe(ctx, s, http.MethodGet, baseURL+"/fdfe/delivery?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	res := p.GetDeliveryResponse()
	if data := res.GetAppDeliveryData(); data.GetDownloadUrl() != "" {
		return data, nil
	}
	// An app already in the library is delivered even if the purchase call
	// failed, so that failure only matters now.
	if purchaseErr != nil {
		return nil, fmt.Errorf("purchase: %w", purchaseErr)
	}
	return nil, fmt.Errorf("delivery: no files (status %d)", res.GetStatus())
}

func apkFiles(d *gpproto.AndroidAppDeliveryData) ([]File, error) {
	var cookies map[string]string
	for _, ck := range d.GetDownloadAuthCookie() {
		if cookies == nil {
			cookies = map[string]string{}
		}
		cookies[ck.GetName()] = ck.GetValue()
	}
	files := []File{{Name: "base", URL: d.GetDownloadUrl(), Size: d.GetDownloadSize(),
		SHA256: hexDigest(d.GetSha256()), SHA1: hexDigest(d.GetSha1()), Cookie: cookies}}
	for _, sp := range d.GetSplitDeliveryData() {
		if sp.GetDownloadUrl() == "" || sp.GetName() == "" {
			// The app would not run without it, so don't hand out the rest.
			return nil, fmt.Errorf("delivery: split %q has no download link", sp.GetName())
		}
		files = append(files, File{Name: sp.GetName(), URL: sp.GetDownloadUrl(), Size: sp.GetDownloadSize(),
			SHA256: hexDigest(sp.GetSha256()), SHA1: hexDigest(sp.GetSha1()), Cookie: cookies})
	}
	return files, nil
}

// hexDigest turns Play's URL-safe base64 checksums into hex.
func hexDigest(v string) string {
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(v, "="))
	if err != nil {
		return ""
	}
	return hex.EncodeToString(b)
}
