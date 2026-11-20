package ui

import "bnema.dev/nefergui/internal/layout"

// resultIndex maps result IDs to results of one layout tree, built on first
// use and kept until reset. Like resultByID, the first result in tree order
// wins a duplicate ID. The map is reused across trees.
type resultIndex struct {
	m     map[string]*layout.Result
	tree  *layout.Result
	built bool
}

// reset marks the index stale; call it whenever its tree may have changed.
func (x *resultIndex) reset() { x.built = false }

// find returns the result of id in tree, like resultByID(tree, id).
func (x *resultIndex) find(tree *layout.Result, id string) *layout.Result {
	if !x.built || x.tree != tree {
		if x.m == nil {
			x.m = make(map[string]*layout.Result)
		}
		clear(x.m)
		x.add(tree)
		x.tree, x.built = tree, true
	}
	return x.m[id]
}

func (x *resultIndex) add(n *layout.Result) {
	if n == nil {
		return
	}
	if _, ok := x.m[n.ID]; !ok {
		x.m[n.ID] = n
	}
	for _, c := range n.Children {
		x.add(c)
	}
}
