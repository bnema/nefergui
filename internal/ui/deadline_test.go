package ui

import (
	"testing"
	"testing/synctest"
	"time"
)

func TestDeadlineReported(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := layerRuntime("")
		rd := &Renderer{rt: r}
		var want time.Time
		if !r.Build(func(f *Frame) {
			f.Root()
			want = f.now.Add(500 * time.Millisecond)
			f.wakeAt(want)
		}) {
			t.Fatal("first build")
		}
		if got, ok := rd.Deadline(); !ok || !got.Equal(want) {
			t.Fatalf("Deadline() = %v, %v; want %v", got, ok, want)
		}
	})
}

func TestDeadlineBuildsAfterExpiry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := layerRuntime("")
		builds := 0
		request := true
		view := func(f *Frame) {
			builds++
			f.Root()
			if request {
				f.wakeAt(f.now.Add(500 * time.Millisecond))
			}
		}
		r.Build(view)
		time.Sleep(400 * time.Millisecond)
		if r.Build(view) || builds != 1 {
			t.Fatalf("built before the deadline: builds %d", builds)
		}
		time.Sleep(100 * time.Millisecond)
		request = false
		if !r.Build(view) || builds != 2 {
			t.Fatalf("no build at the deadline: builds %d", builds)
		}
		if _, ok := (&Renderer{rt: r}).Deadline(); ok {
			t.Fatal("deadline kept after it was no longer requested")
		}
		time.Sleep(time.Second)
		if r.Build(view) {
			t.Fatal("built without input or deadline")
		}
	})
}

func TestDeadlineEarliestWins(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := layerRuntime("")
		var early time.Time
		r.Build(func(f *Frame) {
			f.Root()
			early = f.now.Add(300 * time.Millisecond)
			f.wakeAt(f.now.Add(500 * time.Millisecond))
			f.wakeAt(early)
			f.wakeAt(f.now.Add(400 * time.Millisecond))
		})
		if got, ok := (&Renderer{rt: r}).Deadline(); !ok || !got.Equal(early) {
			t.Fatalf("Deadline() = %v, %v; want %v", got, ok, early)
		}
	})
}

func TestDeadlineNone(t *testing.T) {
	r := layerRuntime("")
	r.Build(func(f *Frame) { f.Root() })
	if _, ok := (&Renderer{rt: r}).Deadline(); ok {
		t.Fatal("Deadline reported without a request")
	}
}

func TestWidgetStateLifetime(t *testing.T) {
	r := layerRuntime("")
	show := true
	var states []*widgetState
	view := func(f *Frame) {
		root := f.Root()
		if show {
			b := root.Box(Key("owner"))
			states = append(states, f.widget(b.element))
		}
	}
	r.Build(view)
	states[0].open = true
	r.Redraw()
	r.Build(view)
	if len(states) != 2 || states[1] != states[0] || !states[1].open {
		t.Fatal("state not kept across frames")
	}
	if states[0].highlight != -1 || states[0].sub != -1 || states[0].hoverItem != -1 {
		t.Fatalf("initial indices %+v", *states[0])
	}
	show = false
	r.Redraw()
	r.Build(view)
	if len(r.widgets) != 0 {
		t.Fatalf("state kept for an owner not built: %d", len(r.widgets))
	}
}

func TestInternalLayerKeepsAppIdentity(t *testing.T) {
	r := layerRuntime("")
	menu := false
	view := func(f *Frame) {
		root := f.Root()
		owner := root.Box(Key("owner"))
		if menu {
			l, _ := f.internalLayer(layerMenu, "m", owner.element)
			l.Box().Rect(0, 0, 10, 10)
		}
		l, _ := f.Layer()
		l.Box().Rect(0, 0, 10, 10)
	}
	r.Build(view)
	app := layerOf(r, 0).identity
	menu = true
	r.Redraw()
	r.Build(view)
	if got := layerOf(r, 1); got == nil || got.identity != app || got.layerKind != layerApp {
		t.Fatal("app layer identity changed when an internal layer was added before it")
	}
	if l := layerOf(r, 0); l.layerKind != layerMenu || !l.identity.internal || l.opener == nil {
		t.Fatal("internal layer not marked")
	}
}

