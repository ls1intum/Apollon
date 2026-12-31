package diagram

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"html"
	"io"
	"unicode"

	tokenize "github.com/tdewolff/parse/v2"
	"github.com/tdewolff/parse/v2/xml"
	"golang.org/x/text/unicode/norm"
)

// interFaces has the same order as the sources of interFonts.
var interFaces = [...]struct {
	weight                      int
	style, compressed, complete string
}{
	{400, "normal", "inter-400-normal.woff2", "Inter-Regular.ttf"},
	{700, "normal", "inter-700-normal.woff2", "Inter-Bold.ttf"},
	{400, "italic", "inter-400-italic.woff2", "Inter-Italic.ttf"},
	{700, "italic", "inter-700-italic.woff2", "Inter-BoldItalic.ttf"},
}

// compressedInter lists the ranges the editor's WOFF2 files keep.
// See RANGES in library/scripts/gen-fonts.mjs.
var compressedInter = &unicode.RangeTable{R16: []unicode.Range16{
	{Lo: 0x20, Hi: 0x7e, Stride: 1},
	{Lo: 0xa0, Hi: 0x24f, Stride: 1},
	{Lo: 0x300, Hi: 0x4ff, Stride: 1},
	{Lo: 0x1e00, Hi: 0x1eff, Stride: 1},
	{Lo: 0x2013, Hi: 0x2014, Stride: 1},
	{Lo: 0x2018, Hi: 0x201f, Stride: 1},
	{Lo: 0x2026, Hi: 0x2026, Stride: 1},
}}

type faceUse struct{ used, complete bool }

// writeInterCSS embeds the Inter faces that the labels in body use. The
// compressed files cover the scripts the editor supports. A face with any
// other Inter character is embedded completely, so its text keeps one font.
func writeInterCSS(out *bytes.Buffer, body []byte) error {
	faces, err := usedInterFaces(body)
	if err != nil {
		return err
	}
	opened := false
	for i, face := range interFaces {
		if !faces[i].used {
			continue
		}
		files, file, mime, format := webFonts, face.compressed, "woff2", "woff2"
		if faces[i].complete {
			files, file, mime, format = fontFiles, face.complete, "ttf", "truetype"
		}
		data, err := files.ReadFile("fonts/" + file)
		if err != nil {
			return err
		}
		if !opened {
			out.WriteString("<style>")
			opened = true
		}
		fmt.Fprintf(out, "@font-face{font-family:'Apollon Inter';font-weight:%d;font-style:%s;src:url(data:font/%s;base64,", face.weight, face.style, mime)
		encoder := base64.NewEncoder(base64.StdEncoding, out)
		if _, err := encoder.Write(data); err != nil {
			return err
		}
		if err := encoder.Close(); err != nil {
			return err
		}
		fmt.Fprintf(out, ") format('%s')}", format)
	}
	if opened {
		out.WriteString("</style>")
	}
	return nil
}

// usedInterFaces reads the font of each label from the SVG vocabulary that
// Render emits, with the same style rules as the PDF writer.
func usedInterFaces(body []byte) (faces [len(interFaces)]faceUse, err error) {
	lexer := xml.NewLexer(tokenize.NewInputBytes(body))
	stack := make([]svgElement, 1, 16)
	var e svgElement
	for {
		token, data := lexer.Next()
		switch token {
		case xml.ErrorToken:
			if lexer.Err() == io.EOF {
				return faces, nil
			}
			return faces, fmt.Errorf("invalid internal SVG: %w", lexer.Err())
		case xml.StartTagToken:
			e = svgElement{tag: string(lexer.Text()), svgStyle: stack[len(stack)-1].svgStyle}
		case xml.AttributeToken:
			key, val := string(lexer.Text()), lexer.AttrVal()
			if len(val) >= 2 && (key == "font-weight" || key == "font-style") {
				if err := e.attribute(key, string(val[1:len(val)-1])); err != nil {
					return faces, err
				}
			}
		case xml.StartTagCloseToken:
			stack = append(stack, e)
		case xml.EndTagToken:
			// The body closes the root element that Render opened before it.
			if len(stack) > 1 {
				stack = stack[:len(stack)-1]
			}
		case xml.TextToken:
			current := &stack[len(stack)-1]
			if current.tag != "text" && current.tag != "tspan" {
				continue
			}
			text := svgText(html.UnescapeString(string(data)))
			if text == "" {
				continue
			}
			i := 0
			if current.bold {
				i++
			}
			if current.italic {
				i += 2
			}
			faces[i].used = true
			faces[i].complete = faces[i].complete || needsCompleteInter(text, i)
		}
	}
}

// Browsers compose a letter and its accents before they choose a glyph.
func needsCompleteInter(text string, face int) bool {
	for _, s := range [...]string{text, norm.NFC.String(text)} {
		for _, r := range s {
			if onlyInCompleteInter(r, face) {
				return true
			}
		}
	}
	return false
}

func onlyInCompleteInter(r rune, face int) bool {
	if unicode.Is(compressedInter, r) {
		return false
	}
	fonts, err := interFonts()
	if err != nil {
		panic(err) // As in selectStyle, the built-in files are always valid.
	}
	_, ok := fonts.sources[face].font.NominalGlyph(r)
	return ok
}
