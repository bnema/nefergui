package ui

import "bnema.dev/nefergui/internal/css"

// ContainerOption, ButtonOption and EditOption are separate option families.
type ContainerOption interface{ container(*element) }
type ButtonOption interface{ button(*element) }
type EditOption interface{ edit(*element) }

// ValueOption accepts CSS options and Disabled for pointer-backed controls.
type ValueOption interface{ valueOption(*element) }

// CommonOption is the concrete type of Key, ID, Class, Inline and
// RequestFocus; it belongs to every option family. It is exported only so the
// root facade can return it.
// Options are plain data applied through applyOption's type switch rather
// than dynamic calls, so passing them to a control does not heap-allocate;
// Inline still parses its CSS on every call.
type CommonOption struct {
	kind commonKind
	b    bool
	s    string
}

type commonKind uint8

const (
	optKey commonKind = iota
	optID
	optClass
	optInline
	optRequestFocus
)

func (o CommonOption) apply(e *element) {
	switch o.kind {
	case optKey:
		e.key, e.hasKey = o.s, true
	case optID:
		e.id = o.s
	case optClass:
		e.classes = append(e.classes, o.s)
	case optInline:
		e.inline, _ = css.ParseInline(o.s)
	case optRequestFocus:
		e.requestFocus = o.b
	}
}
func (CommonOption) container(*element)   {}
func (CommonOption) button(*element)      {}
func (CommonOption) edit(*element)        {}
func (CommonOption) valueOption(*element) {}
func Key(key string) CommonOption         { return CommonOption{kind: optKey, s: key} }
func ID(id string) CommonOption           { return CommonOption{kind: optID, s: id} }
func Class(class string) CommonOption     { return CommonOption{kind: optClass, s: class} }
func Inline(src string) CommonOption      { return CommonOption{kind: optInline, s: src} }

// RequestFocus(true) asks for the focus once: after the frame commits, the
// element takes it, with :focus-visible, if it is laid out and focusable.
func RequestFocus(v bool) CommonOption                  { return CommonOption{kind: optRequestFocus, b: v} }
func (CommonOption) press(*element)                     {}
func applyContainer(e *element, opts []ContainerOption) { applyOptions(e, opts) }

func applyOptions[O any](e *element, opts []O) {
	for _, o := range opts {
		applyOption(e, o)
	}
}

// applyOption applies any option to e. The marker methods only seal the
// families at compile time; applying through a concrete type switch keeps
// escape analysis precise, so boxed option values stay on the caller's stack.
// Options must never be retained: copy fields out. Options must be the
// package's own values; any other type, even one embedding an option family
// interface, panics.
func applyOption(e *element, o any) {
	switch o := o.(type) {
	case CommonOption:
		o.apply(e)
	case TooltipOption:
		e.tooltip = o.text
	case DisabledOption:
		e.disabled = o.disabled
	case FocusableOption:
		e.focusable = o.focusable
	case TextOffsetOption:
		e.textBase, e.hasTextBase = o.base, true
	case NoKeyScrollOption:
		e.noKeyScroll = o.off
	case BlocksOption:
		e.blocks = o.blocks
	case PinnedOption:
		e.pinned = o.pinned
	case headingLevel:
		e.level = int(o)
	case editOnly:
		e.placeholder = o.placeholder
	case passwordOption:
		e.password = bool(o)
	case OpenOption:
		// Read by menuTrigger and ContextMenu, not stored on the element.
	default:
		// Covers nil and foreign types that embed a family interface. A
		// constant message keeps o from escaping.
		panic("nefergui: unsupported option type")
	}
}

// PinnedOption is the concrete type of Pinned. Exported only so the root
// facade can return it.
type PinnedOption struct{ pinned bool }

func (PinnedOption) container(*element) {}

// Pinned(true) on the first child of a VirtualList row keeps it in place
// while the list scrolls horizontally.
func Pinned(v bool) PinnedOption { return PinnedOption{v} }

