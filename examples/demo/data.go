package main

import (
	"cmp"
	"fmt"
	"slices"
	"time"

	"bnema.dev/nefergui"
)

// dataRows is the number of generated rows on the Data page.
const dataRows = 10_000

// dataLabel is built once, so the page bar allocates nothing per frame.
var dataLabel = fmt.Sprintf("%d generated rows", dataRows)

// dataSet holds the Data page rows. The rows are generated once; sorting only
// reorders Order, a permutation of row indexes, so no frame allocates data.
type dataSet struct {
	Names, Sizes, Dates []string // display text per row
	size, modified      []int64  // sort keys per row
	Order               []int    // display position → row index
	Columns             []nefergui.TableColumn
	Sort                nefergui.TableSort
	Selected            nefergui.IndexSelection // display positions
}

// newDataSet generates n deterministic rows.
func newDataSet(n int) dataSet {
	d := dataSet{
		Names: make([]string, n), Sizes: make([]string, n), Dates: make([]string, n),
		size: make([]int64, n), modified: make([]int64, n), Order: make([]int, n),
		Columns: []nefergui.TableColumn{
			{Title: "Name", Width: 280, MinWidth: 120, Sortable: true},
			{Title: "Size", Width: 120, MinWidth: 80, Sortable: true},
			{Title: "Modified", MinWidth: 120, Sortable: true},
		},
		Sort:     nefergui.TableSort{Column: -1},
		Selected: nefergui.IndexSelection{Multiple: true},
	}
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).Unix()
	exts := [...]string{"txt", "md", "go", "png", "csv"}
	for i := range n {
		// A multiplicative hash spreads sizes and dates.
		h := int64(uint32(i*2654435761) >> 4)
		d.Names[i] = fmt.Sprintf("file-%05d.%s", i, exts[i%len(exts)])
		d.size[i] = h % 50_000_000
		d.Sizes[i] = formatSize(d.size[i])
		d.modified[i] = base + h%(300*24*3600)
		d.Dates[i] = time.Unix(d.modified[i], 0).UTC().Format("2006-01-02 15:04")
		d.Order[i] = i
	}
	return d
}

func formatSize(b int64) string {
	switch {
	case b >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(b)/(1<<20))
	case b >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(b)/(1<<10))
	}
	return fmt.Sprintf("%d B", b)
}

// sortRows reorders Order by d.Sort; ties keep row index order.
func (d *dataSet) sortRows() {
	col, desc := d.Sort.Column, d.Sort.Descending
	slices.SortFunc(d.Order, func(a, b int) int {
		c := 0
		switch col {
		case 0:
			c = cmp.Compare(d.Names[a], d.Names[b])
		case 1:
			c = cmp.Compare(d.size[a], d.size[b])
		case 2:
			c = cmp.Compare(d.modified[a], d.modified[b])
		}
		if desc {
			c = -c
		}
		if c == 0 {
			c = cmp.Compare(a, b)
		}
		return c
	})
}

func dataPage(parent nefergui.Node, m *Model) {
	d := &m.Data
	pane := parent.Column(nefergui.Class("data-pane"))
	bar := pane.Row(nefergui.Class("pane-bar"))
	bar.Text("Files", nefergui.Class("document-title"))
	bar.Spacer(nefergui.Class("stretch"))
	bar.Text(dataLabel, nefergui.Class("hint"))
	t := pane.Table(d.Columns, &d.Sort, len(d.Order), 28, &d.Selected, nefergui.Key("data-table"), nefergui.Class("data-table"))
	// Resolve an activation against the order it was made in, before a sort.
	if pos, ok := t.Activated(); ok && pos >= 0 && pos < len(d.Order) {
		m.Status = "Opened " + d.Names[d.Order[pos]]
	}
	if t.SortChanged() {
		d.sortRows()
		d.Selected.Clear() // selection holds display positions
	}
	for i := t.First(); i < t.Last(); i++ {
		r := d.Order[i]
		row := t.Row(i)
		row.Cell().Text(d.Names[r])
		row.Cell(nefergui.Class("num")).Text(d.Sizes[r])
		row.Cell().Text(d.Dates[r])
	}
}
