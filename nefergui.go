// Package nefergui is a pure-Go immediate-mode GUI renderer styled with a
// bounded CSS dialect (see docs/css.md). It draws with Vulkan into DMA-BUF
// buffers and imports no Wayland library: the application owns the Wayland
// client (for example with bnema.dev/neferclient) and feeds events to a
// Renderer.
//
// A view function builds each frame from a Frame; Frame and its Node handles
// are valid only during that call. Key identifies a child among its siblings
// across frames; without a key, position and type determine identity. ID is
// CSS metadata, not frame identity.
//
// The frame tree, controls, editors and input routing are implemented in
// internal/ui; this package is the public facade and re-exports those types.
//
// Builds support CGO_ENABLED=0. At runtime NeferGUI requires libvulkan.so.1 and
// a GPU with DMA-BUF export and DRM syncobj timelines. See docs/runtime.md and
// docs/troubleshooting.md.
package nefergui

import "bnema.dev/nefergui/internal/ui"

// Frame is valid only during one call to the view function. Root builds the
// application element; Layer adds an overlay plane above it; Dialog adds a
// modal dialog above everything built so far; Diagnostics reports identity
// problems in debug builds.
// Alias methods are listed by go doc bnema.dev/nefergui/internal/ui.Frame.
type Frame = ui.Frame

// Node is an ephemeral handle into the current frame. Do not retain it between
// frames. Container methods (Box, Row, Column, Stack, Scroll, Header, Nav,
// Main, Section, Aside, Footer, Element, Pressable, Tabs, TabPanel, SplitPane,
// List, ListItem, Tree, TreeBranch) return child nodes; VirtualList returns
// Rows and Table returns a Table, which build their visible rows; Rect,
// Anchor and AnchorPoint position a node in a Stack or Layer; control methods
// (Button, Checkbox, Radio, Switch, Slider, Number, Select, Input, Textarea,
// Tab, Progress, ProgressIndeterminate, Alert, Text, Heading, Image, Icon,
// Separator, Spacer, TreeItem) declare controls; MenuButton and ContextMenu
// return a Menu while it is open. Interactive controls return event snapshots.
// Alias methods are listed by go doc bnema.dev/nefergui/internal/ui.Node.
type Node = ui.Node

// ButtonEvent is an immutable snapshot queried with Activated.
// Alias methods are listed by go doc bnema.dev/nefergui/internal/ui.ButtonEvent.
type ButtonEvent = ui.ButtonEvent

// EditEvent is an immutable snapshot queried with Changed and Submitted.
// Alias methods are listed by go doc bnema.dev/nefergui/internal/ui.EditEvent.
type EditEvent = ui.EditEvent

// PressEvent is an immutable snapshot of a Pressable container: Activated,
// DoubleActivated, Pressed, Clicks, Modifiers, SecondaryPressed, Hovered,
// Held, Dragging, DragEnded, Pointer and Origin.
// Alias methods are listed by go doc bnema.dev/nefergui/internal/ui.PressEvent.
type PressEvent = ui.PressEvent

// LayerEvent is an immutable snapshot of a Frame.Layer queried with Dismissed.
// Alias methods are listed by go doc bnema.dev/nefergui/internal/ui.LayerEvent.
type LayerEvent = ui.LayerEvent

// Menu is a frame-scoped handle to an open menu panel: Item, Submenu and
// Separator add its entries. Do not retain it between frames.
// Alias methods are listed by go doc bnema.dev/nefergui/internal/ui.Menu.
type Menu = ui.Menu

// ItemEvent is an immutable snapshot of a menu item queried with Activated.
type ItemEvent = ui.ItemEvent

// Side selects where Anchor and AnchorPoint place a node.
type Side = ui.Side

const (
	SideBelow = ui.SideBelow
	SideAbove = ui.SideAbove
	SideRight = ui.SideRight
	SideLeft  = ui.SideLeft
)

// ChangeEvent is an immutable snapshot queried with Changed.
// Alias methods are listed by go doc bnema.dev/nefergui/internal/ui.ChangeEvent.
type ChangeEvent = ui.ChangeEvent

// Span colors part of a Spans text; see Node.Spans.
type Span = ui.Span

// AlertKind selects an Alert's kind class (info, success, warning, error) and
// role. An unknown kind is AlertInfo.
type AlertKind = ui.AlertKind

const (
	AlertInfo    = ui.AlertInfo
	AlertSuccess = ui.AlertSuccess
	AlertWarning = ui.AlertWarning
	AlertError   = ui.AlertError
)

// AlertEvent is an immutable snapshot queried with Dismissed.
// Alias methods are listed by go doc bnema.dev/nefergui/internal/ui.AlertEvent.
type AlertEvent = ui.AlertEvent

// Orientation is the main axis of a SplitPane: Horizontal places the panes
// side by side, Vertical stacks them.
type Orientation = ui.Orientation

