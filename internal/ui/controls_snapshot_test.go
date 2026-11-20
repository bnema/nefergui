package ui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"bnema.dev/nefergui/internal/css"
	"bnema.dev/nefergui/internal/edit"
	"bnema.dev/nefergui/internal/layout"
	"bnema.dev/nefergui/internal/text"
)

// The golden is the serialized display list, not a rendered image; each case
// still checks the intended pseudo-state/event before comparing exact JSON.
func TestControlDisplaySnapshots(t *testing.T) {
	catalog, err := text.Load(text.DirectorySource("../../testdata/fonts"))
	if err != nil {
		t.Fatal(err)
	}
	controls := []string{"text", "heading", "image", "icon", "separator", "spacer", "button", "checkbox", "radio", "slider", "input", "textarea"}
	states := []string{"normal", "hover", "focus-visible", "disabled", "checked"}
	for _, kind := range controls {
		for _, state := range states {
			if (state == "checked" && kind != "checkbox" && kind != "radio") || ((state == "focus-visible" || state == "disabled") && kind != "button" && kind != "checkbox" && kind != "radio" && kind != "slider" && kind != "input" && kind != "textarea") {
				continue
			}
			t.Run(kind+"/"+state, func(t *testing.T) {
				r := newRuntime()
				r.setTextEngine(text.NewEngine(catalog))
				r.styles = css.Compile(css.UA(), css.Parse(`text,heading,image,icon,separator,spacer,button,checkbox,radio,slider,input,textarea {width:120px;height:28px;font-size:16px;background:#ddeeff} button:hover,checkbox:hover,radio:hover,slider:hover,input:hover,textarea:hover {background:#aaccee} button:focus-visible,checkbox:focus-visible,radio:focus-visible,slider:focus-visible,input:focus-visible,textarea:focus-visible {outline:2px solid red} button:disabled,checkbox:disabled,radio:disabled,slider:disabled,input:disabled,textarea:disabled {opacity:0.5}`))
				checked := state == "checked"
				choice := ""
				if checked {
					choice = "yes"
				}
				v := 3.0
				value := "abc"
				disabled := state == "disabled"
				view := func(f *Frame) {
					root := f.Root()
					switch kind {
					case "text":
						root.Text("abc")
					case "heading":
						root.Heading("abc")
					case "image":
						root.Image(image.NewRGBA(image.Rect(0, 0, 12, 12)))
					case "icon":
						root.Icon("star")
					case "separator":
						root.Separator()
					case "spacer":
						root.Spacer()
					case "button":
						root.Button("abc", Disabled(disabled))
					case "checkbox":
						root.Checkbox("abc", &checked, Disabled(disabled))
					case "radio":
						root.Radio("abc", "yes", &choice, Disabled(disabled))
					case "slider":
						root.Slider("abc", &v, 0, 10, 1, Disabled(disabled))
					case "input":
						root.Input("abc", &value, Disabled(disabled))
					case "textarea":
						root.Textarea("abc", &value, Disabled(disabled))
					}
				}
				r.Build(view)
				switch state {
				case "hover":
					r.route(platformInput{Kind: "motion", X: 2, Y: 2})
					r.Build(view)
					if r.state.hover == nil {
						t.Fatal("no hover")
					}
				case "focus-visible":
					r.route(key("Tab"))
					r.Build(view)
					if !r.state.visible {
						t.Fatal("no keyboard focus")
					}
				}
				data, err := json.MarshalIndent(r.output.Display, "", "  ")
				if err != nil {
					t.Fatal(err)
				}
				assertSnapshot(t, kind+"_"+state, data)
			})
		}
	}
	phase3 := map[string][]string{
		"switch":   {"normal", "hover", "focus-visible", "disabled", "checked"},
		"progress": {"normal", "indeterminate"},
		"tab":      {"normal", "hover", "focus-visible", "disabled", "checked"},
		"number":   {"normal", "hover", "focus-visible", "disabled"},
		"alert":    {"normal", "hover", "focus-visible"},
	}
	for _, kind := range []string{"switch", "progress", "tab", "number", "alert"} {
		for _, state := range phase3[kind] {
			t.Run(kind+"/"+state, func(t *testing.T) {
				r := newRuntime()
				r.setTextEngine(text.NewEngine(catalog))
				r.styles = css.Compile(css.UA(), css.Parse(`switch,progress,tab,input,stepper,alert {width:120px;font-size:16px} switch,tab,input,stepper {height:28px} stepper {width:28px} switch:hover,tab:hover,stepper:hover,alert > button:hover {background:#aaccee} switch:focus-visible,tab:focus-visible,input:focus-visible,alert > button:focus-visible {outline:2px solid red} switch:disabled,tab:disabled,input:disabled {opacity:0.5}`))
				checked := state == "checked"
				selected := ""
				if checked {
					selected = "a"
				}
				disabled := state == "disabled"
				v := 2.5
				view := func(f *Frame) {
					root := f.Root()
					switch kind {
					case "switch":
						root.Switch("abc", &checked, Disabled(disabled))
					case "progress":
						if state == "indeterminate" {
							root.ProgressIndeterminate("abc")
						} else {
							root.Progress("abc", 0.5)
						}
					case "tab":
						root.Tabs().Tab("abc", "a", &selected, Disabled(disabled))
					case "number":
						root.Number("abc", &v, 0, 10, 0.5, Disabled(disabled))
					case "alert":
						root.Alert(AlertError, "Title", "abc", true)
					}
				}
				if state == "indeterminate" {
					// The segment position depends on the frame clock.
					synctest.Test(t, func(t *testing.T) {
						time.Sleep(300 * time.Millisecond)
						r.Build(view)
						data, err := json.MarshalIndent(r.output.Display, "", "  ")
						if err != nil {
							t.Fatal(err)
						}
						assertSnapshot(t, kind+"_"+state, data)
					})
					return
				}
				r.Build(view)
				switch state {
				case "hover":
					x, y := 2.0, 2.0
					if kind == "alert" {
						b := r.committed.children[0].children[2]
						n := resultByID(r.output.Tree, idKey(b.identity))
						x, y = n.Border.X+2, n.Border.Y+2
					}
					r.route(platformInput{Kind: "motion", X: x, Y: y})
					r.Build(view)
					if r.state.hover == nil {
						t.Fatal("no hover")
					}
				case "focus-visible":
					r.route(key("Tab"))
					r.Build(view)
					if !r.state.visible {
						t.Fatal("no keyboard focus")
					}
				}
				data, err := json.MarshalIndent(r.output.Display, "", "  ")
				if err != nil {
					t.Fatal(err)
				}
				assertSnapshot(t, kind+"_"+state, data)
			})
		}
	}
	// Data display controls: each case builds once, then applies its state.
	data := []struct {
		name  string
		view  func(f *Frame)
		state func(t *testing.T, r *runtime, view func(*Frame))
	}{
		{"splitpane_horizontal", splitSnapView(Horizontal), nil},
		{"splitpane_vertical", splitSnapView(Vertical), nil},
		{"splitpane_hover", splitSnapView(Horizontal), func(t *testing.T, r *runtime, view func(*Frame)) {
			snapHover(t, r, view, r.committed.children[0].children[1])
		}},
		{"splitpane_focus-visible", splitSnapView(Horizontal), snapTab},
		{"list_selected", listSnapView(), nil},
		{"list_focus-visible", listSnapView(), snapTab},
		{"virtuallist_scrolled", func(f *Frame) {
			sel := &IndexSelection{}
			sel.Set(26)
			rows := f.Root().VirtualList(100, 20, sel, Inline("width:200px;height:100px"))
			for i := rows.First(); i < rows.Last(); i++ {
				rows.Row(i).Text(fmt.Sprint("row ", i))
			}
		}, func(t *testing.T, r *runtime, view func(*Frame)) {
			id := idKey(r.committed.children[0].identity)
			r.state.scroll = map[string]layout.Size{id: {H: 500}}
			r.Redraw()
			r.Build(view)
			if rows := r.committed.children[0].children[0].children; len(rows) < 2 || rows[1].index != 23 {
				t.Fatalf("rows not scrolled: %d", len(rows))
			}
		}},
		{"tree_expanded", func(f *Frame) {
			sel := &Selection{}
			sel.Set("a/1")
			tree, _ := f.Root().Tree(sel, Inline("width:200px"))
			group, _ := tree.TreeBranch("a", "a", true)
			group.TreeItem("a1", "a/1")
			group.TreeItem("a2", "a/2")
			tree.TreeBranch("b", "b", false)
		}, nil},
		{"table_sorted-ascending", tableSnapView(false), nil},
		{"table_sorted-descending", tableSnapView(true), nil},
		{"table_header-hover", tableSnapView(false), func(t *testing.T, r *runtime, view func(*Frame)) {
			snapHover(t, r, view, r.committed.children[0].children[0].children[0])
		}},
	}
	for _, tc := range data {
		t.Run(tc.name, func(t *testing.T) {
			r := newRuntime()
			r.setTextEngine(text.NewEngine(catalog))
			r.styles = css.Compile(css.UA(), css.Parse(`text {font-size:16px}`))
			r.Build(tc.view)
			r.Build(tc.view)
			if tc.state != nil {
				tc.state(t, r, tc.view)
			}
			out, err := json.MarshalIndent(r.output.Display, "", "  ")
			if err != nil {
				t.Fatal(err)
			}
			assertSnapshot(t, tc.name, out)
		})
	}
	for _, name := range []string{"selection-ltr", "selection-arabic", "preedit"} {
		t.Run("input/"+name, func(t *testing.T) {
			r := newRuntime()
			r.setTextEngine(text.NewEngine(catalog))
			r.styles = css.Compile(css.UA(), css.Parse(`input {width:120px;height:28px;font-size:16px;background:#ddeeff}`))
			value := "abc"
			if name == "selection-arabic" {
				value = "مرحبا"
			}
			view := func(f *Frame) { f.Root().Input("", &value) }
			r.Build(view)
			r.route(key("Tab"))
			r.Build(view)
			s := r.edits[idKey(r.Target(0))]
			if name == "preedit" {
				r.route(platformInput{Kind: "ime-done", IME: edit.IMEBatch{Preedit: "é", Begin: len("é")}})
				r.Build(view)
			} else {
				s.Select(0, len(value))
				r.Redraw()
				r.Build(view)
			}
			data, err := json.MarshalIndent(r.output.Display, "", "  ")
			if err != nil {
				t.Fatal(err)
			}
			assertSnapshot(t, "input_"+name, data)
		})
	}
}
func splitSnapView(o Orientation) func(*Frame) {
	return func(f *Frame) {
		size := 100.0
		a, b, _ := f.Root().SplitPane(o, &size, 0, 1000, Inline("width:300px;height:120px"))
		a.Text("first")
		b.Text("second")
	}
}

