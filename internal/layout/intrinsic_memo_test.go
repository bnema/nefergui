package layout

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"bnema.dev/nefergui/internal/css"
	"bnema.dev/nefergui/internal/text"
)

// memoTree nests auto-height flex rows and columns with padding around
// width-dependent leaves, so containers are measured at several widths.
func memoTree() *Node {
	leaf := func(i int) *Node {
		n := node(fmt.Sprint("leaf", i), Text, css.Style{Display: css.KeywordBlock})
		n.Measure = func(w float64) (Size, []text.Line, error) {
			lines := 1 + float64(int(40*float64(i+1))/int(max(w, 1)))
			return Size{W: min(w, 40*float64(i+1)), H: 10 * lines}, nil, nil
		}
		return n
	}
	pad := css.Style{Display: css.KeywordFlex, FlexDirection: css.KeywordColumn}
	pad.Padding = css.LengthSides{Top: px(3), Right: px(7), Bottom: px(3), Left: px(5)}
	row := css.Style{Display: css.KeywordFlex, ColumnGap: px(4), FlexShrink: 1}
	var build func(depth, i int) *Node
	build = func(depth, i int) *Node {
		if depth == 0 {
			return leaf(i)
		}
		s := pad
		if depth%2 == 0 {
			s = row
		}
		// The plain column wraps a subtree measured again at the same width.
		plain := css.Style{Display: css.KeywordFlex, FlexDirection: css.KeywordColumn}
		inner := node(fmt.Sprint("w", depth, "-", i), Column, plain, build(depth-1, i))
		return node(fmt.Sprint("n", depth, "-", i), Column, s, inner, build(depth-1, i+1), leaf(i+2))
	}
	return build(6, 0)
}

func TestIntrinsicMemoMatchesUnmemoized(t *testing.T) {
	root := memoTree()
	run := func(off bool) []byte {
		arena := &Arena{memoOff: off}
		out, err := Layout(root, Options{Width: 300, Height: 500, Arena: arena})
		if err != nil {
			t.Fatal(err)
		}
		if !off && arena.memoHits == 0 {
			t.Fatal("the memo never hit")
		}
		data, err := json.Marshal(out)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	if memo, plain := run(false), run(true); string(memo) != string(plain) {
		t.Fatal("memoized layout differs from the unmemoized one")
	}
}

// A subtree first measured shallow and reached again deep still reports
// ErrDepth: memo results are reused only at no greater depth.
func TestIntrinsicMemoKeepsDepthLimit(t *testing.T) {
	col := css.Style{Display: css.KeywordFlex, FlexDirection: css.KeywordColumn}
	shared := node("leaf", Box, css.Style{Display: css.KeywordBlock})
	for i := 0; i < 20; i++ {
		shared = node("s", Column, col, shared)
	}
	deep := shared
	for i := 0; i < 240; i++ {
		deep = node("d", Column, col, deep)
	}
	root := node("root", Column, col, shared, deep)
	if _, err := Natural(root, Options{Width: 100, Height: 100}); !errors.Is(err, ErrDepth) {
		t.Fatalf("Natural: %v, want ErrDepth", err)
	}
	if _, err := Layout(root, Options{Width: 100, Height: 100}); !errors.Is(err, ErrDepth) {
		t.Fatalf("Layout: %v, want ErrDepth", err)
	}
}
