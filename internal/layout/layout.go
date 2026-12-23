// Package layout computes logical-pixel boxes and an ordered, serializable paint list.
// Input nodes and CSS styles are borrowed for one synchronous Layout call.
package layout

import (
	"errors"
	"image"
	"math"
	"math/bits"
	"slices"

	"bnema.dev/nefergui/internal/css"
	"bnema.dev/nefergui/internal/text"
	"github.com/go-text/typesetting/di"
)

// Kind selects intrinsic and container behavior. CSS display:none suppresses all kinds;
// display:flex takes precedence over Kind, and row/column flex defaults are overridable.
type Kind string

const (
	Box    Kind = "box"
	Row    Kind = "row"
	Column Kind = "column"
	Stack  Kind = "stack"
	Scroll Kind = "scroll"
	Text   Kind = "text"
	Image  Kind = "image"
	// Layer is an overlay plane. It must be a trailing direct child of the
	// root; it takes no part in the root's flow, ContentSize or Natural size,
	// and is placed afterwards over the whole viewport. Its children are
	// positioned like a Stack's (Rect honoured, display:flex ignored) and may
	// use Anchor. Layers paint after root content, so an overflow clip on the
	// root also clips them. Hit testing passes through the layer itself.
	Layer Kind = "layer"
)

var errLayer = errors.New("layout: Layer must be a trailing direct child of the root")

// Side selects where an anchored node goes relative to its anchor rect.
type Side uint8

const (
	SideBelow Side = iota
	SideAbove
	SideRight
	SideLeft
)

// Anchor positions a direct child of a Layer next to the border box of the
// Result with ID, or next to the point X,Y when Point is set. Coordinates are
// in viewport space (unlike Rect, which is relative to the layer content
// box). The target must be laid out before the anchored node: in the root
// tree, an earlier layer, or an earlier sibling in the same layer. A missing
// target places the node at the viewport origin, ignoring Side and Gap. The
// node takes its natural size, with percentage heights resolved against the
// viewport height, capped to the viewport; it flips to the opposite side when
// it overflows and that side has more room, then is clamped inside the viewport.
type Anchor struct {
	ID    string
	X, Y  float64
	Point bool
	Side  Side
	Gap   float64
}

const limit = 1 << 24

// Rect uses logical pixels, including fractional positions.
type Rect struct{ X, Y, W, H float64 }

func (r Rect) Contains(x, y float64) bool { return x >= r.X && y >= r.Y && x < r.X+r.W && y < r.Y+r.H }
func (r Rect) intersect(q Rect) Rect {
	x := math.Max(r.X, q.X)
	y := math.Max(r.Y, q.Y)
	return Rect{x, y, math.Max(0, math.Min(r.X+r.W, q.X+q.W)-x), math.Max(0, math.Min(r.Y+r.H, q.Y+q.H)-y)}
}
func safe(v float64) float64 {
	if math.IsNaN(v) || v < 0 {
		return 0
	}
	if math.IsInf(v, 0) || v > limit {
		return limit
	}
	return v
}
func coord(v float64) float64 {
	if math.IsNaN(v) {
		return 0
	}
	if math.IsInf(v, 1) {
		return limit
	}
	if math.IsInf(v, -1) {
		return -limit
	}
	return math.Max(-limit, math.Min(limit, v))
}
func length(l css.Length, basis float64) (float64, bool) {
	switch l.Unit {
	case "px":
		return coord(l.Value), true
	case "%":
		return coord(safe(basis) * l.Value / 100), true
	}
	return 0, false
}
func positive(l css.Length, basis float64) float64 { v, _ := length(l, basis); return safe(v) }
func edges(s css.LengthSides, basis float64) Edges {
	return Edges{coordValue(s.Top, basis), coordValue(s.Right, basis), coordValue(s.Bottom, basis), coordValue(s.Left, basis)}
}
func coordValue(l css.Length, basis float64) float64 { v, _ := length(l, basis); return v }

// Edges are in top/right/bottom/left order.
type Edges struct{ Top, Right, Bottom, Left float64 }

func (e Edges) horizontal() float64 { return e.Left + e.Right }
func (e Edges) vertical() float64   { return e.Top + e.Bottom }
func nonnegative(e Edges) Edges {
	return Edges{safe(e.Top), safe(e.Right), safe(e.Bottom), safe(e.Left)}
}

// Measure receives the available content width (zero means unbounded), and must
// return finite logical dimensions and optionally shaped lines. It may return an error.
// TextEngine, when supplied, is used for Text nodes without an explicit callback.
type Measure func(width float64) (Size, []text.Line, error)
type Size struct{ W, H float64 }

// Node has no parent pointers or renderer resources. ID identifies hit targets and
// display commands; callers must supply stable, unique IDs if they need identity.
// ImageSize is the decoded image's intrinsic size; image ownership remains with caller.
// Image is borrowed through painting. Treat it as immutable while passed to Image:
// pass a new image value to change pixels. Renderer cache identity requires a
// comparable image.Image interface value (for example, *image.RGBA).
type Node struct {
	ID               string
	Kind             Kind
	Style            *css.Style
	Children         []*Node
	Content          string
	ImageSize        Size
	Image            image.Image `json:"-"`
	Measure          Measure     `json:"-"`
	ScrollX, ScrollY float64
	NoWrap           bool // measure text at unbounded width; useful for single-line editors
	EditorScroll     bool // clip and clamp own text on both axes, without child scrolling
	// Rect, when HasRect is set on a direct child of a Stack, is the child's
	// border-box geometry relative to the Stack's content box. It replaces the
	// child's authored width, height and margin; it is ignored elsewhere.
	// A flex-styled Stack with a visible Rect child is rejected.
	Rect    Rect
	HasRect bool
	// Anchor, when HasAnchor is set on a direct child of a Layer, positions
	// the child and takes precedence over Rect; it is ignored elsewhere.
	Anchor    Anchor
	HasAnchor bool
	// NoHit excludes the node and its subtree from hit testing.
	NoHit bool
	// FixedW and FixedH, when HasFixedW or HasFixedH is set, are border-box
	// sizes set from code. A fixed axis replaces the authored size and
	// min/max, takes no flex grow or shrink and is never stretched. NaN or
	// negative values are 0.
	FixedW, FixedH       float64
	HasFixedW, HasFixedH bool
	// MinW, when positive, is a minimum border-box width set from code. The
	// node still fills its parent when that is wider.
	MinW float64
	// PinRows marks a virtual body scroller: when it is scrolled
	// horizontally, a Pinned first child of one of its flex rows stays in
	// place and the row's later children are cut at its right edge.
	PinRows, Pinned bool
	// BlockScroller marks a virtual body scroller with blocks. A ViewportW
	// descendant is as wide as its content box, less the own margins, and does
	// not move with its horizontal scroll. Its percentage height, min-height,
	// max-height and flex-basis count as unset: the body is as tall as the
	// blocks in it.
	BlockScroller, ViewportW bool
	// OffFlow lays the node of a block or flex column container out past its bottom, where
	// the container's scroller clips it: it takes no room and adds no size.
	OffFlow bool
	// Spans, on a Text node, color rune ranges of Content. They must be
	// sorted and must not overlap; text outside every span keeps the style
	// color, and a cluster takes the color of its first rune. Paint emits one
	// text command per distinct color, so the renderer draws them like any
	// text. Editors must not set Spans: their geometry reads one text command
	// per node.
	Spans []TextSpan
}

// TextSpan colors the runes [Start, End) of a Text node's Content.
type TextSpan struct {
	Start, End int
	Color      css.Color
}

// maxSpanColors is how many distinct colors a Text node's paint tracks on
// the stack; more colors still work but allocate.
const maxSpanColors = 16

// maxPalette bounds a Text node's distinct colors, so a glyph's palette
// index fits a byte. Spans of further colors keep the style color.
const maxPalette = 255

// spanColors returns the distinct colors of a Text node: the style color
// first, then each span color once, appended to palette.
func spanColors(spans []TextSpan, base css.Color, palette []css.Color) []css.Color {
	palette = append(palette, base)
	for i := range spans {
		if len(palette) < maxPalette && colorIndex(palette, spans[i].Color) < 0 {
			palette = append(palette, spans[i].Color)
		}
	}
	return palette
}

func colorIndex(palette []css.Color, c css.Color) int {
	for i := range palette {
		if palette[i] == c {
			return i
		}
	}
	return -1
}

// glyphColors returns the palette index of every glyph of r, in paint order,
// and how many runs paint emits: each run once per distinct color it holds.
// It looks the spans up once per glyph, walking them with a cursor.
func (c context) glyphColors(spans []TextSpan, r *Result, palette []css.Color, glyphs int) ([]uint8, int) {
	spanColor := c.arena.spanColor.take(len(spans))[:len(spans)]
	for i := range spans {
		spanColor[i] = uint8(max(colorIndex(palette, spans[i].Color), 0))
	}
	out := c.arena.glyphColor.take(glyphs)[:glyphs]
	k, slots, cursor := 0, 0, 0
	for _, line := range r.Lines {
		for _, run := range line.Runs {
			if len(run.Glyphs) == 0 {
				slots++ // painted with the style color only
				continue
			}
			var seen [4]uint64 // one bit per palette index (maxPalette < 256)
			for _, g := range run.Glyphs {
				ci := uint8(0)
				if sp, ok := findSpan(spans, g.Cluster, &cursor); ok {
					ci = spanColor[sp]
				}
				out[k] = ci
				k++
				seen[ci>>6] |= 1 << (ci & 63)
			}
			for _, w := range seen {
				slots += bits.OnesCount64(w)
			}
		}
	}
	return out, slots
}

