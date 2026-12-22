package diagram

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	tt "github.com/tdewolff/font"
)

func TestInterMatchesServer(t *testing.T) {
	for _, style := range []string{"Regular", "Bold", "Italic", "BoldItalic"} {
		name := "Inter-" + style + ".ttf"
		embedded, err := fontFiles.ReadFile("fonts/" + name)
		if err != nil {
			t.Fatal(err)
		}
		original, err := os.ReadFile("../standalone/server/assets/fonts/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(embedded, original) {
			t.Errorf("synchronize %s with the server", name)
		}
	}
}

func pdfTool(t *testing.T, tool string, args ...string) string {
	t.Helper()
	cmd := exec.Command(tool, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil || stderr.Len() != 0 {
		t.Fatalf("%s: %v %s", tool, err, stderr.String())
	}
	return string(out)
}

func verifyPDF(t *testing.T, doc []byte) string {
	t.Helper()
	if !bytes.HasPrefix(doc, []byte("%PDF-1.7")) || !bytes.HasSuffix(doc, []byte("%%EOF\n")) || bytes.Contains(doc, []byte("/Subtype /Image")) {
		t.Fatal("expected a vector PDF")
	}
	if os.Getenv("APOLLON_CHECK_PDF") != "1" {
		return ""
	}
	file := filepath.Join(t.TempDir(), "diagram.pdf")
	if err := os.WriteFile(file, doc, 0600); err != nil {
		t.Fatal(err)
	}
	pdfTool(t, "qpdf", "--check", file)
	png := pdfTool(t, "pdftoppm", "-scale-to", "480", "-png", "-singlefile", file)
	if !strings.HasPrefix(png, "\x89PNG") {
		t.Fatal("failed to rasterize PDF")
	}
	return file
}

func TestPDFFixtures(t *testing.T) {
	for _, name := range fixtures(t) {
		t.Run(name, func(t *testing.T) {
			raw := fixture(t, name)
			doc, err := RenderPDF(raw)
			if err != nil {
				t.Fatal(err)
			}
			verifyPDF(t, doc)
		})
	}
}

func TestPDFStylesAndText(t *testing.T) {
	raw := fixture(t, "20")
	raw = bytes.Replace(raw, []byte(`"name":"Customer"`), []byte(`"name":"Café & Δ","isAbstract":true`), 1)
	raw = bytes.Replace(raw, []byte(`"id":"m-0"`), []byte(`"id":"m-0","isAbstract":true`), 1)
	doc, err := RenderPDF(raw)
	if err != nil {
		t.Fatal(err)
	}
	for _, style := range []string{"Regular", "Bold", "Italic", "BoldItalic"} {
		if !bytes.Contains(doc, []byte("+Inter-"+style+" ")) {
			t.Errorf("missing Inter-%s", style)
		}
	}
	if bytes.Count(doc, []byte("/ToUnicode ")) != 4 || bytes.Count(doc, []byte("/FontFile2 ")) != 4 {
		t.Fatal("expected four searchable embedded fonts")
	}
	if file := verifyPDF(t, doc); file != "" {
		text := pdfTool(t, "pdftotext", "-layout", file, "-")
		for _, value := range []string{"Café & Δ", "validate()", "Warehouse", "UUID"} {
			if !strings.Contains(text, value) {
				t.Errorf("missing %s in extracted text %q", value, text)
			}
		}
		info := strings.Fields(pdfTool(t, "pdffonts", file))
		if strings.Count(strings.Join(info, " "), "yes yes yes") != 4 {
			t.Fatalf("expected embedded, subset, searchable fonts: %v", info)
		}
	}
}

// Read the page operators for geometry and text-position assertions.
func pageOperators(t *testing.T, doc []byte) []byte {
	t.Helper()
	_, stream, ok := bytes.Cut(doc, []byte("\nstream\n"))
	if !ok {
		t.Fatal("missing PDF page contents")
	}
	z, err := zlib.NewReader(bytes.NewReader(stream))
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	ops, err := io.ReadAll(z)
	if err != nil || !bytes.Contains(ops, []byte("] TJ")) {
		t.Fatalf("missing PDF text operators: %v", err)
	}
	return ops
}

func TestPDFConcurrent(t *testing.T) {
	raw := fixture(t, "bpmn")
	doc, err := RenderPDF(raw)
	if err != nil {
		t.Fatal(err)
	}
	pageOperators(t, doc)
	for i := range 8 {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			got, err := RenderPDF(raw)
			if err != nil || !bytes.Equal(got, doc) {
				t.Fatalf("concurrent render: %v", err)
			}
		})
	}
}

func TestPDFRejectsMissingGlyphs(t *testing.T) {
	raw := bytes.Replace(fixture(t, "20"), []byte("Customer"), []byte("患者"), 1)
	if _, err := RenderPDF(raw); err == nil {
		t.Fatal("missing glyphs must fail explicitly")
	}
}

func TestPDFPageLimit(t *testing.T) {
	var d map[string]any
	if err := json.Unmarshal(fixture(t, "20"), &d); err != nil {
		t.Fatal(err)
	}
	d["edges"] = []any{}
	d["nodes"].([]any)[0].(map[string]any)["position"] = point{20000, 0}
	raw, _ := json.Marshal(d)
	doc, err := RenderPDF(raw)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(doc, []byte("/MediaBox [0 0 14400.0000 ")) {
		t.Fatal("expected proportional scaling to 14400 points")
	}
}

