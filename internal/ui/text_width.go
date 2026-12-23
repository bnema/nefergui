package ui

import (
	"bnema.dev/nefergui/internal/css"
	"bnema.dev/nefergui/internal/layout"
)

// TextWidth is the unwrapped (max-content) width, in logical pixels, that
// n.Text(text, options...) would have as the next child of n, without margins,
// padding or border: use it in the view to shorten a text. It adds nothing to
// the tree and may be called any number of times. It is 0 for an invalid Node,
// an empty text or a text styled display: none. Width limits of the style are
// not applied.
//
// The style is resolved now, from n and its ancestors as they stand, including
// their :hover, :focus and :checked state. Not taken into account: :hover,
// :active and :focus rules on the text itself, and changes made to n or an
// ancestor after the call (such as the highlight of a menu item, set after the
// view).
//
// Shaping is cached per text and style, so a repeated call does not allocate.
// An Inline option is parsed and resolved again on every call, which does:
// prefer Class.
func (n Node) TextWidth(text string, options ...ContainerOption) float64 {
	if !n.valid() || text == "" {
		return 0
	}
	f := n.frame
	if f.owner == nil || f.owner.textEngine == nil || f.styles == nil {
		return 0
	}
	// A scratch element takes the options; only its classes' storage is kept.
	e := element{typ: "text", classes: f.owner.probeClasses[:0]}
	applyOptions(&e, options)
	f.owner.probeClasses = e.classes
	// No state flags: the text does not exist, so nothing points at it.
	style := f.styles.Compute(&css.Element{Type: e.typ, ID: e.id, Classes: e.classes, Inline: e.inline}, f.styleNow(n.element)).Style
	if style.Display == css.KeywordNone {
		return 0
	}
	l, err := f.owner.textEngine.Measure(text, layout.TextRequest(style), 0)
	if err != nil {
		return 0
	}
	return l.Width
}

// styleNow computes the style of e and its ancestors from their current state.
// The style computed when an element was appended misses what its component
// set just after, such as a checked row.
func (f *Frame) styleNow(e *element) *css.Computed {
	if e == nil {
		return nil
	}
	parent := f.styleNow(e.parent)
	return f.styles.Compute(&css.Element{Type: e.typ, ID: e.id, Classes: e.classes, Inline: e.inline, State: f.state.flags(e)}, parent)
}
