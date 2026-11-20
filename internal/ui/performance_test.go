package ui

import (
	"os"
	"testing"
	"testing/synctest"
	"time"

	"bnema.dev/nefergui/internal/css"

	"bnema.dev/nefergui/internal/text"
)

// demoFrame mirrors the product example's home view without opening a display.
func demoFrame(f *Frame) {
	root := f.Root(Class("app"), Class("light"), Class("comfortable"))
	header := root.Header(Class("header"))
	header.Heading("NeferGUI", Level(1), Class("logo"))
	header.Button("New", Key("new-document"))
	header.Text("Untitled.txt", Class("muted"))
	header.Spacer(Class("stretch"))
	header.Button("Dark mode", Key("dark-mode"), Class("theme-toggle"))
	body := root.Row(Class("body"))
	sidebar := body.Aside(Class("sidebar"))
	sidebar.Text("DOCUMENTS", Class("eyebrow"))
	menu := sidebar.Nav(Class("menu"))
	menu.Button("Untitled.txt", Key("home"), Class("menu-item"), Class("active"))
	menu.Button("Preferences", Key("settings"), Class("menu-item"))
	sidebar.Spacer(Class("stretch"))
	sidebar.Text("Local workspace", Class("sidebar-note"))
	sidebar.Text("1 document · in memory", Class("hint"))
	content := body.Main(Class("content"))
	workspace := content.Row(Class("workspace"))
	editor := workspace.Column(Class("editor-pane"))
	tab := editor.Row(Class("pane-bar"))
	tab.Text("Untitled.txt", Class("document-title"))
	tab.Spacer(Class("stretch"))
	tab.Text("Plain text", Class("hint"))
	notes := "Project notes\n\nA native text workspace built with NeferGUI.\n\nSelect text, edit a paragraph, or paste from your clipboard.\nUse the properties pane to try radio buttons and the slider.\n\nEverything stays in memory for this session."
	editor.Textarea("Document", &notes, Key("document"), Class("document-editor"), Placeholder("Start writing…"))
	inspector := workspace.Aside(Class("inspector"))
	inspector.Text("PROPERTIES", Class("eyebrow"))
	inspector.Text("Author", Class("field-label"))
	name := ""
	inspector.Input("Author", &name, Key("name"), Placeholder("Your name"))
	inspector.Button("Apply", Key("continue"), Disabled(true))
	inspector.Separator()
	inspector.Text("Interface density", Class("field-label"))
	density := "comfortable"
	inspector.Radio("Comfortable", "comfortable", &density, Key("comfortable"))
	inspector.Radio("Compact", "compact", &density, Key("compact"))
	inspector.Separator()
	volume := 40.0
	inspector.Slider("Volume 40 %", &volume, 0, 100, 5, Key("volume"))
	inspector.Spacer(Class("stretch"))
	inspector.Text("Changes stay in this session.", Class("hint"))
	footer := root.Footer(Class("status-bar"))
	footer.Text("Ready")
	footer.Spacer(Class("stretch"))
	footer.Text("UTF-8   •   Plain text", Class("hint"))
}

func demoRuntime(tb testing.TB) *runtime {
	tb.Helper()
	catalog, err := text.Load(text.DirectorySource("../../testdata/fonts"))
	if err != nil {
		tb.Fatal(err)
	}
	r := newRuntime()
	stylesheet, err := os.ReadFile("testdata/demo.css")
	if err != nil {
		tb.Fatal(err)
	}
	r.styles = css.Compile(css.UA(), css.Parse(string(stylesheet)))
	r.setTextEngine(text.NewEngine(catalog))
	return r
}

func BenchmarkDemoFrame(b *testing.B) {
	r := demoRuntime(b)
	if !r.Build(demoFrame) {
		b.Fatal("initial build failed")
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r.Redraw()
		if !r.Build(demoFrame) {
			b.Fatal("build failed")
		}
		if len(r.output.Display) == 0 {
			b.Fatal("empty display list")
		}
	}
}

