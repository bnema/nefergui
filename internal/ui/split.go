package ui

import (
	"math"
	"strings"

	"bnema.dev/nefergui/internal/layout"
)

// Orientation is the main axis of a SplitPane.
type Orientation uint8

const (
	// Horizontal places the panes side by side.
	Horizontal Orientation = iota
	// Vertical stacks the panes.
	Vertical
)

// splitStep is the keyboard step in logical pixels; Shift multiplies it by 5.
const splitStep = 10

// SplitPane adds two panes separated by a draggable splitter. *size is the
// first pane's border-box size along the main axis, clamped to [min, max]
// and to the committed container size minus the splitter. Invalid bounds
// (NaN, negative, max < min) mean 0 and no maximum. Dragging the splitter or
// using Left/Up, Right/Down (Shift ×5), Home and End on the focused splitter
// changes *size; ev reports a change. A nil size gives two inert halves.
// Focusable(false) keeps the splitter draggable but out of the focus.
func (n Node) SplitPane(o Orientation, size *float64, min, max float64, options ...ContainerOption) (first, second Node, ev ChangeEvent) {
	class := "horizontal"
	if o == Vertical {
		class = "vertical"
	}
	box := childBuild(n, "splitpane", "", "", false, class, options, false, 0, true)
	if !box.valid() {
		return Node{}, Node{}, ChangeEvent{}
	}
	// A nil size gives two even halves and an inert splitter.
	even := ""
	if size == nil {
		even = "even"
	}
	first = childPreset(box, "splitfirst", "", "", false, even, []ContainerOption(nil))
	splitter := childOf(box, "splitter", "separator", []PressOption{Disabled(size == nil)})
	splitter.element.focusable = true
	for _, o := range options {
		if f, ok := o.(FocusableOption); ok {
			splitter.element.focusable = f.focusable
		}
	}
	second = childPreset(box, "splitsecond", "", "", false, even, []ContainerOption(nil))
	if size == nil {
		return first, second, ChangeEvent{}
	}
	min, max = splitLimits(min, max)
	lo, hi := splitBounds(box, splitter, o, min, max)
	clamp := func(v float64) float64 {
		if math.IsNaN(v) {
			v = lo
		}
		return math.Max(lo, math.Min(hi, v))
	}
	original := *size
	var zoomBaseline *widgetState
	if !splitter.element.disabled {
		w := box.frame.widget(splitter.element)
		st := &box.frame.state
		if st.sampleResizeBaseline && st.capture.same(splitter.element.identity) {
			zoomBaseline = w
			w.splitSeq = st.pressSeq
			w.splitAtZoomAnchor = true
		}
		for _, in := range splitter.element.events {
			switch in.Kind {
			case "drag":
				if in.Seq != w.splitSeq { // first drag of a press
					w.splitStart, w.splitSeq = clamp(*size), in.Seq
					w.splitAtZoomAnchor = false
				}
				delta := in.X - st.pressX
				if o == Vertical {
					delta = in.Y - st.pressY
				}
				if st.pressRebased {
					delta = pointerDelta(in.X, st.pressX)
					if o == Vertical {
						delta = pointerDelta(in.Y, st.pressY)
					}
				}
				if delta != 0 || !w.splitAtZoomAnchor {
					w.splitAtZoomAnchor = false
					*size = clamp(w.splitStart + delta)
				}
			case "split-key":
				if !splitter.element.focusable {
					continue // queued before this build took it out of the focus
				}
				step := float64(splitStep)
				if in.Shift {
					step *= 5
				}
				switch strings.ToLower(in.Text) {
				case "left", "up":
					*size = clamp(clamp(*size) - step)
				case "right", "down":
					*size = clamp(clamp(*size) + step)
				case "home":
					*size = lo
				case "end":
					if !math.IsInf(hi, 1) {
						*size = hi
					}
				}
			}
		}
	}
	fixed := clamp(*size)
	box.frame.splits = append(box.frame.splits, splitRef{box: box.element, splitter: splitter.element, o: o, fixed: fixed, request: *size, min: min, max: max, zoomBaseline: zoomBaseline})
	if o == Vertical {
		first.element.fixedH, first.element.hasFixedH = fixed, true
	} else {
		first.element.fixedW, first.element.hasFixedW = fixed, true
	}
	return first, second, ChangeEvent{changed: *size != original && !(math.IsNaN(*size) && math.IsNaN(original))}
}

// splitLimits validates the app's min and max: invalid bounds give
// [0, +Inf).
func splitLimits(min, max float64) (float64, float64) {
	if math.IsNaN(min) || math.IsInf(min, 0) || min < 0 || math.IsNaN(max) || max < 0 || max < min {
		return 0, math.Inf(1)
	}
	return min, max
}

// splitBounds caps the validated max at the committed container content size
// minus the committed splitter size along the main axis.
func splitBounds(box, splitter Node, o Orientation, min, max float64) (float64, float64) {
	if room, ok := splitRoom(box.frame.layout.Tree, box.element, splitter.element, o); ok {
		max = splitCap(min, max, room)
	}
	return min, max
}

// splitCap caps max at room, never below min.
func splitCap(min, max, room float64) float64 { return math.Min(max, math.Max(min, room)) }

// splitRoom returns the room left for the first pane in tree: the container
// content size minus the splitter size along the main axis.
func splitRoom(tree *layout.Result, box, splitter *element, o Orientation) (float64, bool) {
	r := resultByID(tree, idKey(box.identity))
	if r == nil {
		return 0, false
	}
	room := r.Content.W
	if o == Vertical {
		room = r.Content.H
	}
	if s := resultByID(r, idKey(splitter.identity)); s != nil {
		if o == Vertical {
			room -= s.Border.H + s.Margin.Top + s.Margin.Bottom
		} else {
			room -= s.Border.W + s.Margin.Left + s.Margin.Right
		}
	}
	return room, true
}

// splitRef records a split pane built this frame, checked after layout.
type splitRef struct {
	box, splitter *element
	o             Orientation
	fixed         float64      // first pane size laid out this frame
	request       float64      // app size after this frame's input, before the clamp
	min, max      float64      // validated app bounds
	zoomBaseline  *widgetState // set only for the captured splitter in a zoom build
}

// commitSplits samples zoom baselines against the new layout and reports
// whether any pane needs a follow-up frame to settle against its new room.
func (r *runtime) commitSplits(refs []splitRef) (over bool) {
	for _, v := range refs {
		room, ok := splitRoom(r.output.Tree, v.box, v.splitter, v.o)
		if !ok {
			continue
		}
		want := v.request
		if math.IsNaN(want) {
			want = v.min
		}
		want = math.Max(v.min, math.Min(splitCap(v.min, v.max, room), want))
		if v.zoomBaseline != nil {
			v.zoomBaseline.splitStart = want
		}
		over = over || want != v.fixed
	}
	return over
}
