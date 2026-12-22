// Package diagram embeds only the TrueType glyphs painted on a PDF page.
package diagram

import (
	"bytes"
	"embed"
	"encoding/binary"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"unicode/utf16"

	tt "github.com/tdewolff/font"
)

//go:embed fonts/Inter-*.ttf fonts/inter-*.woff2
var fontFiles embed.FS

var interFonts = sync.OnceValues(func() (*Fonts, error) {
	set := &Fonts{}
	seen := map[string]bool{}
	for _, style := range []string{"Regular", "Bold", "Italic", "BoldItalic"} {
		name := "fonts/Inter-" + style + ".ttf"
		data, err := fontFiles.ReadFile(name)
		if err != nil {
			return nil, err
		}
		if err = set.addFont(data, name, seen); err != nil {
			return nil, err
		}
	}
	// No need to rewrite SVG font-family attributes for the internal PDF pass.
	set.families = nil
	return set, nil
})

// Fonts are immutable. Parse outlines lazily so loading an SVG fallback
// family does not require the PDF subsetter to support its format.
type fontProgram struct{ parse func() (*tt.SFNT, error) }

func newFontProgram(data []byte, index int) *fontProgram {
	return &fontProgram{sync.OnceValues(func() (*tt.SFNT, error) {
		sfnt, err := tt.ParseSFNT(data, index)
		if err != nil {
			return nil, err
		}
		if !sfnt.IsTrueType {
			return nil, fmt.Errorf("PDF requires TrueType outlines")
		}
		return sfnt, nil
	})}
}

type glyphText struct {
	gid  uint16
	text string
}

type pdfFont struct {
	source   *tt.SFNT
	name     string
	cids     map[uint16]uint16
	variants map[glyphText]uint16
	overflow bool
	ids      []uint16
	text     []string
}

func (p *pdfPage) useFont(index int) (*pdfFont, error) {
	if f := p.fonts[index]; f != nil {
		return f, nil
	}
	src := p.typography.fonts.sources[index]
	sfnt, err := src.pdf.parse()
	if err != nil {
		return nil, err
	}
	name := "Fallback" + strconv.Itoa(index)
	if sfnt.Name != nil {
		for _, record := range sfnt.Name.Get(tt.NamePostScript) {
			candidate := record.String()
			if candidate != "" && strings.Trim(candidate, "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_.") == "" {
				name = candidate
				break
			}
		}
	}
	f := &pdfFont{source: sfnt, name: "APOLL" + string('A'+rune(index%26)) + "+" + name, cids: make(map[uint16]uint16), ids: []uint16{0}, text: []string{""}}
	p.fonts[index] = f
	return f, nil
}

// A CID names a painted glyph and its Unicode meaning. The subsetter
// preserves request order, so a glyph used with two different clusters
// can have two CIDs pointing to identical outlines. Keep the common case
// (one meaning per glyph) on the integer lookup path.
func (f *pdfFont) cid(gid uint16, text string) uint16 {
	first := f.cids[gid]
	if first != 0 {
		if f.text[first] == text {
			return first
		}
		if id := f.variants[glyphText{gid, text}]; id != 0 {
			return id
		}
	}
	if len(f.ids) >= math.MaxUint16 {
		f.overflow = true
		return 0
	}
	id := uint16(len(f.ids))
	if first == 0 {
		f.cids[gid] = id
	} else {
		if f.variants == nil {
			f.variants = make(map[glyphText]uint16)
		}
		f.variants[glyphText{gid, text}] = id
	}
	f.ids = append(f.ids, gid)
	f.text = append(f.text, text)
	return id
}

func writeHex(out *bytes.Buffer, id uint16) {
	const hex = "0123456789ABCDEF"
	out.WriteByte(hex[id>>12])
	out.WriteByte(hex[id>>8&15])
	out.WriteByte(hex[id>>4&15])
	out.WriteByte(hex[id&15])
}

func writeUTF16(out *bytes.Buffer, text string) {
	for _, r := range text {
		if r > 0xffff {
			hi, lo := utf16.EncodeRune(r)
			writeHex(out, uint16(hi))
			writeHex(out, uint16(lo))
		} else {
			writeHex(out, uint16(r))
		}
	}
}

func (f *pdfFont) cmap() []byte {
	var out bytes.Buffer
	out.WriteString(`/CIDInit /ProcSet findresource begin
12 dict begin
begincmap
/CIDSystemInfo << /Registry (Adobe) /Ordering (UCS) /Supplement 0 >> def
/CMapName /Adobe-Identity-UCS def
/CMapType 2 def
1 begincodespacerange
<0000> <FFFF>
endcodespacerange
`)
	// Omit glyphs that only paint part of another character. Each block
	// maps at most 100 consecutive character codes with nonempty text.
	for start := 1; start < len(f.text); {
		if f.text[start] == "" {
			start++
			continue
		}
		end := start + 1
		for end < len(f.text) && end-start < 100 && f.text[end] != "" {
			end++
		}
		fmt.Fprintf(&out, "%d beginbfchar\n", end-start)
		for i := start; i < end; i++ {
			out.WriteByte('<')
			writeHex(&out, uint16(i))
			out.WriteString("> <")
			writeUTF16(&out, f.text[i])
			out.WriteString(">\n")
		}
		out.WriteString("endbfchar\n")
		start = end
	}
	out.WriteString("endcmap\nCMapName currentdict /CMap defineresource pop\nend\nend")
	return out.Bytes()
}

