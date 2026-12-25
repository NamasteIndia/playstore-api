// Package playdevice asks Google Play for an app's version the way a phone
// does: through Play's device API (android.clients.google.com/fdfe), signed in
// with a Google account and describing one device. The public web page says
// "Varies with device" for apps that ship several builds; the device API
// answers with the exact version name and code that this device would get.
//
// The account is a dedicated, spare Google account, identified by its email
// and its long-lived AAS token (aas_et/...). The password is never needed.
package playdevice

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/ark3us/gplayapi-go"
	"github.com/ark3us/gplayapi-go/gpproto"
	"google.golang.org/protobuf/proto"
)

const (
	baseURL = "https://android.clients.google.com"

	// Every Play endpoint here answers small protobuf bodies.
	maxBodyBytes = 4 << 20

	// After a failed sign-in, wait this long before trying again, so a
	// revoked token or a Play outage does not cost a login on every request.
	signInBackoff = 10 * time.Minute

	// Signature of the Play Store app, sent by every real device at sign-in.
	clientSig = "38918a453d07199354f8b19af05ec6562ced5788"
)

// ErrNotFound means Play's device API returned no app for the package: it does
// not exist, is not offered in the account's country, or not to this device.
var ErrNotFound = errors.New("playdevice: no app details for this device")

// ErrLimited means Google is rate limiting the account (status 429).
var ErrLimited = errors.New("playdevice: status 429, Google is rate limiting the account")

var errUnauthorized = errors.New("playdevice: unauthorized")

// Version is what Play tells a device it would install.
type Version struct {
	Name string // e.g. "2.24.25.78"
	Code int64  // e.g. 242578000
	// The listing's title and developer, for apps whose web page can't be read.
	Title, Developer string
}

// Client is safe for concurrent use. Lookups run in parallel; signing in and
// renewing the token, which change the shared session, take turns.
type Client struct {
	httpc    *http.Client
	email    string
	aasToken string
	country  string // lower-case ISO code, e.g. "us"
	locale   string // e.g. "en_US"
	device   *gplayapi.DeviceInfo

	lock       chan struct{} // one call at a time; a channel so waiting honours ctx
	sess       *session
	lastFailed time.Time
}

type session struct {
	gsfID, checkinToken, configToken, authToken, cookie string
}

// New returns a client for the given account. country is an ISO code such as
// "US"; it sets the account's store country for the sign-in. android is the
// Android version the device reports: 14 or 16 (0 means 16).
func New(email, aasToken, country string, android int) *Client {
	email, aasToken = cleanSecret(email), cleanSecret(aasToken)
	country = strings.ToLower(country)
	if country == "" {
		country = "us"
	}
	return newClient(email, aasToken, country, pixel8(android))
}

func newClient(email, aasToken, country string, dev *gplayapi.DeviceInfo) *Client {
	return &Client{
		httpc:    &http.Client{Timeout: 20 * time.Second},
		email:    email,
		aasToken: aasToken,
		country:  country,
		locale:   "en_US",
		device:   dev,
		lock:     make(chan struct{}, 1),
	}
}

// WithTransport replaces the outbound transport, for tests.
func (c *Client) WithTransport(rt http.RoundTripper) *Client {
	c.httpc.Transport = rt
	return c
}

// Version returns the version Play would install on this client's device.
// Lookups run in parallel; only signing in and renewing the token take turns.
func (c *Client) Version(ctx context.Context, packageID string) (v Version, err error) {
	err = c.withSession(ctx, func(s *session) error {
		_, v, err = c.details(ctx, s, packageID)
		return err
	})
	return v, err
}

// withSession runs call signed in, once more with a renewed token if Play
// says the token expired (they last about an hour). The device identity stays
// valid; only the token is renewed.
func (c *Client) withSession(ctx context.Context, call func(*session) error) error {
	s, err := c.session(ctx)
	if err != nil {
		return err
	}
	if err = call(s); errors.Is(err, errUnauthorized) {
		if s, err = c.renew(ctx, s); err != nil {
			return err
		}
		err = call(s)
	}
	return err
}

