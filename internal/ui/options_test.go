package ui

import (
	"slices"
	"testing"
)

func TestApplyOptionConstructors(t *testing.T) {
	open := false
	cases := []struct {
		name  string
		opt   any
		check func(*element) bool
	}{
		{"Key", Key("k"), func(e *element) bool { return e.hasKey && e.key == "k" }},
		{"ID", ID("i"), func(e *element) bool { return e.id == "i" }},
		{"Class", Class("c"), func(e *element) bool { return slices.Equal(e.classes, []string{"c"}) }},
		{"Inline", Inline("color: red"), func(e *element) bool { return e.inline != nil }},
		{"Tooltip", Tooltip("t"), func(e *element) bool { return e.tooltip == "t" }},
		{"Disabled", Disabled(true), func(e *element) bool { return e.disabled }},
		{"Focusable", Focusable(true), func(e *element) bool { return e.focusable }},
		{"NoKeyScroll", NoKeyScroll(true), func(e *element) bool { return e.noKeyScroll }},
		{"Level", Level(4), func(e *element) bool { return e.level == 4 }},
		{"Placeholder", Placeholder("p"), func(e *element) bool { return e.placeholder == "p" }},
		{"Password", Password(true), func(e *element) bool { return e.password }},
		{"Open", Open(&open), func(e *element) bool { return true }},
	}
	for _, c := range cases {
		e := &element{}
		applyOption(e, c.opt)
		if !c.check(e) {
			t.Errorf("%s: not applied: %+v", c.name, e)
		}
	}
}

func TestApplyOptionRejectsForeignTypes(t *testing.T) {
	type wrapped struct{ ButtonOption }
	for name, o := range map[string]any{"nil": nil, "embedded": wrapped{Key("k")}} {
		func() {
			defer func() {
				if r := recover(); r != "nefergui: unsupported option type" {
					t.Errorf("%s: recovered %v", name, r)
				}
			}()
			applyOption(&element{}, o)
		}()
	}
}
