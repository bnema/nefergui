package ui

import (
	"math"
	"strings"
	"testing"

	"bnema.dev/nefergui/internal/css"
	"github.com/stretchr/testify/mock"
)

type numberHarness struct {
	r         *runtime
	value     float64
	min, max  float64
	step      float64
	disabled  bool
	nilValue  bool
	changes   int
	lastEvent bool
	view      func(*Frame)
}

func newNumberHarness(value, min, max, step float64) *numberHarness {
	h := &numberHarness{r: newRuntime(), value: value, min: min, max: max, step: step}
	h.r.styles = css.Compile(css.UA(), css.Parse(`input {width:100px;height:24px} stepper {width:24px;height:24px} button {width:60px;height:24px}`))
	h.view = func(f *Frame) {
		root := f.Root()
		p := &h.value
		if h.nilValue {
			p = nil
		}
		h.lastEvent = root.Number("Qty", p, h.min, h.max, h.step, Key("qty"), Disabled(h.disabled)).Changed()
		if h.lastEvent {
			h.changes++
		}
		root.Button("Other", Key("other"))
	}
	h.r.Build(h.view)
	return h
}

func (h *numberHarness) build() {
	h.r.Build(h.view)
	h.r.Build(h.view)
}

func (h *numberHarness) route(in platformInput) {
	h.r.route(in)
	h.build()
}

func (h *numberHarness) focusInput() {
	h.route(key("tab"))
	if h.focusKey() != "qty" {
		panic("number input not focused: " + h.focusKey())
	}
}

func (h *numberHarness) focusKey() string {
	if h.r.state.focus == nil {
		return ""
	}
	return h.r.state.focus.key
}

func (h *numberHarness) box() *element { return h.r.committed.children[0] }
func (h *numberHarness) text() string  { return h.box().children[0].text }

func (h *numberHarness) typeText(text string) {
	for _, c := range text {
		h.route(platformInput{Kind: "key", Key: keyEvent{Text: string(c), Pressed: true}})
	}
}

func (h *numberHarness) clear() {
	for range 10 {
		h.route(key("backspace"))
	}
}

func (h *numberHarness) clickStepper(i int) {
	s := h.box().children[1+i]
	n := resultByID(h.r.output.Tree, idKey(s.identity))
	click(h.r, h.view, n.Border.X+3, n.Border.Y+3)
	h.r.Build(h.view)
}

func TestNumberFormatsByStepDecimals(t *testing.T) {
	for _, c := range []struct {
		v, step float64
		want    string
	}{{3, 1, "3"}, {2.5, 0.5, "2.5"}, {1, 0.25, "1.00"}, {0.1, 0.0000001, "0.100000"}} {
		h := newNumberHarness(c.v, 0, 10, c.step)
		if h.text() != c.want {
			t.Fatalf("step %v: %q want %q", c.step, h.text(), c.want)
		}
	}
}

func TestNumberTypingCommitsOnEnter(t *testing.T) {
	h := newNumberHarness(3, 0, 10, 1)
	h.focusInput()
	h.clear()
	h.typeText("7")
	if h.value != 3 || h.changes != 0 || h.text() != "7" {
		t.Fatalf("typing changed the model: %v %q", h.value, h.text())
	}
	h.route(key("return"))
	if h.value != 7 || h.changes != 1 || h.text() != "7" {
		t.Fatalf("enter: %v changes=%d", h.value, h.changes)
	}
	h.route(key("return"))
	if h.changes != 1 {
		t.Fatal("Enter without a change reported Changed")
	}
}

func TestNumberBlurCommits(t *testing.T) {
	h := newNumberHarness(3, 0, 10, 1)
	h.focusInput()
	h.typeText("1") // "31" clamps to 10
	h.route(key("tab"))
	if h.focusKey() != "other" || h.value != 10 || h.text() != "10" || h.changes != 1 {
		t.Fatalf("tab blur: focus=%q value=%v text=%q", h.focusKey(), h.value, h.text())
	}
	h.route(key("tab")) // wraps back to the field
	h.clear()
	h.typeText("4.4")
	other := resultByID(h.r.output.Tree, idKey(h.r.committed.children[1].identity))
	click(h.r, h.view, other.Border.X+3, other.Border.Y+3)
	h.build()
	if h.value != 4 || h.text() != "4" {
		t.Fatalf("click blur: value=%v text=%q", h.value, h.text())
	}
}

