package ui

import (
	"unicode/utf8"

	"bnema.dev/nefergui/internal/css"
	"bnema.dev/nefergui/internal/layout"
)

// Span colors the bytes [Start, End) of a Spans text with the color of the
// CSS rule matching span.<Class>, a child of the text element.
type Span struct {
	Start, End int
	Class      string
}

// Spans shows text like Text, with parts colored by spans: use it for syntax
// highlighting. Spans hold UTF-8 byte offsets into text, must be sorted and
// must not overlap; a span outside text, empty, reversed or overlapping the
// previous one is ignored, and an offset inside a rune moves to the rune's
// start. Text outside every span keeps the text's color.
//
// Each span takes the color of span.<Class> in the style sheet, computed with
// the text element as its parent, so rules like "text.code span.keyword" or
// "app.dark span.string" apply. Only color is used: spans never change the
// font or the layout; a ligature or cluster takes the color of its first
// character, and a text holds at most 254 distinct span colors (further ones
// keep the text's color). The spans slice is borrowed until Render or Measure returns
// (later frames keep it referenced but never read it); do not change it
// before. Build spans once, outside the view, so passing them allocates
// nothing.
func (n Node) Spans(text string, spans []Span, options ...ContainerOption) {
	child := n.child("text", "", options)
	if child.valid() {
		child.element.text = text
		child.element.spans = spans
	}
}

// resolveSpans computes the color of each span once the text element has its
// style. A small table on the stack maps the classes seen in this text to
// their color, so highlighted code, which changes class at almost every
// token, looks each class up in the style sheet once.
func (f *Frame) resolveSpans(e *element) {
	e.spanColors = e.spanColors[:0]
	if f.styles == nil || e.computed == nil {
		return
	}
	var table [8]struct {
		class string
		color css.Color
	}
	known := 0
	for i := range e.spans {
		c := e.spans[i].Class
		j := 0
		for j < known && table[j].class != c {
			j++
		}
		if j < known {
			e.spanColors = append(e.spanColors, table[j].color)
			continue
		}
		f.spanClass[0] = c
		color := f.styles.Compute(&css.Element{Type: "span", Classes: f.spanClass[:]}, e.computed).Style.Color
		if known < len(table) {
			table[known].class, table[known].color = c, color
			known++
		}
		e.spanColors = append(e.spanColors, color)
	}
	f.spanClass[0] = ""
}

// textSpans converts the element's byte spans to the layout's rune spans in
// one pass over the text, appending to dst.
func textSpans(dst []layout.TextSpan, e *element) []layout.TextSpan {
	if len(e.spans) == 0 || len(e.spanColors) != len(e.spans) {
		return dst
	}
	text := e.text
	b, r := 0, 0 // byte offset and rune index walked so far
	runeAt := func(off int) int {
		for b < off && b < len(text) {
			_, size := utf8.DecodeRuneInString(text[b:])
			if b+size > off {
				break // off is inside this rune: it moves to the rune's start
			}
			b += size
			r++
		}
		return r
	}
	end := 0
	for i, sp := range e.spans {
		if sp.Start < end || sp.End <= sp.Start || sp.End > len(text) {
			continue // overlapping, empty, reversed or out of range
		}
		start := runeAt(sp.Start)
		stop := runeAt(sp.End)
		if stop > start {
			dst = append(dst, layout.TextSpan{Start: start, End: stop, Color: e.spanColors[i]})
		}
		end = sp.End
	}
	return dst
}
