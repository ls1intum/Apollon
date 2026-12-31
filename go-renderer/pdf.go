// Package diagram writes single-page vector PDFs using the same geometry as SVG.
package diagram

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"io"
	"math"
	"strconv"
	"sync"
)

// RenderPDF exports an Apollon model to a searchable vector PDF with embedded Inter.
func RenderPDF(raw []byte) ([]byte, error) { return Options{}.RenderPDF(raw) }

// RenderPDF uses the four Inter styles from the TypeScript converter. Additional
// fonts supplied in Options are used as fallbacks for missing glyphs. These must
// have embeddable TrueType outlines. Unsupported characters return an error.
func (options Options) RenderPDF(raw []byte) ([]byte, error) {
	fonts, err := options.pdfFonts()
	if err != nil {
		return nil, err
	}
	options.Fonts = fonts
	options.EmbedInter = false
	svg, err := options.Render(raw)
	if err != nil {
		return nil, err
	}
	doc, err := convertPDF(svg, fonts, nil)
	if err != nil {
		return nil, err
	}
	return doc.finish()
}

func convertPDF(svg []byte, fonts *Fonts, colors map[string]string) (*pdfPage, error) {
	doc := &pdfPage{colors: colors, typography: typography{fonts: fonts}, fonts: make([]*pdfFont, len(fonts.sources))}
	doc.Grow(len(svg) / 2)
	if err := doc.convert(svg); err != nil {
		return nil, err
	}
	return doc, nil
}

// pdfFonts selects the faces for the internal SVG, omitting family names that
// only an external SVG viewer needs.
func (options Options) pdfFonts() (*Fonts, error) {
	if options.Fonts != nil && len(options.Fonts.sources) > 0 {
		return &Fonts{sources: options.Fonts.sources}, nil
	}
	return interFonts()
}

type pdfPage struct {
	colors     map[string]string // replacements for a theme, nil for the original colors
	actualText bool
	line       []pdfGlyph
	bytes.Buffer
	width, height float64
	typography    typography
	fonts         []*pdfFont
}

// PDF allows decimals but no exponent notation. Four digits after the decimal
// point are sufficient even for the small transforms used by message arrows.
func (p *pdfPage) numbers(op string, values ...float64) {
	for _, v := range values {
		if i := int64(v); float64(i) == v {
			p.Write(strconv.AppendInt(p.AvailableBuffer(), i, 10))
		} else {
			precision := 1e4
			if op == "cm" {
				precision = 1e8
			}
			v = math.Round(v*precision) / precision
			p.Write(strconv.AppendFloat(p.AvailableBuffer(), v, 'f', -1, 64))
		}
		p.WriteByte(' ')
	}
	p.WriteString(op)
	p.WriteByte('\n')
}

type pdfFile struct {
	bytes.Buffer
	offsets []int
}

func (f *pdfFile) begin() int {
	f.offsets = append(f.offsets, f.Len())
	fmt.Fprintf(f, "%d 0 obj\n", len(f.offsets))
	return len(f.offsets)
}

func (f *pdfFile) object(body string, args ...any) int {
	id := f.begin()
	fmt.Fprintf(f, body, args...)
	f.WriteString("\nendobj\n")
	return id
}

// Reuse compressor workspaces only. No document, glyph subset or rendered
// output is retained between requests.
var compressors = sync.Pool{New: func() any {
	z, _ := zlib.NewWriterLevel(io.Discard, zlib.BestSpeed)
	return z
}}

func (f *pdfFile) stream(data []byte, extra string) int {
	id := f.begin()
	f.WriteString("<< /Length ")
	start := f.Len()
	f.WriteString("           /Filter /FlateDecode " + extra + " >>\nstream\n")
	offset := f.Len()
	z := compressors.Get().(*zlib.Writer)
	z.Reset(&f.Buffer)
	_, _ = z.Write(data)
	_ = z.Close()
	z.Reset(io.Discard)
	compressors.Put(z)
	copy(f.Bytes()[start:], strconv.Itoa(f.Len()-offset))
	f.WriteString("\nendstream\nendobj\n")
	return id
}

func (p *pdfPage) finish() ([]byte, error) {
	var f pdfFile
	f.Grow(8192 + p.Len()/2)
	f.WriteString("%PDF-1.7\n%\xe2\xe3\xcf\xd3\n")
	f.object("<< /Type /Catalog /Pages 2 0 R >>")
	f.object("<< /Type /Pages /Count 1 /Kids [3 0 R] >>")
	// Reserve object 3 for the page so resources can be written in one pass.
	f.offsets = append(f.offsets, 0)
	contents := f.stream(p.Bytes(), "")
	var resources bytes.Buffer
	for i, font := range p.fonts {
		if font == nil {
			continue
		}
		id, err := font.embed(&f)
		if err != nil {
			return nil, err
		}
		fmt.Fprintf(&resources, " /F%d %d 0 R", i, id)
	}
	f.offsets[2] = f.Len()
	fmt.Fprintf(&f, "3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.4f %.4f] /Contents %d 0 R /Resources << /Font <<%s >> >> >>\nendobj\n", p.width, p.height, contents, resources.Bytes())
	start := f.Len()
	fmt.Fprintf(&f, "xref\n0 %d\n0000000000 65535 f \n", len(f.offsets)+1)
	for _, offset := range f.offsets {
		fmt.Fprintf(&f, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&f, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(f.offsets)+1, start)
	return f.Bytes(), nil
}
