package ui

import (
	"fmt"
	"strings"
	"testing"
)

func TestAutoWidthInputScrollsWithinColumn(t *testing.T) {
	assertAutoWidthInputScroll(t, "column", 1)
}

func TestAutoWidthInputScrollsWithinRow(t *testing.T) {
	assertAutoWidthInputScroll(t, "row", 0)
}

func assertAutoWidthInputScroll(t *testing.T, direction string, shrink int) {
	t.Helper()
	r := geometryRuntime(t, fmt.Sprintf(`app {display:flex;flex-direction:%s;align-items:flex-start;width:100px;padding:0} input {width:auto;white-space:normal;flex-shrink:%d}`, direction, shrink))
	value := strings.Repeat("one two three ", 12)
	view := func(f *Frame) { f.Root().Input("single", &value) }
	r.Build(view)
	r.route(key("Tab"))
	r.Build(view)
	root := r.output.Tree
	input := root.Children[0]
	if input.Border.W > root.Content.W {
		t.Fatalf("input width %g exceeds flex container width %g", input.Border.W, root.Content.W)
	}
	if len(input.Lines) != 1 || input.ScrollX <= 0 || input.ScrollY != 0 {
		t.Fatalf("want one line and horizontal caret scroll; got %d lines, scroll (%g, %g)", len(input.Lines), input.ScrollX, input.ScrollY)
	}
	caret, ok := displayCommand(r, input.ID, "caret")
	if !ok || caret.Rect.X < input.Content.X || caret.Rect.X > input.Content.X+input.Content.W {
		t.Fatalf("caret outside input content: %+v, content %+v", caret.Rect, input.Content)
	}
}

func TestTextareaIgnoresInheritedWhiteSpace(t *testing.T) {
	r := geometryRuntime(t, `app {white-space:nowrap} textarea {width:65px;height:40px}`)
	value := "one two three four five six"
	r.Build(func(f *Frame) { f.Root().Textarea("multiline", &value) })
	if got := len(r.output.Tree.Children[0].Lines); got < 2 {
		t.Fatalf("textarea should wrap despite inherited nowrap; got %d lines", got)
	}
}
