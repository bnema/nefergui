// Package ui owns the immediate-mode frame tree, controls, editors, input
// routing and the Renderer behind the public nefergui facade.
package ui

import (
	"fmt"
	"image"
	"time"

	"bnema.dev/nefergui/internal/css"
	"bnema.dev/nefergui/internal/edit"
	"bnema.dev/nefergui/internal/layout"
)

// Identity is a path of sibling-local keys or positional element identities.
// It is opaque to applications; ID is CSS metadata, not identity.
type identity struct {
	parent   *identity
	key      string
	position int
	typ      string
	explicit bool
	layer    bool   // a Frame.Layer; position is its call index
	internal bool   // a layer built by a component (internalLayer); key is component-scoped
	indexed  bool   // an app data index (childIndexed); position is the index
	path     string // idKey result, set when the identity is built
}

func (i *identity) same(j *identity) bool {
	if i == nil || j == nil {
		return i == j
	}
	return i.key == j.key && i.position == j.position && i.typ == j.typ && i.explicit == j.explicit && i.indexed == j.indexed && i.layer == j.layer && i.internal == j.internal && i.parent.same(j.parent)
}

// Frame is valid only during one call to the view function.
type Frame struct {
	generation    uint64
	active        bool
	root          *element
	previous      *element
	events        []inputEvent
	styles        *css.Engine
	spanClass     [1]string // Classes buffer for span styles; Compute keeps no reference
	edits         map[string]*edit.State
	clipboard     edit.Clipboard
	owner         *runtime
	arena         *elementArena
	ime           edit.IME
	state         interactionState
	layout        layout.Output
	diagnostics   []string
	layers        []*element      // Frame.Layer calls, appended to root children after the view
	menus         []menuRef       // menu panels built this frame
	reveals       []reveal        // selection leads moved by a key this frame
	virtuals      []virtualRef    // virtual lists built this frame, checked after layout
	splits        []splitRef      // split panes built this frame, checked after layout
	scrollReqs    []scrollRequest // Rows scroll calls, applied at commit
	cells         []cellRef       // Cells calls of this frame, checked after layout
	hasFocusReq   bool            // an element was built with RequestFocus(true)
	keys          []KeyPress      // unconsumed key presses, see Keys
	dialogs       int             // Dialog calls so far; unkeyed dialog index
	hasTooltip    bool            // an element of this frame has a Tooltip
	appLayers     int             // Frame.Layer calls so far; unkeyed app layer index
	now           time.Time       // frame clock, read once at the start of Build
	wake          time.Time       // earliest wakeAt request; zero when none
	width, height float64
	scale         float64 // device pixels per layout pixel
}

