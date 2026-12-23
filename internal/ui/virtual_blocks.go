package ui

import (
	"fmt"
	"math"
	"slices"
	"sort"

	"bnema.dev/nefergui/internal/css"
	"bnema.dev/nefergui/internal/layout"
)

// Block is content of its own height that a VirtualList shows after one of its
// rows. It is not a row: row indexes, selection, Press and TextAt rows ignore
// it.
type Block struct {
	After    int     // the row it follows; -1 is before the first row
	Key      string  // unique in the list: identifies its state and measured height
	Estimate float64 // height used until it is measured
}

// BlocksOption is the concrete type of Blocks. Exported only so the root
// facade can return it.
type BlocksOption struct{ blocks []Block }

func (BlocksOption) container(*element) {}

// Blocks gives a VirtualList its blocks, sorted by After; blocks after the
// same row stack in slice order. The slice is borrowed for the frame. Entries
// that are out of order, have an empty or repeated Key, or an After outside
// [-1, count) are ignored and reported by debug builds. Other containers,
// Table included, ignore the option.
func Blocks(blocks []Block) BlocksOption { return BlocksOption{blocks} }

// virtualBlocks is the immutable geometry of the blocks of one list: a frame
// that changes nothing keeps the same pointer.
type virtualBlocks struct {
	list  []Block        // accepted entries, sorted by After
	after []int          // list[k].After
	sum   []float64      // sum[k] is the height of the first k blocks
	max   float64        // tallest block
	index map[string]int // key to position in list
}

// blockState lives as long as the list keeps its identity.
type blockState struct {
	heights map[string]float64 // measured heights by key
	current *virtualBlocks     // last geometry built
	scratch []Block            // BlocksAfter results that are not contiguous
	// A keyboard reveal made with estimated heights is repeated in the next
	// frame, unless the offset left revealAt since.
	reveal    int
	revealAt  float64
	revealing bool
	retries   int // of that reveal, at most revealRetries
}

// revealRetries bounds the frames one keyboard reveal asks for while heights
// keep changing.
const revealRetries = 3

func (b *virtualBlocks) height(k int) float64 { return b.sum[k+1] - b.sum[k] }

// sameHeight ignores the rounding of prefix sum differences.
func sameHeight(a, b float64) bool { return math.Abs(a-b) < 0.01 }

func (s *blockState) heightOf(b Block) float64 {
	if h, ok := s.heights[b.Key]; ok {
		return h
	}
	return b.Estimate
}

// newVirtualBlocks sums the heights of list; index is shared when given.
func (s *blockState) newVirtualBlocks(list []Block, after []int, index map[string]int) *virtualBlocks {
	b := &virtualBlocks{list: list, after: after, index: index, sum: make([]float64, len(list)+1)}
	for k := range list {
		h := s.heightOf(list[k])
		b.sum[k+1] = b.sum[k] + h
		b.max = math.Max(b.max, h)
	}
	return b
}

// unchanged reports whether cur still describes list.
func (s *blockState) unchanged(cur *virtualBlocks, list []Block, count int) bool {
	if cur == nil || !slices.Equal(cur.list, list) || len(cur.after) > 0 && cur.after[len(cur.after)-1] >= count {
		return false
	}
	for k := range list {
		if !sameHeight(cur.height(k), s.heightOf(list[k])) {
			return false
		}
	}
	return true
}

// build validates the app's blocks and returns their geometry, nil when none
// is usable. A frame with the same blocks and heights allocates nothing.
func (s *blockState) build(f *Frame, input []Block, count int) *virtualBlocks {
	if s.unchanged(s.current, input, count) {
		return s.current
	}
	list := make([]Block, 0, len(input))
	after := make([]int, 0, len(input))
	index := make(map[string]int, len(input))
	prev := -1
	for i, b := range input {
		reason := ""
		_, duplicate := index[b.Key]
		switch {
		case b.After < -1 || b.After >= count:
			reason = "After out of range"
		case b.After < prev:
			reason = "not sorted by After"
		case b.Key == "":
			reason = "empty Key"
		case duplicate:
			reason = "duplicate Key"
		}
		if reason != "" {
			if debugDiagnostics {
				f.diagnostics = append(f.diagnostics, fmt.Sprintf("block %d %q ignored: %s", i, b.Key, reason))
			}
			continue
		}
		if !(b.Estimate >= 0) || math.IsInf(b.Estimate, 0) {
			if debugDiagnostics {
				f.diagnostics = append(f.diagnostics, fmt.Sprintf("block %q: invalid Estimate %g", b.Key, b.Estimate))
			}
			b.Estimate = 0
		}
		prev = b.After
		index[b.Key] = len(list)
		list, after = append(list, b), append(after, b.After)
	}
	switch {
	case len(list) == 0:
		s.current = nil
	case !s.unchanged(s.current, list, count):
		s.current = s.newVirtualBlocks(list, after, index)
	}
	return s.current
}

// The geometry below is in virtual pixels. All of it is nil-safe: a mapping
// without blocks has rows only.