const (
	Horizontal = ui.Horizontal
	Vertical   = ui.Vertical
)

// Selection is an app-owned set of selected string values with an anchor and
// a lead, used by List and Tree. The zero value is an empty single-selection;
// set Multiple for multi-selection.
// Alias methods are listed by go doc bnema.dev/nefergui/internal/ui.Selection.
type Selection = ui.Selection

// IndexSelection is an app-owned set of selected row indexes, stored as
// ranges, used by VirtualList and Table. The zero value is an empty
// single-selection; set Multiple for multi-selection.
// Alias methods are listed by go doc bnema.dev/nefergui/internal/ui.IndexSelection.
type IndexSelection = ui.IndexSelection

// ListEvent is an immutable snapshot queried with Changed and Activated.
type ListEvent = ui.ListEvent

// TreeEvent is an immutable snapshot queried with Changed and Activated.
type TreeEvent = ui.TreeEvent

// BranchEvent is an immutable snapshot of a TreeBranch queried with Toggled.
type BranchEvent = ui.BranchEvent

// Rows is the frame-scoped row range of a VirtualList: First, Last, Row,
// Focused, Changed, Activated, Press (the gesture started on its rows),
// TextAt and DragScroll. Do not retain it between frames.
// Alias methods are listed by go doc bnema.dev/nefergui/internal/ui.Rows.
type Rows = ui.Rows

// KeyPress is a key press nothing consumed, reported by Frame.Keys for app
// shortcuts.
type KeyPress = ui.KeyPress

// ScrollLineStep is the distance in logical pixels one arrow key scrolls;
// use it for app scroll keys (j/k) so they match the arrows.
const ScrollLineStep = ui.ScrollLineStep

// Table is the frame-scoped handle of a Table: First, Last, Row, Changed,
// Activated, SortChanged and Resized. Do not retain it between frames.
// Alias methods are listed by go doc bnema.dev/nefergui/internal/ui.Table.
type Table = ui.Table

// TableRow is one built Table row; Cell adds its next cell.
type TableRow = ui.TableRow

// TableColumn describes a Table column: title, width, minimum width and
// whether its header sorts.
type TableColumn = ui.TableColumn

// TableSort is the app-owned sort state of a Table; Column −1 is unsorted.
type TableSort = ui.TableSort

// Option families are sealed: ContainerOption, ButtonOption, EditOption,
// ValueOption, HeadingOption, PressOption, MenuOption and ItemOption accept the common CSS options (Key, ID,
// Class, Inline) plus the control-specific options listed on each function.
type (
	ContainerOption = ui.ContainerOption
	ButtonOption    = ui.ButtonOption
	EditOption      = ui.EditOption
	ValueOption     = ui.ValueOption
	HeadingOption   = ui.HeadingOption
	PressOption     = ui.PressOption
	MenuOption      = ui.MenuOption
	ItemOption      = ui.ItemOption
)

// These are the concrete internal option types, aliased so the constructors
// below can return them without a second implementation.
type (
	commonOption      = ui.CommonOption
	disabledOption    = ui.DisabledOption
	focusableOption   = ui.FocusableOption
	noKeyScrollOption = ui.NoKeyScrollOption
	textOffsetOption  = ui.TextOffsetOption
	pinnedOption      = ui.PinnedOption
	blocksOption      = ui.BlocksOption
	openOption        = ui.OpenOption
	tooltipOption     = ui.TooltipOption
)

// Key identifies an element among its siblings across frames.
func Key(key string) commonOption { return ui.Key(key) }

// ID sets the CSS ID; it does not affect frame identity.
func ID(id string) commonOption { return ui.ID(id) }

// Class adds a CSS class.
func Class(class string) commonOption { return ui.Class(class) }

// Inline applies inline CSS declarations. src is parsed every time the
// option is applied, which may allocate; prefer Class in hot views.
func Inline(src string) commonOption { return ui.Inline(src) }

// RequestFocus(true) moves the focus to the element, as keyboard focus does,
// once the frame commits: the first laid-out, focusable requester in document
// order, inside the open dialog if any, wins. It does not hold the focus:
// pass true only on the frames that ask for it.
func RequestFocus(v bool) commonOption { return ui.RequestFocus(v) }

// Disabled blocks focus and interaction on an interactive control.
func Disabled(v bool) disabledOption { return ui.Disabled(v) }

// Focusable makes a Pressable reachable by Tab; Enter and Space then
// activate it. Pressables are not focusable by default. On a SplitPane,
// Focusable(false) keeps the splitter draggable but takes it out of the
// focus: it is no Tab stop and a press on it leaves the focus where it was.
// Other containers ignore it.
func Focusable(v bool) focusableOption { return ui.Focusable(v) }

