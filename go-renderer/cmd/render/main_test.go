package main

import (
	"bytes"
	"net/http/httptest"
	"os"
	"testing"
)

func TestEndpoint(t *testing.T) {
	input, err := os.ReadFile("../../testdata/models/20.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name, query string
		body        []byte
		want        int
	}{
		{"valid", "?embedFonts=false", input, 200},
		{"no embedded fonts", "", input, 400},
		{"invalid model", "?embedFonts=false", []byte("{}"), 422},
		{"body too large", "?embedFonts=false", make([]byte, 4<<20+1), 413},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/api/converter/svg"+test.query, bytes.NewReader(test.body))
			w := httptest.NewRecorder()
			renderer{}.serveSVG(w, r)
			if w.Code != test.want {
				t.Fatalf("status %d, want %d", w.Code, test.want)
			}
			if test.want == 200 && (w.Header().Get("Content-Type") != "image/svg+xml" || w.Header().Get("Cache-Control") != "no-store" || !bytes.Contains(w.Body.Bytes(), []byte("Customer"))) {
				t.Fatal("missing SVG headers or body")
			}
		})
	}
}

func TestPDFEndpoint(t *testing.T) {
	input, err := os.ReadFile("../../testdata/models/20.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		body []byte
		want int
	}{{input, 200}, {[]byte("{}"), 422}, {make([]byte, 4<<20+1), 413}} {
		r := httptest.NewRequest("POST", "/api/converter/pdf", bytes.NewReader(test.body))
		w := httptest.NewRecorder()
		renderer{}.servePDF(w, r)
		if w.Code != test.want {
			t.Fatalf("status %d, want %d", w.Code, test.want)
		}
		if test.want == 200 && (w.Header().Get("Content-Type") != "application/pdf" || w.Header().Get("Cache-Control") != "no-store" || !bytes.HasPrefix(w.Body.Bytes(), []byte("%PDF-1.7"))) {
			t.Fatal("missing PDF headers or body")
		}
	}
}