func (f *pdfFont) units(value int) int {
	return int(math.Round(float64(value) * 1000 / float64(f.source.UnitsPerEm())))
}

func (f *pdfFont) width(gid uint16) int { return f.units(int(f.source.GlyphAdvance(gid))) }

func (f *pdfFont) embed(file *pdfFile) (int, error) {
	if f.overflow {
		return 0, fmt.Errorf("too many glyph mappings for %s", f.name)
	}
	subset, err := f.source.Subset(f.ids, tt.SubsetOptions{Tables: tt.KeepPDFTables})
	if err != nil {
		return 0, fmt.Errorf("subset %s: %w", f.name, err)
	}
	program := subset.Write()
	if err := restoreFontTimestamp(program, f.source.Tables["head"]); err != nil {
		return 0, fmt.Errorf("font metadata for %s: %w", f.name, err)
	}
	stream := file.stream(program, "/Length1 "+strconv.Itoa(len(program)))
	h := f.source.Head
	asc := f.units(int(f.source.Hhea.Ascender))
	desc := f.units(int(f.source.Hhea.Descender))
	flags, angle := 4, 0
	if f.source.Post != nil && f.source.Post.ItalicAngle != 0 {
		flags |= 64
		angle = int(f.source.Post.ItalicAngle)
	}
	descriptor := file.object("<< /Type /FontDescriptor /FontName /%s /Flags %d /ItalicAngle %d /Ascent %d /Descent %d /CapHeight %d /StemV 80 /FontBBox [%d %d %d %d] /FontFile2 %d 0 R >>", f.name, flags, angle, asc, desc, asc, f.units(int(h.XMin)), f.units(int(h.YMin)), f.units(int(h.XMax)), f.units(int(h.YMax)), stream)
	var widths bytes.Buffer
	for _, gid := range f.ids {
		widths.Write(strconv.AppendInt(widths.AvailableBuffer(), int64(f.width(gid)), 10))
		widths.WriteByte(' ')
	}
	descendant := file.object("<< /Type /Font /Subtype /CIDFontType2 /BaseFont /%s /CIDSystemInfo << /Registry (Adobe) /Ordering (Identity) /Supplement 0 >> /FontDescriptor %d 0 R /CIDToGIDMap /Identity /W [0 [%s]] >>", f.name, descriptor, widths.Bytes())
	unicode := file.stream(f.cmap(), "")
	return file.object("<< /Type /Font /Subtype /Type0 /BaseFont /%s /Encoding /Identity-H /DescendantFonts [%d 0 R] /ToUnicode %d 0 R >>", f.name, descendant, unicode), nil
}

// The subsetter stamps each new font with the wall clock, so even identical
// renderings could differ across a second boundary. Use the source font's
// modified time. This touches only the private, freshly serialized subset.
// See the OpenType head and sfnt table directory specifications.
func restoreFontTimestamp(program, sourceHead []byte) error {
	const (
		directory  = 12
		recordSize = 16
		modified   = 28
		timeEnd    = 36
	)
	if len(program) < directory || len(program)%4 != 0 || len(sourceHead) < timeEnd {
		return fmt.Errorf("invalid TrueType header")
	}
	be := binary.BigEndian
	records := int(be.Uint16(program[4:]))
	if records > (len(program)-directory)/recordSize {
		return fmt.Errorf("truncated TrueType directory")
	}
	for i := range records {
		entry := program[directory+i*recordSize:]
		if string(entry[:4]) != "head" {
			continue
		}
		offset, length := int(be.Uint32(entry[8:])), int(be.Uint32(entry[12:]))
		if offset < directory+records*recordSize || length < timeEnd || offset%4 != 0 || length > len(program)-offset {
			return fmt.Errorf("invalid head table")
		}
		head := program[offset : offset+(length+3)&^3]
		copy(head[modified:timeEnd], sourceHead[modified:timeEnd])
		// Both checksums are computed with checkSumAdjustment set to zero.
		be.PutUint32(head[8:], 0)
		be.PutUint32(entry[4:], fontChecksum(head))
		be.PutUint32(head[8:], 0xb1b0afba-fontChecksum(program))
		return nil
	}
	return fmt.Errorf("missing head table")
}

func fontChecksum(padded []byte) uint32 {
	var sum uint32
	for len(padded) >= 4 {
		sum += binary.BigEndian.Uint32(padded)
		padded = padded[4:]
	}
	return sum
}
