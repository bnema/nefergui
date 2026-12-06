//go:build nefergui_debug

package ui

import (
	"strings"
	"testing"
)

func TestNodeRectOutsideStackDiagnostic(t *testing.T) {
	r := newRuntime()
	var diags []string
	r.Build(func(f *Frame) {
		root := f.Root()
		root.Box(Key("bad")).Rect(1, 2, 3, 4)
		root.Stack().Box(Key("ok")).Rect(1, 2, 3, 4)
		diags = f.Diagnostics()
	})
	if len(diags) != 1 || !strings.Contains(diags[0], "not a Stack") {
		t.Fatalf("diagnostics %q", diags)
	}
}

func TestFocusableIgnoredDiagnostic(t *testing.T) {
	for _, tt := range []struct {
		name string
		view func(root Node)
		want string // "" for no diagnostic
	}{
		{"pressable", func(root Node) { root.Pressable(Focusable(true)) }, ""},
		{"split pane", func(root Node) {
			size := 10.0
			root.SplitPane(Horizontal, &size, 0, 100, Focusable(false))
		}, ""},
		{"raw splitpane", func(root Node) { root.Element("splitpane", Focusable(false)) }, "Focusable ignored on splitpane"},
		{"virtual list", func(root Node) { root.VirtualList(1, 20, nil, Focusable(false)) }, "Focusable ignored on virtuallist"},
		{"column", func(root Node) { root.Column(Focusable(true)) }, "Focusable ignored on column"},
		{"layer", func(root Node) { root.frame.Layer(Focusable(true)) }, "Focusable ignored on layer"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRuntime()
			var diags []string
			r.Build(func(f *Frame) {
				tt.view(f.Root())
				diags = f.Diagnostics()
			})
			if tt.want == "" {
				if len(diags) != 0 {
					t.Fatalf("diagnostics %q, want none", diags)
				}
				return
			}
			if len(diags) != 1 || diags[0] != tt.want {
				t.Fatalf("diagnostics %q, want %q", diags, tt.want)
			}
		})
	}
}

func TestFocusableIgnoredOnRoot(t *testing.T) {
	r := newRuntime()
	var diags []string
	r.Build(func(f *Frame) {
		f.Root(Focusable(true))
		diags = f.Diagnostics()
	})
	if len(diags) != 1 || diags[0] != "Focusable ignored on the root" {
		t.Fatalf("diagnostics %q", diags)
	}
}