// before is the height of the blocks above row i.
func (m virtualMapping) before(i int) float64 {
	if m.blocks == nil {
		return 0
	}
	return m.blocks.sum[sort.SearchInts(m.blocks.after, i)]
}

// top is the top of row i.
func (m virtualMapping) top(i int) float64 { return float64(i)*m.row + m.before(i) }

// blockTop is the top of block k.
func (m virtualMapping) blockTop(k int) float64 {
	return float64(m.blocks.after[k]+1)*m.row + m.blocks.sum[k]
}

// rowAt is the first row ending below o, or count.
func (m virtualMapping) rowAt(o float64) int {
	const eps = 1e-6
	b := m.blocks
	k, above := 0, 0.0
	if b != nil {
		// The blocks ending at or above o.
		k = sort.Search(len(b.list), func(k int) bool { return m.blockTop(k)+b.height(k) > o+eps })
		above = b.sum[k]
	}
	i := math.Floor((o - above + eps) / m.row)
	if b != nil && k < len(b.list) && o+eps >= m.blockTop(k) {
		i = float64(b.after[k] + 1)
	}
	return int(math.Max(0, math.Min(i, float64(m.count))))
}

// anchorRow is the row a change of blocks keeps in place: the first visible row
// of m at virtual offset o. Without a visible row, because a block
// covers the viewport, the row above that block is the anchor; inside the
// block before the first row, and at the very top, there is none. A sliver of
// a row no taller than sliver is not visible: it is the rounding of an offset
// snapped to device pixels.
func anchorRow(m virtualMapping, o, sliver float64) (int, bool) {
	if o <= 0 {
		return 0, false
	}
	i := m.rowAt(o + sliver)
	if i >= m.count || m.top(i) >= o+m.viewport {
		if i--; i < 0 {
			return 0, false
		}
	}
	return i, true
}

// blockAnchor is the anchor a view chose from the blocks before its change. The
// commit reuses it for the measured heights, which would otherwise pick another
// row in the estimated geometry.
type blockAnchor struct {
	row  int
	lost float64 // virtual pixels the estimated content was too short for
	ok   bool
}

// anchor returns the anchor of the change remap makes at layout scroll s.
func (remap virtualRemap) anchor(s float64) blockAnchor {
	old, next := remap.old, remap.next
	if old.row <= 0 || old.blocks == next.blocks || next.count == 0 {
		return blockAnchor{}
	}
	o := old.offset(s)
	i, ok := anchorRow(old, o, remap.sliver(s))
	if !ok {
		return blockAnchor{}
	}
	i = min(i, next.count-1)
	want := o + next.before(i) - old.before(i)
	return blockAnchor{row: i, lost: want - next.offset(next.scroll(want)), ok: true}
}

// virtualItems is what a virtual body builds: rows [first, last) and the
// blocks [lo, hi), in display order.
type virtualItems struct{ first, last, lo, hi int }

// start is the top of the first item.
func (m virtualMapping) start(v virtualItems) float64 {
	if v.lo < v.hi && (v.first >= v.last || m.blocks.after[v.lo] < v.first) {
		return m.blockTop(v.lo)
	}
	return m.top(v.first)
}

// window returns, for layout scroll s, the virtual offset, the items to build,
// and the spacer height placing them.
func (m virtualMapping) window(s float64) (o float64, v virtualItems, spacer float64) {
	if m.blocks == nil {
		o, v.first, v.last, spacer = virtualWindow(m.count, m.row, m.viewport, s)
		return o, v, spacer
	}
	o = m.offset(s)
	total, height := m.extent()
	viewport := math.Max(0, m.viewport)
	at := math.Max(0, math.Min(o, math.Max(0, total-viewport)))
	v.first = max(0, m.rowAt(at)-2)
	end := m.rowAt(at + viewport)
	if end < m.count && m.top(end) < at+viewport {
		end++
	}
	v.last = max(v.first, min(m.count, end+2))
	from := v.first
	if from == 0 {
		from = -1
	}
	v.lo = sort.SearchInts(m.blocks.after, from)
	v.hi = max(v.lo, sort.SearchInts(m.blocks.after, v.last))
	s = math.Max(0, math.Min(s, math.Max(0, height-viewport)))
	spacer = s + m.start(v) - o
	if spacer < 0 {
		// Capped lists only: drop the items starting above the content.
		t := o - s
		row := m.rowAt(t)
		if row < m.count && m.top(row) < t-1e-6 {
			row++
		}
		v.first = min(v.last, max(v.first, row))
		k := sort.Search(len(m.blocks.list), func(k int) bool { return m.blockTop(k) >= t-1e-6 })
		v.lo = min(v.hi, max(v.lo, k))
		spacer = math.Max(0, s+m.start(v)-o)
	}
	return o, v, spacer
}

// percentHeights reports a percentage height, which a block cannot have: the
// list's content is as tall as its blocks, so the block would grow with itself.
func percentHeights(s *css.Style) bool {
	return s.Height.Unit == "%" || s.MinHeight.Unit == "%" || s.MaxHeight.Unit == "%" || s.FlexBasis.Unit == "%"
}

