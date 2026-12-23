package layout

import (
	"testing"

	"bnema.dev/nefergui/internal/css"
)

// A pinned list inside a row of another pinned list: each text is cut at the
// tighter of the two edges, by the display list and by Hit alike.
func TestNestedPinnedCut(t *testing.T) {
	block := func() *css.Style {
		return &css.Style{Display: css.KeywordBlock, OverflowX: css.KeywordVisible, OverflowY: css.KeywordVisible}
	}
	box := func(id string, w float64, children ...*Node) *Node {
		return &Node{ID: id, Style: block(), FixedW: w, HasFixedW: w > 0, FixedH: 20, HasFixedH: true, Children: children}
	}
	list := func(id string, width, scroll float64, gutter, body *Node) *Node {
		row := box(id+"row", 600, gutter, body)
		row.Style.Display, row.Style.FlexDirection = css.KeywordFlex, css.KeywordRow
		n := box(id, width, box(id+"content", 600, row))
		n.Style.OverflowX = css.KeywordAuto
		n.PinRows, n.ScrollX = true, scroll
		return n
	}
	pinned := func(id string, w float64) *Node {
		n := box(id, w)
		n.Pinned = true
		return n
	}
	for _, tc := range []struct {
		name   string
		scroll float64 // outer offset
		cut    float64 // of the inner body
		pushes int
	}{
		// The inner gutter ends at 20 - scroll + 30; the outer one at 20.
		{"inner edge tighter", 10, 40, 2},
		{"outer edge tighter", 40, 20, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := box("text", 400)
			body.Style.BackgroundColor = css.Color{A: 1}
			inner := list("in", 300, 50, pinned("ingutter", 30), body)
			root := list("out", 200, tc.scroll, pinned("outgutter", 20), box("holder", 500, inner))
			out, err := Layout(root, Options{Width: 200, Height: 20})
			if err != nil {
				t.Fatal(err)
			}
			var find func(*Result) *Result
			find = func(r *Result) *Result {
				if r.ID == "text" {
					return r
				}
				for _, c := range r.Children {
					if f := find(c); f != nil {
						return f
					}
				}
				return nil
			}
			text := find(out.Tree)
			if !text.Cut || text.CutX != tc.cut {
				t.Fatalf("cut %v at %v, want %v", text.Cut, text.CutX, tc.cut)
			}
			var clips []Rect
			pushes, depth := 0, 0
			for _, c := range out.Display {
				switch c.Op {
				case "clip-push":
					clips = append(clips, c.Rect)
					if c.ID == "" {
						pushes++
					}
				case "clip-pop":
					clips = clips[:len(clips)-1]
				case "rect":
					if c.ID != "text" {
						continue
					}
					left := float64(-limit)
					for _, clip := range clips {
						left, depth = max(left, clip.X), depth+1
					}
					if left != tc.cut {
						t.Errorf("painted from %v, want %v", left, tc.cut)
					}
				}
			}
			if pushes != tc.pushes || depth == 0 || len(clips) != 0 {
				t.Errorf("%d cut pushes, want %d; %d unbalanced", pushes, tc.pushes, len(clips))
			}
			if id := Hit(out.Tree, tc.cut-1, 10); id == "text" {
				t.Error("hit left of the cut")
			}
		})
	}
}
