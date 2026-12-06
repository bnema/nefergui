package nefergui_test

import (
	"fmt"
	"log"

	"bnema.dev/nefergui"
)

// ExampleRenderer shows the shape of a client loop. The Wayland side (display
// connection, linux-dmabuf feedback, buffer import, event dispatch) belongs to
// the application, for instance through bnema.dev/neferclient; it is
// elided here. The example needs a GPU and a compositor, so it is compiled but
// not run by go test.
func ExampleRenderer() {
	type model struct{ count int }
	view := func(f *nefergui.Frame, m *model) {
		root := f.Root().Column()
		root.Text("Hello, Wayland!")
		if root.Button("Count", nefergui.Key("count")).Activated() {
			m.count++
		}
		root.Text(fmt.Sprintf("Clicked %d times", m.count))
	}

	// mainDevice and formats come from the compositor's linux-dmabuf feedback.
	var (
		mainDevice uint64
		formats    []nefergui.Format
	)
	r, err := nefergui.NewRenderer(nefergui.RendererConfig{MainDevice: mainDevice, Formats: formats})
	if err != nil {
		log.Fatal(err)
	}
	defer func() { _ = r.Close() }()

	// Forward the surface size, then wire events as they arrive.
	r.Resize(320, 200, 1)
	r.Input(&nefergui.Input{Kind: nefergui.InputPointerMotion, X: 10, Y: 10})

	m := &model{}
	var out nefergui.Output
	// One iteration of the client loop; real clients repeat it forever.
	drawn, err := r.Render(&out, m, view)
	if err != nil {
		log.Fatal(err)
	}
	if drawn {
		// Import out.Planes as a wl_buffer when out.NewBuffer is set, attach
		// it with the Acquire/Release points, commit, and call r.Released
		// when out.ReleaseFD becomes readable.
		_ = out.Buffer
	}
	// Then sleep until a Wayland event, <-r.Wake(), or a short timer when
	// r.Pending() reports a frame waiting for the GPU.
}

// Example_dataDisplay shows the data display controls in one view: a split
// pane, a selectable list, a tree, a virtual list and a sortable table. It
// is compiled but not run by go test.
func Example_dataDisplay() {
	type model struct {
		sidebar  float64
		files    nefergui.Selection
		nodes    nefergui.Selection
		open     bool
		lines    nefergui.IndexSelection
		columns  []nefergui.TableColumn
		sort     nefergui.TableSort
		rows     nefergui.IndexSelection
		rowNames []string
	}
	view := func(f *nefergui.Frame, m *model) {
		left, right, _ := f.Root().SplitPane(nefergui.Horizontal, &m.sidebar, 120, 400)

		list, _ := left.List(&m.files)
		list.ListItem("a.txt").Text("a.txt")

		tree, _ := left.Tree(&m.nodes)
		group, branch := tree.TreeBranch("src", "src", m.open)
		if branch.Toggled() {
			m.open = !m.open
		}
		if m.open {
			group.TreeItem("main.go", "src/main.go")
		}

		var lines nefergui.Rows = right.VirtualList(1_000_000, 20, &m.lines) //nolint:staticcheck // ST1023: the type names what VirtualList returns
		for i := lines.First(); i < lines.Last(); i++ {
			lines.Row(i).Text(fmt.Sprint("line ", i))
		}

		var t nefergui.Table = right.Table(m.columns, &m.sort, len(m.rowNames), 24, &m.rows) //nolint:staticcheck // ST1023: the type names what Table returns
		if t.SortChanged() {
			// Re-sort m.rowNames by m.sort; indexes are not remapped.
			m.rows.Clear()
		}
		for i := t.First(); i < t.Last(); i++ {
			var row nefergui.TableRow = t.Row(i) //nolint:staticcheck // ST1023: the type names what Row returns
			row.Cell().Text(m.rowNames[i])
		}
	}
	m := &model{sidebar: 200, files: nefergui.Selection{Multiple: true}, sort: nefergui.TableSort{Column: -1},
		columns: []nefergui.TableColumn{{Title: "Name", Width: 200, Sortable: true}}}
	_ = view
	_ = m
	_ = nefergui.Vertical
	var _ nefergui.ListEvent
	var _ nefergui.TreeEvent
	var _ nefergui.BranchEvent
}

// Example_selectableText shows the mouse selection loop over a virtual list:
// texts marked with TextOffset, Rows.Press for the gesture, Rows.TextAt for
// the position, Rows.DragScroll near the edges and TextDrag for the state.
// It needs a Renderer, so it is compiled but not run by go test.
func Example_selectableText() {
	type model struct {
		lines []string
		drag  nefergui.TextDrag
	}
	view := func(f *nefergui.Frame, m *model, src nefergui.TextSource) {
		rows := f.Root().VirtualList(len(m.lines), 20, nil, nefergui.NoKeyScroll(true))
		press := rows.Press() // readable before the rows are built
		at := func(h nefergui.TextHit) nefergui.TextPos {
			if m.drag.Cells { // block cursor: both ends are characters
				return nefergui.TextPos{Row: h.Row, Offset: h.Cell}
			}
			return nefergui.TextPos{Row: h.Row, Offset: h.Caret}
		}
		switch {
		case press.Pressed():
			if h, ok := rows.TextAt(press.Pointer()); ok {
				m.drag.Press(src, at(h), press.Clicks())
			}
		case press.Dragging():
			x, y := press.Pointer()
			rows.DragScroll(y)
			if h, ok := rows.TextAt(x, y); ok {
				m.drag.Move(src, at(h))
			}
		}
		if press.Released() { // a click or the end of a drag
			m.drag.Release()
		}
		for i := rows.First(); i < rows.Last(); i++ {
			row := rows.Row(i).Row()
			row.Text(fmt.Sprint(i+1), nefergui.Class("gutter")) // not selectable
			row.Text(m.lines[i], nefergui.TextOffset(0))
		}
	}
	_ = view
}

// textLines gives TextDrag the text of each row.
type textLines []string

func (l textLines) RowText(row int) string {
	if row < 0 || row >= len(l) {
		return ""
	}
	return l[row]
}

// ExampleTextDrag runs a double click on "brave" dragged to the next row:
// the selection grows by whole words.
func ExampleTextDrag() {
	src := textLines{"hello brave world", "next line"}
	var d nefergui.TextDrag
	d.Press(src, nefergui.TextPos{Row: 0, Offset: 8}, 2)
	d.Move(src, nefergui.TextPos{Row: 1, Offset: 2})
	d.Release()
	start, end := d.Range()
	fmt.Println(start, end, d.Unit() == nefergui.TextWord)
	// Output: {0 6} {1 4} true
}