// findSpan returns the span holding the rune at cluster. cursor is the last
// span found: glyphs mostly come in rune order, so the span at or after the
// cursor answers without a search, and so does a gap right after it.
func findSpan(spans []TextSpan, cluster int, cursor *int) (int, bool) {
	if h := *cursor; h < len(spans) {
		if spans[h].Start <= cluster && cluster < spans[h].End {
			return h, true
		}
		if h > 0 && cluster < spans[h].Start { // going back, as in RTL runs
			if cluster >= spans[h-1].End {
				return 0, false // between the previous span and this one
			}
			if cluster >= spans[h-1].Start {
				*cursor = h - 1
				return h - 1, true
			}
		}
		if cluster >= spans[h].End {
			next := h + 1
			if next == len(spans) || cluster < spans[next].Start {
				return 0, false // between this span and the next
			}
			if cluster < spans[next].End {
				*cursor = next
				return next, true
			}
		}
	}
	lo, hi := 0, len(spans)
	for lo < hi { // first span ending after cluster
		mid := (lo + hi) / 2
		if spans[mid].End <= cluster {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	if lo < len(spans) && spans[lo].Start <= cluster {
		*cursor = lo
		return lo, true
	}
	return 0, false
}

// Result is a detached layout snapshot. Style is deliberately not retained.
type Result struct {
	ID                            string
	Kind                          Kind
	Border, Content, Clip         Rect
	Margin, Padding, BorderWidths Edges
	ContentSize                   Size
	ScrollX, ScrollY              float64
	Lines                         []text.Line `json:"-"`
	Children                      []*Result
	Clipped                       bool
	NoHit                         bool `json:"-"` // copied from Node.NoHit; Hit skips this subtree
	// Cut hides the box and its subtree left of CutX: it slid under a pinned
	// sibling. It is set on every node of the hidden subtree.
	Cut  bool    `json:",omitempty"`
	CutX float64 `json:",omitempty"`
	PinX float64 `json:"-"` // how far a pinned box was moved back right
}

// Command is a paint operation. Text line ranges refer to rune offsets
// in Text; image pixels are borrowed and excluded from serialized display lists.
type Command struct {
	Op      string
	ID      string
	Rect    Rect
	Color   css.Color
	Opacity float64
	Widths  Edges
	Colors  css.ColorSides
	Radii   [4]float64
	Shadow  *css.Shadow `json:",omitempty"`
	Text    string      `json:",omitempty"`
	Runs    []Run       `json:",omitempty"`
	Image   image.Image `json:"-"`
}
type Run struct {
	Start, End    int
	X, Y, Advance float64
	// Face is borrowed for in-process rasterization. FaceID and Size preserve
	// the shaping identity and logical pixel size in serialized display lists.
	Face   *text.Face `json:"-"`
	FaceID string
	Size   float64
	Glyphs []Glyph
}
type Glyph struct {
	ID            uint32
	X, Y, Advance float64
	Cluster       int
}

// Output contains a JSON-safe tree and paint list in back-to-front command order.
type Output struct {
	Tree    *Result
	Display []Command
}

// Options provide logical viewport size and an optional text shaping engine.
// Arena, when set, supplies reusable storage for the Output.
type Options struct {
	Width, Height float64
	TextEngine    *text.Engine
	Arena         *Arena
}

// Arena holds the result tree and display storage of one Output, so a steady
// layout reuses it instead of allocating. An Output stays valid until its
// arena is passed to Layout again; alternate two arenas to keep the previous
// Output readable while building the next.
type Arena struct {
	results  slab[Result]
	children slab[*Result]
	commands []Command
	kept     int // length of the last list passed to Keep, until the next Keep
	// Flex scratch: valid during one Layout call only.
	flexItems slab[flexItem]
	flexEnds  slab[int]
	shadows   slab[css.Shadow]
	runs      slab[Run]
	glyphs    slab[Glyph]
	// Spans scratch, valid during paint: the palette index of each span and
	// of each glyph of the Text node being painted.
	spanColor  slab[uint8]
	glyphColor slab[uint8]
	// intrinsic memoizes container measurements for one Layout call.
	intrinsic map[intrinsicKey]intrinsicMemo
	memoOff   bool // tests: disable memo hits
	memoHits  int  // memo hits of the last Layout call, read by tests
}

type intrinsicKey struct {
	n *Node
	w float64
}

type intrinsicMemo struct {
	size  Size
	depth int
}

// Keep makes display, the Output.Display of the arena's last Layout after the
// caller appended to it, the list the arena recycles next. Without it, a list
// that outgrew its arena block is reallocated by the caller every frame.
func (a *Arena) Keep(display []Command) {
	if cap(display) > cap(a.commands) {
		a.commands = display[:0]
	}
	a.kept = len(display)
}

var ErrDepth = errors.New("layout: tree depth exceeds 256")

// Layout does not mutate inputs. The caller must not create cycles in the node tree.
func Layout(root *Node, options Options) (Output, error) {
	if root == nil {
		return Output{}, nil
	}
	if root.Kind == Layer {
		return Output{}, errLayer
	}
	layers := false
	for _, child := range root.Children {
		if child == nil {
			continue
		}
		if child.Kind == Layer {
			layers = true
		} else if layers {
			return Output{}, errLayer
		}
	}
	ctx := newContext(options)
	viewport := Rect{0, 0, safe(options.Width), safe(options.Height)}
	tree, err := ctx.place(root, viewport.X, viewport.Y, viewport.W, viewport.H, nil, nil, 0)
	if err != nil {
		return Output{}, err
	}
	if layers && tree != nil {
		ctx.tree = tree
		for _, child := range root.Children {
			if child == nil || child.Kind != Layer {
				continue
			}
			w, h := viewport.W, viewport.H
			res, err := ctx.place(child, 0, 0, w, h, &w, &h, 1)
			if err != nil {
				return Output{}, err
			}
			if res != nil {
				tree.Children = ctx.appendChild(tree.Children, res, len(root.Children))
			}
		}
	}
	out := Output{Tree: tree}
	out.Display = ctx.display(root, tree)
	return out, nil
}

// Natural returns the border-box size root takes when it is not stretched: the
// widest and tallest envelope of its content plus its padding and border,
// honoring explicit width, height, min and max like Layout. Text wraps at
// options.Width minus the root margins, but the width may still exceed
// options.Width when content cannot wrap (a long word, an unwrapped text, an
// explicit width): callers clamp. The root's own margins are not part of the
// result. Percentage height, min-height and max-height of root are treated as
// auto, as for nested nodes (CSS: the containing height is indefinite), so
// options.Height has no effect.
func Natural(root *Node, options Options) (Size, error) {
	if root == nil {
		return Size{}, nil
	}
	return newContext(options).natural(root, options.Width, false)
}

// natural is Natural for root at the given available width. With
// definiteHeight, percentage heights resolve against options.Height instead
// of being treated as auto.
func (c context) natural(root *Node, availableW float64, definiteHeight bool) (Size, error) {
	s := style(root)
	if s.Display == css.KeywordNone {
		return Size{}, nil
	}
	if err := validateStackRects(root, s); err != nil {
		return Size{}, err
	}
	if !definiteHeight {
		s = IndefiniteHeights(s)
	}
	availableW, availableH := safe(availableW), safe(c.options.Height)
	margin := edges(s.Margin, availableW)
	padding := nonnegative(edges(s.Padding, availableW))
	border := nonnegative(edges(s.BorderWidth, availableW))
	if s.BorderStyle.Top != css.KeywordSolid {
		border.Top = 0
	}
	if s.BorderStyle.Right != css.KeywordSolid {
		border.Right = 0
	}
	if s.BorderStyle.Bottom != css.KeywordSolid {
		border.Bottom = 0
	}
	if s.BorderStyle.Left != css.KeywordSolid {
		border.Left = 0
	}
	insetW := padding.horizontal() + border.horizontal()
	insetH := padding.vertical() + border.vertical()
	borderBox := s.BoxSizing == css.KeywordBorderBox
	w, explicitW := length(s.Width, availableW)
	h, explicitH := length(s.Height, availableH)
	if explicitW {
		w = bounded(w, s.MinWidth, s.MaxWidth, availableW)
		if !borderBox {
			w += insetW
		}
	}
	if explicitH {
		h = bounded(h, s.MinHeight, s.MaxHeight, availableH)
		if !borderBox {
			h += insetH
		}
	}
	contentW := safe(availableW - margin.horizontal() - insetW)
	if explicitW {
		contentW = safe(w - insetW)
	}
	measureW := contentW
	if root.Kind == Text && root.NoWrap && root.EditorScroll {
		measureW = 0
	}
	measured, _, err := c.intrinsicDepth(root, measureW, 1)
	if err != nil {
		return Size{}, err
	}
	if !explicitW {
		w = boxBound(measured.W+insetW, s.MinWidth, s.MaxWidth, availableW, insetW, borderBox)
	}
	if !explicitH {
		h = boxBound(measured.H+insetH, s.MinHeight, s.MaxHeight, availableH, insetH, borderBox)
	}
	return Size{safe(math.Max(w, insetW)), safe(math.Max(h, insetH))}, nil
}

// IndefiniteHeights returns s with percentage height, min-height and max-height
// replaced by auto (no constraint), for a root whose containing height is not
// known, such as a surface that does not exist yet.
func IndefiniteHeights(s css.Style) css.Style {
	if s.Height.Unit == "%" {
		s.Height = css.Length{Unit: "auto"}
	}
	if s.MinHeight.Unit == "%" {
		s.MinHeight = css.Length{}
	}
	if s.MaxHeight.Unit == "%" {
		s.MaxHeight = css.Length{}
	}
	return s
}

// display paints the placed tree into a list sized once from the tree.
func (c context) display(root *Node, tree *Result) []Command {
	n := countCommands(root, tree)
	a := c.arena
	// Size by what the list held last time, so caller decorations do not make
	// a kept list look oversized and get dropped every frame.
	need := max(n.commands, a.kept)
	if oversized(cap(a.commands), need) {
		a.commands = nil // do not pin one huge frame's list
	} else {
		clear(a.commands[:cap(a.commands)]) // callers may have appended in place
	}
	a.shadows.reset(n.shadows)
	// Spans make the run count an estimate: paint knows the exact count, so
	// size by the larger of the estimate and the last frame's demand.
	a.runs.reset(max(n.runs, a.runs.need))
	a.glyphs.reset(n.glyphs)
	a.spanColor.reset(n.spans)
	a.glyphColor.reset(n.spanGlyphs)
	if n.commands == 0 {
		return nil
	}
	out := slices.Grow(a.commands[:0], n.commands)
	c.paint(root, tree, &out)
	a.commands = out
	return out
}

type context struct {
	viewportW float64 // content width of the nearest BlockScroller
	options   Options
	arena     *Arena  // storage for results and display; never nil
	tree      *Result // placed root, set before layers for anchor lookup
}

// newContext recycles options.Arena, or uses a fresh one.
func newContext(options Options) context {
	arena := options.Arena
	if arena == nil {
		arena = new(Arena)
	}
	// The tree size is only known after placing it: size by the last demand.
	arena.results.reset(arena.results.need)
	arena.children.reset(arena.children.need)
	arena.flexItems.reset(arena.flexItems.need)
	arena.flexEnds.reset(arena.flexEnds.need)
	clear(arena.intrinsic) // created on first store
	arena.memoHits = 0
	return context{options: options, arena: arena}
}

func style(n *Node) css.Style {
	if n.Style != nil {
		s := *n.Style
		if n.ViewportW {
			if s.Height.Unit == "%" {
				s.Height = css.Length{Unit: "auto"}
			}
			if s.MinHeight.Unit == "%" {
				s.MinHeight = css.Length{}
			}
			if s.MaxHeight.Unit == "%" {
				s.MaxHeight = css.Length{}
			}
			if s.FlexBasis.Unit == "%" {
				s.FlexBasis = css.Length{Unit: "auto"}
			}
		}
		return s
	}
	return css.Style{Display: css.KeywordBlock, OverflowX: css.KeywordVisible, OverflowY: css.KeywordVisible, FlexShrink: 1}
}
func validateStackRects(n *Node, s css.Style) error {
	if n.Kind == Stack && s.Display == css.KeywordFlex {
		for _, child := range n.Children {
			if child != nil && child.HasRect && style(child).Display != css.KeywordNone {
				return errors.New("layout: Rect is unsupported in a flex-styled Stack")
			}
		}
	}
	return nil
}
func bounded(v float64, minL, maxL css.Length, basis float64) float64 {
	v = safe(v)
	if min, ok := length(minL, basis); ok {
		v = math.Max(v, safe(min))
	}
	if max, ok := length(maxL, basis); ok {
		v = math.Min(v, safe(max))
	}
	return safe(v)
}

// boxBound applies constraints to the CSS sizing space, not to the outer box.
func boxBound(border float64, minL, maxL css.Length, basis, insets float64, borderBox bool) float64 {
	if borderBox {
		return math.Max(insets, bounded(border, minL, maxL, basis))
	}
	return safe(bounded(safe(border-insets), minL, maxL, basis) + insets)
}
func (c context) intrinsic(n *Node, w float64) (Size, []text.Line, error) {
	return c.intrinsicDepth(n, w, 0)
}

func (c context) intrinsicDepth(n *Node, w float64, depth int) (Size, []text.Line, error) {
	if depth > 256 {
		return Size{}, nil, ErrDepth
	}
	st := style(n)
	if err := validateStackRects(n, st); err != nil {
		return Size{}, nil, err
	}
	// Editors retain constrained text measurements for sizing their boxes.
	if n.Kind == Text && n.NoWrap && !n.EditorScroll {
		w = 0
	}
	if n.Measure != nil {
		s, lines, err := n.Measure(w)
		if err != nil {
			return Size{}, nil, err
		}
		for _, line := range lines {
			if math.IsNaN(line.Width) || math.IsInf(line.Width, 0) || math.IsNaN(line.Height) || math.IsInf(line.Height, 0) {
				return Size{}, nil, errors.New("layout: invalid measured text")
			}
		}
		return Size{safe(s.W), safe(s.H)}, lines, nil
	}
	if n.Kind == Image {
		return Size{safe(n.ImageSize.W), safe(n.ImageSize.H)}, nil, nil
	}
	if n.Kind == Text && c.options.TextEngine != nil {
		st := style(n)
		req := TextRequest(&st)
		content := n.Content
		if content == "" && n.EditorScroll {
			// Preserve one font-metric line for empty editors, caret geometry
			// and IME composition without painting a visible glyph.
			content = " "
		}
		// The engine applies the line height once and caches the result.
		l, err := c.options.TextEngine.Measure(content, req, w)
		if err != nil {
			return Size{}, nil, err
		}
		return Size{safe(l.Width), safe(l.Height)}, l.Lines, nil
	}
	if depth == 0 {
		return Size{}, nil, nil
	}
	// Containers contribute their children to auto flex sizing. Measuring them
	// as zero compresses nested columns and makes empty editors collapse.
	// Nested flex containers measure the same subtree at each level: reuse a
	// result measured at no smaller depth, so the depth limit still holds.
	key := intrinsicKey{n, w}
	if m, ok := c.arena.intrinsic[key]; ok && depth <= m.depth && !c.arena.memoOff {
		c.arena.memoHits++
		return m.size, nil, nil
	}
	size, err := c.measureChildren(n, st, w, depth)
	if err != nil {
		return Size{}, nil, err
	}
	if c.arena.intrinsic == nil {
		c.arena.intrinsic = make(map[intrinsicKey]intrinsicMemo)
	}
	c.arena.intrinsic[key] = intrinsicMemo{size, depth}
	return size, nil, nil
}

func (c context) measureChildren(n *Node, st css.Style, w float64, depth int) (Size, error) {
	row := st.Display == css.KeywordFlex && st.FlexDirection != css.KeywordColumn
	gap := positive(st.RowGap, w)
	if row {
		gap = positive(st.ColumnGap, w)
	}
	var size Size
	count := 0
	// Keep row items so intrinsic height follows the same lines and resolved
	// widths as placement.
	var items []flexItem
	if row && w > 0 {
		items = c.arena.flexItems.take(len(n.Children))
	}
	for _, child := range n.Children {
		if child == nil || child.Kind == Layer || child.OffFlow || style(child).Display == css.KeywordNone {
			continue
		}
		if n.Kind == Stack && child.HasRect {
			size.W = math.Max(size.W, safe(child.Rect.X+child.Rect.W))
			size.H = math.Max(size.H, safe(child.Rect.Y+child.Rect.H))
			count++
			continue
		}
		cs := style(child)
		inW, inH := flexInsets(cs, w)
		margin := edges(cs.Margin, w)
		measured, _, err := c.intrinsicDepth(child, itemMeasureWidth(child, cs, w, margin.horizontal(), inW, row), depth+1)
		if err != nil {
			return Size{}, err
		}
		cw, ch := measured.W+inW, measured.H+inH
		if value, ok := length(cs.Width, w); ok && cs.Width.Unit != "%" {
			cw = value
			if cs.BoxSizing != css.KeywordBorderBox {
				cw += inW
			}
		}
		// Percent heights need a definite containing height, unavailable here.
		if cs.Height.Unit != "%" {
			if value, ok := length(cs.Height, 0); ok {
				ch = value
				if cs.BoxSizing != css.KeywordBorderBox {
					ch += inH
				}
			}
		}
		cw = boxBound(cw, cs.MinWidth, cs.MaxWidth, w, inW, cs.BoxSizing == css.KeywordBorderBox)
		ch = boxBound(ch, cs.MinHeight, cs.MaxHeight, 0, inH, cs.BoxSizing == css.KeywordBorderBox)
		if child.HasFixedW {
			cw = safe(child.FixedW)
		}
		if child.HasFixedH {
			ch = safe(child.FixedH)
		}
		// Natural measurement is an unwrapped envelope; actual placement
		// distributes flex-basis and wraps against the definite container size.
		if items != nil {
			base := flexBase(cs, cs.Width, w, inW, measured.W)
			if child.HasFixedW {
				base = cw
			}
			it := flexItem{node: child, base: base, cross: ch, grow: safe(cs.FlexGrow), shrink: safe(cs.FlexShrink),
				marginMain: margin.horizontal(), marginCross: margin.vertical(),
				autoCross: !child.HasFixedH && (cs.Height.Unit == "%" || !isLength(cs.Height)),
				minCross:  cs.MinHeight, maxCross: cs.MaxHeight, inCross: inH, borderBox: cs.BoxSizing == css.KeywordBorderBox,
				natural: measured.W, inMain: inW}
			it.min, it.max = flexBounds(cs, true, w, inW)
			if child.HasFixedW {
				it.min, it.max, it.grow, it.shrink = cw, cw, 0, 0
			}
			items = append(items, it)
		}
		cw += margin.horizontal()
		ch += margin.vertical()
		if row {
			if count > 0 {
				size.W += gap
			}
			size.W += cw
			size.H = math.Max(size.H, ch)
		} else if n.Kind == Stack {
			size.W = math.Max(size.W, cw)
			size.H = math.Max(size.H, ch)
		} else {
			if count > 0 && st.Display == css.KeywordFlex {
				size.H += gap
			}
			size.W = math.Max(size.W, cw)
			size.H += ch
		}
		count++
	}
	if len(items) > 0 {
		// The natural width stays the unwrapped envelope; only the height
		// follows the resolved widths and line breaks.
		ends := c.flexLineEnds(items, w, gap, st.FlexWrap == css.KeywordWrap)
		crossGap := positive(st.RowGap, w)
		size.H = 0
		start := 0
		for _, end := range ends {
			line := items[start:end]
			resolveFlex(line, w-gap*float64(len(line)-1))
			if err := c.wrapCross(line, 0, depth); err != nil {
				return Size{}, err
			}
			var cross float64
			for _, it := range line {
				cross = math.Max(cross, it.cross+it.marginCross)
			}
			if start > 0 {
				size.H += crossGap
			}
			size.H += cross
			start = end
		}
	}
	return size, nil
}

// TextRequest is the shaping request of a Text node styled st: what layout
// measures it with.
func TextRequest(st *css.Style) text.Request {
	req := text.Request{Families: st.FontFamily, Weight: float32(st.FontWeight), Italic: st.FontStyle == css.KeywordItalic || st.FontStyle == css.KeywordOblique, Size: safe(st.FontSize.Value), LetterSpacing: coordValue(st.LetterSpacing, 0)}
	if req.Size == 0 {
		req.Size = 16
	}
	switch st.LineHeightKind {
	case css.KeywordNumber:
		req.LineHeight, req.SetLineHeight = safe(req.Size*st.LineHeightNumber), true
	case css.KeywordNormal:
	default:
		if st.LineHeight.Unit != "auto" && st.LineHeight.Unit != "" {
			req.LineHeight, req.SetLineHeight = positive(st.LineHeight, req.Size), true
		}
	}
	return req
}

// isLength reports a definite authored length (not auto or unset).
func isLength(l css.Length) bool {
	_, ok := length(l, 0)
	return ok
}

// A nonshrinking, non-editable row text item with auto width starts at max-content,
// not at a width already wrapped to fit the row. Explicit constraints can
// still narrow its resolved width and trigger a remeasure in wrapCross.
func itemMeasureWidth(n *Node, st css.Style, available, margins, inW float64, row bool) float64 {
	if row && n.Kind == Text && !n.EditorScroll && st.FlexShrink == 0 && !n.HasFixedW && !isLength(st.Width) {
		return 0
	}
	return contentWidth(n, st, available, margins, inW)
}

// contentWidth returns the width a child's content is measured at: its
// fixed width, else its authored width, else the available width less its
// margins, bounded by min/max-width; then less its padding and border (inW).
// Percentages resolve against available. The text engine reads a width of 0
// as unbounded, so a positive available width or a definite own width never
// yields 0: when the insets use it all, the content gets minContentWidth and
// wraps as tightly as it can.
func contentWidth(n *Node, st css.Style, available, margins, inW float64) float64 {
	var v float64
	if n.HasFixedW {
		v = n.FixedW - inW
	} else {
		borderBox := st.BoxSizing == css.KeywordBorderBox
		w, ok := length(st.Width, available)
		if !ok {
			w = available - margins
			if !borderBox {
				w -= inW
			}
		}
		v = bounded(w, st.MinWidth, st.MaxWidth, available)
		if borderBox {
			v -= inW
		}
	}
	// An unknown available width stays unbounded unless the item's own width
	// is definite.
	if v > 0 || available <= 0 && !n.HasFixedW && !isLength(st.Width) {
		return safe(v)
	}
	return minContentWidth
}

// minContentWidth is one step of the text engine's 26.6 fixed point: a
// positive width below any glyph, so text measured at it breaks at every
// opportunity (CSS min-content).
const minContentWidth = 1.0 / 64

// flexBase returns an item's flex base size as a border box: flex-basis,
// else the main dimension dim, else the content size. Percentages resolve
// against mainSize.
func flexBase(st css.Style, dim css.Length, mainSize, inMain, content float64) float64 {
	value, ok := length(st.FlexBasis, mainSize)
	if !ok {
		value, ok = length(dim, mainSize)
	}
	if !ok {
		return content + inMain
	}
	if st.BoxSizing != css.KeywordBorderBox {
		return safe(value) + inMain
	}
	return safe(value)
}
func (c context) place(n *Node, x, y, availableW, availableH float64, forcedW, forcedH *float64, depth int) (*Result, error) {
	if depth > 256 {
		return nil, ErrDepth
	}
	if n == nil {
		return nil, nil
	}
	s := style(n)
	if s.Display == css.KeywordNone {
		return nil, nil
	}
	if err := validateStackRects(n, s); err != nil {
		return nil, err
	}
	availableW = safe(availableW)
	availableH = safe(availableH)
	margin := edges(s.Margin, availableW)
	padding := nonnegative(edges(s.Padding, availableW))
	border := nonnegative(edges(s.BorderWidth, availableW))
	if s.BorderStyle.Top != css.KeywordSolid {
		border.Top = 0
	}
	if s.BorderStyle.Right != css.KeywordSolid {
		border.Right = 0
	}
	if s.BorderStyle.Bottom != css.KeywordSolid {
		border.Bottom = 0
	}
	if s.BorderStyle.Left != css.KeywordSolid {
		border.Left = 0
	}
	outerW := safe(availableW - margin.horizontal())
	insetW := padding.horizontal() + border.horizontal()
	insetH := padding.vertical() + border.vertical()
	w, explicitW := length(s.Width, availableW)
	h, explicitH := length(s.Height, availableH)
	borderBox := s.BoxSizing == css.KeywordBorderBox
	// Forced flex lengths are border-box; authored dimensions and constraints use box-sizing.
	if n.ViewportW && c.viewportW > 0 {
		w, explicitW = safe(c.viewportW-margin.horizontal()), true
	} else if forcedW != nil {
		w, explicitW = *forcedW, true
	} else if n.HasFixedW {
		w, explicitW = safe(n.FixedW), true
	} else if explicitW {
		w = bounded(w, s.MinWidth, s.MaxWidth, availableW)
		if !borderBox {
			w += insetW
		}
	}
	if forcedH != nil {
		h, explicitH = *forcedH, true
	} else if n.HasFixedH {
		h, explicitH = safe(n.FixedH), true
	} else if explicitH {
		h = bounded(h, s.MinHeight, s.MaxHeight, availableH)
		if !borderBox {
			h += insetH
		}
	}
	if !explicitW {
		w = outerW
		if n.Kind == Image {
			w = 0
		}
	}
	if !explicitW && n.Kind != Image {
		w = boxBound(w, s.MinWidth, s.MaxWidth, availableW, insetW, borderBox)
	}
	w = safe(math.Max(w, insetW))
	if n.MinW > w {
		w = safe(n.MinW)
	}
	contentW := safe(w - insetW)
	measureW := contentW
	if n.Kind == Text && n.NoWrap && n.EditorScroll {
		measureW = 0
	}
	measured, lines, err := c.intrinsic(n, measureW)
	if err != nil {
		return nil, err
	}
	if !explicitW && n.Kind == Image {
		w = boxBound(measured.W+insetW, s.MinWidth, s.MaxWidth, availableW, insetW, borderBox)
		contentW = safe(w - insetW)
		measured, lines, err = c.intrinsic(n, contentW)
		if err != nil {
			return nil, err
		}
	}
	if !explicitH {
		h = measured.H + insetH
		if n.Kind == Image && measured.W > 0 && explicitW {
			h = measured.H*contentW/measured.W + insetH
		}
	}
	if n.Kind == Image && !explicitW && explicitH && measured.H > 0 {
		w = boxBound(measured.W*safe(h-insetH)/measured.H+insetW, s.MinWidth, s.MaxWidth, availableW, insetW, borderBox)
		contentW = safe(w - insetW)
	}
	h = safe(math.Max(h, insetH))
	if !explicitH {
		h = boxBound(h, s.MinHeight, s.MaxHeight, availableH, insetH, borderBox)
	}
	r := c.arena.results.one(Result{ID: n.ID, Kind: n.Kind, Border: Rect{coord(x + margin.Left), coord(y + margin.Top), w, h}, Margin: margin, Padding: padding, BorderWidths: border, Lines: lines, NoHit: n.NoHit})
	r.Content = Rect{coord(r.Border.X + border.Left + padding.Left), coord(r.Border.Y + border.Top + padding.Top), contentW, safe(h - insetH)}
	r.ContentSize = Size{measured.W, measured.H}
	if n.BlockScroller {
		c.viewportW = contentW
	}
	// Block and stack auto heights depend on their children's envelopes.
	flex := s.Display == css.KeywordFlex && n.Kind != Layer
	if flex {
		// An auto-height flex container needs its children's natural height
		// before distributing space. Otherwise every child is shrunk into zero.
		// Nested auto-height containers measure the same subtrees; the arena
		// memoizes container results per node and width for this Layout call.
		if !explicitH {
			natural, _, measureErr := c.intrinsicDepth(n, contentW, 1)
			if measureErr != nil {
				return nil, measureErr
			}
			r.Border.H = boxBound(math.Max(natural.H+insetH, h), s.MinHeight, s.MaxHeight, availableH, insetH, borderBox)
			r.Content.H = safe(r.Border.H - insetH)
		}
		err = c.flex(n, r, s, explicitH, depth)
	} else {
		err = c.children(n, r, s, depth)
	}
	if err != nil {
		return nil, err
	}
	if !explicitH {
		r.Border.H = boxBound(math.Max(safe(h-insetH), r.ContentSize.H)+insetH, s.MinHeight, s.MaxHeight, availableH, insetH, borderBox)
		r.Content.H = safe(r.Border.H - insetH)
	}
	clipX := overflowClips(s.OverflowX) || n.Kind == Scroll || n.EditorScroll
	clipY := overflowClips(s.OverflowY) || n.Kind == Scroll || n.EditorScroll
	if clipX || clipY {
		r.Clipped = true
		r.Clip = r.Content
		if !clipX {
			r.Clip.X = -limit
			r.Clip.W = 2 * limit
		}
		if !clipY {
			r.Clip.Y = -limit
			r.Clip.H = 2 * limit
		}
		if clipX && (s.OverflowX == css.KeywordScroll || s.OverflowX == css.KeywordAuto || n.Kind == Scroll || n.EditorScroll) {
			r.ScrollX = math.Min(safe(n.ScrollX), safe(r.ContentSize.W-r.Content.W))
		}
		if clipY && (s.OverflowY == css.KeywordScroll || s.OverflowY == css.KeywordAuto || n.Kind == Scroll || n.EditorScroll) {
			r.ScrollY = math.Min(safe(n.ScrollY), safe(r.ContentSize.H-r.Content.H))
		}
		for _, child := range r.Children {
			shift(child, -r.ScrollX, -r.ScrollY)
		}
		if n.PinRows && r.ScrollX > 0 {
			pinRows(n, r)
		}
		if n.BlockScroller && r.ScrollX > 0 {
			holdBlocks(n, r)
		}
	}
	return r, nil
}
func overflowClips(k css.Keyword) bool {
	return k == css.KeywordHidden || k == css.KeywordScroll || k == css.KeywordAuto
}
func shift(r *Result, dx, dy float64) {
	r.Border.X = coord(r.Border.X + dx)
	r.Border.Y = coord(r.Border.Y + dy)
	r.Content.X = coord(r.Content.X + dx)
	r.Content.Y = coord(r.Content.Y + dy)
	r.Clip.X = coord(r.Clip.X + dx)
	r.Clip.Y = coord(r.Clip.Y + dy)
	if r.Cut {
		r.CutX = coord(r.CutX + dx)
	}
	for _, child := range r.Children {
		shift(child, dx, dy)
	}
}
func envelope(r *Result) (float64, float64) {
	return safe(r.Border.W + r.Margin.horizontal()), safe(r.Border.H + r.Margin.vertical())
}
func (c context) children(n *Node, r *Result, s css.Style, depth int) error {
	y := r.Content.Y
	for _, ch := range n.Children {
		if ch == nil {
			continue
		}
		if ch.Kind == Layer {
			if depth != 0 {
				return errLayer
			}
			continue
		}
		var child *Result
		var err error
		stacked := n.Kind == Stack || n.Kind == Layer
		anchored := n.Kind == Layer && ch.HasAnchor
		absolute := stacked && ch.HasRect || anchored
		if ch.OffFlow {
			if err := c.placeOffFlow(n, r, ch, depth); err != nil {
				return err
			}
			continue
		}
		var rect Rect
		if anchored {
			rect, err = c.anchor(ch, r)
			if err != nil {
				return err
			}
			rect.X, rect.Y = rect.X-r.Content.X, rect.Y-r.Content.Y // relative, like Rect
		} else if absolute {
			rect = ch.Rect
		}
		if absolute {
			// Direct geometry: forced border-box size, and the origin is offset
			// by the resolved margin so the border box lands exactly at Rect.
			w, h := safe(rect.W), safe(rect.H)
			m := edges(style(ch).Margin, r.Content.W)
			child, err = c.place(ch, coord(r.Content.X+rect.X-m.Left), coord(r.Content.Y+rect.Y-m.Top), r.Content.W, r.Content.H, &w, &h, depth+1)
		} else {
			child, err = c.place(ch, r.Content.X, y, r.Content.W, r.Content.H, nil, nil, depth+1)
		}
		if err != nil {
			return err
		}
		if child == nil {
			continue
		}
		cw, chh := envelope(child)
		if absolute {
			cw, chh = safe(rect.X+rect.W), safe(rect.Y+rect.H)
		}
		r.Children = c.appendChild(r.Children, child, len(n.Children))
		r.ContentSize.W = math.Max(r.ContentSize.W, cw)
		if stacked {
			r.ContentSize.H = math.Max(r.ContentSize.H, chh)
		} else {
			y = coord(y + chh)
			r.ContentSize.H = math.Max(r.ContentSize.H, y-r.Content.Y)
		}
	}
	return nil
}

// placeOffFlow places ch past the bottom of r, adding nothing to its sizes.
// The result keeps ch's place among its siblings'.
func (c context) placeOffFlow(n *Node, r *Result, ch *Node, depth int) error {
	child, err := c.place(ch, r.Content.X, coord(r.Content.Y+r.Content.H+offFlowGap), r.Content.W, r.Content.H, nil, nil, depth+1)
	if child == nil {
		return err
	}
	at := 0 // results of the siblings before ch
	for _, sibling := range n.Children {
		if sibling == ch {
			break
		}
		if at < len(r.Children) && sibling != nil && r.Children[at].ID == sibling.ID {
			at++
		}
	}
	r.Children = c.appendChild(r.Children, child, len(n.Children))
	copy(r.Children[at+1:], r.Children[at:])
	r.Children[at] = child
	return err
}

// anchor returns the absolute border box of ch, an anchored child of layer r.
func (c context) anchor(ch *Node, r *Result) (Rect, error) {
	W, H := safe(c.options.Width), safe(c.options.Height)
	size, err := c.natural(ch, W, true)
	if err != nil {
		return Rect{}, err
	}
	w, h := math.Min(size.W, W), math.Min(size.H, H)
	an := ch.Anchor
	var a Rect
	if an.Point {
		a = Rect{coord(an.X), coord(an.Y), 0, 0}
	} else if an.ID != "" {
		found := false
		for _, placed := range r.Children {
			if a, found = find(placed, an.ID); found {
				break
			}
		}
		if !found {
			a, found = find(c.tree, an.ID)
		}
		if !found {
			return Rect{0, 0, w, h}, nil
		}
	}
	gap := coord(an.Gap)
	var x, y float64
	switch an.Side {
	case SideAbove:
		x, y = a.X, a.Y-gap-h
		if y < 0 && H-(a.Y+a.H+gap) > a.Y-gap {
			y = a.Y + a.H + gap
		}
	case SideRight:
		x, y = a.X+a.W+gap, a.Y
		if x+w > W && a.X-gap > W-(a.X+a.W+gap) {
			x = a.X - gap - w
		}
	case SideLeft:
		x, y = a.X-gap-w, a.Y
		if x < 0 && W-(a.X+a.W+gap) > a.X-gap {
			x = a.X + a.W + gap
		}
	default:
		x, y = a.X, a.Y+a.H+gap
		if y+h > H && a.Y-gap > H-(a.Y+a.H+gap) {
			y = a.Y - gap - h
		}
	}
	x = math.Max(0, math.Min(x, math.Max(0, W-w)))
	y = math.Max(0, math.Min(y, math.Max(0, H-h)))
	return Rect{x, y, w, h}, nil
}

// find returns the border box of the first Result with id in r's subtree.
func find(r *Result, id string) (Rect, bool) {
	if r == nil {
		return Rect{}, false
	}
	if r.ID == id {
		return r.Border, true
	}
	for _, child := range r.Children {
		if b, ok := find(child, id); ok {
			return b, true
		}
	}
	return Rect{}, false
}

// appendChild appends child, taking room for the n input children from the
// arena on the first call so a node's children never regrow.
func (c context) appendChild(children []*Result, child *Result, n int) []*Result {
	if children == nil {
		children = c.arena.children.take(n)
	}
	return append(children, child)
}

type flexItem struct {
	node                                                     *Node
	base, size, cross, grow, shrink, marginMain, marginCross float64 // sizes are border boxes
	min, max                                                 float64
	frozen                                                   bool
	// Stretch applies only to an auto cross size, within the item's cross bounds.
	autoCross, borderBox bool
	minCross, maxCross   css.Length
	inCross              float64
	// Rows only: natural is the content width the height was measured with,
	// inMain the horizontal insets. An item resolved narrower than natural
	// wraps and needs its height measured again (wrapCross).
	natural, inMain float64
}

// flexInsets computes effective border-box insets, using the same border-style
// treatment as place. Percentage padding is relative to the containing width.
func flexInsets(s css.Style, basis float64) (float64, float64) {
	p := nonnegative(edges(s.Padding, basis))
	b := nonnegative(edges(s.BorderWidth, basis))
	if s.BorderStyle.Top != css.KeywordSolid {
		b.Top = 0
	}
	if s.BorderStyle.Right != css.KeywordSolid {
		b.Right = 0
	}
	if s.BorderStyle.Bottom != css.KeywordSolid {
		b.Bottom = 0
	}
	if s.BorderStyle.Left != css.KeywordSolid {
		b.Left = 0
	}
	return p.horizontal() + b.horizontal(), p.vertical() + b.vertical()
}
func flexBounds(s css.Style, main bool, basis, inset float64) (float64, float64) {
	minL, maxL := s.MinWidth, s.MaxWidth
	if !main {
		minL, maxL = s.MinHeight, s.MaxHeight
	}
	low, high := inset, float64(limit)
	if v, ok := length(minL, basis); ok {
		if s.BoxSizing != css.KeywordBorderBox {
			low = math.Max(inset, safe(v)+inset)
		} else {
			low = math.Max(inset, safe(v))
		}
	}
	if v, ok := length(maxL, basis); ok {
		high = safe(v)
		if s.BoxSizing != css.KeywordBorderBox {
			high += inset
		}
		high = math.Max(high, inset)
	}
	return low, math.Max(low, high)
}

func (it flexItem) hypotheticalMain() float64 {
	return math.Max(it.min, math.Min(it.base, it.max))
}

// resolveFlex freezes violating items, then redistributes the remaining free
// space among unfrozen items. Shrink weights always use the original base.
func resolveFlex(items []flexItem, available float64) {
	total := 0.0
	for _, it := range items {
		total += it.hypotheticalMain() + it.marginMain
	}
	grow := available > total
	for i := range items {
		it := &items[i]
		hypothetical := it.hypotheticalMain()
		it.frozen = grow && (it.grow == 0 || it.base > hypothetical) ||
			!grow && (it.shrink == 0 || it.base < hypothetical)
		it.size = it.base
		if it.frozen {
			it.size = hypothetical
		}
	}
	// Each pass freezes at least one violator, or all remaining items.
	for range items {
		free, weight, factors := available, 0.0, 0.0
		for i := range items {
			it := &items[i]
			free -= it.marginMain
			if it.frozen {
				free -= it.size
				continue
			}
			free -= it.base
			factor := it.grow
			if !grow {
				factor = it.shrink * it.base
			}
			weight += factor
			if grow {
				factors += it.grow
			}
		}
		// CSS resolve-flexible-lengths limits growth when total grow factors < 1.
		if grow && factors < 1 {
			free *= factors
		}
		violation := 0.0
		for i := range items {
			it := &items[i]
			if it.frozen {
				continue
			}
			factor := it.grow
			if !grow {
				factor = it.shrink * it.base
			}
			tentative := it.base
			if weight > 0 {
				tentative += free * factor / weight
			}
			it.size = math.Max(it.min, math.Min(it.max, safe(tentative)))
			violation += it.size - tentative
		}
		if math.Abs(violation) < 1e-9 {
			for i := range items {
				items[i].frozen = true
			}
			break
		}
		for i := range items {
			it := &items[i]
			if it.frozen {
				continue
			}
			factor := it.grow
			if !grow {
				factor = it.shrink * it.base
			}
			tentative := it.base
			if weight > 0 {
				tentative += free * factor / weight
			}
			if violation > 0 && it.size > tentative || violation < 0 && it.size < tentative {
				it.frozen = true
			}
		}
	}
}

// wrapCross measures again the auto cross size (height) of row items
// resolved narrower than the content they were measured with: their text
// wraps to more lines, so they need more height (CSS flexbox 9.4, step 7).
func (c context) wrapCross(line []flexItem, crossSize float64, depth int) error {
	for i := range line {
		it := &line[i]
		content := safe(it.size - it.inMain)
		if !it.autoCross || content >= it.natural-1e-9 {
			continue
		}
		measured, _, err := c.intrinsicDepth(it.node, content, depth+1)
		if err != nil {
			return err
		}
		it.cross = boxBound(measured.H+it.inCross, it.minCross, it.maxCross, crossSize, it.inCross, it.borderBox)
	}
	return nil
}

func (c context) flexLineEnds(items []flexItem, mainSize, gap float64, wrap bool) []int {
	// Each line is a run of consecutive items; ends holds each line's end index.
	if !wrap && len(items) > 0 {
		return append(c.arena.flexEnds.take(1), len(items))
	}
	ends := c.arena.flexEnds.take(len(items))
	start, used := 0, 0.0
	for i, item := range items {
		// Collect by hypothetical outer size; flex resolution still uses base.
		outer := item.hypotheticalMain() + item.marginMain
		if i > start {
			if used+gap+outer > mainSize {
				ends = append(ends, i)
				start, used = i, 0
			} else {
				used += gap
			}
		}
		used += outer
	}
	if len(items) > start {
		ends = append(ends, len(items))
	}
	return ends
}

// flex lays out a flex container. definiteH reports an authored or forced
// height; a column's content width is always definite.
func (c context) flex(n *Node, r *Result, s css.Style, definiteH bool, depth int) error {
	row := s.FlexDirection != css.KeywordColumn
	mainSize, crossSize := r.Content.W, r.Content.H
	gap, crossGap := positive(s.ColumnGap, r.Content.W), positive(s.RowGap, r.Content.W)
	if !row {
		mainSize, crossSize = crossSize, mainSize
		gap, crossGap = crossGap, gap
	}
	items := c.arena.flexItems.take(len(n.Children))
	for _, ch := range n.Children {
		if ch != nil && ch.Kind == Layer {
			if depth != 0 {
				return errLayer
			}
			continue
		}
		if ch == nil || ch.OffFlow || style(ch).Display == css.KeywordNone {
			continue
		}
		st := style(ch)
		m := edges(st.Margin, r.Content.W)
		inW, inH := flexInsets(st, r.Content.W)
		inMain, inCross := inW, inH
		if !row {
			inMain, inCross = inH, inW
		}
		it := flexItem{node: ch, grow: safe(st.FlexGrow), shrink: safe(st.FlexShrink)}
		if row {
			it.marginMain = m.horizontal()
			it.marginCross = m.vertical()
		} else {
			it.marginMain = m.vertical()
			it.marginCross = m.horizontal()
		}
		dim, crossDim := st.Width, st.Height
		minCross, maxCross := st.MinHeight, st.MaxHeight
		if !row {
			dim, crossDim = st.Height, st.Width
			minCross, maxCross = st.MinWidth, st.MaxWidth
		}
		// Measure at the width the item's content gets, as measureChildren
		// does, so both paths size a nested row the same way.
		available := r.Content.W
		if ch.ViewportW && c.viewportW > 0 {
			available = c.viewportW
		}
		measured, _, err := c.intrinsicDepth(ch, itemMeasureWidth(ch, st, available, m.horizontal(), inW, row), 1)
		if err != nil {
			return err
		}
		intrinsicMain, intrinsicCross := measured.W, measured.H
		if !row {
			intrinsicMain, intrinsicCross = measured.H, measured.W
		}
		it.base = flexBase(st, dim, mainSize, inMain, intrinsicMain)
		value, ok := length(crossDim, crossSize)
		if ok {
			it.cross = safe(value)
			if st.BoxSizing != css.KeywordBorderBox {
				it.cross += inCross
			}
		} else {
			it.cross = intrinsicCross + inCross
		}
		it.autoCross = !ok
		if row {
			it.natural, it.inMain = intrinsicMain, inMain
		}
		it.minCross, it.maxCross, it.inCross, it.borderBox = minCross, maxCross, inCross, st.BoxSizing == css.KeywordBorderBox
		it.min, it.max = flexBounds(st, row, mainSize, inMain)
		if !row && !isLength(st.MinHeight) && !overflowClips(st.OverflowY) && ch.Kind != Scroll && !ch.EditorScroll {
			// min-height: auto: a column item does not shrink below its
			// content; a scrolling parent scrolls it instead.
			content := intrinsicMain + inMain
			if v, ok := length(dim, mainSize); ok {
				if st.BoxSizing != css.KeywordBorderBox {
					v += inMain
				}
				content = math.Min(content, v)
			}
			it.min = math.Max(it.min, math.Min(content, it.max))
		}
		it.cross = boxBound(it.cross, minCross, maxCross, crossSize, inCross, st.BoxSizing == css.KeywordBorderBox)
		fixedMain, hasMain, fixedCross, hasCross := ch.FixedW, ch.HasFixedW, ch.FixedH, ch.HasFixedH
		if !row {
			fixedMain, hasMain, fixedCross, hasCross = fixedCross, hasCross, fixedMain, hasMain
		}
		if hasMain {
			it.base = safe(fixedMain)
			it.min, it.max = it.base, it.base
			it.grow, it.shrink = 0, 0
		}
		if hasCross {
			it.cross = safe(fixedCross)
			it.autoCross = false
		}
		if ch.ViewportW {
			it.grow, it.shrink = 0, 0 // a block keeps its measured height
		}
		items = append(items, it)
	}
	ends := c.flexLineEnds(items, mainSize, gap, s.FlexWrap == css.KeywordWrap)
	crossPos := 0.0
	lineStart := 0
	for _, end := range ends {
		line := items[lineStart:end:end]
		lineStart = end
		resolveFlex(line, mainSize-gap*float64(len(line)-1))
		if row {
			// Depth 0 measures at depth 1, like the items above.
			if err := c.wrapCross(line, crossSize, 0); err != nil {
				return err
			}
		}
		lineCross := 0.0
		for _, it := range line {
			lineCross = math.Max(lineCross, it.cross+it.marginCross)
		}
		if len(ends) == 1 && crossSize > 0 && (!row || definiteH) {
			if s.FlexWrap == css.KeywordWrap {
				// A wrapping container's one line grows to the container but
				// never below its content.
				lineCross = math.Max(lineCross, crossSize)
			} else {
				lineCross = crossSize // single-line container (CSS flexbox 9.4)
			}
		}
		occupied := gap * float64(len(line)-1)
		for _, it := range line {
			occupied += it.size + it.marginMain
		}
		remaining := safe(mainSize - occupied)
		start, spacing := 0.0, gap
		switch s.JustifyContent {
		case css.KeywordFlexEnd:
			start = remaining
		case css.KeywordCenter:
			start = remaining / 2
		case css.KeywordSpaceBetween:
			if len(line) > 1 {
				spacing += remaining / float64(len(line)-1)
			}
		case css.KeywordSpaceAround:
			spacing += remaining / float64(len(line))
			start = remaining / float64(2*len(line))
		case css.KeywordSpaceEvenly:
			spacing += remaining / float64(len(line)+1)
			start = remaining / float64(len(line)+1)
		}
		pos := start
		for _, it := range line {
			align := style(it.node).AlignSelf
			if align == css.KeywordAuto || align == css.KeywordNone {
				align = s.AlignItems
			}
			cross := it.cross
			if align == css.KeywordStretch && it.autoCross {
				cross = boxBound(safe(lineCross-it.marginCross), it.minCross, it.maxCross, crossSize, it.inCross, it.borderBox)
			}
			offset := 0.0
			switch align {
			case css.KeywordCenter:
				offset = safe(lineCross-cross-it.marginCross) / 2
			case css.KeywordFlexEnd:
				offset = safe(lineCross - cross - it.marginCross)
			}
			main := safe(it.size)
			cross = safe(cross)
			var x, y float64
			var w, h *float64
			if row {
				x = r.Content.X + pos
				y = r.Content.Y + crossPos + offset
				w = &main
				h = &cross
			} else {
				x = r.Content.X + crossPos + offset
				y = r.Content.Y + pos
				w = &cross
				h = &main
			}
			child, err := c.place(it.node, x, y, r.Content.W, r.Content.H, w, h, depth+1)
			if err != nil {
				return err
			}
			if child != nil {
				r.Children = c.appendChild(r.Children, child, len(n.Children))
				cw, ch := envelope(child)
				r.ContentSize.W = math.Max(r.ContentSize.W, child.Border.X-r.Content.X+cw)
				r.ContentSize.H = math.Max(r.ContentSize.H, child.Border.Y-r.Content.Y+ch)
			}
			pos += main + it.marginMain + spacing
		}
		crossPos += lineCross + crossGap
	}
	for _, ch := range n.Children {
		if ch != nil && ch.OffFlow {
			if err := c.placeOffFlow(n, r, ch, depth); err != nil {
				return err
			}
		}
	}
	return nil
}

// slab hands out values or sub-slices from one block, so an Output costs no
// allocation per node, shadow, run or text command once the block is large
// enough. The block is reused by reset: pointers and slices from it are valid
// until the owning Arena is passed to Layout again. Sub-slices have their
// capacity clipped, so a caller's append cannot overwrite a neighbour. A
// miscount only falls back to individual allocations, and need grows so the
// next reset fits.
type slab[T any] struct {
	block []T
	need  int // demand since the last reset, including fallbacks
}

// retainSlack is how much larger than needed retained storage may be before
// it is dropped, so one huge frame does not pin its memory. render uses the
// same rule for its quad and instance buffers.
const retainSlack = 4

// oversized reports that storage of the given capacity holds far more than
// need and should be dropped rather than reused.
func oversized(capacity, need int) bool { return capacity > retainSlack*need+64 }

// reset recycles the block for n elements, zeroing the previous contents so
// they do not keep text, faces or images alive.
func (a *slab[T]) reset(n int) {
	clear(a.block)
	a.need = 0
	if cap(a.block) < n || oversized(cap(a.block), n) {
		a.block = make([]T, 0, n)
		return
	}
	a.block = a.block[:0]
}

// one stores v in the slab and returns its address.
func (a *slab[T]) one(v T) *T {
	a.need++
	if len(a.block) == cap(a.block) {
		p := new(T) // copy, so v itself never escapes
		*p = v
		return p
	}
	a.block = append(a.block, v)
	return &a.block[len(a.block)-1]
}

// take returns an empty slice with capacity exactly n (nil for n == 0).
func (a *slab[T]) take(n int) []T {
	if n <= 0 {
		return nil
	}
	a.need += n
	if cap(a.block)-len(a.block) < n {
		return make([]T, 0, n)
	}
	i := len(a.block)
	a.block = a.block[:i+n]
	return a.block[i : i : i+n]
}

// radiiOf resolves border-radius percentages against basis.
func radiiOf(s *css.Style, basis float64) [4]float64 {
	return [4]float64{positive(s.BorderRadius.TopLeft, basis), positive(s.BorderRadius.TopRight, basis), positive(s.BorderRadius.BottomRight, basis), positive(s.BorderRadius.BottomLeft, basis)}
}

func hasOutline(s *css.Style, r *Result) bool {
	return s.OutlineStyle == css.KeywordSolid && positive(s.OutlineWidth, r.Border.W) > 0
}

// countCommands returns how many commands and shadow copies paint emits for
// the subtree, so Layout can size the display list once. It mirrors paint's
// conditions; if it ever drifts, paint still appends correctly and only regrows.
func countCommands(n *Node, r *Result) (c counts) {
	if r == nil {
		return c
	}
	s := style(n)
	total := len(s.BoxShadow)
	c.shadows = len(s.BoxShadow)
	if s.BackgroundColor.A > 0 {
		total++
	}
	if r.BorderWidths != (Edges{}) {
		total++
	}
	if hasOutline(&s, r) {
		total++
	}
	if r.Clipped {
		total += 2
	}
	if n.Kind == Image {
		total++
	}
	if n.Kind == Text {
		colors := 1
		if len(n.Spans) > 0 {
			var stack [maxSpanColors]css.Color
			colors = len(spanColors(n.Spans, s.Color, stack[:0]))
		}
		total += colors
		c.runs, c.glyphs = textCounts(r)
		if colors > 1 { // paint's glyphColors scratch
			c.spans, c.spanGlyphs = len(n.Spans), c.glyphs
		}
		// An estimate: paint counts the exact number, and the arena keeps
		// the last frame's demand.
		c.runs = min(c.runs*colors, c.runs+2*len(n.Spans))
	}
	j := 0
	for _, child := range n.Children {
		if child == nil || style(child).Display == css.KeywordNone {
			continue
		}
		if j < len(r.Children) {
			cc := countCommands(child, r.Children[j])
			if cutsDeeper(r, r.Children[j]) {
				total += 2
			}
			total += cc.commands
			c.shadows += cc.shadows
			c.runs += cc.runs
			c.spans += cc.spans
			c.spanGlyphs += cc.spanGlyphs
			c.glyphs += cc.glyphs
			j++
		}
	}
	c.commands += total
	return c
}

type counts struct{ commands, shadows, runs, glyphs, spans, spanGlyphs int }

func textCounts(r *Result) (runs, glyphs int) {
	for i := range r.Lines {
		runs += len(r.Lines[i].Runs)
		for j := range r.Lines[i].Runs {
			glyphs += len(r.Lines[i].Runs[j].Glyphs)
		}
	}
	return runs, glyphs
}

func (c context) paint(n *Node, r *Result, out *[]Command) {
	if r == nil {
		return
	}
	s := style(n)
	base := Command{ID: r.ID, Rect: r.Border, Opacity: math.Min(1, safe(s.Opacity))}
	borderRadii := radiiOf(&s, r.Border.W)
	for i := range s.BoxShadow {
		if s.BoxShadow[i].Inset {
			continue
		}
		cmd := base
		cmd.Op = "shadow"
		cmd.Shadow = c.arena.shadows.one(s.BoxShadow[i])
		cmd.Radii = borderRadii
		*out = append(*out, cmd)
	}
	if s.BackgroundColor.A > 0 {
		cmd := base
		cmd.Op = "rect"
		cmd.Color = s.BackgroundColor
		cmd.Radii = borderRadii
		*out = append(*out, cmd)
	}
	cmd := base
	cmd.Op = "border"
	cmd.Widths = r.BorderWidths
	cmd.Colors = s.BorderColor
	cmd.Radii = borderRadii
	if cmd.Widths != (Edges{}) { // radius-only borders paint nothing
		cmd.Color = s.BorderColor.Top
		*out = append(*out, cmd)
	}
	for i := range s.BoxShadow {
		if !s.BoxShadow[i].Inset {
			continue
		}
		cmd := base
		cmd.Op = "shadow"
		cmd.Shadow = c.arena.shadows.one(s.BoxShadow[i])
		cmd.Radii = borderRadii
		*out = append(*out, cmd)
	}
	if r.Clipped {
		cmd = base
		cmd.Op = "clip-push"
		cmd.Rect = r.Clip
		*out = append(*out, cmd)
	}
	if n.Kind == Image {
		cmd = base
		cmd.Op = "image"
		cmd.Rect = r.Content
		cmd.Image = n.Image
		cmd.Radii = radiiOf(&s, r.Content.W)
		*out = append(*out, cmd)
	}
	if n.Kind == Text {
		var stack [maxSpanColors]css.Color
		palette := stack[:1]
		palette[0] = s.Color
		if len(n.Spans) > 0 {
			palette = spanColors(n.Spans, s.Color, stack[:0])
		}
		runs, glyphs := textCounts(r)
		var colorOf []uint8 // palette index of each glyph; nil with one color
		if len(palette) > 1 {
			colorOf, runs = c.glyphColors(n.Spans, r, palette, glyphs)
		}
		runBacking := c.arena.runs.take(runs)
		backing := c.arena.glyphs.take(glyphs)
		for ci, color := range palette {
			k := 0 // index of the next glyph in colorOf
			cmd = base
			cmd.Op = "text"
			cmd.Rect = r.Content
			cmd.Text = n.Content
			cmd.Color = color
			first := len(runBacking)
			for li := range r.Lines {
				line := &r.Lines[li]
				x0 := LineOrigin(r, s.TextAlign, line)
				for _, run := range line.Runs {
					if len(run.Glyphs) == 0 && ci > 0 {
						continue // a glyph-less run goes with the style color only
					}
					rr := Run{Start: run.Start, End: run.End, X: run.X + x0, Y: run.Y + r.Content.Y - r.ScrollY, Advance: run.Advance, Face: run.Face, Size: s.FontSize.Value}
					if rr.Size <= 0 {
						rr.Size = 16 // matches the intrinsic text.Measure request fallback
					}
					if run.Face != nil {
						rr.FaceID = run.Face.ID
					}
					if len(run.Glyphs) > 0 { // keep nil for glyph-less runs
						g0 := len(backing)
						for _, g := range run.Glyphs {
							k++
							if colorOf != nil && int(colorOf[k-1]) != ci {
								continue
							}
							backing = append(backing, Glyph{uint32(g.ID), g.X + x0, g.Y + r.Content.Y - r.ScrollY, g.Advance, g.Cluster})
						}
						if len(backing) == g0 {
							continue // no glyph of this run has this color
						}
						rr.Glyphs = backing[g0:len(backing):len(backing)]
					}
					runBacking = append(runBacking, rr)
				}
			}
			cmd.Runs = runBacking[first:len(runBacking):len(runBacking)]
			if ci > 0 && len(cmd.Runs) == 0 {
				continue
			}
			*out = append(*out, cmd)
		}
	}
	j := 0
	for _, child := range n.Children {
		if child == nil || style(child).Display == css.KeywordNone {
			continue
		}
		if j < len(r.Children) {
			sub := r.Children[j]
			// The cut clip has no ID: it belongs to no node's own paint.
			cutHere := cutsDeeper(r, sub)
			if cutHere {
				*out = append(*out, Command{Op: "clip-push", Rect: CutClip(sub)})
			}
			c.paint(child, sub, out)
			if cutHere {
				*out = append(*out, Command{Op: "clip-pop"})
			}
			j++
		}
	}
	if r.Clipped {
		cmd = base
		cmd.Op = "clip-pop"
		*out = append(*out, cmd)
	}
	// The outline paints over the children and outside the box's own clip,
	// as CSS does: a child's background never hides a focus ring.
	if hasOutline(&s, r) {
		cmd = base
		cmd.Op = "outline"
		cmd.Color = s.OutlineColor
		cmd.Radii = borderRadii
		width := positive(s.OutlineWidth, r.Border.W)
		cmd.Widths = Edges{Top: width, Right: width, Bottom: width, Left: width}
		offset := coordValue(s.OutlineOffset, r.Border.W)
		cmd.Rect = Rect{X: coord(r.Border.X - offset), Y: coord(r.Border.Y - offset), W: safe(r.Border.W + 2*offset), H: safe(r.Border.H + 2*offset)}
		*out = append(*out, cmd)
	}
}

// AlignOffset is the horizontal offset of a line of width lineW inside a
// content box of width contentW under text-align and the line's direction.
func AlignOffset(align css.Keyword, direction di.Direction, contentW, lineW float64) float64 {
	switch align {
	case css.KeywordCenter:
		return safe(contentW-lineW) / 2
	case css.KeywordRight:
		return safe(contentW - lineW)
	case css.KeywordStart:
		if direction == di.DirectionRTL {
			return safe(contentW - lineW)
		}
	case css.KeywordEnd:
		if direction != di.DirectionRTL {
			return safe(contentW - lineW)
		}
	}
	return 0
}

// Hit returns the frontmost node ID whose border box contains the logical point.
// Ancestor content clips constrain descendants, but not the ancestor border itself.
func Hit(r *Result, x, y float64) string {
	if math.IsNaN(x) || math.IsNaN(y) || math.IsInf(x, 0) || math.IsInf(y, 0) {
		return ""
	}
	return hit(r, x, y, Rect{-limit, -limit, 2 * limit, 2 * limit})
}
func hit(r *Result, x, y float64, clip Rect) string {
	if r == nil || r.NoHit || !clip.Contains(x, y) || r.Cut && x < r.CutX {
		return ""
	}
	childClip := clip
	if r.Clipped {
		childClip = clip.intersect(r.Clip)
	}
	if childClip.Contains(x, y) {
		for i := len(r.Children) - 1; i >= 0; i-- {
			if id := hit(r.Children[i], x, y, childClip); id != "" {
				return id
			}
		}
	}
	if r.Kind != Layer && r.Border.Contains(x, y) {
		return r.ID
	}
	return ""
}

// Physical is the explicit renderer boundary; all layout and hit testing stay logical.
// It rounds edges independently to avoid accumulated fractional-scale drift.
func Physical(r Rect, scale float64) (x, y, w, h int) {
	if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
		return
	}
	scale = math.Min(scale, 1024)
	x = int(math.Round(coord(r.X) * scale))
	y = int(math.Round(coord(r.Y) * scale))
	// Only NaN and negative sizes are dropped: an unbounded clip axis spans
	// [-limit, +limit], so clamping its size to limit would end it at 0.
	w = int(math.Round(coord(r.X+extent(r.W))*scale)) - x
	h = int(math.Round(coord(r.Y+extent(r.H))*scale)) - y
	return
}

func extent(v float64) float64 {
	if math.IsNaN(v) || v < 0 {
		return 0
	}
	return v
}