func TestAllocDemoFrame(t *testing.T) {
	r := demoRuntime(t)
	if !r.Build(demoFrame) {
		t.Fatal("initial build failed")
	}
	allocs := testing.AllocsPerRun(10, func() {
		r.Redraw()
		if !r.Build(demoFrame) || len(r.output.Display) == 0 {
			panic("demo frame failed")
		}
	})
	const budget = 600
	if allocs > budget {
		t.Fatalf("demo frame allocations: %.0f > %d", allocs, budget)
	}
}

var pressRowKeys = func() [50]string {
	var keys [50]string
	for i := range keys {
		keys[i] = "row" + string(rune('a'+i/26)) + string(rune('a'+i%26))
	}
	return keys
}()

// steadyAllocs settles style and arena caches, then returns the allocations
// of one steady Redraw and Build of view.
func steadyAllocs(t *testing.T, view func(*Frame)) float64 {
	t.Helper()
	r := demoRuntime(t)
	for range 3 {
		r.Redraw()
		if !r.Build(view) {
			t.Fatal("initial build failed")
		}
	}
	return testing.AllocsPerRun(10, func() {
		r.Redraw()
		if !r.Build(view) {
			panic("steady frame failed")
		}
	})
}

// TestAllocPressableRows guards that keyed Pressable rows cost no more than
// the same rows built with Box.
func TestAllocPressableRows(t *testing.T) {
	boxes := steadyAllocs(t, func(f *Frame) {
		list := f.Root().Column()
		for _, key := range pressRowKeys {
			list.Box(Key(key), Class("row")).Text(key)
		}
	})
	pressables := steadyAllocs(t, func(f *Frame) {
		list := f.Root().Column()
		for _, key := range pressRowKeys {
			row, _ := list.Pressable(Key(key), Class("row"))
			row.Text(key)
		}
	})
	t.Logf("pressable rows %.0f, box rows %.0f", pressables, boxes)
	if pressables > boxes {
		t.Fatalf("pressable rows allocations: %.0f > box rows %.0f", pressables, boxes)
	}
}

// TestAllocLayerFrame guards that an open layer holding one anchored
// pressable costs no more than the same widgets in the root.
func TestAllocLayerFrame(t *testing.T) {
	if debugDiagnostics {
		t.Skip("debug builds allocate a duplicate-key map per keyed parent")
	}
	rootOnly := steadyAllocs(t, func(f *Frame) {
		root := f.Root()
		root.Box(Key("opener")).Button("Menu", Key("menu"))
		item, _ := root.Pressable(Key("item"))
		item.Text("Open")
	})
	layered := steadyAllocs(t, func(f *Frame) {
		root := f.Root()
		opener := root.Box(Key("opener"))
		opener.Button("Menu", Key("menu"))
		layer, _ := f.Layer()
		item, _ := layer.Pressable(Key("item"))
		item.Anchor(opener, SideBelow, 4)
		item.Text("Open")
	})
	t.Logf("layer frame %.0f, root-only frame %.0f", layered, rootOnly)
	if layered > rootOnly {
		t.Fatalf("layer frame allocations: %.0f > root-only %.0f", layered, rootOnly)
	}
}

// TestAllocClosedMenus guards that a closed Select and a closed MenuButton
// cost no more than two Buttons with the same labels.
func TestAllocClosedMenus(t *testing.T) {
	if debugDiagnostics {
		t.Skip("debug builds allocate a duplicate-key map per keyed parent")
	}
	options := []string{"Compact", "Comfortable"}
	selected := "Compact"
	buttons := steadyAllocs(t, func(f *Frame) {
		root := f.Root()
		root.Button(selected)
		root.Button("File")
	})
	menus := steadyAllocs(t, func(f *Frame) {
		root := f.Root()
		root.Select("Density", options, &selected)
		root.MenuButton("File")
	})
	t.Logf("closed menus %.0f, buttons %.0f", menus, buttons)
	if menus != 0 || menus > buttons {
		t.Fatalf("closed menu allocations: %.0f > buttons %.0f", menus, buttons)
	}
}