func TestNumberInvalidReverts(t *testing.T) {
	for _, draft := range []string{"", "abc", "NaN", "Inf", "1e999"} {
		h := newNumberHarness(3, 0, 10, 1)
		h.focusInput()
		h.clear()
		h.typeText(draft)
		h.route(key("return"))
		if h.value != 3 || h.changes != 0 || h.text() != "3" {
			t.Fatalf("%q: value=%v text=%q changes=%d", draft, h.value, h.text(), h.changes)
		}
	}
}

func TestNumberStepsKeysAndSteppers(t *testing.T) {
	h := newNumberHarness(5, 0, 20, 0.5)
	h.focusInput()
	for _, c := range []struct {
		key  string
		want float64
	}{{"up", 5.5}, {"down", 5}, {"page_up", 10}, {"page_down", 5}, {"page_down", 0}, {"down", 0}} {
		h.route(key(c.key))
		if h.value != c.want {
			t.Fatalf("%s: %v want %v", c.key, h.value, c.want)
		}
	}
	if h.changes != 5 {
		t.Fatalf("changes %d", h.changes)
	}
	h.clickStepper(1)
	if h.value != 0.5 || h.focusKey() != "qty" || h.text() != "0.5" {
		t.Fatalf("+ stepper: %v focus=%q", h.value, h.focusKey())
	}
	h.clickStepper(0)
	if h.value != 0 || h.focusKey() != "qty" {
		t.Fatalf("- stepper: %v focus=%q", h.value, h.focusKey())
	}
	// A stepper commits the draft first.
	h.clear()
	h.typeText("3")
	h.clickStepper(1)
	if h.value != 3.5 {
		t.Fatalf("draft then +: %v", h.value)
	}
	h.route(key("tab"))
	h.value = 19.9 // an external, off-grid model change shows once not editing
	h.r.Redraw()
	h.build()
	if h.text() != "19.9" {
		t.Fatalf("external change not shown: %q", h.text())
	}
	h.route(key("tab"))
	h.route(key("page_up"))
	if h.value != 20 {
		t.Fatalf("clamp max: %v", h.value)
	}
}

func TestNumberTabSkipsSteppers(t *testing.T) {
	h := newNumberHarness(1, 0, 10, 1)
	var stops []string
	for range 3 {
		h.route(key("tab"))
		stops = append(stops, h.focusKey())
	}
	if got := strings.Join(stops, ","); got != "qty,other,qty" {
		t.Fatalf("Tab order %s", got)
	}
}

func TestNumberInert(t *testing.T) {
	h := newNumberHarness(5, 0, 10, 1)
	h.disabled = true
	h.build()
	h.clickStepper(1)
	if h.value != 5 || h.changes != 0 || !h.box().children[1].disabled {
		t.Fatalf("disabled: %v", h.value)
	}
	h = newNumberHarness(5, 0, 10, math.NaN())
	h.focusInput()
	h.route(key("up"))
	h.clickStepper(1)
	if h.value != 5 || h.changes != 0 {
		t.Fatalf("invalid range: %v", h.value)
	}
	h = newNumberHarness(5, 0, 10, 1)
	h.nilValue = true
	h.build()
	h.clickStepper(1)
	if h.changes != 0 {
		t.Fatal("nil value changed")
	}
}

func TestNumberKeyedSwapKeepsDraftAndValue(t *testing.T) {
	r := newRuntime()
	r.styles = css.Compile(css.UA(), css.Parse(`input {width:100px;height:24px} stepper {width:24px;height:24px}`))
	a, b := 1.0, 2.0
	swapped := false
	view := func(f *Frame) {
		root := f.Root()
		first, second := "a", "b"
		pa, pb := &a, &b
		if swapped {
			first, second, pa, pb = "b", "a", &b, &a
		}
		root.Number("A", pa, 0, 100, 1, Key(first))
		root.Number("B", pb, 0, 100, 1, Key(second))
	}
	r.Build(view)
	r.route(key("tab"))
	r.Build(view)
	r.route(platformInput{Kind: "key", Key: keyEvent{Text: "5", Pressed: true}})
	r.Build(view)
	swapped = true
	r.Redraw()
	r.Build(view)
	if r.state.focus == nil || r.state.focus.parent.key != "a" {
		t.Fatalf("focus did not follow number a")
	}
	if got := r.committed.children[1].children[0].text; got != "15" {
		t.Fatalf("a's draft after swap: %q", got)
	}
	r.route(key("tab"))
	r.Build(view)
	r.Build(view)
	if a != 15 || b != 2 {
		t.Fatalf("blur commit after swap: a=%v b=%v", a, b)
	}
}

