package ui

import (
	"strings"
	"testing"

	"bnema.dev/nefergui/internal/css"
)

func TestAlertKindClassAndRole(t *testing.T) {
	for _, c := range []struct {
		kind        AlertKind
		class, role string
	}{
		{AlertInfo, "info", "status"}, {AlertSuccess, "success", "status"},
		{AlertWarning, "warning", "alert"}, {AlertError, "error", "alert"},
		{AlertKind(200), "info", "status"},
	} {
		r := newRuntime()
		r.Build(func(f *Frame) { f.Root().Alert(c.kind, "", "msg", false, Class("mine")) })
		e := r.committed.children[0]
		if got := strings.Join(e.classes, " "); got != c.class+" mine" || e.role != c.role {
			t.Fatalf("kind %d: classes %q role %q", c.kind, got, e.role)
		}
	}
}

func TestAlertTitleAndDismissChildren(t *testing.T) {
	r := newRuntime()
	title := ""
	r.Build(func(f *Frame) { f.Root().Alert(AlertWarning, title, "Disk almost full", false) })
	if e := r.committed.children[0]; len(e.children) != 1 || e.children[0].text != "Disk almost full" {
		t.Fatalf("no title: %d children", len(e.children))
	}
	title = "Storage"
	r.Redraw()
	r.Build(func(f *Frame) { f.Root().Alert(AlertWarning, title, "Disk almost full", true) })
	e := r.committed.children[0]
	if len(e.children) != 3 || e.children[0].text != "Storage" || e.children[0].classes[0] != "title" {
		t.Fatalf("title child: %+v", e.children)
	}
	b := e.children[2]
	if b.typ != "button" || b.identity.key != "\x00dismiss" || b.classes[0] != "dismiss" || b.text != "×" {
		t.Fatalf("dismiss button: %+v", b)
	}
}

func TestAlertDismissedOncePerActivation(t *testing.T) {
	r := newRuntime()
	r.styles = css.Compile(css.UA(), css.Parse(`alert {width:300px} button {width:24px;height:24px}`))
	dismissed := 0
	view := func(f *Frame) {
		if f.Root().Alert(AlertError, "Error", "Failed", true, Key("a")).Dismissed() {
			dismissed++
		}
	}
	r.Build(view)
	b := r.committed.children[0].children[2]
	n := resultByID(r.output.Tree, idKey(b.identity))
	click(r, view, n.Border.X+3, n.Border.Y+3)
	r.Build(view)
	r.Build(view)
	if dismissed != 1 {
		t.Fatalf("click: %d", dismissed)
	}
	if r.state.focus == nil || r.state.focus.key != "\x00dismiss" {
		t.Fatal("dismiss button not focused")
	}
	r.route(key("return"))
	r.Build(view)
	r.Build(view)
	if dismissed != 2 {
		t.Fatalf("enter: %d", dismissed)
	}
	r.route(key("space"))
	r.Build(view)
	r.route(platformInput{Kind: "key", Key: keyEvent{Name: "space"}})
	r.Build(view)
	r.Build(view)
	if dismissed != 3 {
		t.Fatalf("space: %d", dismissed)
	}
}

func TestAlertAuthorCSSRestyles(t *testing.T) {
	r := newRuntime()
	r.styles = css.Compile(css.UA(), css.Parse(`alert.error { background: #00ff00 }`))
	r.Build(func(f *Frame) {
		root := f.Root()
		root.Alert(AlertError, "", "x", false)
		root.Alert(AlertInfo, "", "y", false)
	})
	errBG := r.committed.children[0].computed.Style.BackgroundColor
	infoBG := r.committed.children[1].computed.Style.BackgroundColor
	if errBG != (css.Color{G: 1, A: 1}) || infoBG == errBG {
		t.Fatalf("backgrounds error=%+v info=%+v", errBG, infoBG)
	}
}

func TestAllocAlert(t *testing.T) {
	base := steadyAllocs(t, func(f *Frame) {
		box := f.Root().Row(Class("x"))
		box.Text("Title", Class("title"))
		box.Text("Message")
		box.Button("×", Key("\x00dismiss"), Class("dismiss"))
	})
	alert := steadyAllocs(t, func(f *Frame) { f.Root().Alert(AlertError, "Title", "Message", true) })
	t.Logf("base=%v alert=%v", base, alert)
	if alert > base {
		t.Fatalf("alert allocs %v > container+texts+button %v", alert, base)
	}
}
