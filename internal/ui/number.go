package ui

import (
	"math"
	"strconv"
	"strings"
)

// Number edits *value as text with − and + steppers. Typing changes only the
// draft; Enter, blur, a stepper or Up/Down/PageUp/PageDown commit it. Invalid
// or non-finite text reverts. Values snap to the min+n*step grid within
// [min, max]. Options apply to the inner input.
func (n Node) Number(label string, value *float64, min, max, step float64, options ...EditOption) ChangeEvent {
	box := childOf(n, "number", "", []ContainerOption(nil))
	if !box.valid() {
		return ChangeEvent{}
	}
	f := box.frame
	st := f.widget(box.element)
	usable := value != nil && finiteRange(min, max, step)
	if usable {
		bits := math.Float64bits(*value)
		if !st.numFormatted || st.numShown != bits {
			st.numText = formatNumber(*value, step)
			st.numShown, st.numFormatted = bits, true
			if !st.numEditing {
				st.numDraft = st.numText
			}
		}
	}
	ev := box.editControl("input", label, &st.numDraft, options)
	input := box.element.children[len(box.element.children)-1]
	input.numeric = true
	disabled := input.disabled || !usable
	minus := box.child("stepper", "button", nil)
	plus := box.child("stepper", "button", nil)
	for _, s := range [2]Node{minus, plus} {
		if s.valid() {
			s.element.disabled = s.element.disabled || disabled
		}
	}
	if minus.valid() {
		minus.element.text = "−"
	}
	if plus.valid() {
		plus.element.text = "+"
	}
	if !usable {
		return ChangeEvent{}
	}
	focused := input.identity.same(f.state.focus)
	commit := ev.Submitted() || (st.numEditing && !focused)
	delta := 0.0
	for _, e := range input.events {
		if e.Kind != "number-step" || input.disabled {
			continue
		}
		commit = true
		switch e.Text {
		case "up":
			delta += step
		case "down":
			delta -= step
		case "page_up":
			delta += 10 * step
		case "page_down":
			delta -= 10 * step
		}
	}
	if activated(minus) {
		commit, delta = true, delta-step
	}
	if activated(plus) {
		commit, delta = true, delta+step
	}
	st.numEditing = focused
	if !commit || disabled {
		return ChangeEvent{}
	}
	original := *value
	next := original
	if v, err := strconv.ParseFloat(strings.TrimSpace(st.numDraft), 64); err == nil && !math.IsNaN(v) && !math.IsInf(v, 0) {
		next = sliderGrid(v, min, max, step)
	}
	if delta != 0 {
		if math.IsNaN(next) || math.IsInf(next, 0) {
			next = min
		}
		next = sliderGrid(next+delta, min, max, step)
	}
	changed := next != original && !(math.IsNaN(next) && math.IsNaN(original))
	*value = next
	if bits := math.Float64bits(next); !st.numFormatted || st.numShown != bits {
		st.numText = formatNumber(next, step)
		st.numShown, st.numFormatted = bits, true
	}
	if st.numDraft != st.numText {
		// Show the committed text this frame; Sync also resets the history.
		st.numDraft = st.numText
		if editor := f.edits[idKey(input.identity)]; editor != nil {
			editor.Sync(st.numDraft)
			editor.Move(len(editor.Value), false)
		}
		if !input.password {
			input.text = st.numDraft
		}
	}
	return ChangeEvent{changed}
}

// formatNumber formats v with as many decimals as step has, at most 6.
func formatNumber(v, step float64) string {
	return strconv.FormatFloat(v, 'f', decimals(step), 64)
}

func decimals(step float64) int {
	s := strconv.FormatFloat(step, 'f', -1, 64)
	i := strings.IndexByte(s, '.')
	if i < 0 {
		return 0
	}
	return min(6, len(s)-i-1)
}
