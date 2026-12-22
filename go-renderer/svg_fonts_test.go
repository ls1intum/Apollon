package diagram

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	tt "github.com/tdewolff/font"
)

var fontFace = regexp.MustCompile(`@font-face\{font-family:'Apollon Inter';font-weight:(\d+);font-style:(\w+);src:url\(data:font/(\w+);base64,([^)]+)\) format\('(\w+)'\)\}`)

// embeddedFaces lists "weight style format" for each embedded font and
// verifies that the data is the font it claims to be.
func embeddedFaces(t *testing.T, svg []byte) []string {
	t.Helper()
	var faces []string
	for _, m := range fontFace.FindAllSubmatch(svg, -1) {
		data, err := base64.StdEncoding.DecodeString(string(m[4]))
		if err != nil {
			t.Fatal(err)
		}
		magic, format := "wOF2", "woff2"
		if string(m[3]) == "ttf" {
			magic, format = "\x00\x01\x00\x00", "truetype"
		}
		if !bytes.HasPrefix(data, []byte(magic)) || string(m[5]) != format {
			t.Errorf("%s font declared as %s starts with %q", m[3], m[5], data[:4])
		}
		faces = append(faces, fmt.Sprintf("%s %s %s", m[1], m[2], m[3]))
	}
	if n := bytes.Count(svg, []byte("@font-face")); n != len(faces) {
		t.Fatalf("%d of %d font faces are readable", len(faces), n)
	}
	return faces
}

func TestEmbedOnlyUsedInterFaces(t *testing.T) {
	class := func(name, attribute string, abstract bool) string {
		return fmt.Sprintf(`{"version":"4.0.0","id":"d","title":"t","type":"ClassDiagram","edges":[],"assessments":{},"nodes":[
 {"id":"a","type":"class","position":{"x":0,"y":0},"width":200,"height":110,"measured":{"width":200,"height":110},
 "data":{"name":%q,"isAbstract":%t,"methods":[],"attributes":[{"id":"b","name":%q}]}}]}`, name, abstract, attribute)
	}
	const regular, bold, boldItalic = "400 normal woff2", "700 normal woff2", "700 italic woff2"
	for _, tc := range []struct {
		name, model string
		want        []string
	}{
		{"regular and bold", class("Ticket", "+ id: int", false), []string{regular, bold}},
		{"italic tspan", class("Ticket", "+ id: int", true), []string{regular, boldItalic}},
		{"blank label", class("Ticket", " ", false), []string{bold}},
		{"supported scripts", class("Größe", "Σ Привет ử", false), []string{regular, bold}},
		// Only the complete font has these. The other face stays small.
		{"arrow", class("Ticket", "a → b", false), []string{"400 normal ttf", bold}},
		{"escaped entity", class("A→<B>", "+ id: int", false), []string{regular, "700 normal ttf"}},
		// Embedding the complete font would not help here.
		{"script Inter lacks", class("図", "+ id: int", false), []string{regular, bold}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svg, err := Options{EmbedInter: true}.Render([]byte(tc.model))
			if err != nil {
				t.Fatal(err)
			}
			if got := embeddedFaces(t, svg); !slices.Equal(got, tc.want) {
				t.Errorf("embedded %q, want %q", got, tc.want)
			}
			if !strings.Contains(strings.Join(tc.want, " "), "ttf") && len(svg) > 300_000 {
				t.Errorf("SVG has %d bytes", len(svg))
			}
		})
	}
}

// A browser composes a letter and its accents before choosing a glyph.

// A browser composes a letter and its accents before choosing a glyph.
func TestComposedCharacterNeedsCompleteInter(t *testing.T) {
	if needsCompleteInter("e\u0301", 0) {
		t.Error("é is part of the compressed font")
	}
	if !needsCompleteInter("\u03b1\u0342", 0) {
		t.Error("ᾶ is only part of the complete font")
	}
}

func TestCompressedInterMatchesEditor(t *testing.T) {
	for i, face := range interFaces {
		embedded, err := fontFiles.ReadFile("fonts/" + face.compressed)
		if err != nil {
			t.Fatal(err)
		}
		original, err := os.ReadFile("../library/lib/assets/fonts/" + face.compressed)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(embedded, original) {
			t.Errorf("synchronize %s with the library", face.compressed)
		}
		sfnt, err := tt.ParseWOFF2(embedded)
		if err != nil {
			t.Fatal(err)
		}
		small, err := tt.ParseSFNT(sfnt, 0)
		if err != nil {
			t.Fatal(err)
		}
		data, err := fontFiles.ReadFile("fonts/" + face.complete)
		if err != nil {
			t.Fatal(err)
		}
		full, err := tt.ParseSFNT(data, 0)
		if err != nil {
			t.Fatal(err)
		}
		for r := rune(0x20); r <= 0x1ffff; r++ {
			want := full.GlyphIndex(r) != 0 && small.GlyphIndex(r) == 0
			if got := onlyInCompleteInter(r, i); got != want {
				t.Fatalf("%s: %U needs the complete font: %t, want %t", face.compressed, r, got, want)
			}
		}
	}
}