// Node is an ephemeral handle into the current frame. Do not retain it between frames.
type Node struct {
	frame      *Frame
	element    *element
	generation uint64
}
type element struct {
	identity      *identity
	typ, role, id string
	key           string // Key option, applied to identity when the element is built
	hasKey        bool
	classes       []string
	inline        *css.Declarations
	computed      *css.Computed
	parent        *element
	indexHint     int // prev position minus position of the last reused indexed child
	children      []*element
	prev          *element        // previous-frame counterpart while building; its identity is reused
	usedKeys      map[string]bool // debug builds only
	events        []inputEvent
	disabled      bool
	requestFocus  bool // RequestFocus option, read once after commit
	focusable     bool // Focusable option, pressable only; sortable columnheader
	textBase      int  // TextOffset: byte offset of the text in its logical line
	hasTextBase   bool // TextOffset was given: TextAt sees this text
	noKeyScroll   bool // NoKeyScroll option: navigation keys never scroll this element
	pinned        bool // Pinned option
	layer         bool // a Frame.Layer; never set by Element("layer")
	layerKind     layerKind
	opener        *element // owner of an internal layer
	menuLevel     int      // menu layer nesting depth, 0 for a root menu
	submenu       bool     // a menuitem that opens a submenu
	highlighted   bool     // the highlighted menuitem of its panel
	tooltip       string
	anchor        layout.Anchor
	hasAnchor     bool
	checked       bool
	fraction      float64 // slider or progress position in [0,1]; negative when unknown
	indeterminate bool    // progress without a known fraction
	numeric       bool    // input owned by Number: Up/Down/Page keys step
	placeholder   string
	text          string
	spans         []Span      // Spans: borrowed from the view until Render or Measure returns
	spanColors    []css.Color // spans resolved by refresh, one per span
	password      bool
	imageSize     layout.Size
	image         image.Image
	grid          *CellGrid // cells: borrowed until the next view call
	level         int
	rect          layout.Rect // absolute geometry, see Node.Rect
	hasRect       bool
	value         string // listitem value
	index         int    // vlrow data index
	expanded      bool   // treetoggle: the branch is expanded
	sortDir       uint8  // sortindicator: 0 unsorted, 1 ascending, 2 descending
	paintFirst    int    // paintIndicators: first display index of the subtree, or -1
	branchToggle  string // tree: the branch a Right or Left key toggles this frame
	hasToggle     bool
	listSel       *Selection     // list: the app selection, read by its items
	indexSel      bool           // index container (VirtualList, Table body) with a selection
	virtualTotal  float64        // virtual body scroller: count·rowHeight, sizes its scrollbar thumb
	vm            virtualMapping // coordinates used to build a virtual body
	widest        float64        // virtuallist with overflow-x: widest row content seen
	minW          float64        // vlcontent: minimum width; see layout.Node.MinW
	blocks        []Block        // Blocks option, borrowed until the list is built
	bstate        *blockState    // virtuallist with blocks: state across frames
	parked        bool           // vlblock kept for its focus outside the built range
	// fixedW and fixedH, when hasFixedW or hasFixedH is set, are border-box
	// sizes set by a component; see layout.Node.FixedW.
	fixedW, fixedH       float64
	hasFixedW, hasFixedH bool
	ln                   layout.Node // reused by layoutTree; never read after layout.Layout returns
}

func (n Node) valid() bool {
	return n.frame != nil && n.frame.active && n.generation == n.frame.generation && n.element != nil
}
func (n Node) check() bool {
	if n.valid() {
		return true
	}
	if debugDiagnostics {
		panic("nefergui: stale Node")
	}
	return false
}
func (f *Frame) Root(options ...ContainerOption) Node {
	if !f.active {
		panic("nefergui: Root outside frame")
	}
	if f.root != nil {
		panic("nefergui: Root called twice")
	}
	root := f.arena.newElement()
	root.typ = "app"
	applyContainer(root, options)
	if debugDiagnostics {
		focusableIgnored(f, "the root", options)
	}
	if root.hasKey {
		root.identity = &identity{key: root.key}
	} else if p := f.previous; p != nil && p.identity != nil && p.identity.typ == "app" && p.identity.parent == nil && !p.identity.explicit {
		root.identity, root.prev = p.identity, p
	} else {
		root.identity = &identity{typ: "app", path: "root"}
	}
	f.root = root
	n := Node{f, root, f.generation}
	f.compute(root)
	f.deliver(root)
	return n
}
func (f *Frame) compute(e *element) {
	if e.tooltip != "" {
		f.hasTooltip = true
	}
	if f.styles != nil {
		var p *css.Computed
		if e.parent != nil {
			p = e.parent.computed
		}
		e.computed = f.styles.Compute(&css.Element{Type: e.typ, ID: e.id, Classes: e.classes, Inline: e.inline, State: f.state.flags(e)}, p)
	}
}

// refresh recomputes styles after the view ran and drops the previous-tree
// links, which only serve identity reuse while building.
func (f *Frame) refresh(e *element) {
	f.compute(e)
	if len(e.spans) > 0 {
		f.resolveSpans(e)
	}
	e.prev = nil
	for _, ch := range e.children {
		f.refresh(ch)
	}
}
func (f *Frame) deliver(e *element) {
	for _, ev := range f.events {
		if ev.Target.same(e.identity) {
			e.events = append(e.events, ev)
		}
	}
}
func (n Node) child(typ, role string, options []ContainerOption) Node {
	return childOf(n, typ, role, options)
}

// childOf appends a child element and applies options of any family to it
// before its identity and style are resolved. Options are applied in place
// rather than filtered into a new slice: storing boxed options into a slice
// would make escape analysis move every option value to the heap.
func childOf[O any](n Node, typ, role string, options []O) Node {
	return childPreset(n, typ, role, "", false, "", options)
}