// NoKeyScroll(true) stops navigation keys (arrows, Page Up/Down, Home, End,
// Space) from scrolling a scroll container (Scroll, VirtualList, Table,
// overflow auto or scroll), for example a VirtualList that moves its own
// cursor: with the focus inside it or the pointer over it they reach
// Frame.Keys unconsumed, and no outer scroller takes them. Wheel and
// scrollbar scrolling still work. Keys are only left over for a list with a
// nil selection (a selection consumes up/down/page/home/end), and Space on a
// focused activatable element still activates it.
func NoKeyScroll(v bool) noKeyScrollOption { return ui.NoKeyScroll(v) }

// Pinned(true), on a container that is the first child of a flex VirtualList
// row, keeps it at the row's left edge while the list scrolls horizontally
// (overflow-x auto or scroll), for line numbers: the later children of the row
// slide under it and are clipped at its right edge. Elsewhere it does nothing.
func Pinned(v bool) pinnedOption { return ui.Pinned(v) }

// Block is content a VirtualList shows after one of its rows, at its own
// measured height: After is the row it follows (-1 before the first), Key
// identifies its state and height, Estimate is used until it is measured.
type Block = ui.Block

// Blocks gives a VirtualList its blocks, sorted by After; the slice is borrowed
// for the frame. Build them with Rows.BlocksAfter and Rows.Block.
func Blocks(blocks []Block) blocksOption { return ui.Blocks(blocks) }

// TextOffset marks a Text or Spans as selectable: its byte 0 is byte base
// of its logical line. Node.TextAt and Rows.TextAt see only marked texts.
func TextOffset(base int) textOffsetOption { return ui.TextOffset(base) }

// TextHit is the result of Node.TextAt and Rows.TextAt: the row (-1
// outside virtual list rows), the byte under the point (Cell), the nearest
// boundary (Caret), and whether the point was over a glyph (Inside).
type TextHit = ui.TextHit

// Open hands a menu's open state to the application: the menu reads *p every
// frame and writes it back when it opens or closes itself. Use it with MenuButton, Select
// or ContextMenu.
func Open(p *bool) openOption { return ui.Open(p) }

// Tooltip shows text below the element after the pointer rests on it, or on
// a descendant, for 500 ms. A press hides it until the pointer leaves.
// It belongs to every option family.
func Tooltip(text string) tooltipOption { return ui.Tooltip(text) }

// Level sets the accessibility heading level (1 through 6).
func Level(level int) HeadingOption { return ui.Level(level) }

// Placeholder sets the text shown in an empty editor.
func Placeholder(v string) EditOption { return ui.Placeholder(v) }

// Password masks displayed editor text and blocks copy and cut.
func Password(v bool) EditOption { return ui.Password(v) }

// Rect is an integer logical-pixel rectangle in surface coordinates, used by
// Frame.SetInputRects and Output.InputRects.
type Rect = ui.Rect

// InputKind classifies an Input; Modifiers is a bit set of held modifiers and
// latched Caps Lock and Num Lock state.
type (
	InputKind = ui.InputKind
	// AxisSource identifies the device behind a pointer axis event.
	AxisSource = ui.AxisSource
	Modifiers  = ui.Modifiers
)

const (
	InputPointerMotion  = ui.InputPointerMotion
	InputPointerPress   = ui.InputPointerPress
	InputPointerRelease = ui.InputPointerRelease
	InputPointerAxis    = ui.InputPointerAxis
	InputPointerLeave   = ui.InputPointerLeave
	InputKey            = ui.InputKey
	InputFocusIn        = ui.InputFocusIn
	InputFocusOut       = ui.InputFocusOut
	InputReset          = ui.InputReset

	AxisSourceUnknown    = ui.AxisSourceUnknown
	AxisSourceWheel      = ui.AxisSourceWheel
	AxisSourceFinger     = ui.AxisSourceFinger
	AxisSourceContinuous = ui.AxisSourceContinuous
	AxisSourceWheelTilt  = ui.AxisSourceWheelTilt

	ModShift = ui.ModShift
	ModCtrl  = ui.ModCtrl
	ModAlt   = ui.ModAlt
	ModSuper = ui.ModSuper

	ModCapsLock = ui.ModCapsLock
	ModNumLock  = ui.ModNumLock
)

// Mouse text selection over rows: TextDrag holds the press, drag and release
// state, by character, word or row, over a TextSource.
// Alias methods are listed by go doc bnema.dev/nefergui/internal/ui.TextDrag
// (and ui.TextPos).
type (
	TextPos    = ui.TextPos
	TextUnit   = ui.TextUnit
	TextSource = ui.TextSource
	TextDrag   = ui.TextDrag
)

// Selection units of TextDrag: characters, words and whole rows.
const (
	TextChar = ui.TextChar
	TextWord = ui.TextWord
	TextRow  = ui.TextRow
)
