package layout

import (
	"errors"
	"testing"

	"bnema.dev/nefergui/internal/css"
)

func layerStyle() css.Style {
	return css.Style{Display: css.KeywordBlock, OverflowX: css.KeywordVisible, OverflowY: css.KeywordVisible, FlexShrink: 1}
}

func sized(id string, w, h float64, children ...*Node) *Node {
	s := layerStyle()
	s.Width, s.Height = px(w), px(h)
	s.BackgroundColor = css.Color{R: 1, A: 1}
	return node(id, Box, s, children...)
}

func at(n *Node, r Rect) *Node { n.Rect, n.HasRect = r, true; return n }

func anchored(n *Node, a Anchor) *Node { n.Anchor, n.HasAnchor = a, true; return n }

func layer(children ...*Node) *Node { return node("layer", Layer, layerStyle(), children...) }

func commandIndex(out Output, id string) int {
	for i, c := range out.Display {
		if c.ID == id {
			return i
		}
	}
	return -1
}

func TestLayerPostPass(t *testing.T) {
	flexCol := layerStyle()
	flexCol.Display, flexCol.FlexDirection = css.KeywordFlex, css.KeywordColumn
	for name, rs := range map[string]css.Style{"block": layerStyle(), "flex": flexCol} {
		t.Run(name, func(t *testing.T) {
			opts := Options{Width: 200, Height: 100}
			plain, err := Layout(node("root", Box, rs, sized("a", 50, 20), sized("b", 50, 20)), opts)
			if err != nil {
				t.Fatal(err)
			}
			out, err := Layout(node("root", Box, rs, sized("a", 50, 20), sized("b", 50, 20), layer(at(sized("pop", 30, 30), Rect{10, 10, 30, 30}))), opts)
			if err != nil {
				t.Fatal(err)
			}
			kids := out.Tree.Children
			if len(kids) != 3 || kids[2].Kind != Layer || kids[2].Border != (Rect{0, 0, 200, 100}) {
				t.Fatalf("root children = %d, want 3 with trailing layer at {0,0,200,100}", len(kids))
			}
			if got := kids[2].Children[0].Border; got != (Rect{10, 10, 30, 30}) {
				t.Fatalf("pop border = %+v", got)
			}
			if out.Tree.ContentSize != plain.Tree.ContentSize || out.Tree.Border != plain.Tree.Border {
				t.Fatalf("root changed: %+v vs %+v", out.Tree, plain.Tree)
			}
			if kids[1].Border != (Rect{0, 20, 50, 20}) {
				t.Fatalf("b border = %+v", kids[1].Border)
			}
			if p, b := commandIndex(out, "pop"), commandIndex(out, "b"); p < 0 || b < 0 || p < b {
				t.Fatalf("pop index %d, b index %d", p, b)
			}
		})
	}
	out, err := Layout(node("root", Box, layerStyle(), layer(at(sized("pop", 30, 30), Rect{5, 6, 30, 30}))), Options{Width: 200, Height: 100})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Tree.Children) != 1 || out.Tree.Children[0].Children[0].Border != (Rect{5, 6, 30, 30}) || out.Tree.ContentSize != (Size{}) {
		t.Fatalf("only-layer tree = %+v", out.Tree)
	}
	if commandIndex(out, "pop") < 0 {
		t.Fatal("pop not painted")
	}
}

func TestLayerHitPassThrough(t *testing.T) {
	out, err := Layout(node("root", Box, layerStyle(), sized("a", 200, 100), layer(at(sized("pop", 30, 30), Rect{10, 10, 30, 30}))), Options{Width: 200, Height: 100})
	if err != nil {
		t.Fatal(err)
	}
	if id := Hit(out.Tree, 100, 50); id != "a" {
		t.Fatalf("empty layer area hit %q", id)
	}
	if id := Hit(out.Tree, 15, 15); id != "pop" {
		t.Fatalf("layer child hit %q", id)
	}
}

