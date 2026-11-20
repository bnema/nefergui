package ui

import (
	"strconv"
	"strings"
	"testing"
)

type indexedHarness struct {
	r           *runtime
	start, rows int
	key         bool
	diagnostics []string
}

func (h *indexedHarness) view(f *Frame) {
	col := f.Root().Column()
	col.Box() // positional sibling
	col.Box(Key("k"))
	for i := h.start; i < h.start+h.rows; i++ {
		var options []ContainerOption
		if h.key {
			options = []ContainerOption{Key("author")}
		}
		childIndexed(col, "box", "", i, options)
	}
	h.diagnostics = f.Diagnostics()
}

func (h *indexedHarness) build() { h.r.Redraw(); h.r.Build(h.view) }

// indexed returns the identities of the indexed children by data index.
func (h *indexedHarness) indexed() map[int]*identity {
	out := map[int]*identity{}
	for _, c := range h.r.committed.children[0].children[2:] {
		out[c.identity.position] = c.identity
	}
	return out
}

func TestIndexedIdentityKeptWhenRangeShifts(t *testing.T) {
	for _, shift := range []int{1, 50} {
		h := &indexedHarness{r: newRuntime(), start: 100, rows: 60}
		h.build()
		before := h.indexed()
		h.start += shift
		h.build()
		after := h.indexed()
		if len(after) != h.rows {
			t.Fatalf("shift %d: %d rows", shift, len(after))
		}
		kept := 0
		for i, id := range after {
			if !id.indexed || id.position != i {
				t.Fatalf("shift %d: identity %+v for index %d", shift, id, i)
			}
			if old, ok := before[i]; ok {
				if old != id {
					t.Fatalf("shift %d: index %d identity not reused", shift, i)
				}
				kept++
			}
		}
		if kept != h.rows-shift {
			t.Fatalf("shift %d: kept %d", shift, kept)
		}
	}
}

func TestIndexedIdentityPath(t *testing.T) {
	h := &indexedHarness{r: newRuntime(), start: 0, rows: 1}
	h.build()
	children := h.r.committed.children[0].children
	positional, keyed, indexed := idKey(children[0].identity), idKey(children[1].identity), idKey(children[2].identity)
	if !strings.HasSuffix(indexed, "/n0") {
		t.Fatalf("indexed path %q", indexed)
	}
	if positional == indexed || keyed == indexed || positional == keyed {
		t.Fatalf("paths collide: %q %q %q", positional, keyed, indexed)
	}
	if children[2].identity.same(children[0].identity) {
		t.Fatal("indexed same as positional")
	}
}

func TestIndexedIgnoresAuthorKey(t *testing.T) {
	h := &indexedHarness{r: newRuntime(), start: 3, rows: 1, key: true}
	h.build()
	id := h.r.committed.children[0].children[2].identity
	if !id.indexed || id.explicit || id.position != 3 {
		t.Fatalf("identity %+v", id)
	}
	if debugDiagnostics != (len(h.diagnostics) == 1 && strings.Contains(h.diagnostics[0], "ignored on indexed")) {
		t.Fatalf("diagnostics %q", h.diagnostics)
	}
}

func TestIndexedSteadyFrameAllocations(t *testing.T) {
	measure := func(indexed bool) float64 {
		r := newRuntime()
		r.width, r.height = 640, 480
		view := func(f *Frame) {
			col := f.Root().Column()
			for i := 0; i < 64; i++ {
				if indexed {
					childIndexed(col, "box", "", 1000+i, nil)
				} else {
					col.Box()
				}
			}
		}
		r.Build(view)
		return testing.AllocsPerRun(20, func() { r.Redraw(); r.Build(view) })
	}
	if plain, indexed := measure(false), measure(true); indexed > plain {
		t.Fatalf("indexed added allocations: %v vs %v", indexed, plain)
	}
}

// BenchmarkIndexedShift rebuilds 2000 indexed rows whose range shifts by
// shift rows every frame, alternating back and forth.
func BenchmarkIndexedShift(b *testing.B) {
	for _, shift := range []int{1, 50} {
		b.Run(strconv.Itoa(shift), func(b *testing.B) {
			h := &indexedHarness{r: newRuntime(), rows: 2000}
			h.build()
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				h.start = shift * (i % 2)
				h.build()
			}
		})
	}
}