// TestAllocOpenMenu guards that an open 5-item menu costs no more than the
// same items built as Pressables in an app Layer.
func TestAllocOpenMenu(t *testing.T) {
	if debugDiagnostics {
		t.Skip("debug builds allocate a duplicate-key map per keyed parent")
	}
	labels := []string{"New", "Open", "Save", "Close", "Quit"}
	layered := steadyAllocs(t, func(f *Frame) {
		root := f.Root()
		opener := root.Box()
		opener.Button("File")
		layer, _ := f.Layer()
		panel := layer.Column()
		panel.Anchor(opener, SideBelow, 0)
		for _, l := range labels {
			item, _ := panel.Pressable()
			item.Text(l)
		}
	})
	open := true
	menu := steadyAllocs(t, func(f *Frame) {
		m, ok := f.Root().MenuButton("File", Open(&open))
		if !ok {
			panic("menu closed")
		}
		for _, l := range labels {
			m.Item(l)
		}
	})
	t.Logf("open menu %.0f, layer pressables %.0f", menu, layered)
	if menu != 0 || menu > layered {
		t.Fatalf("open menu allocations: %.0f > layer pressables %.0f", menu, layered)
	}
}

// steadyAllocsOn measures a steady frame of an already settled runtime.
func steadyAllocsOn(r *runtime, view func(*Frame)) float64 {
	return testing.AllocsPerRun(10, func() {
		r.Redraw()
		if !r.Build(view) {
			panic("steady frame failed")
		}
	})
}

// TestAllocOpenDialog guards that an open Dialog costs no more than the same
// content in an app Layer.
func TestAllocOpenDialog(t *testing.T) {
	if debugDiagnostics {
		t.Skip("debug builds allocate a duplicate-key map per keyed parent")
	}
	layered := steadyAllocs(t, func(f *Frame) {
		f.Root().Button("Open")
		layer, _ := f.Layer()
		w, h := f.Size()
		backdrop := layer.Box()
		backdrop.Rect(0, 0, w, h)
		d := backdrop.Box()
		d.Text("About")
		d.Button("Close")
	})
	open := true
	dialog := steadyAllocs(t, func(f *Frame) {
		f.Root().Button("Open")
		d, ok := f.Dialog(&open)
		if !ok {
			panic("dialog closed")
		}
		d.Text("About")
		d.Button("Close")
	})
	t.Logf("open dialog %.0f, layer content %.0f", dialog, layered)
	if dialog != 0 || dialog > layered {
		t.Fatalf("open dialog allocations: %.0f > layer content %.0f", dialog, layered)
	}
}

// TestAllocShownTooltip guards that a shown tooltip costs no more than the
// same label anchored in an app Layer.
func TestAllocShownTooltip(t *testing.T) {
	if debugDiagnostics {
		t.Skip("debug builds allocate a duplicate-key map per keyed parent")
	}
	// Any option holding a string boxes it per frame (1 allocation); the
	// layer view pays the same with Class.
	layered := steadyAllocs(t, func(f *Frame) {
		box := f.Root().Box(Class("Save the file"))
		box.Button("Save")
		layer, _ := f.Layer()
		tip := layer.Box()
		tip.Anchor(box, SideBelow, 4)
		tip.Text("Save the file")
	})
	synctest.Test(t, func(t *testing.T) {
		r := demoRuntime(t)
		view := func(f *Frame) { f.Root().Box(Tooltip("Save the file")).Button("Save") }
		r.Redraw()
		r.Build(view)
		b := r.output.Tree.Children[0].Border
		r.route(platformInput{Kind: "motion", X: b.X + 2, Y: b.Y + 2})
		r.Build(view)
		time.Sleep(time.Second)
		for range 3 {
			r.Redraw()
			r.Build(view)
		}
		if tooltipLayer(r) == nil {
			t.Fatal("tooltip not shown")
		}
		tip := steadyAllocsOn(r, view)
		t.Logf("shown tooltip %.0f, layer label %.0f", tip, layered)
		if tip > layered {
			t.Fatalf("shown tooltip allocations: %.0f > layer label %.0f", tip, layered)
		}
	})
}