// childPreset is childOf with a default key and a reserved class preset
// before the options apply: an author Key option still overrides the key, and
// author classes follow the reserved one.
func childPreset[O any](n Node, typ, role, key string, hasKey bool, class string, options []O) Node {
	return childBuild(n, typ, role, key, hasKey, class, options, false, 0, false)
}

// childIndexed appends a child whose identity is an app data index, so the
// child keeps its identity (focus, scroll, edit state) when the visible range
// of a large collection shifts. The index wins over an author Key option.
func childIndexed(n Node, typ, role string, index int, options []ContainerOption) Node {
	return childBuild(n, typ, role, "", false, "", options, true, index, false)
}

func childBuild[O any](n Node, typ, role, key string, hasKey bool, class string, options []O, indexed bool, index int, consumesFocusable bool) Node {
	if !n.check() {
		return Node{}
	}
	e := n.frame.arena.newElement()
	e.typ, e.role, e.parent = typ, role, n.element
	e.key, e.hasKey = key, hasKey
	if class != "" {
		e.classes = append(e.classes, class)
	}
	applyOptions(e, options)
	if e.requestFocus {
		n.frame.hasFocusReq = true
	}
	if debugDiagnostics && typ != "pressable" && !consumesFocusable {
		focusableIgnored(n.frame, typ, options)
	}
	if e.hasTextBase && typ != "text" {
		if debugDiagnostics {
			n.frame.diagnostics = append(n.frame.diagnostics, "TextOffset ignored on "+typ)
		}
		e.hasTextBase = false
	}
	if indexed && e.hasKey {
		if debugDiagnostics {
			n.frame.diagnostics = append(n.frame.diagnostics, fmt.Sprintf("Key %q ignored on indexed child %d", e.key, index))
		}
		e.key, e.hasKey = "", false
	}
	position := len(n.element.children)
	var i *identity
	if indexed {
		i, e.prev = n.reuseIndexed(index)
	} else {
		i = n.reuseIdentity(e, position)
		if i != nil {
			e.prev = n.element.prev.children[position]
		}
	}
	if i == nil {
		i = &identity{parent: n.element.identity, typ: typ, position: position}
		if indexed {
			i.indexed, i.position, i.typ = true, index, ""
		} else if e.hasKey {
			i.explicit = true
			i.key = e.key
			i.position = 0
			i.typ = ""
		}
		i.path = identityPath(i)
	}
	if e.hasKey && debugDiagnostics {
		if n.element.usedKeys == nil {
			n.element.usedKeys = make(map[string]bool)
		}
		if n.element.usedKeys[i.key] {
			n.frame.diagnostics = append(n.frame.diagnostics, fmt.Sprintf("duplicate sibling key %q", i.key))
		}
		n.element.usedKeys[i.key] = true
	}
	e.identity = i
	if debugDiagnostics && !i.explicit && !i.indexed && n.frame.previous != nil {
		if prior := findIdentity(n.frame.previous, n.element.identity); prior != nil && i.position < len(prior.children) {
			old := prior.children[i.position]
			if !old.identity.explicit && !old.identity.indexed && !old.layer && old.typ != typ {
				n.frame.diagnostics = append(n.frame.diagnostics, fmt.Sprintf("unkeyed child changed type at position %d: %s -> %s", i.position, old.typ, typ))
			}
		}
	}
	n.element.children = append(n.element.children, e)
	n.frame.compute(e)
	n.frame.deliver(e)
	return Node{n.frame, e, n.generation}
}

// reuseIdentity returns the previous frame's identity for the child about to
// be appended at position when it denotes the same path, so a steady frame
// neither allocates identities nor rebuilds their path strings. It only looks
// at the same sibling position; any other case builds a fresh identity, which
// compares equal by value, so behaviour is unchanged. n.element.prev is set
// only when n.element reuses its own previous identity, which makes pointer
// equality of the parent a complete parent comparison.
func (n Node) reuseIdentity(e *element, position int) *identity {
	p := n.element.prev
	if p == nil || position >= len(p.children) {
		return nil
	}
	old := p.children[position].identity
	if old == nil || old.layer || old.parent != n.element.identity {
		return nil
	}
	if e.hasKey {
		if !old.explicit || old.key != e.key {
			return nil
		}
	} else if old.explicit || old.indexed || old.position != position || old.typ != e.typ {
		return nil
	}
	return old
}