// withoutPercentHeights is a copy of s where those count as unset.
func withoutPercentHeights(s *css.Style) *css.Style {
	c := *s
	if c.Height.Unit == "%" {
		c.Height = css.Length{Unit: "auto"}
	}
	if c.MinHeight.Unit == "%" {
		c.MinHeight = css.Length{}
	}
	if c.MaxHeight.Unit == "%" {
		c.MaxHeight = css.Length{}
	}
	if c.FlexBasis.Unit == "%" {
		c.FlexBasis = css.Length{Unit: "auto"}
	}
	return &c
}

// keptBlock is the block holding the keyboard focus in the list box, or -1.
func keptBlock(f *Frame, box *element, blocks *virtualBlocks) int {
	for p := f.state.focus; p != nil && p.parent != nil; p = p.parent {
		if c := p.parent; p.explicit && c.typ == "vlcontent" && c.parent.same(box.identity) {
			if k, ok := blocks.index[p.key]; ok {
				return k
			}
		}
	}
	return -1
}

// measureBlocks records the laid out heights of the blocks of list, whose
// layout is n, and returns the geometry that follows from them.
func measureBlocks(list *element, cur *virtualBlocks, content []*element, n *layout.Result) *virtualBlocks {
	s := list.bstate
	changed, next := false, 0
	for _, e := range content {
		if e.typ != "vlblock" {
			continue
		}
		res := childResult(n, e, &next)
		k, ok := cur.index[e.key]
		if !ok {
			continue
		}
		h := 0.0 // a hidden block takes no room
		if res != nil {
			h = res.Border.H + res.Margin.Top + res.Margin.Bottom
		}
		if !sameHeight(cur.height(k), h) {
			changed = true
		}
		if s.heights == nil {
			s.heights = make(map[string]float64)
		}
		s.heights[e.key] = h
	}
	if !changed {
		return cur
	}
	s.current = s.newVirtualBlocks(cur.list, cur.after, cur.index)
	return s.current
}

// BlocksAfter returns the blocks to build after row i, in order; -1 is before
// the first row. Call it for First()-1 and then after every built row. A block
// holding the keyboard focus outside the built range is returned for First()-1
// when it is above and for Last()-1 when it is below. The result is valid for
// this frame and must not be modified.
func (r Rows) BlocksAfter(i int) []Block {
	b := r.remap.next.blocks
	if b == nil || !r.content.valid() || i < r.first-1 || i >= max(r.last, r.first) {
		return nil
	}
	lo := max(r.lo, sort.SearchInts(b.after, i))
	hi := min(r.hi, sort.SearchInts(b.after, i+1))
	hi = max(lo, hi)
	k := r.kept
	if k < 0 || !(k < r.lo && i == r.first-1 || k >= r.hi && i == r.last-1) {
		return b.list[lo:hi:hi]
	}
	switch {
	case lo == hi:
		return b.list[k : k+1 : k+1]
	case k == lo-1:
		return b.list[k:hi:hi]
	case k == hi:
		return b.list[lo : k+1 : k+1]
	}
	s := r.box.element.bstate
	s.scratch = s.scratch[:0]
	if k < lo {
		s.scratch = append(append(s.scratch, b.list[k]), b.list[lo:hi]...)
	} else {
		s.scratch = append(append(s.scratch, b.list[lo:hi]...), b.list[k])
	}
	return s.scratch
}

// Block adds the block key and returns its container. ok is false when the
// block is not to be built this frame: the node is then inert. Add rows and
// blocks in display order, and every block BlocksAfter returns: a skipped one
// moves the content below it up.
func (r Rows) Block(key string, options ...ContainerOption) (Node, bool) {
	b := r.remap.next.blocks
	if b != nil && r.content.valid() {
		if k, ok := b.index[key]; ok && (k >= r.lo && k < r.hi || k == r.kept) {
			return r.block(key, k == r.kept, options), true
		}
	}
	return detached(r.content.frame, "vlblock"), false
}

func (r Rows) block(key string, parked bool, options []ContainerOption) Node {
	n := childPreset(r.content, "vlblock", "group", key, true, "", options)
	e := n.element
	if e.key != key { // a Key option would detach the block from its height
		e.key, e.identity = key, &identity{parent: r.content.element.identity, explicit: true, key: key}
		e.identity.path = identityPath(e.identity)
		e.prev = nil
	}
	e.parked = parked
	// Blocks move among their siblings as rows scroll: find the previous one
	// by key, so its identity and layout stay available.
	if p := r.content.element.prev; p != nil && (e.prev == nil || e.prev.typ != "vlblock") {
		e.prev = nil
		for _, old := range p.children {
			if old.typ == "vlblock" && old.key == key && old.identity.parent == r.content.element.identity {
				e.prev, e.identity = old, old.identity
				break
			}
		}
	}
	return n
}