func BenchmarkPDF(b *testing.B) {
	for _, name := range []string{"20", "35", "50", "bpmn", "activity-50", "usecase-50"} {
		b.Run(name, func(b *testing.B) {
			raw := fixture(b, name)
			b.ReportAllocs()
			for b.Loop() {
				if _, err := RenderPDF(raw); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func TestPDFRoundedRectangle(t *testing.T) {
	var p pdfPage
	p.width, p.height = 200, 100
	p.rectangle(svgElement{x: 20, y: 10, w: 160, h: 80, rx: 10, ry: 10})
	p.WriteString("S\n")
	if !strings.Contains(p.String(), "30 90 l\n") {
		t.Fatal("the bottom edge must remain horizontal up to the corner")
	}
	doc, err := p.finish()
	if err != nil {
		t.Fatal(err)
	}
	if file := verifyPDF(t, doc); file != "" {
		data := pdfTool(t, "pdftoppm", "-r", "144", "-singlefile", "-png", file)
		img, err := png.Decode(strings.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		for x := 62; x < 338; x++ {
			for _, y := range []int{20, 180} {
				r, _, _, _ := img.At(x, y).RGBA()
				if r > 0x8000 {
					t.Fatalf("expected level border at (%d,%d)", x, y)
				}
			}
		}
	}
}

func TestPDFLabelPositions(t *testing.T) {
	fonts, err := interFonts()
	if err != nil {
		t.Fatal(err)
	}
	for _, style := range []string{"normal", "bold", "italic"} {
		p := pdfPage{typography: typography{fonts: fonts}, fonts: make([]*pdfFont, len(fonts.sources))}
		for _, text := range []string{"Warehouse", "- name: String", "+ validate(): bool", "Account", "Customer", "UUID", "OrderItem", "AVATAR", "processOrder()", "<<include>>", "<<extend>>"} {
			if !simpleLabel(text, style) {
				t.Errorf("expected fast path for %s", text)
			}
			p.line = nil
			advance, err := p.latin(text, style)
			if err != nil {
				t.Fatal(err)
			}
			if advance != p.typography.width(text, style)*1000/fontSize {
				t.Errorf("%s %q layout advance mismatch", style, text)
			}
			if os.Getenv("APOLLON_CHECK_PDF") != "1" {
				continue
			}
			file := "fonts/Inter-Regular.ttf"
			if style == "bold" {
				file = "fonts/Inter-Bold.ttf"
			} else if style == "italic" {
				file = "fonts/Inter-Italic.ttf"
			}
			// Compare with native HarfBuzz, independently of the generated Go tables.
			data := pdfTool(t, "hb-shape", file, "--font-size=2048", "--no-glyph-names", "--output-format=json", "--", text)
			var glyphs []struct {
				G      uint16
				Dx, Ax int
			}
			if err := json.Unmarshal([]byte(data), &glyphs); err != nil {
				t.Fatal(err)
			}
			if len(glyphs) != len(p.line) {
				t.Fatalf("%q glyph count mismatch", text)
			}
			pen := 0
			for i, g := range glyphs {
				got := p.line[i]
				if p.fonts[got.index].ids[got.cid] != g.G || got.x != float64(pen+g.Dx)*1000/2048 {
					t.Errorf("%s %q glyph %d differs from HarfBuzz", style, text, i)
				}
				pen += g.Ax
			}
			if advance != float64(pen)*1000/2048 {
				t.Errorf("%s %q total width differs from HarfBuzz", style, text)
			}
		}
	}
	for _, text := range []string{"(AB)", "11:10", "A -> B", "café", "Δ"} {
		if simpleLabel(text, "normal") {
			t.Errorf("expected contextual shaping for %q", text)
		}
	}
}

func TestPDFComplexText(t *testing.T) {
	path := os.Getenv("APOLLON_DEVANAGARI_FONT")
	if path == "" {
		t.Skip("set APOLLON_DEVANAGARI_FONT to an embeddable Devanagari TTF")
	}
	fonts, err := LoadFonts(path)
	if err != nil {
		t.Fatal(err)
	}
	const text = "हिन्दी परीक्षण"
	raw := bytes.Replace(fixture(t, "20"), []byte("Customer"), []byte(text), 1)
	doc, err := (Options{Fonts: fonts}).RenderPDF(raw)
	if err != nil {
		t.Fatal(err)
	}
	if file := verifyPDF(t, doc); file != "" {
		extracted := pdfTool(t, "pdftotext", "-layout", file, "-")
		if !strings.Contains(extracted, text) {
			t.Fatal("complex text did not round-trip", extracted)
		}
	}
}

func TestSubsetTimestamp(t *testing.T) {
	data, err := fontFiles.ReadFile("fonts/Inter-Regular.ttf")
	if err != nil {
		t.Fatal(err)
	}
	font, err := tt.ParseSFNT(data, 0)
	if err != nil {
		t.Fatal(err)
	}
	subset, err := font.Subset([]uint16{0, 1, 2}, tt.SubsetOptions{Tables: tt.KeepMinTables})
	if err != nil {
		t.Fatal(err)
	}
	// Exercise two distinct modification dates without sleeping or mocking time.
	program := subset.Write()
	source := bytes.Clone(font.Tables["head"])
	original := bytes.Clone(source)
	for _, stamp := range []uint64{3200000000, 3300000000} {
		binary.BigEndian.PutUint64(source[28:], stamp)
		if err := restoreFontTimestamp(program, source); err != nil {
			t.Fatal(err)
		}
		parsed, err := tt.ParseSFNT(bytes.Clone(program), 0)
		if err != nil {
			t.Fatal(err)
		}
		if binary.BigEndian.Uint64(parsed.Tables["head"][28:]) != stamp || fontChecksum(program) != 0xb1b0afba {
			t.Fatal("incorrect head timestamp or file checksum")
		}
	}
	if !bytes.Equal(original, font.Tables["head"]) {
		t.Fatal("modified shared source")
	}
}
