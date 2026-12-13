package models

import "testing"

// A trimmed ds:5 payload with only the "App support" block (index 69) filled.
func TestAppSupportFields(t *testing.T) {
	block := []interface{}{
		[]interface{}{nil, nil, nil, nil, nil, []interface{}{nil, nil, "https://example.com"}},
		[]interface{}{"help@example.com"},
		[]interface{}{"1 Main St\nSpringfield\nUS"},
		nil,
		[]interface{}{"Example Ltd", []interface{}{"legal@example.com"}, []interface{}{"2 Side St\nLondon"}, "+44 20 0000 0000"},
	}
	inner := make([]interface{}, 100)
	inner[69] = block
	data := []interface{}{nil, []interface{}{nil, nil, inner}}

	p := NewPlaystoreData("com.example", data)
	checks := [][2]string{
		{p.Website, "https://example.com"},
		{p.SupportEmail, "help@example.com"},
		{p.DeveloperAddress, "1 Main St, Springfield, US"},
		{p.DeveloperLegalName, "Example Ltd"},
		{p.DeveloperLegalEmail, "legal@example.com"},
		{p.DeveloperLegalAddress, "2 Side St, London"},
		{p.DeveloperPhone, "+44 20 0000 0000"},
	}
	for _, c := range checks {
		if got, want := c[0], c[1]; got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
	if _, v := p.GetField("developerPhone"); v != "+44 20 0000 0000" {
		t.Errorf("GetField developerPhone = %q", v)
	}
}