// reuseIndexed returns the previous frame's identity and element for the
// indexed child index. It tries the offset of the last match first, which
// covers a shifted range where every row moves by the same offset, then the
// same position (a steady frame), then scans the previous children of this
// parent.
func (n Node) reuseIndexed(index int) (*identity, *element) {
	p := n.element.prev
	if p == nil {
		return nil, nil
	}
	match := func(e *element) bool {
		old := e.identity
		return old != nil && old.indexed && !old.layer && old.position == index && old.parent == n.element.identity
	}
	// After a range shift every row moves by the same offset: try the last
	// match's offset, then the same position, before scanning.
	position := len(n.element.children)
	if at := position + n.element.indexHint; at >= 0 && at < len(p.children) && match(p.children[at]) {
		return p.children[at].identity, p.children[at]
	}
	if n.element.indexHint != 0 && position < len(p.children) && match(p.children[position]) {
		n.element.indexHint = 0
		return p.children[position].identity, p.children[position]
	}
	for at, e := range p.children {
		if match(e) {
			n.element.indexHint = at - position
			return e.identity, e
		}
	}
	return nil, nil
}
func findIdentity(e *element, id *identity) *element {
	if e == nil {
		return nil
	}
	if e.identity.same(id) {
		return e
	}
	for _, child := range e.children {
		if found := findIdentity(child, id); found != nil {
			return found
		}
	}
	return nil
}
func (n Node) Element(typ string, options ...ContainerOption) Node { return n.child(typ, "", options) }
func (n Node) Box(options ...ContainerOption) Node                 { return n.child("box", "", options) }
func (n Node) Row(options ...ContainerOption) Node                 { return n.child("row", "", options) }
func (n Node) Column(options ...ContainerOption) Node              { return n.child("column", "", options) }
func (n Node) Stack(options ...ContainerOption) Node               { return n.child("stack", "", options) }
func (n Node) Scroll(options ...ContainerOption) Node              { return n.child("scroll", "", options) }
func (n Node) Header(options ...ContainerOption) Node              { return n.child("header", "banner", options) }
func (n Node) Nav(options ...ContainerOption) Node                 { return n.child("nav", "navigation", options) }
func (n Node) Main(options ...ContainerOption) Node                { return n.child("main", "main", options) }
func (n Node) Section(options ...ContainerOption) Node             { return n.child("section", "region", options) }
func (n Node) Aside(options ...ContainerOption) Node {
	return n.child("aside", "complementary", options)
}
func (n Node) Footer(options ...ContainerOption) Node {
	return n.child("footer", "contentinfo", options)
}

// Diagnostics returns a copy of frame diagnostics (populated with -tags nefergui_debug).
func (f *Frame) Diagnostics() []string { return append([]string(nil), f.diagnostics...) }

// Size is the logical surface size this frame is laid out against.
func (f *Frame) Size() (width, height float64) { return f.width, f.height }

// Rect positions the node at x, y with size w, h in logical pixels, relative
// to the content box of its Stack or Layer parent, without CSS parsing or per-frame
// strings or style copies. The geometry is border-box and overrides authored
// width, height and margin. Rect is valid only on a direct child of Stack
// or Layer;
// elsewhere it is ignored, keeping normal flex and block layout, and debug
// builds (-tags nefergui_debug) report it through Frame.Diagnostics.
func (n Node) Rect(x, y, w, h float64) Node {
	if !n.check() {
		return n
	}
	if p := n.element.parent; p == nil || (p.typ != "stack" && !p.layer) {
		if debugDiagnostics {
			n.frame.diagnostics = append(n.frame.diagnostics, "Rect used on a node whose parent is not a Stack or Layer")
		}
		return n
	}
	n.element.rect, n.element.hasRect = layout.Rect{X: x, Y: y, W: w, H: h}, true
	n.element.hasAnchor = false
	return n
}

// focusableIgnored reports, in debug builds, a Focusable option given to a
// container that ignores it.
func focusableIgnored[O any](f *Frame, typ string, options []O) {
	for _, o := range options {
		if _, ok := any(o).(FocusableOption); ok {
			f.diagnostics = append(f.diagnostics, "Focusable ignored on "+typ)
			return
		}
	}
}