// DisabledOption is the concrete type of Disabled. It applies to every
// interactive control (buttons, value controls and editors) but not to
// containers or headings. Exported only so the root facade can return it.
type DisabledOption struct{ disabled bool }

func (DisabledOption) button(*element)      {}
func (DisabledOption) edit(*element)        {}
func (DisabledOption) valueOption(*element) {}
func (DisabledOption) press(*element)       {}

// Disabled blocks focus and interaction on an interactive control.
func Disabled(v bool) DisabledOption { return DisabledOption{v} }

// HeadingOption accepts common CSS options and Level, but not control options.
type HeadingOption interface{ heading(*element) }

func (CommonOption) heading(*element) {}

type headingLevel int

func (headingLevel) heading(*element) {}

// Level sets the accessibility heading level (1 through 6).
func Level(level int) HeadingOption {
	if level < 1 || level > 6 {
		panic("nefergui: heading level must be between 1 and 6")
	}
	return headingLevel(level)
}

type editOnly struct{ placeholder string }

func (editOnly) edit(*element)        {}
func Placeholder(v string) EditOption { return editOnly{v} }

type passwordOption bool

func (passwordOption) edit(*element) {}
func Password(v bool) EditOption     { return passwordOption(v) }

// PressOption accepts common CSS options, Disabled and Focusable.
type PressOption interface{ press(*element) }

// FocusableOption is the concrete type of Focusable. Exported only so the
// root facade can return it.
type FocusableOption struct{ focusable bool }

func (FocusableOption) press(*element)     {}
func (FocusableOption) container(*element) {}

// Focusable makes a pressable container reachable by keyboard traversal. On
// a SplitPane, Focusable(false) takes its splitter out of the focus: no Tab
// stop, and a press does not move the focus. Other containers ignore it.
func Focusable(v bool) FocusableOption { return FocusableOption{v} }

// NoKeyScrollOption is the concrete type of NoKeyScroll. Exported only so the
// root facade can return it.
type NoKeyScrollOption struct{ off bool }

func (NoKeyScrollOption) container(*element) {}

// NoKeyScroll(true) stops navigation keys from scrolling a scroll container
// (Scroll, VirtualList, Table, overflow auto or scroll): with the focus inside
// it, or the pointer over it, they are left unconsumed and no outer scroller
// takes them. Wheel and scrollbar scrolling still work. It does not stop
// controls that consume keys first: a list with a selection turns
// up/down/page/home/end into selection moves, and Space on a focused
// activatable element activates it.
func NoKeyScroll(v bool) NoKeyScrollOption { return NoKeyScrollOption{v} }

// TextOffsetOption is the concrete type of TextOffset. Exported only so the
// root facade can return it.
type TextOffsetOption struct{ base int }

func (TextOffsetOption) container(*element) {}

// TextOffset marks a Text or Spans as selectable: its byte 0 is byte base of
// its logical line. TextAt sees only marked texts. Other nodes ignore it,
// with a diagnostic in debug builds.
func TextOffset(base int) TextOffsetOption { return TextOffsetOption{base} }

// MenuOption accepts common CSS options, Disabled and Open for menu triggers.
type MenuOption interface{ menu(*element) }

// ItemOption accepts common CSS options and Disabled for menu items.
type ItemOption interface{ item(*element) }

func (CommonOption) menu(*element)   {}
func (CommonOption) item(*element)   {}
func (DisabledOption) menu(*element) {}
func (DisabledOption) item(*element) {}

// OpenOption is the concrete type of Open. Exported only so the root facade
// can return it. The padding field keeps it from being pointer-shaped: a
// lone pointer would be stored directly in the interface word, and escape
// analysis would then confuse the retained *bool with the boxed values of
// the other options in the same slice, moving them all to the heap.
type OpenOption struct {
	p *bool
	_ bool
}

func (OpenOption) menu(*element) {}

// Open hands the open state of a menu to the application: the menu reads *p
// every frame and writes it back when it opens or closes itself.
func Open(p *bool) OpenOption { return OpenOption{p: p} }