func TestLayerPlacementError(t *testing.T) {
	flex := layerStyle()
	flex.Display = css.KeywordFlex
	for name, root := range map[string]*Node{
		"before":      node("root", Box, layerStyle(), layer(), sized("a", 10, 10)),
		"nested":      node("root", Box, layerStyle(), node("box", Box, layerStyle(), layer())),
		"nested-flex": node("root", Box, layerStyle(), node("box", Box, flex, layer())),
		"in-layer":    node("root", Box, layerStyle(), layer(layer())),
		"root":        layer(),
	} {
		if _, err := Layout(root, Options{Width: 100, Height: 100}); !errors.Is(err, errLayer) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func TestLayerNaturalIgnored(t *testing.T) {
	opts := Options{Width: 200, Height: 100}
	plain, err := Natural(node("root", Box, layerStyle(), sized("a", 50, 20)), opts)
	if err != nil {
		t.Fatal(err)
	}
	with, err := Natural(node("root", Box, layerStyle(), sized("a", 50, 20), layer(at(sized("pop", 300, 300), Rect{0, 0, 300, 300}))), opts)
	if err != nil {
		t.Fatal(err)
	}
	if plain != with || plain != (Size{50, 20}) {
		t.Fatalf("natural %+v vs %+v", plain, with)
	}
}

// anchorLayout places a 40x20-ish "btn" at r in a 200x100 Stack root and a
// 50x30 "menu" anchored by a.
func anchorLayout(t *testing.T, btn Rect, a Anchor) Rect {
	t.Helper()
	root := node("root", Stack, layerStyle(), at(sized("btn", btn.W, btn.H), btn), layer(anchored(sized("menu", 50, 30), a)))
	out, err := Layout(root, Options{Width: 200, Height: 100})
	if err != nil {
		t.Fatal(err)
	}
	return out.Tree.Children[1].Children[0].Border
}

func TestAnchorBelow(t *testing.T) {
	if got := anchorLayout(t, Rect{20, 10, 40, 20}, Anchor{ID: "btn", Gap: 4}); got != (Rect{20, 34, 50, 30}) {
		t.Fatalf("got %+v", got)
	}
}

func TestAnchorFlipAbove(t *testing.T) {
	if got := anchorLayout(t, Rect{20, 70, 40, 20}, Anchor{ID: "btn", Gap: 4}); got != (Rect{20, 36, 50, 30}) {
		t.Fatalf("got %+v", got)
	}
}

func TestAnchorClampRight(t *testing.T) {
	if got := anchorLayout(t, Rect{180, 10, 20, 20}, Anchor{ID: "btn", Gap: 4}); got != (Rect{150, 34, 50, 30}) {
		t.Fatalf("got %+v", got)
	}
}

func TestAnchorRightFlipLeft(t *testing.T) {
	if got := anchorLayout(t, Rect{170, 10, 20, 20}, Anchor{ID: "btn", Side: SideRight, Gap: 4}); got != (Rect{116, 10, 50, 30}) {
		t.Fatalf("got %+v", got)
	}
}

func TestAnchorPoint(t *testing.T) {
	if got := anchorLayout(t, Rect{0, 0, 10, 10}, Anchor{Point: true, X: 60, Y: 40}); got != (Rect{60, 40, 50, 30}) {
		t.Fatalf("got %+v", got)
	}
}

func TestAnchorMissingID(t *testing.T) {
	if got := anchorLayout(t, Rect{20, 10, 40, 20}, Anchor{ID: "nope", Side: SideRight, Gap: 7}); got != (Rect{0, 0, 50, 30}) {
		t.Fatalf("got %+v", got)
	}
}

func TestAnchorSiblingInLayer(t *testing.T) {
	// The root also holds an "item"; the layer's own earlier child wins.
	root := node("root", Stack, layerStyle(), at(sized("item", 20, 20), Rect{100, 50, 20, 20}),
		layer(
			at(sized("menu", 60, 60, sized("item", 60, 20)), Rect{10, 10, 60, 60}),
			anchored(sized("sub", 50, 30), Anchor{ID: "item", Side: SideRight}),
		))
	out, err := Layout(root, Options{Width: 200, Height: 100})
	if err != nil {
		t.Fatal(err)
	}
	if got := out.Tree.Children[1].Children[1].Border; got != (Rect{70, 10, 50, 30}) {
		t.Fatalf("got %+v", got)
	}
}

func TestAnchorAboveFlipBelow(t *testing.T) {
	if got := anchorLayout(t, Rect{20, 10, 40, 20}, Anchor{ID: "btn", Side: SideAbove, Gap: 4}); got != (Rect{20, 34, 50, 30}) {
		t.Fatalf("got %+v", got)
	}
}

func TestAnchorLeftFlipRight(t *testing.T) {
	if got := anchorLayout(t, Rect{10, 10, 20, 20}, Anchor{ID: "btn", Side: SideLeft, Gap: 4}); got != (Rect{34, 10, 50, 30}) {
		t.Fatalf("got %+v", got)
	}
}

func TestAnchorCappedToViewport(t *testing.T) {
	root := node("root", Box, layerStyle(), layer(anchored(sized("menu", 300, 150), Anchor{Point: true, X: 40, Y: 40})))
	out, err := Layout(root, Options{Width: 200, Height: 100})
	if err != nil {
		t.Fatal(err)
	}
	if got := out.Tree.Children[0].Children[0].Border; got != (Rect{0, 0, 200, 100}) {
		t.Fatalf("got %+v", got)
	}
}

func TestAnchorPercentHeight(t *testing.T) {
	maxHalf := layerStyle()
	maxHalf.Width, maxHalf.Height, maxHalf.MaxHeight = px(50), px(300), css.Length{Value: 50, Unit: "%"}
	half := layerStyle()
	half.Width, half.Height = px(50), css.Length{Value: 50, Unit: "%"}
	for name, s := range map[string]css.Style{"max-height": maxHalf, "height": half} {
		root := node("root", Box, layerStyle(), layer(anchored(node("menu", Box, s), Anchor{Point: true})))
		out, err := Layout(root, Options{Width: 200, Height: 100})
		if err != nil {
			t.Fatal(err)
		}
		if got := out.Tree.Children[0].Children[0].Border; got != (Rect{0, 0, 50, 50}) {
			t.Errorf("%s: got %+v", name, got)
		}
	}
}

func TestAllocLayerLayout(t *testing.T) {
	flex := layerStyle()
	flex.Display, flex.FlexDirection = css.KeywordFlex, css.KeywordColumn
	for name, rs := range map[string]css.Style{"block": layerStyle(), "flex": flex} {
		root := node("root", Box, rs, sized("btn", 40, 20), layer(anchored(sized("menu", 50, 30), Anchor{ID: "btn", Gap: 4})))
		opts := Options{Width: 200, Height: 100, Arena: new(Arena)}
		if _, err := Layout(root, opts); err != nil {
			t.Fatal(err)
		}
		if n := testing.AllocsPerRun(20, func() { _, _ = Layout(root, opts) }); n != 0 {
			t.Fatalf("%s: steady layer layout allocs=%v, want 0", name, n)
		}
	}
}

func TestNoHit(t *testing.T) {
	pop := at(sized("pop", 30, 30, at(sized("inner", 10, 10), Rect{0, 0, 10, 10})), Rect{10, 10, 30, 30})
	pop.NoHit = true
	out, err := Layout(sized("root", 200, 100, layer(pop)), Options{Width: 200, Height: 100})
	if err != nil {
		t.Fatal(err)
	}
	if !out.Tree.Children[0].Children[0].NoHit {
		t.Fatal("NoHit not copied to the result")
	}
	for _, p := range [][2]float64{{12, 12}, {30, 30}} {
		if id := Hit(out.Tree, p[0], p[1]); id != "root" {
			t.Fatalf("hit at %v = %q, want root", p, id)
		}
	}
}
