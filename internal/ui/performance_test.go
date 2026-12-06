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
	t.Logf("demo frame allocations: %.0f", allocs)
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
	if menus != 0 {
		t.Fatalf("closed menu allocations: %.0f, want 0 (buttons %.0f)", menus, buttons)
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
	if menu != 0 {
		t.Fatalf("open menu allocations: %.0f, want 0 (layer pressables %.0f)", menu, layered)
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
	if dialog != 0 {
		t.Fatalf("open dialog allocations: %.0f, want 0 (layer content %.0f)", dialog, layered)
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

var optionRowKeys = func() [200]string {
	var keys [200]string
	for i := range keys {
		keys[i] = "opt" + string(rune('a'+i/26%26)) + string(rune('a'+i%26)) + string(rune('a'+i/676))
	}
	return keys
}()

// optionsFree asserts that adding options to a steady view costs nothing.
func optionsFree(t *testing.T, name string, bare, opts func(*Frame)) {
	t.Helper()
	without := steadyAllocs(t, bare)
	with := steadyAllocs(t, opts)
	t.Logf("%s: %.0f allocs with options, %.0f without", name, with, without)
	if with > without {
		t.Fatalf("%s: options allocate: %.0f > %.0f", name, with, without)
	}
}

// TestAllocOptionRows guards that Key, ID, Class, Tooltip and Disabled do
// not heap-allocate when passed to controls.
func TestAllocOptionRows(t *testing.T) {
	if debugDiagnostics {
		t.Skip("debug builds allocate a duplicate-key map per keyed parent")
	}
	ids := func() [200]string {
		var ids [200]string
		for i, k := range optionRowKeys {
			ids[i] = "id-" + k
		}
		return ids
	}()
	optionsFree(t, "rows", func(f *Frame) {
		list := f.Root().Column()
		for range optionRowKeys {
			row, _ := list.Pressable()
			row.Text("label")
			row.Button("Go")
		}
	}, func(f *Frame) {
		list := f.Root().Column()
		for i, key := range optionRowKeys {
			row, _ := list.Pressable(Key(key), ID(ids[i]), Class("row"), Tooltip("tip"))
			row.Text("label", Class("label"))
			row.Button("Go", Key("go"), Class("go"), Disabled(false))
		}
	})
}

// TestAllocControlOptions guards that control-specific options do not
// heap-allocate. Inputs hold text so the placeholder is not painted, and
// Password is false: painting a placeholder and masking a password cost
// their own rendering allocations, unrelated to applying the option.
func TestAllocControlOptions(t *testing.T) {
	if debugDiagnostics {
		t.Skip("debug builds allocate a duplicate-key map per keyed parent")
	}
	name, note := "name", "note"
	volume := 0.5
	open := false
	choice := "a"
	choices := []string{"a", "b"}
	shown := true
	optionsFree(t, "controls", func(f *Frame) {
		root := f.Root()
		root.Heading("Title")
		root.Input("Name", &name)
		root.Textarea("Note", &note)
		root.Slider("Volume", &volume, 0, 1, 0.1)
		root.Select("Choice", choices, &choice)
		root.MenuButton("Menu")
		d, _ := f.Dialog(&shown)
		d.Text("body")
	}, func(f *Frame) {
		root := f.Root()
		root.Heading("Title", Level(3), Class("h"), Tooltip("t"))
		root.Input("Name", &name, Placeholder("name"), Password(false), Key("in"), Disabled(false))
		root.Textarea("Note", &note, Placeholder("note"), Class("ta"), Tooltip("t"))
		root.Slider("Volume", &volume, 0, 1, 0.1, Key("vol"), Class("s"), Disabled(false), Tooltip("t"))
		root.Select("Choice", choices, &choice, Open(&open), Tooltip("t"), Class("sel"))
		root.MenuButton("Menu", Open(&open), Key("mb"), Tooltip("t"), Disabled(false))
		d, _ := f.Dialog(&shown, Key("dlg"), ID("dlg"), Class("dialog"))
		d.Text("body")
	})
}

// TestAllocItemAndToggleOptions guards menu item, Focusable, Checkbox and
// Radio options.
func TestAllocItemAndToggleOptions(t *testing.T) {
	if debugDiagnostics {
		t.Skip("debug builds allocate a duplicate-key map per keyed parent")
	}
	labels := []string{"New", "Open", "Save"}
	open := true
	checked := false
	picked := "a"
	optionsFree(t, "items and toggles", func(f *Frame) {
		root := f.Root()
		p, _ := root.Pressable()
		p.Text("p")
		root.Checkbox("Check", &checked)
		root.Radio("A", "a", &picked)
		m, ok := root.MenuButton("File", Open(&open))
		if !ok {
			panic("menu closed")
		}
		for _, l := range labels {
			m.Item(l)
		}
	}, func(f *Frame) {
		root := f.Root()
		p, _ := root.Pressable(Focusable(true), Key("p"), Disabled(false))
		p.Text("p")
		root.Checkbox("Check", &checked, Key("cb"), Class("c"), Tooltip("t"), Disabled(false))
		root.Radio("A", "a", &picked, Key("ra"), Class("r"), Disabled(false))
		m, ok := root.MenuButton("File", Open(&open))
		if !ok {
			panic("menu closed")
		}
		for _, l := range labels {
			m.Item(l, Key(l), Class("item"), Tooltip("t"), Disabled(false))
		}
	})
}

// TestAllocPhase3Controls guards that each phase 3 control's steady frame costs
// no more than an existing equivalent.
func TestAllocPhase3Controls(t *testing.T) {
	on, choice, text, v := true, "b", "3", 3.0
	determinateView := func(f *Frame) { f.Root().Progress("A", 0.5, Key("a")) }
	pairs := []struct {
		name          string
		control, base func(*Frame)
	}{
		{"switch vs checkbox",
			func(f *Frame) { f.Root().Switch("A", &on, Key("a")) },
			func(f *Frame) { f.Root().Checkbox("A", &on, Key("a")) }},
		{"tabs vs radios",
			func(f *Frame) {
				row := f.Root().Tabs()
				for _, k := range pressRowKeys[:3] {
					row.Tab(k, k, &choice, Key(k))
				}
			},
			func(f *Frame) {
				row := f.Root().Row()
				for _, k := range pressRowKeys[:3] {
					row.Radio(k, k, &choice, Key(k))
				}
			}},
		{"number vs input and two buttons",
			func(f *Frame) { f.Root().Number("Qty", &v, 0, 10, 1, Key("q")) },
			func(f *Frame) {
				// Key keys the whole Number and its input, so key both here.
				row := f.Root().Row(Key("q"))
				row.Input("Qty", &text, Key("q"))
				row.Button("-")
				row.Button("+")
			}},
		// The dismiss button is keyed, so the base keys its button too: debug
		// builds track sibling keys per keyed parent.
		{"alert vs box with two texts and a button",
			func(f *Frame) { f.Root().Alert(AlertError, "Title", "Message", true) },
			func(f *Frame) {
				box := f.Root().Box(Class("x"))
				box.Text("Title")
				box.Text("Message")
				box.Button("×", Key("\x00dismiss"))
			}},
		{"progress vs slider",
			determinateView,
			func(f *Frame) { f.Root().Slider("A", &v, 0, 10, 1, Key("a")) }},
	}
	for _, p := range pairs {
		control, base := steadyAllocs(t, p.control), steadyAllocs(t, p.base)
		if control > base {
			t.Errorf("%s: %v allocs > %v", p.name, control, base)
		}
	}
	determinate := steadyAllocs(t, determinateView)
	synctest.Test(t, func(t *testing.T) {
		// Each frame advances the clock, so the segment moves and a wake is
		// requested every frame.
		view := func(f *Frame) { f.Root().ProgressIndeterminate("A", Key("a")) }
		r := demoRuntime(t)
		for range 3 {
			time.Sleep(16 * time.Millisecond)
			r.Build(view)
		}
		got := testing.AllocsPerRun(10, func() {
			time.Sleep(16 * time.Millisecond)
			if !r.Build(view) {
				panic("animated frame failed")
			}
		})
		t.Logf("indeterminate=%v determinate=%v", got, determinate)
		if got > determinate {
			t.Errorf("indeterminate progress: %v allocs > determinate %v", got, determinate)
		}
	})
}

// TestAllocDataDisplay guards that each data display control's steady frame
// costs no more than the same visible nodes built with existing containers.
func TestAllocDataDisplay(t *testing.T) {
	keys := pressRowKeys[:20]
	sel := &Selection{Multiple: true}
	sel.Set(keys[3])
	isel := &IndexSelection{Multiple: true}
	isel.SelectAll(1_000_000)
	size := 200.0
	columns := []TableColumn{{Title: "Name", Width: 120, Sortable: true}, {Title: "Size", Width: 80}, {Title: "Kind"}}
	sort := &TableSort{Column: 0}
	// 300px / 20px rows + 2 rows of slack below: 17 rows from 0.
	const rows = 17
	pairs := []struct {
		name          string
		control, base func(*Frame)
	}{
		{"list vs column of pressables",
			func(f *Frame) {
				list, _ := f.Root().List(sel)
				for _, k := range keys {
					list.ListItem(k).Text(k)
				}
			},
			func(f *Frame) {
				col := f.Root().Column()
				for _, k := range keys {
					row, _ := col.Pressable(Key(k))
					row.Text(k)
				}
			}},
		{"virtual list of 1e6 vs column of the built rows",
			func(f *Frame) {
				r := f.Root().VirtualList(1_000_000, 20, isel, Class("h300"))
				for i := r.First(); i < r.Last(); i++ {
					r.Row(i).Text(pressRowKeys[i%len(pressRowKeys)])
				}
			},
			func(f *Frame) {
				col := f.Root().Scroll(Class("h300")).Column()
				col.Box() // the spacer
				for i := range rows {
					row, _ := col.Pressable(Key(keys[i]))
					row.Text(keys[i])
				}
			}},
		{"tree vs nested columns",
			func(f *Frame) {
				tree, _ := f.Root().Tree(sel)
				for _, k := range keys[:5] {
					g, _ := tree.TreeBranch(k, k, true)
					for _, l := range keys[5:8] {
						g.TreeItem(l, l)
					}
				}
			},
			func(f *Frame) {
				col := f.Root().Column()
				for _, k := range keys[:5] {
					item := col.Column(Key(k))
					row, _ := item.Pressable()
					row.Box()
					row.Text(k)
					g := item.Column()
					for _, l := range keys[5:8] {
						leaf := g.Column(Key(l))
						lr, _ := leaf.Pressable()
						lr.Text(l)
					}
				}
			}},
		{"table vs rows of fixed cells",
			func(f *Frame) {
				tb := f.Root().Table(columns, sort, 1_000_000, 20, isel, Class("h300"))
				for i := tb.First(); i < tb.Last(); i++ {
					row := tb.Row(i)
					for range columns {
						row.Cell().Text(pressRowKeys[i%len(pressRowKeys)])
					}
				}
			},
			func(f *Frame) {
				col := f.Root().Column()
				head := col.Row()
				for _, c := range columns {
					h, _ := head.Pressable()
					h.Text(c.Title)
					h.Box()
					h.Box()
				}
				body := col.Scroll(Class("h300")).Column()
				body.Box() // the spacer
				for i := range rows {
					row, _ := body.Pressable(Key(keys[i]))
					for range columns {
						row.Box().Text(keys[i])
					}
				}
			}},
		{"split pane vs row with three boxes",
			func(f *Frame) {
				a, b, _ := f.Root().SplitPane(Horizontal, &size, 0, 1000)
				a.Text("a")
				b.Text("b")
			},
			func(f *Frame) {
				row := f.Root().Row()
				row.Box().Text("a")
				row.Box()
				row.Box().Text("b")
			}},
		{"split pane out of the focus vs row with three boxes",
			func(f *Frame) {
				a, b, _ := f.Root().SplitPane(Horizontal, &size, 0, 1000, Focusable(false))
				a.Text("a")
				b.Text("b")
			},
			func(f *Frame) {
				row := f.Root().Row()
				row.Box().Text("a")
				row.Box()
				row.Box().Text("b")
			}},
	}
	for _, p := range pairs {
		control, base := steadyAllocsCSS(t, ".h300 {height:300px}", p.control), steadyAllocsCSS(t, ".h300 {height:300px}", p.base)
		t.Logf("%s: %v vs %v", p.name, control, base)
		if control > base {
			t.Errorf("%s: %v allocs > %v", p.name, control, base)
		}
	}
}

// steadyAllocsCSS is steadyAllocs with extra author CSS after the demo
// sheet, so views size nodes by class instead of a per-frame Inline parse.
func steadyAllocsCSS(t *testing.T, extra string, view func(*Frame)) float64 {
	t.Helper()
	r := demoRuntime(t)
	sheet, err := os.ReadFile("testdata/demo.css")
	if err != nil {
		t.Fatal(err)
	}
	r.styles = css.Compile(css.UA(), css.Parse(string(sheet)+"\n"+extra))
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

// treeBenchNames are the 300 branch values and their 3 leaf values each.
var treeBenchNames = func() (names [300][4]string) {
	for i := range names {
		branch := pressRowKeys[i/20] + pressRowKeys[i%20]
		names[i] = [4]string{branch, branch + "/a", branch + "/b", branch + "/c"}
	}
	return names
}()

// treeBenchView builds 300 expanded branches of 3 leaves each.
func treeBenchView(f *Frame) {
	tree, _ := f.Root().Tree(nil)
	for _, n := range treeBenchNames {
		g, _ := tree.TreeBranch(n[0], n[0], true)
		for _, leaf := range n[1:] {
			g.TreeItem(leaf, leaf)
		}
	}
}

func BenchmarkTreeFrame(b *testing.B) {
	r := demoRuntime(b)
	r.Build(treeBenchView)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r.Redraw()
		if !r.Build(treeBenchView) {
			b.Fatal("build failed")
		}
	}
}

var tableBenchColumns = []TableColumn{{Title: "Name", Width: 260}, {Title: "Size", Width: 90}, {Title: "Modified"}}

var tableBenchCells = func() (cells [10000][3]string) {
	for i := range cells {
		name := pressRowKeys[i%20] + pressRowKeys[(i/20)%20] + pressRowKeys[(i/400)%25]
		cells[i] = [3]string{name + ".txt", pressRowKeys[i%7] + " KB", "2026-11-" + pressRowKeys[i%28]}
	}
	return cells
}()

// tableBenchView mirrors the example demo's data page: a sidebar tree beside
// a 10 000-row table, under a header and above a status bar.
func tableBenchView(sel *IndexSelection) func(*Frame) {
	return func(f *Frame) {
		root := f.Root(Class("app"))
		header := root.Header(Class("header"))
		header.Heading("NeferGUI", Level(1), Class("logo"))
		header.Spacer(Class("stretch"))
		header.Button("Dark mode", Key("dark-mode"), Class("theme-toggle"))
		body := root.Row(Class("body"))
		sidebar := body.Aside(Class("sidebar"))
		sidebar.Text("DOCUMENTS", Class("eyebrow"))
		tree, _ := sidebar.Tree(nil, Class("files"))
		for _, n := range treeBenchNames[:2] {
			g, _ := tree.TreeBranch(n[0], n[0], true)
			for _, leaf := range n[1:] {
				g.TreeItem(leaf, leaf)
			}
		}
		sidebar.Spacer(Class("stretch"))
		sidebar.Text("Local workspace", Class("sidebar-note"))
		content := body.Main(Class("content"))
		pane := content.Column(Class("data-pane"))
		bar := pane.Row(Class("pane-bar"))
		bar.Text("Files", Class("document-title"))
		bar.Spacer(Class("stretch"))
		bar.Text("10 000 generated rows", Class("hint"))
		t := pane.Table(tableBenchColumns, nil, len(tableBenchCells), 28, sel, Class("data-table"))
		for i := t.First(); i < t.Last(); i++ {
			row := t.Row(i)
			c := &tableBenchCells[i]
			row.Cell().Text(c[0])
			row.Cell(Class("num")).Text(c[1])
			row.Cell().Text(c[2])
		}
		footer := root.Footer(Class("status-bar"))
		footer.Text("Ready")
		footer.Spacer(Class("stretch"))
		footer.Text("UTF-8   •   Plain text", Class("hint"))
	}
}

// BenchmarkTableFrame moves the selection each frame, like a key press, on
// the example demo's stylesheet.
func BenchmarkTableFrame(b *testing.B) {
	r := demoRuntime(b)
	sheet, err := os.ReadFile("../../examples/demo/app.css")
	if err != nil {
		b.Fatal(err)
	}
	r.styles = css.Compile(css.UA(), css.Parse(string(sheet)))
	r.width, r.height = 1100, 760
	sel := &IndexSelection{}
	view := tableBenchView(sel)
	if !r.Build(view) {
		b.Fatal("initial build failed")
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sel.Set(i % 20)
		r.Redraw()
		if !r.Build(view) {
			b.Fatal("build failed")
		}
	}
}

// BenchmarkTreeKeyFrame presses Down on the focused 1200-row tree each frame.
func BenchmarkTreeKeyFrame(b *testing.B) {
	r := demoRuntime(b)
	sel := &Selection{}
	view := func(f *Frame) {
		tree, _ := f.Root().Tree(sel)
		for _, n := range treeBenchNames {
			g, _ := tree.TreeBranch(n[0], n[0], true)
			for _, leaf := range n[1:] {
				g.TreeItem(leaf, leaf)
			}
		}
	}
	r.Build(view)
	r.mu.Lock()
	r.setFocus(r.committed.children[0], true)
	r.mu.Unlock()
	r.Redraw()
	r.Build(view)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		name := "down"
		if i%1000 >= 500 {
			name = "up"
		}
		r.route(platformInput{Kind: "key", Key: keyEvent{Name: name, Pressed: true}})
		if !r.Build(view) {
			b.Fatal("build failed")
		}
	}
	if sel.Len() != 1 {
		b.Fatalf("selection %d", sel.Len())
	}
}

// TestAllocPressSequence guards that the press edge, Clicks and Modifiers
// add no allocation to a click: the only one left is the release's existing
// "activate" event, as r.pending restarts from nil every frame. Presses are
// 600 ms apart so no double-activate event is queued.
func TestAllocPressSequence(t *testing.T) {
	if debugDiagnostics {
		t.Skip("debug builds allocate a duplicate-key map per keyed parent")
	}
	r := pressRuntime("")
	clicks := 0
	view := func(f *Frame) {
		row, ev := f.Root().Pressable(Key("row"))
		row.Text("label")
		if ev.Pressed() && ev.Modifiers()&ModCtrl != 0 {
			clicks += ev.Clicks()
		}
	}
	r.Build(view)
	b := r.output.Tree.Children[0].Border
	at := time.Unix(100, 0)
	step := func() {
		at = at.Add(600 * time.Millisecond)
		r.route(platformInput{Kind: "press", Button: pointerPrimary, X: b.X + 5, Y: b.Y + 5, Mods: ModCtrl | ModAlt, Time: at})
		r.route(platformInput{Kind: "release", Button: pointerPrimary, X: b.X + 5, Y: b.Y + 5, Time: at})
		r.Build(view)
	}
	for range 10 {
		step()
	}
	if n := testing.AllocsPerRun(100, step); n > 1 {
		t.Fatalf("press sequence allocations: %.0f", n)
	}
	if clicks == 0 {
		t.Fatal("presses not reported")
	}
}

// TestAllocRowsPressSequence guards that Rows.Press tracking adds no
// allocation to a click on a list row: compared with a plain redraw of the
// same view, the only extra one is the row pressable's "activate" event, as
// in TestAllocPressSequence.
func TestAllocRowsPressSequence(t *testing.T) {
	h := newRowsPress()
	h.route(platformInput{Kind: "motion", X: 100, Y: 50})
	step := func() {
		h.route(platformInput{Kind: "press", X: 100, Y: 50, Mods: ModCtrl})
		h.route(platformInput{Kind: "release", X: 100, Y: 50})
		h.r.Build(h.view)
	}
	for range 10 {
		step()
	}
	base := testing.AllocsPerRun(100, h.frame)
	if n := testing.AllocsPerRun(100, step); n > base+1 {
		t.Fatalf("list press allocations: %.0f, redraw %.0f", n, base)
	}
}

func TestAllocRendererIntercept(t *testing.T) {
	for _, tc := range []struct {
		name string
		hook bool
	}{
		{name: "nil hook"},
		{name: "intercept", hook: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			r := &Renderer{rt: newRuntime()}
			if tc.hook {
				r.intercept = func(*Input) bool { calls++; return false }
				r.rt.interceptInput = r.interceptEvent
			}
			if n := testing.AllocsPerRun(100, func() {
				r.Input(&Input{Kind: InputPointerMotion, X: 5, Y: 5})
			}); n != 0 {
				t.Errorf("immediate input allocated %v per call", n)
			}
			want := 0
			if tc.hook {
				want = 101
			}
			if calls != want {
				t.Errorf("hook called %d times, want %d", calls, want)
			}
		})
	}
}

func TestAllocResolveFocusKey(t *testing.T) {
	for _, tc := range []struct {
		key   string
		found bool
	}{
		{key: "missing"},
		{key: "group", found: true},
	} {
		t.Run(tc.key, func(t *testing.T) {
			r := dialogRuntime()
			if !r.Build(func(f *Frame) {
				group := f.Root().Box(Key("group"))
				for range 256 {
					group.Button("Go")
				}
			}) {
				t.Fatal(r.layoutErr)
			}
			r.mu.Lock()
			defer r.mu.Unlock()
			if got := r.resolveFocusKey(tc.key); (got != nil) != tc.found {
				t.Fatalf("resolved %q to %v, want match: %v", tc.key, got, tc.found)
			}
			if n := testing.AllocsPerRun(20, func() { r.resolveFocusKey(tc.key) }); n != 0 {
				t.Fatalf("focus resolution allocated %v per call", n)
			}
		})
	}
}