// acquire takes the sign-in lock, giving up when ctx ends.
func (c *Client) acquire(ctx context.Context) (release func(), err error) {
	select {
	case c.lock <- struct{}{}:
		return func() { <-c.lock }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// session returns the signed-in session, signing in first if needed.
// A session is never changed once made; renewing replaces it.
func (c *Client) session(ctx context.Context) (*session, error) {
	release, err := c.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	if c.sess != nil {
		return c.sess, nil
	}
	if !c.lastFailed.IsZero() && time.Since(c.lastFailed) < signInBackoff {
		return nil, fmt.Errorf("playdevice: sign-in failed recently, retrying after %s", signInBackoff)
	}
	s, err := c.signIn(ctx)
	if err != nil {
		c.lastFailed = time.Now()
		return nil, fmt.Errorf("playdevice: sign-in: %w", err)
	}
	c.sess, c.lastFailed = s, time.Time{}
	return s, nil
}

// renew replaces an expired session's token. If another lookup already
// renewed it, that newer session is used instead of asking again.
func (c *Client) renew(ctx context.Context, old *session) (*session, error) {
	release, err := c.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	if c.sess != nil && c.sess != old {
		return c.sess, nil
	}
	tok, err := c.playToken(ctx, old.gsfID)
	if err != nil {
		c.sess, c.lastFailed = nil, time.Now()
		return nil, fmt.Errorf("playdevice: renewing token: %w", err)
	}
	s := *old
	s.authToken = tok
	c.sess = &s
	return c.sess, nil
}

func (c *Client) details(ctx context.Context, s *session, packageID string) (*gpproto.Item, Version, error) {
	u := baseURL + "/fdfe/details?doc=" + url.QueryEscape(packageID)
	payload, err := c.fdfe(ctx, s, http.MethodGet, u, nil)
	if err != nil {
		return nil, Version{}, err
	}
	item := payload.GetDetailsResponse().GetItem()
	app := item.GetDetails().GetAppDetails()
	if app == nil || app.GetVersionString() == "" {
		return nil, Version{}, ErrNotFound
	}
	dev := app.GetDeveloperName()
	if dev == "" {
		dev = item.GetCreator()
	}
	return item, Version{Name: app.GetVersionString(), Code: int64(app.GetVersionCode()), Title: item.GetTitle(), Developer: dev}, nil
}

// signIn registers the device with Play as a phone does on first boot:
// check in (which assigns the device id), sign the account in for Play,
// upload the device's hardware profile, and read the store's table of
// contents (which accepts the terms of service if Play asks).
func (c *Client) signIn(ctx context.Context) (*session, error) {
	s := &session{}

	checkin, err := c.checkIn(ctx)
	if err != nil {
		return nil, fmt.Errorf("check-in: %w", err)
	}
	s.gsfID = fmt.Sprintf("%x", checkin.GetAndroidId())
	s.checkinToken = checkin.GetDeviceCheckinConsistencyToken()

	if strings.HasPrefix(c.aasToken, "oauth2_4/") {
		// A one-time sign-in token (the oauth_token cookie from Google's
		// embedded sign-in page). Trade it for the account's lasting AAS
		// token, kept in memory: the sign-in token cannot be used twice, so a
		// restart needs a fresh one, or the aas_et/... token configured.
		aas, err := c.exchangeSignInToken(ctx, s.gsfID)
		if err != nil {
			return nil, fmt.Errorf("trading the oauth2_4 sign-in token: %w", err)
		}
		c.aasToken = aas
		log.Printf("playdevice: traded the one-time oauth2_4 sign-in token for an AAS token; after a restart, set PLAY_DEVICE_AAS_TOKEN to an aas_et/... token or a fresh oauth2_4 one")
	}
	if s.authToken, err = c.playToken(ctx, s.gsfID); err != nil {
		return nil, fmt.Errorf("token: %w", err)
	}

	body, err := proto.Marshal(&gpproto.UploadDeviceConfigRequest{DeviceConfiguration: c.device.GetDeviceConfigProto()})
	if err != nil {
		return nil, err
	}
	p, err := c.fdfe(ctx, s, http.MethodPost, baseURL+"/fdfe/uploadDeviceConfig", body)
	if err != nil {
		return nil, fmt.Errorf("device config: %w", err)
	}
	s.configToken = p.GetUploadDeviceConfigResponse().GetUploadDeviceConfigToken()

	p, err = c.fdfe(ctx, s, http.MethodGet, baseURL+"/fdfe/toc", nil)
	if err != nil {
		return nil, fmt.Errorf("toc: %w", err)
	}
	toc := p.GetTocResponse()
	if toc.GetTosContent() != "" && toc.GetTosToken() != "" {
		u := baseURL + "/fdfe/acceptTos?toscme=false&tost=" + url.QueryEscape(toc.GetTosToken())
		if _, err := c.fdfe(ctx, s, http.MethodPost, u, nil); err != nil {
			return nil, fmt.Errorf("accept terms: %w", err)
		}
	}
	s.cookie = toc.GetCookie()
	return s, nil
}

func (c *Client) checkIn(ctx context.Context) (*gpproto.AndroidCheckinResponse, error) {
	body, err := proto.Marshal(c.device.GenerateAndroidCheckInRequest())
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/checkin", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-protobuffer")
	req.Header.Set("User-Agent", c.device.GetAuthUserAgent())
	b, status, err := c.do(req)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("status %d", status)
	}
	resp := &gpproto.AndroidCheckinResponse{}
	if err := proto.Unmarshal(b, resp); err != nil {
		return nil, err
	}
	if resp.GetAndroidId() == 0 {
		return nil, errors.New("no device id in response")
	}
	return resp, nil
}

