package playdevice

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ark3us/gplayapi-go/gpproto"
	"google.golang.org/protobuf/proto"
)

// regionPlay offers apps only from its own country's catalogue.
type regionPlay struct {
	fakePlay
	has     map[string]bool
	badAuth bool
	asked   int
}

func (p *regionPlay) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Path != "/fdfe/details" {
		p.fakePlay.badAuth = p.badAuth
		return p.fakePlay.RoundTrip(r)
	}
	p.asked++
	if !p.has[r.URL.Query().Get("doc")] {
		w := httptest.NewRecorder()
		b, _ := proto.Marshal(&gpproto.ResponseWrapper{Payload: &gpproto.Payload{DetailsResponse: &gpproto.DetailsResponse{}}})
		w.Write(b)
		return w.Result(), nil
	}
	return p.fakePlay.RoundTrip(r)
}

func TestChainTriesTheNextAccountOnlyWhenNeeded(t *testing.T) {
	india := &regionPlay{has: map[string]bool{"com.whatsapp": true}}
	us := &regionPlay{has: map[string]bool{"com.whatsapp": true, "com.magicv.airbrush": true}}
	ch := Chain{
		New("in@example.com", "aas_et/in", "US", 0).WithTransport(india),
		New("us@example.com", "aas_et/us", "US", 0).WithTransport(us),
	}
	if _, err := ch.Version(context.Background(), "com.whatsapp"); err != nil {
		t.Fatal(err)
	}
	if us.asked != 0 {
		t.Errorf("backup account asked although the first one answered")
	}
	v, err := ch.Version(context.Background(), "com.magicv.airbrush")
	if err != nil || v.Name == "" {
		t.Fatalf("got %+v, %v", v, err)
	}
	if _, err := ch.Version(context.Background(), "com.nowhere"); err != ErrNotFound {
		t.Errorf("missing everywhere: got %v, want ErrNotFound", err)
	}
}

func TestChainReportsABrokenBackupAccount(t *testing.T) {
	ch := Chain{
		New("in@example.com", "aas_et/in", "US", 0).WithTransport(&regionPlay{has: map[string]bool{}}),
		New("us@example.com", "aas_et/us", "US", 0).WithTransport(&regionPlay{badAuth: true}),
	}
	_, err := ch.Version(context.Background(), "com.magicv.airbrush")
	if err == nil || errors.Is(err, ErrNotFound) {
		t.Errorf("got %v, want the backup's sign-in error", err)
	}
}
