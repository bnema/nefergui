package ui

import (
	"math"
	"strconv"
	"strings"
)

// Number edits *value as text with − and + steppers. Typing changes only the
// draft; Enter, blur, a stepper or Up/Down/PageUp/PageDown commit it. Invalid
// or non-finite text reverts; an untouched draft never changes the value.
// Values snap to the min+n*step grid within [min, max]. A Key option keys the
// whole control; all options also apply to the inner input.
func (n Node) Number(label string, value *float64, min, max, step float64, options ...EditOption) ChangeEvent {
	key, hasKey := "", false
	for _, o := range options {
		if c, ok := o.(CommonOption); ok && c.kind == optKey {
			key, hasKey = c.s, true
		}
	}
	box := childPreset(n, "number", "", key, hasKey, "", []ContainerOption(nil))
	if !box.valid() {
		return ChangeEvent{}
	}
	f := box.frame
	st := f.widget(box.element)
	usable := value != nil && finiteRange(min, max, step)
	follow := false
	if usable {
		// An unedited draft follows the model, even while focused.
		old := st.numText
		if st.format(*value, step) && (!st.numEditing || st.numDraft == old) && st.numDraft != st.numText {
			st.numDraft, follow = st.numText, true
		}
	}
	ev := box.editControl("input", label, &st.numDraft, options)
	input := box.element.children[len(box.element.children)-1]
	if follow {
		// editControl synced the editor to the new draft; finish like a commit.
		st.showDraft(f, input)
	}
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
	if disabled {
		// A disabled field drops its draft; it never commits later.
		st.numEditing = false
		st.resetDraft(f, input)
		return ChangeEvent{}
	}
	commit := ev.Submitted() || (st.numEditing && !focused)
	delta := 0.0
	for _, e := range input.events {
		if e.Kind != "number-step" {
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
	if !commit {
		return ChangeEvent{}
	}
	original := *value
	next := original
	if st.numDraft != st.numText {
		if v, err := strconv.ParseFloat(strings.TrimSpace(st.numDraft), 64); err == nil && !math.IsNaN(v) && !math.IsInf(v, 0) {
			next = sliderGrid(v, min, max, step)
		}
	}
	if delta != 0 {
		if math.IsNaN(next) || math.IsInf(next, 0) {
			next = min
		}
		next = sliderGrid(next+delta, min, max, step)
	}
	changed := next != original && !(math.IsNaN(next) && math.IsNaN(original))
	*value = next
	st.format(next, step)
	st.resetDraft(f, input)
	return ChangeEvent{changed}
}

// format caches the text of v for step. It reports whether it re-formatted,
// that is whether the value or the step changed.
func (st *widgetState) format(v, step float64) bool {
	bits, stepBits := math.Float64bits(v), math.Float64bits(step)
	if st.numFormatted && st.numShown == bits && st.numStep == stepBits {
		return false
	}
	st.numText = formatNumber(v, step)
	st.numShown, st.numStep, st.numFormatted = bits, stepBits, true
	return true
}

// resetDraft shows the committed text this frame: it syncs the editor (which
// also resets its history) and tells the input method.
func (st *widgetState) resetDraft(f *Frame, input *element) {
	if st.numDraft == st.numText {
		return
	}
	st.numDraft = st.numText
	st.showDraft(f, input)
}

// showDraft syncs the editor to the draft with the caret at the end, tells
// the input method when the field has focus, and updates the displayed text.
func (st *widgetState) showDraft(f *Frame, input *element) {
	if editor := f.edits[idKey(input.identity)]; editor != nil {
		editor.Sync(st.numDraft)
		editor.Move(len(editor.Value), false)
		if input.identity.same(f.state.focus) {
			editor.Surround(f.ime, input.password)
		}
	}
	if !input.password {
		input.text = st.numDraft
	}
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