// playToken trades the account's AAS token for a short-lived OAuth token
// scoped to Google Play, as the Play Store app does.
func (c *Client) playToken(ctx context.Context, gsfID string) (string, error) {
	b := c.device.Build
	form := url.Values{
		"androidId":                    {gsfID},
		"sdk_version":                  {strconv.Itoa(int(b.GetSdkVersion()))},
		"email":                        {c.email},
		"google_play_services_version": {strconv.Itoa(int(b.GetGoogleServices()))},
		"device_country":               {c.country},
		"lang":                         {strings.ReplaceAll(c.locale, "_", "-")},
		"callerSig":                    {clientSig},
		"client_sig":                   {clientSig},
		"callerPkg":                    {"com.google.android.gms"},
		"app":                          {"com.google.android.gms"},
		"service":                      {"oauth2:https://www.googleapis.com/auth/googleplay"},
		"Token":                        {c.aasToken},
		"oauth2_foreground":            {"1"},
		"token_request_options":        {"CAA4AVAB"},
		"check_email":                  {"1"},
		"system_partition":             {"1"},
	}
	// Sent as a form body, not in the URL, so the token never lands in a
	// proxy's or Google's request-line logs.
	vals, status, err := c.authForm(ctx, gsfID, form)
	if err != nil {
		return "", err
	}
	if t := vals["Auth"]; t != "" {
		return t, nil
	}
	if e := vals["Error"]; e == "BadAuthentication" {
		return "", fmt.Errorf("status %d: %s (Google refused PLAY_DEVICE_AAS_TOKEN for PLAY_DEVICE_EMAIL: "+
			"it must be the aas_et/... token issued for exactly that account, and is revoked by a password change or sign-out)", status, e)
	} else if e != "" {
		return "", fmt.Errorf("status %d: %s", status, e)
	}
	return "", fmt.Errorf("status %d: no token in response", status)
}

// exchangeSignInToken trades a one-time oauth2_4/... sign-in token for the
// account's AAS token, as Android's add-account flow does.
func (c *Client) exchangeSignInToken(ctx context.Context, gsfID string) (string, error) {
	b := c.device.Build
	form := url.Values{
		"accountType":                  {"HOSTED_OR_GOOGLE"},
		"Email":                        {c.email},
		"has_permission":               {"1"},
		"add_account":                  {"1"},
		"ACCESS_TOKEN":                 {"1"},
		"Token":                        {c.aasToken},
		"service":                      {"ac2dm"},
		"source":                       {"android"},
		"androidId":                    {gsfID},
		"device_country":               {c.country},
		"operatorCountry":              {c.country},
		"lang":                         {strings.ReplaceAll(c.locale, "_", "-")},
		"sdk_version":                  {strconv.Itoa(int(b.GetSdkVersion()))},
		"google_play_services_version": {strconv.Itoa(int(b.GetGoogleServices()))},
		"client_sig":                   {clientSig},
		"callerSig":                    {clientSig},
		"droidguard_results":           {"dummy123"},
	}
	vals, status, err := c.authForm(ctx, gsfID, form)
	if err != nil {
		return "", err
	}
	if t := vals["Token"]; strings.HasPrefix(t, "aas_et/") {
		return t, nil
	}
	if e := vals["Error"]; e != "" {
		return "", fmt.Errorf("status %d: %s (the sign-in token works once and expires within minutes)", status, e)
	}
	return "", fmt.Errorf("status %d: no AAS token in response", status)
}