func TestNumberUntouchedNeverChanges(t *testing.T) {
	h := newNumberHarness(0.123456789, 0, 10, 0.5)
	h.focusInput()
	h.route(key("tab"))
	if h.value != 0.123456789 || h.changes != 0 {
		t.Fatalf("untouched blur changed %v", h.value)
	}
	h = newNumberHarness(3e-7, 0, 1, 1e-7)
	h.focusInput()
	h.route(key("up"))
	if math.Abs(h.value-4e-7) > 1e-15 {
		t.Fatalf("tiny step: %v", h.value)
	}
	h = newNumberHarness(2.5, 0, 10, 1)
	h.focusInput()
	h.route(key("tab"))
	if h.value != 2.5 || h.changes != 0 {
		t.Fatalf("external off-grid value changed on Tab-through: %v", h.value)
	}
}

func TestNumberExternalChangeWhileFocusedUnedited(t *testing.T) {
	h := newNumberHarness(3, 0, 10, 1)
	h.focusInput()
	h.value = 8
	h.r.Redraw()
	h.build()
	if h.text() != "8" {
		t.Fatalf("unedited draft did not follow: %q", h.text())
	}
	h.route(key("tab"))
	if h.value != 8 || h.text() != "8" {
		t.Fatalf("value %v text %q", h.value, h.text())
	}
	// An edited draft is kept.
	h.route(key("tab"))
	h.typeText("1")
	h.value = 4
	h.r.Redraw()
	h.build()
	if h.text() != "81" {
		t.Fatalf("edited draft replaced: %q", h.text())
	}
}

func TestNumberDisableDropsDraft(t *testing.T) {
	h := newNumberHarness(3, 0, 10, 1)
	h.focusInput()
	h.typeText("7")
	h.disabled = true
	h.r.Redraw()
	h.build()
	if h.text() != "3" {
		t.Fatalf("disabled kept draft %q", h.text())
	}
	h.disabled = false
	h.r.Redraw()
	h.build()
	h.focusInput()
	h.route(key("tab"))
	if h.value != 3 || h.changes != 0 {
		t.Fatalf("stale commit: %v", h.value)
	}
}

func TestNumberReformatsOnStepChange(t *testing.T) {
	h := newNumberHarness(1, 0, 10, 1)
	h.step = 0.1
	h.r.Redraw()
	h.build()
	if h.text() != "1.0" {
		t.Fatalf("step change: %q", h.text())
	}
}

type surroundCall struct {
	text           string
	cursor, anchor int
}

func numberWithIME(t *testing.T, value float64) (*numberHarness, *[]surroundCall) {
	h := newNumberHarness(value, 0, 10, 1)
	ime := NewMockIME(t)
	calls := new([]surroundCall)
	ime.EXPECT().Enable().Maybe()
	ime.EXPECT().Disable().Maybe()
	ime.EXPECT().ContentType(mock.Anything, mock.Anything).Maybe()
	ime.EXPECT().CursorRect(mock.Anything, mock.Anything, mock.Anything, mock.Anything).Maybe()
	ime.EXPECT().Surrounding(mock.Anything, mock.Anything, mock.Anything).Run(func(text string, cursor, anchor int) {
		*calls = append(*calls, surroundCall{text, cursor, anchor})
	}).Maybe()
	h.r.ime = ime
	h.focusInput()
	return h, calls
}

func TestNumberFollowTellsIME(t *testing.T) {
	h, calls := numberWithIME(t, 5)
	editor := h.r.edits[idKey(h.box().children[0].identity)]
	editor.Move(0, false)
	*calls = nil
	h.value = 8
	h.r.Redraw()
	h.build()
	if len(*calls) == 0 || (*calls)[len(*calls)-1] != (surroundCall{"8", 1, 1}) {
		t.Fatalf("surrounding after an external change: %+v", *calls)
	}
	if editor.Cursor != 1 || editor.Anchor != 1 {
		t.Fatalf("caret not at the end: %d %d", editor.Cursor, editor.Anchor)
	}
}

func TestNumberCommitTellsIME(t *testing.T) {
	h, calls := numberWithIME(t, 5)
	h.typeText("0") // draft "50" clamps to 10
	*calls = nil
	h.route(key("return"))
	if h.value != 10 || len(*calls) == 0 || (*calls)[len(*calls)-1] != (surroundCall{"10", 2, 2}) {
		t.Fatalf("surrounding after a commit: value=%v %+v", h.value, *calls)
	}
}