func TestInternalLayerKeyNamespace(t *testing.T) {
	r := layerRuntime("")
	view := func(f *Frame) {
		root := f.Root()
		l, _ := f.Layer(Key("k"))
		l.Box().Rect(0, 0, 10, 10)
		il, _ := f.internalLayer(layerMenu, "k", root.element)
		il.Box().Rect(0, 0, 10, 10)
	}
	r.Build(view)
	app, internal := layerOf(r, 0).identity, layerOf(r, 1).identity
	if app.same(internal) || idKey(app) == idKey(internal) {
		t.Fatalf("app %q and internal %q layers collide", idKey(app), idKey(internal))
	}
	r.Redraw()
	r.Build(view)
	if layerOf(r, 0).identity != app || layerOf(r, 1).identity != internal {
		t.Fatal("identities not reused")
	}
}

func TestNoHitTooltipLayer(t *testing.T) {
	r := layerRuntime("")
	r.Build(func(f *Frame) {
		root := f.Root()
		root.Box(Key("under"))
		l, _ := f.internalLayer(layerTooltip, "tip", root.element)
		l.Box().Rect(0, 0, 60, 20)
	})
	under := idKey(r.committed.children[0].identity)
	if got := r.hit(5, 5); got == nil || idKey(got.identity) != under {
		t.Fatal("tooltip layer must pass hits through")
	}
	if r.topLayer() != nil || len(r.visibleLayers()) != 0 {
		t.Fatal("tooltip layer must not be a visible layer")
	}
}

func TestDeadlineIgnoresPast(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := layerRuntime("")
		builds := 0
		view := func(f *Frame) {
			builds++
			f.Root()
			f.wakeAt(f.now)
			f.wakeAt(f.now.Add(-time.Second))
		}
		r.Build(view)
		if _, ok := (&Renderer{rt: r}).Deadline(); ok {
			t.Fatal("past wake request kept as a deadline")
		}
		time.Sleep(time.Second)
		if r.Build(view) || builds != 1 {
			t.Fatalf("built for a past request: builds %d", builds)
		}
	})
}

func TestInternalLayerKeyKinds(t *testing.T) {
	r := layerRuntime("")
	open := [3]bool{true, true, true}
	var diags []string
	view := func(f *Frame) {
		root := f.Root()
		m, _ := f.internalLayer(layerMenu, "tooltip", root.element)
		m.Box().Rect(0, 0, 10, 10)
		if d, ok := f.Dialog(&open[0]); ok { // unkeyed, index 0
			d.Box()
		}
		if d, ok := f.Dialog(&open[1], Key("0")); ok {
			d.Box()
		}
		if d, ok := f.Dialog(&open[2], Key("#0")); ok {
			d.Box()
		}
		tl, _ := f.internalLayer(layerTooltip, "tooltip", root.element)
		tl.Box().Rect(0, 0, 10, 10)
		diags = f.Diagnostics()
	}
	r.Build(view)
	seen := map[string]bool{}
	for i := range 5 {
		id := layerOf(r, i).identity
		if seen[idKey(id)] {
			t.Fatalf("layer %d key %q collides", i, idKey(id))
		}
		seen[idKey(id)] = true
	}
	if len(diags) != 0 {
		t.Fatalf("diagnostics %v", diags)
	}
	ids := make([]*identity, 5)
	for i := range ids {
		ids[i] = layerOf(r, i).identity
	}
	r.Redraw()
	r.Build(view)
	for i := range ids {
		if layerOf(r, i).identity != ids[i] {
			t.Fatalf("layer %d identity not reused", i)
		}
	}
}

func TestInternalLayerDuplicateKeyDiagnostic(t *testing.T) {
	if !debugDiagnostics {
		t.Skip("debug diagnostics only")
	}
	r := layerRuntime("")
	var diags []string
	r.Build(func(f *Frame) {
		root := f.Root()
		f.internalLayer(layerMenu, "m", root.element)
		f.internalLayer(layerMenu, "m", root.element)
		diags = f.Diagnostics()
	})
	if len(diags) != 1 || diags[0] != `duplicate internal layer key "m"` {
		t.Fatalf("diagnostics %v", diags)
	}
}