// authForm posts a form to Google's account endpoint and parses its
// key=value lines.
func (c *Client) authForm(ctx context.Context, gsfID string, form url.Values) (map[string]string, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/auth", strings.NewReader(form.Encode()))
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("app", "com.google.android.gms")
	req.Header.Set("device", gsfID)
	req.Header.Set("User-Agent", c.device.GetAuthUserAgent())
	body, status, err := c.do(req)
	if err != nil {
		return nil, status, err
	}
	vals := map[string]string{}
	for _, line := range strings.Split(string(body), "\n") {
		if k, v, ok := strings.Cut(strings.TrimSpace(line), "="); ok {
			vals[k] = v
		}
	}
	return vals, status, nil
}

// cleanSecret drops what pasting into a dashboard tends to add: spaces,
// line breaks and surrounding quotes.
func cleanSecret(v string) string {
	v = strings.TrimSpace(v)
	if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
		v = strings.TrimSpace(v[1 : len(v)-1])
	}
	return v
}

// fdfe calls one of Play's device endpoints with the headers a phone sends.
func (c *Client) fdfe(ctx context.Context, s *session, method, u string, body []byte) (*gpproto.Payload, error) {
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rd)
	if err != nil {
		return nil, err
	}
	h := req.Header
	if body != nil {
		h.Set("Content-Type", "application/x-protobuf")
	}
	h.Set("Authorization", "Bearer "+s.authToken)
	h.Set("User-Agent", userAgent(c.device))
	h.Set("X-DFE-Device-Id", s.gsfID)
	h.Set("Accept-Language", strings.ReplaceAll(c.locale, "_", "-"))
	h.Set("X-DFE-Encoded-Targets", "CAEaSuMFBdCPgQYJxAIED+cBfS+6AVYBIQojDSI3hAEODGxYvQGMAhRMWQEVWxniBQSSAjycAuESkgrgBeAfgCv4KI8VgxHqGNxrRbkI")
	h.Set("X-DFE-Client-Id", "am-google")
	h.Set("X-DFE-Network-Type", "4")
	h.Set("X-DFE-Content-Filters", "")
	h.Set("X-Limit-Ad-Tracking-Enabled", "false")
	h.Set("X-Ad-Id", "00000000-0000-0000-0000-000000000000")
	h.Set("X-DFE-UserLanguages", c.locale)
	h.Set("X-DFE-Request-Params", "timeoutMs=4000")
	if c.device.SimOperator != "" {
		h.Set("X-DFE-MCCMNC", c.device.SimOperator)
	}
	if s.checkinToken != "" {
		h.Set("X-DFE-Device-Checkin-Consistency-Token", s.checkinToken)
	}
	if s.configToken != "" {
		h.Set("X-DFE-Device-Config-Token", s.configToken)
	}
	if s.cookie != "" {
		h.Set("X-DFE-Cookie", s.cookie)
	}

	b, status, err := c.do(req)
	if err != nil {
		return nil, err
	}
	switch {
	case status == http.StatusUnauthorized:
		return nil, errUnauthorized
	case status == http.StatusNotFound:
		return nil, ErrNotFound
	case status == http.StatusTooManyRequests:
		return nil, fmt.Errorf("%s: %w", req.URL.Path, ErrLimited)
	case status != http.StatusOK:
		return nil, fmt.Errorf("%s: status %d", req.URL.Path, status)
	}
	wrapper := &gpproto.ResponseWrapper{}
	if err := proto.Unmarshal(b, wrapper); err != nil {
		return nil, fmt.Errorf("%s: %w", req.URL.Path, err)
	}
	if wrapper.GetPayload() == nil {
		return nil, fmt.Errorf("%s: empty payload", req.URL.Path)
	}
	return wrapper.GetPayload(), nil
}

func (c *Client) do(req *http.Request) ([]byte, int, error) {
	res, err := c.httpc.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, maxBodyBytes+1))
	if err != nil {
		return nil, res.StatusCode, err
	}
	if len(b) > maxBodyBytes {
		return nil, res.StatusCode, errors.New("response too large")
	}
	return b, res.StatusCode, nil
}