func listSnapView() func(*Frame) {
	return func(f *Frame) {
		sel := &Selection{}
		sel.Set("b")
		list, _ := f.Root().List(sel, Inline("width:200px"))
		for _, v := range []string{"a", "b", "c"} {
			list.ListItem(v).Text(v)
		}
	}
}

func tableSnapView(descending bool) func(*Frame) {
	return func(f *Frame) {
		columns := []TableColumn{{Title: "Name", Width: 100, Sortable: true}, {Title: "Size", Sortable: true}}
		sort := &TableSort{Column: 0, Descending: descending}
		t := f.Root().Table(columns, sort, 3, 20, nil, Inline("width:300px;height:120px"))
		for i := t.First(); i < t.Last(); i++ {
			row := t.Row(i)
			row.Cell().Text(fmt.Sprint("file ", i))
			row.Cell().Text(fmt.Sprint(i * 10))
		}
	}
}

// snapHover moves the pointer into e and rebuilds.
func snapHover(t *testing.T, r *runtime, view func(*Frame), e *element) {
	t.Helper()
	b := resultByID(r.output.Tree, idKey(e.identity)).Border
	r.route(platformInput{Kind: "motion", X: b.X + b.W/2, Y: b.Y + b.H/2})
	r.Build(view)
	if r.state.hover == nil {
		t.Fatal("no hover")
	}
}

// snapTab focuses the first stop by keyboard and rebuilds.
func snapTab(t *testing.T, r *runtime, view func(*Frame)) {
	t.Helper()
	r.route(key("Tab"))
	r.Build(view)
	if !r.state.visible {
		t.Fatal("no keyboard focus")
	}
}

func assertSnapshot(t *testing.T, name string, data []byte) {
	t.Helper()
	path := filepath.Join("testdata", "control-display", name+".json")
	if os.Getenv("NEFERGUI_WRITE_SNAPSHOTS") == "1" {
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, append(data, '\n'), 0644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("missing snapshot %s: %v", name, err)
	}
	if !bytes.Equal(bytes.TrimSpace(want), bytes.TrimSpace(data)) {
		t.Fatalf("snapshot %s changed (got %d bytes, want %d): %s", name, len(data), len(want), fmt.Sprintf("first 120: %s", data[:min(len(data), 120)]))
	}
}
