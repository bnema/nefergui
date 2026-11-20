package ui

import (
	"math"
	"strings"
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
func (n Node) SplitPane(o Orientation, size *float64, min, max float64, options ...ContainerOption) (first, second Node, ev ChangeEvent) {
	class := "horizontal"
	if o == Vertical {
		class = "vertical"
	}
	box := childPreset(n, "splitpane", "", "", false, class, options)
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
	second = childPreset(box, "splitsecond", "", "", false, even, []ContainerOption(nil))
	if size == nil {
		return first, second, ChangeEvent{}
	}
	lo, hi := splitBounds(box, splitter, o, min, max)
	clamp := func(v float64) float64 {
		if math.IsNaN(v) {
			v = lo
		}
		return math.Max(lo, math.Min(hi, v))
	}
	original := *size
	if !splitter.element.disabled {
		w := box.frame.widget(splitter.element)
		st := &box.frame.state
		held := splitter.element.identity.same(st.capture) && st.down && st.button == pointerPrimary
		if held && w.splitSeq != st.pressSeq {
			w.splitStart, w.splitSeq = clamp(*size), st.pressSeq
		}
		for _, in := range splitter.element.events {
			switch in.Kind {
			case "drag":
				delta := in.X - st.pressX
				if o == Vertical {
					delta = in.Y - st.pressY
				}
				*size = clamp(w.splitStart + delta)
			case "split-key":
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
	if o == Vertical {
		first.element.fixedH, first.element.hasFixedH = fixed, true
	} else {
		first.element.fixedW, first.element.hasFixedW = fixed, true
	}
	return first, second, ChangeEvent{changed: *size != original && !(math.IsNaN(*size) && math.IsNaN(original))}
}

// splitBounds validates min and max, then caps max at the committed container
// content size minus the committed splitter size along the main axis.
func splitBounds(box, splitter Node, o Orientation, min, max float64) (float64, float64) {
	if math.IsNaN(min) || math.IsInf(min, 0) || min < 0 || math.IsNaN(max) || max < 0 || max < min {
		min, max = 0, math.Inf(1)
	}
	tree := box.frame.layout.Tree
	if r := resultByID(tree, idKey(box.element.identity)); r != nil {
		room := r.Content.W
		if o == Vertical {
			room = r.Content.H
		}
		if s := resultByID(r, idKey(splitter.element.identity)); s != nil {
			if o == Vertical {
				room -= s.Border.H + s.Margin.Top + s.Margin.Bottom
			} else {
				room -= s.Border.W + s.Margin.Left + s.Margin.Right
			}
		}
		max = math.Min(max, math.Max(min, room))
	}
	return min, max
}
