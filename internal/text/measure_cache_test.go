package text

import (
	"fmt"
	"math"
	"testing"

	"github.com/go-text/typesetting/font"
	ot "github.com/go-text/typesetting/font/opentype"
)

func TestMeasureCacheHitsKeysAndEviction(t *testing.T) {
	e := NewEngine(fixture(t))
	r := Request{Families: []string{"Noto Sans"}, Size: 16}
	first, err := e.Measure("Bonjour Ada", r, 0)
	if err != nil {
		t.Fatal(err)
	}
	allocs := testing.AllocsPerRun(5, func() {
		if _, err := e.Measure("Bonjour Ada", r, 0); err != nil {
			panic(err)
		}
	})
	if allocs > 1 {
		t.Fatalf("cached Measure allocates %.0f times", allocs)
	}
	// Any request field, the text or the width must miss.
	for name, other := range map[string]func() (Layout, error){
		"size": func() (Layout, error) { return e.Measure("Bonjour Ada", Request{Families: r.Families, Size: 20}, 0) },
		"family": func() (Layout, error) {
			return e.Measure("Bonjour Ada", Request{Families: []string{"serif"}, Size: 16}, 0)
		},
		"weight": func() (Layout, error) {
			return e.Measure("Bonjour Ada", Request{Families: r.Families, Size: 16, Weight: 700}, 0)
		},
		"width": func() (Layout, error) { return e.Measure("Bonjour Ada", r, 40) },
		"text":  func() (Layout, error) { return e.Measure("Bonjour", r, 0) },
	} {
		l, err := other()
		if err != nil {
			t.Fatal(name, err)
		}
		if l.Width == first.Width && len(l.Lines) == len(first.Lines) && name != "family" && name != "weight" {
			t.Errorf("%s: expected a different measurement", name)
		}
	}
	if n := len(e.cache.entries); n != 6 {
		t.Fatalf("entries=%d, want 6", n)
	}
	// Entries unused for two frames are evicted; used ones stay.
	e.EndFrame()
	if _, err := e.Measure("Bonjour Ada", r, 0); err != nil {
		t.Fatal(err)
	}
	e.EndFrame()
	e.EndFrame()
	if n := len(e.cache.entries); n != 1 {
		t.Fatalf("after eviction entries=%d, want 1", n)
	}
	// Evicted entries are recycled with a fresh family list and layout.
	if n := len(e.cache.free); n != 5 {
		t.Fatalf("free=%d, want 5", n)
	}
	serif := Request{Families: []string{"serif", "sans"}, Size: 16, Variations: []font.Variation{{Tag: ot.MustNewTag("wght"), Value: 500}}}
	l, err := e.Measure("recycled", serif, 0)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(e.cache.free); n != 4 {
		t.Fatalf("put did not take a recycled entry: free=%d, want 4", n)
	}
	// The hit verifies the entry's families and variations were replaced, not
	// kept stale.
	if hit, ok := e.cache.get("recycled", serif, 0); !ok || hit.Width != l.Width {
		t.Fatalf("recycled entry missed: %+v %v", hit, ok)
	}
}

func TestMeasureCacheBound(t *testing.T) {
	e := NewEngine(fixture(t))
	r := Request{Families: []string{"Noto Sans"}, Size: 16}
	for i := 0; i < maxMeasureEntries+10; i++ {
		if _, err := e.Measure(fmt.Sprint(i), r, 0); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(e.cache.entries); n != maxMeasureEntries {
		t.Fatalf("entries=%d, want bound %d", n, maxMeasureEntries)
	}
	cached, err := e.Measure("0", r, 0)
	if err != nil || len(cached.Lines) == 0 || len(cached.Lines[0].Runs) == 0 || len(cached.Lines[0].Runs[0].Glyphs) == 0 {
		t.Fatalf("measure: %+v %v", cached, err)
	}
}

// TestMeasureLineHeight checks that a set line height spaces lines, is part
// of the cache key, and that invalid values are rejected.
func TestMeasureLineHeight(t *testing.T) {
	e := NewEngine(fixture(t))
	r := Request{Families: []string{"Noto Sans"}, Size: 16}
	natural, err := e.Measure("a\nb", r, 0)
	if err != nil {
		t.Fatal(err)
	}
	set := r
	set.LineHeight, set.SetLineHeight = 30, true
	spaced, err := e.Measure("a\nb", set, 0)
	if err != nil {
		t.Fatal(err)
	}
	if spaced.Height != 60 || spaced.Lines[1].Height != 30 {
		t.Fatalf("spaced height %v, line %v; want 60 and 30", spaced.Height, spaced.Lines[1].Height)
	}
	again, _ := e.Measure("a\nb", r, 0)
	if again.Height != natural.Height {
		t.Fatalf("natural measure changed to %v after a spaced one", again.Height)
	}
	zero := r
	zero.SetLineHeight = true
	if z, err := e.Measure("a\nb", zero, 0); err != nil || z.Height != 0 {
		t.Fatalf("line-height 0: height %v, err %v; want 0", z.Height, err)
	}
	for _, h := range []float64{math.NaN(), math.Inf(1), -1} {
		bad := r
		bad.LineHeight, bad.SetLineHeight = h, true
		if _, err := e.Measure("a", bad, 0); err == nil {
			t.Errorf("line height %v accepted", h)
		}
	}
}
