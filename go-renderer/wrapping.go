package diagram

import (
	"math"
	"strings"
	"unicode"

	"github.com/go-text/typesetting/segmenter"
)

// Preserve Unicode break opportunities except inside slash-separated
// words. Pretext treats those as one run and prefers breaks after hyphens.
func labelWords(text string) []string {
	var words []string
	var seg segmenter.Segmenter
	for i, paragraph := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		if i > 0 {
			words = append(words, "\n")
		}
		runes := []rune(paragraph)
		start := 0
		seg.Init(runes)
		it := seg.LineIterator()
		for it.Next() {
			line := it.Line()
			end := line.Offset + len(line.Text)
			if end < len(runes) && runes[end-1] == '/' {
				continue
			}
			words = append(words, string(runes[start:end]))
			start = end
		}
	}
	return words
}

// A cursor is local to one trial line count. Keep the original words
// intact so ellipse and diamond trials can restart from the beginning.
type lineCursor struct {
	words []string
	rest  string
	split []string
}

func (c *lineCursor) done() bool { return len(c.words) == 0 && c.rest == "" }

func (c *lineCursor) next(m *typography, width float64, style string) string {
	line := ""
	for !c.done() {
		if c.rest == "" {
			c.rest, c.words = c.words[0], c.words[1:]
		}
		if c.rest == "\n" {
			c.rest = ""
			break
		}
		if len(c.split) > 0 {
			line = c.fitPrefix(m, width, style)
			if c.rest != "" {
				break
			}
			continue
		}
		candidate := line + c.rest
		if m.width(strings.TrimRight(candidate, " "), style) <= width {
			line, c.rest = candidate, ""
			continue
		}
		if line == "" {
			c.split = clusters(c.rest)
			line = c.fitPrefix(m, width, style)
		}
		break
	}
	return line
}

// Whole words include kerning. To split an overflowing word, Chromium's
// Pretext layout sums isolated grapheme advances. Always make progress at
// the narrow tips of a diamond, even if a single cluster is too wide.
func (c *lineCursor) fitPrefix(m *typography, width float64, style string) string {
	end := 0
	for _, g := range c.split {
		width -= m.width(g, style)
		if end > 0 && width < 0 {
			break
		}
		end += len(g)
		c.split = c.split[1:]
	}
	line := c.rest[:end]
	c.rest = c.rest[end:]
	return line
}

func truncateLabel(lines []string) {
	last := len(lines) - 1
	lines[last] = strings.TrimRightFunc(lines[last], unicode.IsSpace) + "…"
}

func (m *typography) linesFor(text string, w float64, limit int) []string {
	return m.wrap(text, w, limit, "bold")
}

func (m *typography) wrap(text string, w float64, limit int, style string) []string {
	if limit <= 0 {
		return nil
	}
	cursor := lineCursor{words: labelWords(text)}
	var lines []string
	for !cursor.done() {
		if len(lines) == limit {
			truncateLabel(lines)
			break
		}
		lines = append(lines, cursor.next(m, max(1, w), style))
	}
	return lines
}

// shapeLines tries progressively taller centered blocks, measuring the
// narrowest point of each row. This mirrors the editor's layoutTextInShape
// with 8px horizontal and 6px vertical padding and a limit of 32 rows.
func (m *typography) shapeLines(text string, b box, fraction func(float64) float64) []string {
	width, height := b.w-16, b.h-12
	if text == "" || width <= 0 || height <= 0 {
		return nil
	}
	words := labelWords(text)
	var best []string
	for count := 1; count <= 32 && float64(count*nameLineHeight) < height; count++ {
		cursor := lineCursor{words: words}
		lines := make([]string, 0, count)
		for row := 0; row < count && !cursor.done(); row++ {
			edge := float64(max(count-2*row, 2*row-count+2)) * nameLineHeight
			lines = append(lines, cursor.next(m, width*fraction(edge/height), "bold"))
		}
		if cursor.done() {
			return lines
		}
		best = lines
	}
	if len(best) == 0 {
		return m.linesFor(text, width, 1)
	}
	truncateLabel(best)
	return best
}

func (m *typography) ellipseLines(text string, b box) []string {
	return m.shapeLines(text, b, func(ratio float64) float64 { return math.Sqrt(1 - ratio*ratio) })
}

func (m *typography) diamondLines(text string, b box) []string {
	return m.shapeLines(text, b, func(ratio float64) float64 { return 1 - ratio })
}
