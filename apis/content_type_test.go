package apis

import (
	"net/http"
	"testing"
)

func TestSetFileHeaders(t *testing.T) {
	cases := []struct {
		name            string
		mimeType        string
		attachment      bool
		wantType        string
		wantDisposition bool
		wantCSP         bool
	}{
		{"png inline", "image/png", false, "image/png", false, true},
		{"jpg alias", "image/jpg", false, "image/jpeg", false, true},
		{"upper case", "IMAGE/PNG", false, "image/png", false, true},
		{"audio prefix", "audio/mpeg", false, "audio/mpeg", false, true},
		{"video prefix", "video/mp4", false, "video/mp4", false, true},
		{"text keeps charset", "text/plain; charset=utf-8", false, "text/plain; charset=utf-8", false, true},
		{"pdf without csp", "application/pdf", false, "application/pdf", false, false},
		{"download keeps attachment", "image/png", true, "image/png", true, true},
		{"svg is opaque", "image/svg+xml", false, opaqueMimeType, true, true},
		{"html is opaque", "text/html", false, opaqueMimeType, true, true},
		{"html with charset is opaque", "Text/HTML; charset=utf-8", false, opaqueMimeType, true, true},
		{"xhtml is opaque", "application/xhtml+xml", false, opaqueMimeType, true, true},
		{"xml is opaque", "text/xml", false, opaqueMimeType, true, true},
		{"empty is opaque", "", false, opaqueMimeType, true, true},
		{"malformed is opaque", "image/png;;", false, opaqueMimeType, true, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := http.Header{}
			setFileHeaders(h, tc.mimeType, "a b.svg", tc.attachment)

			if got := h.Get("Content-Type"); got != tc.wantType {
				t.Errorf("Content-Type = %q, want %q", got, tc.wantType)
			}

			if got := h.Get("Content-Disposition") != ""; got != tc.wantDisposition {
				t.Errorf("Content-Disposition = %q, want set %v", h.Get("Content-Disposition"), tc.wantDisposition)
			}

			if got := h.Get("Content-Security-Policy") != ""; got != tc.wantCSP {
				t.Errorf("Content-Security-Policy = %q, want set %v", h.Get("Content-Security-Policy"), tc.wantCSP)
			}
		})
	}
}
