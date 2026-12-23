# Controls

Import `bnema.dev/nefergui`. Public `Frame`, `Node` and event types alias their implementation types, so `go doc` does not list their methods at the root. Inspect signatures with `go doc bnema.dev/nefergui/internal/ui.Node` (or `.Frame`, `.ButtonEvent`, `.EditEvent`, `.ChangeEvent`, `.AlertEvent`, `.Selection`, `.IndexSelection`, `.Rows`, `.Table`). Applications still use the public package; do not import `internal/ui`.

`ButtonEvent.Activated()` reports activation; `EditEvent.Changed()` and `.Submitted()` report edits and submission; `ChangeEvent.Changed()` reports value changes. These snapshots can be queried repeatedly without consuming an event.

`Text`, `Spans`, `Heading`, `Image`, `Icon`, `Separator`, `Spacer`, `Button`, `Checkbox`, `Radio`, `Slider`, `Input` and `Textarea` build semantic nodes in the immediate frame. `Key` identifies reorderable controls; `ID` and `Class` are CSS metadata. `Image` accepts an existing `image.Image` with bounded intrinsic dimensions. Style is computed via the existing CSS cascade; the caller owns images. CSS types and default accessibility roles are assigned even though a platform accessibility adapter is not yet connected.

`Cells` draws a `CellGrid`: one character per cell, each with its own colors and bold, italic, underline or strikethrough, such as a terminal screen. The font comes from `font-family` (UA default `monospace`) and `font-size`. There is no shaping, so no ligatures, and no color emoji. Box drawing and block characters (U+2500 to U+259F) are drawn to the cell size instead of taken from the font, so borders have no gaps. Only rows whose cells changed are rebuilt; keep the same `CellGrid` pointer across frames to benefit. A `CellCursor` with `Width` 2 puts an underline or outline cursor under or around a wide character (0 means 1 cell, and it stops at the last column); a bar cursor stays thin at the left edge. Cells have whole physical-pixel dimensions; the returned `CellArea` gives the cell size, how many cells fit in the last committed layout, and `At` to map the pointer to a cell. When a new layout changes that area, for example on the first frame or after a resize, another frame follows without input. The node has no size of its own: set one in CSS. The grid is borrowed until the next view call, so call `Invalidate` after changing it.

`Button`, `Checkbox`, `Radio` and `Slider` paint their label as text in the control's content box, using its font, `color` and `text-align` (buttons center by default).

Checkbox and radio paint a one-em indicator, centered vertically, in their left padding (UA `padding-left: 1.5em`). Unchecked, it is an outline in `color` at 45% alpha. Checked, it is filled with `accent-color` and carries a white mark: a rounded square for checkboxes, a dot for radios. The slider paints, in its bottom padding (UA `padding-bottom: 1.25em`), a rail across the content width the pointer maps to, filled with `accent-color` up to the value, plus a round `accent-color` thumb. The indicator size follows `font-size`; `accent-color` (UA default `#3584e4`), `color`, `opacity` and `:checked` let author CSS restyle them, for example `checkbox:checked { accent-color: green }`. The painter fixes the rest: shapes and proportions, the white mark and the 45% outline alpha. Indicators stay visible when the control clips its content. The indicator always sits at the left, including for RTL labels. A slider with no bottom padding paints no track; checkbox and radio indicators still paint at the left edge, so keep their left padding. Disabled checkboxes, radios and sliders are dimmed by UA `opacity: 0.5`.

The pointer cursor follows the CSS `cursor` of the hovered element (`pointer`, `text`, `not-allowed`, `col-resize`, `row-resize`; `auto` and `default` use the default arrow). While a primary button is held, the pressed element keeps its cursor. The UA sheet sets `pointer` on buttons, checkboxes, radios, switches, tabs, steppers and sliders, `text` on inputs and textareas, `not-allowed` on disabled controls, `col-resize`/`row-resize` on splitters and table column resizers. `Renderer` reports the shape in `Output.Cursor`; the application applies it, for example through `wp_cursor_shape_manager_v1`. `Placeholder` paints dimmed text (half opacity) in an empty `Input` or `Textarea` until a value or preedit exists; it never enters the bound value. The `label` argument of `Input` and `Textarea` is not painted; place a visible label with `Text`.

`Checkbox` toggles `*bool`; `Radio(label, option, *string, ...)` selects an option in a string-valued group; `Slider(label, *float64, min, max, step, ...)` changes its pointer-backed value on arrow, Home/End and PageUp/Down keys. These controls never retain the model pointer. `Disabled(true)` blocks interaction. `Input` and `Textarea` bind `*string`; `Password(true)` masks the displayed string per Unicode grapheme and blocks copy/cut, but not paste. The editor stores cursor and anchor in UTF-8 byte offsets at extended-grapheme boundaries. Left/Right and selections are **logical**, not visual. Primary pointer press places the caret at the nearest shaped grapheme boundary, Shift+press extends from the existing anchor, and captured dragging extends even outside the control. A second press on the same control within 500 ms and 4 logical pixels selects exactly the word-iterator segment under that boundary; at a boundary the segment to the right wins, including whitespace or punctuation segments. An unrelated press resets this sequence. Pointer hit testing requires a measured text layout. Textarea Up/Down traverse wrapped visual lines at a retained preferred x; horizontal movement and edits reset it. The per-identity editor viewport scrolls vertically in Textarea and horizontally in unwrapped Input to keep the caret visible, clamping at the measured extent. Focused editors emit visual cluster highlight rectangles and a one-pixel caret inside the editor clip. At LTR/RTL run boundaries and soft wraps, caret painting, scrolling and preedit positioning use the preceding character's trailing edge. Up/Down navigation treats a shared soft-wrap offset as belonging to the following line. Password geometry maps offsets by grapheme, like the displayed mask.

Enter in an `Input` reports `Submitted()`. In a `Textarea`, Enter and Shift+Enter insert a new line, and Ctrl+Enter (Return or keypad Enter, with or without Shift) reports `Submitted()` and inserts nothing. Neither submits on key repeat or while an input method is composing.

A `Textarea` without a `height` grows with its wrapped lines between `min-height` and `max-height`, then scrolls to keep the caret in view; `overflow-y: auto` adds wheel scrolling and a scrollbar, and the textarea then keeps wheel input even when its text fits. While it is focused the caret stays in view, so the wheel cannot scroll it away from the caret.

Escape in a focused `Input` or `Textarea` reaches `Keys()` unless an input method is composing or a layer (`Frame.Layer`, menu or dialog) is visible: Escape then dismisses the top one. It also drops the focus when the focus shows `:focus-visible` (Tab or `RequestFocus`), and keeps it after a pointer press.

`internal/edit` supplies the headless clipboard (`ReadText(limit)`, `WriteText`) and IME (`Enable`, `Disable`, `Surrounding`, `CursorRect`, `ContentType`) ports. A read is limited to 1 MiB and rejected unless UTF-8. IME batches represent preedit, commit and delete-surrounding relative to the UTF-8 cursor, processed at done. The preedit is shaped inline at the model cursor with an underline and its own cursor commands, without changing the model or its normal text run until commit. Password preedit is masked per grapheme before shaping or entering the display list. Ordinary keyboard text is inserted while an IME port is active, except while a preedit is shown; an input method that grabs the keyboard receives its keys instead of the editor. The ports do not negotiate MIME types or own FDs; the application implements them and passes them in `RendererConfig`.

Controls are implemented in `internal/ui`; the root package re-exports their types. Display-list JSON snapshots under `internal/ui/testdata/control-display` cover every control's normal and hover states, interactive focus-visible and disabled states, checkbox/radio checked states, and Input LTR/Arabic selections and preedit. They are deterministic command snapshots, not raster screenshots. `Renderer` uses the same control tree and display list.

The additive UA rules for `checkbox`, `radio`, `slider`, `separator`, `spacer`, and `icon` live in `internal/css/ua.css`. Their dimensions and colors are regular computed CSS and can be overridden by author styles. The control helpers hard-code no paint values; only the indicator painter fixes the shape details listed above.

Sliders are left-to-right: minimum is at the left edge. CSS `direction` is not part of the supported CSS dialect; this is an explicit limitation, not an inferred text direction. Primary-pointer press/drag/release maps the computed content-box track to the min+n*step grid, clamps at both ends (a partial final step is not a stop) and keeps capture while dragging outside the slider. Keyboard steps use the same grid; NaN/Inf values normalize to the minimum.

`node.TextWidth(s, ...)` takes the options of `Text` and returns the unwrapped width, in logical pixels, that `node.Text(s, ...)` would have as the next child, without margins, padding or border, so a view can shorten a text with "…" where it chooses. It adds no node. The style comes from the node and its ancestors as they stand during the view; `:hover`, `:active` and `:focus` rules on the text itself and later changes to an ancestor are not seen, and the text's width limits are not applied. A text styled `display: none` measures 0. Shaping is cached, so a repeated call with the same text and style does not allocate; an `Inline` option allocates on every call. Trying many prefixes shapes and caches each one: binary-search the cut.

## Spans

`Spans(text, spans, ...)` shows text like `Text`, with parts colored: use it for syntax highlighting. A `Span{Start, End, Class}` covers the UTF-8 bytes `[Start, End)` of `text` and takes the `color` of the CSS rule matching `span.<Class>`, computed with the text element as parent, so `text.code span.keyword` or `app.dark span.string` apply.

- Spans must be sorted and must not overlap. A span that is empty, reversed, past the end or overlapping the previous one is ignored; an offset inside a rune moves to the rune's start.
- Text outside every span keeps the text's color. Only `color` applies: spans never change the font or the layout.
- A ligature or cluster that crosses a span boundary takes the color of its first character.
- A text holds at most 254 distinct span colors; spans of further colors keep the text's color.
- The spans slice is borrowed until `Render` or `Measure` returns; do not change it before. Build the spans once, outside the view (for example when the text changes), and keep them in the model.
- Paint emits one text command per distinct color. With at most 16 distinct colors per text and spans kept in the model, a steady frame allocates nothing.

```go
// Once, when the line changes:
m.spans = []nefergui.Span{{Start: 0, End: 4, Class: "keyword"}}
// In the view:
row.Spans(m.line, m.spans, nefergui.Class("code"))
```

```css
text.code span.keyword { color: #cf222e; }
```

## Undo and redo

`Input` and `Textarea` keep an undo history per editor. Ctrl+Z undoes; Ctrl+Shift+Z and Ctrl+Y redo (key repeat allowed). Without Ctrl, Z and Y type text.

- Typing groups into words: a run of typed text is one step, and a step ends after a whitespace character. Typing over a selection puts the replaced text in the same step. Runs of single-character Backspace or Delete are one step each.
- Paste, cut, word deletes, deleting a selection and an IME commit are single steps.
- Moving the caret or the selection ends the current step.
- Undo and redo restore the caret and selection, and report `Changed()`.
- A new edit clears the redo steps. A model change from outside the editor clears the history.
- `Password(true)` editors keep no history. Undo and redo do nothing while a preedit is shown.
- The history holds at most 200 steps and 1 MiB of text; the oldest steps drop first.

## Switch

`Switch(label, *bool, ...)` toggles `*bool` on click, Enter or Space, like `Checkbox`, and matches `:checked` when on. It paints a `2em × 1em` track in its left padding (UA `padding-left: 2.5em`): outlined in `color` at 45% alpha when off, filled with `accent-color` when on. A `0.75em` thumb sits at the left when off (45% `color`) and at the right when on (white).

## Progress

`Progress(label, fraction, ...)` paints a rail across the content width in the bottom padding (UA `padding-bottom: 0.75em`), in `color` at 20% alpha, filled with `accent-color` up to `fraction`. The fraction is clamped to [0, 1], and NaN counts as 0. `ProgressIndeterminate(label, ...)` paints a 30% segment that sweeps across the rail every 1.5 s. It requests frames through `Renderer.Deadline` only while the bar paints its rail; a `display: none` bar, or one with no bottom padding, requests none. The label is painted as text.

## Tabs

`Tabs(...)` returns a tab-list row. `Tab(label, value, &selected, ...)` in it sets `selected` to `value` on click, Enter or Space, and reports `Changed()` only when the selection differs. The selected tab matches `:checked`.

- Tab reaches one tab per list, among its enabled, laid-out tabs: the focused tab, else the selected one, else the first.
- On a focused tab, Left/Up and Right/Down select and focus the previous or next enabled tab, wrapping; Home and End jump to the first and last. Disabled tabs are skipped.

`TabPanel(value, ...)` returns a container keyed by `value`, so panels for different values never share identities: an Input in one panel never reuses another panel's editor. Only the shown panel is built, so a hidden panel's control state (caret, undo history, Number draft) is dropped; keep values in the app model. The value key shares the sibling key space, so a sibling `Key("general")` collides with `TabPanel("general")`. A `Key` option replaces the value key.

```go
tabs := root.Tabs()
tabs.Tab("General", "general", &m.tab)
tabs.Tab("Advanced", "advanced", &m.tab)
panel := root.TabPanel(m.tab)
```

## Number

`Number(label, *float64, min, max, step, ...)` is an `input` with − and + steppers inside a `number` row. A `Key` option keys the whole control, so its draft and focus follow it when siblings move. The options also apply to the input. The value shows with as many decimals as `step` has (at most 6).

- Typing edits a draft only; the model does not change.
- An untouched field never changes the value: blurring it or pressing Enter keeps the value as is, even off-grid. Steps start from the current value.
- The draft commits on Enter, when the field loses focus (Tab away or a click elsewhere), on a stepper press, and on Up/Down (±step) or PageUp/PageDown (±10 steps).
- A committed value snaps to the min+n×step grid within [min, max]. Empty or invalid text, NaN and infinities revert to the current value.
- `Changed()` is true only when the value changes.
- Pressing a stepper keeps focus in the field; steppers are not Tab stops.
- An outside change of the model replaces an untouched draft at once. While the field is focused, an edited draft is kept and the change shows once the field loses focus.
- Disabling the field drops its draft.
- A nil value, an invalid range or `Disabled(true)` make the control inert, steppers included.

## Alert

`Alert(kind, title, message, dismissible, ...)` adds an inline banner with the kind class `info`, `success`, `warning` or `error` (before author classes). Its role is `alert` for warnings and errors and `status` otherwise. A bold `text.title` child appears when `title` is not empty, followed by the message. When `dismissible`, a `button.dismiss` "×" follows; `AlertEvent.Dismissed()` reports its click, Enter or Space. The application hides the alert. Restyle a kind with CSS such as `alert.error { background: #ffe0e0 }`.

## Pressable

`Node.Pressable(options...)` returns a container `Node` and a `PressEvent`. Children are ordinary nodes; a press on a non-interactive child (text, box, image) targets the pressable, while an interactive child such as a `Button` keeps its own events. It accepts `Key`, `ID`, `Class`, `Inline`, `Disabled` and `Focusable`.

- `Activated()`: primary press and release on the pressable, or Enter/Space while focused.
- `DoubleActivated()`: a second primary press within 500 ms and 4 logical pixels of the first.
- `SecondaryPressed()`: a secondary (right) button press; focus does not move.
- `Hovered()`: the pointer is over the pressable or a non-interactive child; CSS `pressable:hover` matches at the same time.
- `Held()`, `Dragging()`, `DragEnded()`: a primary press becomes a drag once the pointer moves more than 4 logical pixels, inside or outside the node. A drag ends on release, focus loss or input reset, and never also activates.
- `Pointer()`: the position of the last pointer event delivered this frame, else the last known pointer position. `Origin()`: the press point while held and in the frame reporting `DragEnded()`.

Pressables are not focusable unless `Focusable(true)` is set. A disabled pressable reports no events and uses `cursor: not-allowed`; the UA sheet sets `cursor: pointer` otherwise. Give a dragged pressable a `Key` so its identity survives sibling changes during the drag.

## Menus

`Node.MenuButton(label, options...)` adds a button that toggles a menu below it. It returns a `Menu` and true while the menu is open; add entries in the same frame:

```go
if m, open := bar.MenuButton("File"); open {
	if m.Item("Open").Activated() { /* ... */ }
	if sub, ok := m.Submenu("Recent"); ok {
		sub.Item("notes.txt")
	}
	m.Separator()
	m.Item("Quit", nf.Disabled(true))
}
```

`Menu.Item` returns an `ItemEvent`; `Activated()` reports a click, or Enter/Space on the highlighted item, and closes the whole menu. A disabled item is inert. `Separator` adds a divider that is not an item. A `Menu` is valid only for the current frame; the zero `Menu` ignores every call.

`Menu.Submenu(label, options...)` adds an item that opens a nested menu to its right (to its left when there is no room). It opens when the pointer rests on the item for 300 ms, on a click, or with Right; Left or Escape closes it. A click on an item whose submenu the resting pointer opened keeps it open; another click closes it. The delay uses `Renderer.Deadline` (see [runtime](runtime.md)).

Keyboard: Down or Up on a focused trigger opens its menu. In an open menu, Up/Down move the highlight over enabled items and wrap, Home/End jump to the first/last one, Enter/Space activate, Escape closes the top menu level and Tab closes every menu and moves focus as usual. A click outside closes the menu.

`Open(&b)` hands the open state to the application: the menu reads `b` every frame and writes it back when it opens or closes itself. `MenuButton` and `Select` accept `Open`, `Disabled`, `Tooltip` and the CSS options; a disabled trigger never opens. `ContextMenu` options are listed below.

## Select

`Node.Select(label, options, &selected, opts...)` adds a drop-down that shows `selected` and lists `options` as checked menu items. It returns a `ChangeEvent` that reports a different pick. The menu opens on the current option. `label` names the control for accessibility and is not painted. A value not in `options` shows as empty; a nil `selected` never opens.

## Context menu

`Node.ContextMenu(options...)` on a `Pressable` opens a menu at the pointer on a secondary press; a new secondary press reopens it at the new point. It returns a `Menu` and true while it is open. It accepts `Open`, `Disabled`, `ID`, `Class` and `Inline`; the CSS options style the menu panel. `Key` and `Tooltip` are ignored (a diagnostic in debug builds). `Open(&b)` with `b` true before any secondary press shows the menu below the pressable. On any node other than a `Pressable` it does nothing (a diagnostic in debug builds).

## Dialog

`Frame.Dialog(&open, options...)` adds a modal dialog above everything built so far while `open` is true, and returns the dialog panel and true. A backdrop covers the viewport and blocks input below; pressing it does nothing. Escape sets `open` to false. Focus moves into the dialog, Tab cycles inside it, a press on a non-focusable spot inside it keeps the focus, and focus returns to the previous control when it closes. Without `Key`, dialogs are identified by call order. Hiding the panel with CSS keeps the backdrop; set `open` to false to close the dialog.

```go
if d, ok := f.Dialog(&m.about); ok {
	d.Text("NeferGUI demo")
	if d.Button("Close").Activated() {
		m.about = false
	}
}
```

## Focus

`RequestFocus(v)` is accepted wherever `Key` is. Once the frame commits, the first laid-out, focusable requester in document order, inside the open dialog if any, takes the focus with `:focus-visible`, as with keyboard focus. It is a one-shot request, not a binding: pass true only on the frames that ask for it, for example `RequestFocus(m.refocus)` and then clear the flag. Requests on hidden, disabled or non-focusable elements (such as `VirtualList` rows), or behind an open modal dialog, do nothing.

## Tooltip

`Tooltip(text)` belongs to every option family. The text shows below the element after the pointer rests on it, or on a descendant, for 500 ms. A press hides it until the pointer leaves. The tooltip never takes input. Like submenus, the delay needs a loop that honours `Renderer.Deadline`.

## Split pane

`SplitPane(orientation, &size, min, max, ...)` returns two panes separated by a splitter. `Horizontal` places them side by side, `Vertical` stacks them. `size` is the first pane's border-box size along the main axis, in logical pixels; the second pane takes the rest. The returned `ChangeEvent` reports a change of `size`.

- `size` is clamped to `[min, max]` and to the container size minus the splitter. Invalid bounds (NaN, negative, `max < min`) mean 0 and no maximum.
- Dragging the splitter moves it. On the focused splitter, Left/Up and Right/Down step 10 px (Shift: 50 px); Home and End jump to `min` and `max`.
- The splitter is a Tab stop with `cursor: col-resize` (horizontal) or `row-resize` (vertical). With `Focusable(false)` it stays draggable but is out of the focus: no Tab stop, no keyboard steps, and a press leaves the focus where it was.
- A nil `size` gives two even halves and an inert splitter.

## Selection

`List`, `Tree`, `VirtualList` and `Table` share one selection model. The application owns the selection: a `Selection` holds string values (List, Tree), an `IndexSelection` holds row indexes as ranges (VirtualList, Table). The zero value is an empty single selection; set `Multiple: true` for multi-selection. Both track an *anchor* (where a range starts) and a *lead* (the keyboard position). Reads (`Has`, `Len`, `Lead`, `All`/`Ranges`) never allocate. The app may also call `Set`, `Toggle`, `Clear` and, on an `IndexSelection`, `SelectAll(count)`.

The container is one Tab stop; its items are not focusable. A press on an item focuses the container. Interactive controls inside an item (a `Checkbox`, a `Button`) keep their own events and do not select. Disabled items are skipped. "Visible order" is the order of the items that are laid out.

| Gesture | Single mode | Multiple mode |
|---|---|---|
| Click | select the item | select only the item |
| Ctrl+click | select the item | toggle the item |
| Shift+click | select the item | select the range from the anchor to the item (no anchor: select the item) |
| Up / Down | select the previous / next item | same |
| Home / End | select the first / last item | same |
| PageUp / PageDown | move by the rows that fit the viewport (at least 1) | same |
| Shift + a move key | like the plain key | select the range from the anchor to the target |
| Ctrl + a move key | like the plain key | move the lead only |
| Space | select the lead | same |
| Ctrl+Space | select the lead | toggle the lead |
| Ctrl+A | nothing | select every item |
| Enter, double click | `Activated` | same |

A lead that is not visible (in a collapsed branch, removed or disabled) counts as no lead. Without a lead, Space and Enter do nothing, Down and Home go to the first item, Up and End to the last. A key move scrolls the lead into view. `Changed()` reports a change of the selection; `Activated()` returns the activated item. A nil selection selects nothing; a double click still reports `Activated`.

## List

`List(&sel, ...)` returns a list box and a `ListEvent`. `ListItem(value, ...)` adds an item keyed by `value`, with arbitrary content, and matches `:checked` while selected. A `ListItem` must be a direct child of a `List`; elsewhere it is inert (a diagnostic in debug builds).

```go
list, ev := root.List(&m.files)
for _, f := range m.names {
	list.ListItem(f).Text(f)
}
if v, ok := ev.Activated(); ok { open(v) }
```

## Virtual list

`VirtualList(count, rowHeight, &sel, ...)` is a scrolling list box of `count` rows of `rowHeight` logical pixels with an `IndexSelection`. It builds only the rows near its viewport, two extra rows on each side. The returned `Rows` is valid for the current frame only:

```go
rows := root.VirtualList(len(m.lines), 20, &m.sel, nf.Inline("height: 300px"))
for i := rows.First(); i < rows.Last(); i++ {
	rows.Row(i).Text(m.lines[i])
}
```

- Add rows in ascending order within `[First, Last)`; a row outside the range is inert. Rows are identified by index.
- Rows outside the range are not built, so their widget state (focus, caret, undo history) is dropped. Keep values in the app model.
- The selection is clamped to `count` every frame. Ctrl+A stays one range, even for millions of rows.
- When the viewport needs rows that were not built (a resize), the runtime builds one follow-up frame.
- `Visible()` is the number of whole rows the viewport holds (at least 1 with rows, partial rows and overscan excluded, independent of the scroll). It is measured from the last layout, so read it every frame.
- Content taller than 1<<23 logical pixels is capped: the first three rows scroll exactly, then the rest scrolls linearly with a steeper slope. Wheel and touchpad deltas apply in virtual pixels, independent of the row count. Rows too tall for that leave the whole range proportional.
- Invalid `rowHeight` (≤ 0, NaN, Inf) or `count < 0` give an empty, inert list.
- Give the list a bounded height; debug builds report a viewport that builds over 2000 rows.
- Horizontal scrolling is opt-in: style the list `overflow-x: auto` (or `scroll`) and keep long content from wrapping or shrinking, for example `vlrow { display: flex } vlrow > text { flex-shrink: 0; white-space: nowrap }`. Touchpad, tilt wheel, Left/Right keys and the horizontal bar then scroll, and row backgrounds cover the whole scrolled width. Only built rows are measured: the range grows as wider rows are seen and does not shrink, even when rows change or the count drops, until the list gets a new identity (`Key`). Content clipped by `overflow` does not widen the list. Do not give rows or row items percentage widths that overflow the row: they resolve against the widened content, so the range would keep growing.
- `Pinned(true)` pins a leading part of a row, such as line numbers, while the list scrolls horizontally. Put it on a container that is the first child of a `display: flex` row, with `flex-shrink: 0`: `line := rows.Row(i); gutter := line.Row(nf.Pinned(true))`. The box stays at the row's left edge; later children are clipped at its right edge (margins and gaps included), so neither it nor the row needs an opaque background. Pointer hits and `TextAt` there never reach the text underneath: `TextAt` returns the pinned box's marked text, else clamps to the first visible position with `Inside` false. Without a horizontal offset, or anywhere else, it is an ordinary box.
- `rows.RevealText(row, offset)` keeps a code cursor on screen: it scrolls horizontally, as little as needed, until the character at byte `offset` of `row` (the `TextOffset` coordinates of `TextAt`; past the end means the end) shows between the pinned box and the right edge, with a margin of 4 em, at most a quarter of that width, on the side it scrolls towards. Scrolling left returns to 0 when the character fits there with the margin. It applies in the frame that lays the row out, without showing the old position. For a row not built yet, combine it with `ScrollTo`: the list keeps the request until the row is laid out; a newer call replaces it, and horizontal scrolling by the user or a new `Key` drops it. Call it when the cursor moves, not every frame, or the user cannot scroll away. The vertical scroll is untouched. It does nothing without `overflow-x: auto`/`scroll`, for a row out of range or a row without marked text.
- The list itself is one Tab stop, even with a nil selection. Plain rows are not Tab stops; focusable controls inside them have their own stops.
- With a nil selection the arrow, Page and Home/End keys scroll the list instead of moving a lead. Use `NoKeyScroll(true)` to leave those keys to the app.
- For custom navigation with or without a selection, gate unconsumed `f.Keys()` on `rows.Focused()`. It reports whether the list or any descendant has keyboard focus after the input applied before this build; `Keys()` does not track the focus target of each key. Nested lists can both report true for the same key batch; handle it only in the innermost focused list. Focus inside a `Layer` anchored to a row does not count as focus inside the list because layers are rooted separately.
- `rows.ScrollBy(dy)` animates by `dy` pixels of rows and `rows.ScrollTo(i)` animates until row `i` is at the top, clamped to the scroll range. `rows.TopRow()` is the top row at the end of the current motion, so `rows.ScrollTo(rows.TopRow() + n)` chains across repeated calls. All three use row space, also for capped lists.

### Blocks

A block is content of its own height shown after a row, such as a review thread between two lines of code. Pass the blocks to the list and add them in display order:

```go
blocks := []nf.Block{{After: 41, Key: "thread-7", Estimate: 120}}
rows := root.VirtualList(len(m.lines), 20, &m.sel, nf.Blocks(blocks), nf.Inline("height: 300px"))
add := func(after int) {
	for _, b := range rows.BlocksAfter(after) {
		if node, ok := rows.Block(b.Key); ok {
			m.thread(node, b.Key)
		}
	}
}
add(rows.First() - 1)
for i := rows.First(); i < rows.Last(); i++ {
	rows.Row(i).Text(m.lines[i])
	add(i)
}
```

- `After` is the row the block follows, `-1` before the first row. Sort blocks by `After`; blocks after one row stack in slice order. `Key` is unique in the list. The slice is borrowed for the frame. An entry that is out of order, has an empty or repeated key or an `After` outside `[-1, count)` is ignored, with a debug diagnostic.
- Add every block `BlocksAfter` returns: a skipped one moves the content below it up. `Block(key)` reports `false`, with an inert node, for a block that is not to be built.
- A block is a `vlblock` element, as wide as the viewport: it does not widen the list and does not move with its horizontal scroll. Its height comes from layout. A margin on the `vlblock` element counts in it. A percentage `height`, `min-height`, `max-height` or `flex-basis` on the `vlblock` element counts as unset, since the list's content is as tall as its blocks. A hidden block (`display: none`) takes no room.
- `Estimate` is the height until the block is first laid out; the measured height is remembered by `Key` while the list keeps its identity, so after a width change a block outside the built range keeps its old height until it is built again. When blocks change height, appear or disappear, the first visible row stays where it is. At the very top the list stays at the top. While a block covers the whole viewport, the position inside it is kept.
- Blocks are not rows: row indexes, selection, `ScrollTo`, `TopRow`, `RevealText` and `IndexSelection` count rows only. `ScrollTo` follows its row while blocks are measured on the way, until it rests there or something else scrolls the list. `Rows.Press` does not report a press in a block, and `TextAt` over a block is never `Inside`. A row outside the viewport can still be the one `TextAt` reports there.
- A block holding the keyboard focus, such as a `Textarea` being typed in, keeps being built when scrolled out of the built range, so its caret, selection and undo history survive. It is laid out out of sight and takes no room, and typing in it does not scroll the list back to it. `BlocksAfter` returns it first or last.
- `RequestFocus(true)` on a control in a block works from the first frame that builds it; a block outside the built range is not built, so scroll to it first. Removing a block that holds the focus leaves nothing focused: pass `RequestFocus(true)` to the list on that frame to return to it.
- The cost depends on the number of blocks, not on the row count. The 1<<23 cap counts block heights; on a capped list the exactly scrolling top zone also covers the tallest block, and one layout pixel stands for several virtual ones below it, so positions there are approximate to that factor.
- `ScrollTo` brings rows into view, not the inside of a block. `Rows.RevealBlock(block, key)` scrolls vertically, as little as needed, until the element keyed `key` inside the block keyed `block` shows entirely, or its top when it is taller than the viewport; an element that already shows stays put. Give the element a `Key`: the label of an `Input` or `Textarea` is not one. The scroll is not animated: it is applied once a frame has laid the element out and shows in the next frame, and a block that is not built is scrolled near first. The request follows the element while block heights are measured and ends after a few frames at most. A newer call replaces it; `ScrollTo`, `ScrollBy`, `DragScroll`, the user scrolling, a selection key that moves the lead or another list `Key` drops it. It does nothing for a block the list does not have; for a key the block does not hold it only brings an unbuilt block near. Call it on an event, such as opening a composer or a change of its text, not on every frame.
- `Renderer.VisibleHeight(key)` tells whether such an element is on screen; see [runtime](runtime.md).
- `Table` ignores blocks.

## Selectable text

Mouse text selection over virtual list rows is built from small parts; the selection itself stays in the app model, and the app paints it (for example as span classes).

- `TextOffset(base)` marks a `Text` or `Spans` as selectable: its byte 0 is byte `base` of its logical line, so a line split into coloured pieces stays one line. Unmarked texts (a gutter) are ignored.
- `node.TextAt(x, y)` and `rows.TextAt(x, y)` map a pointer point to a `TextHit`: `Row` (-1 outside virtual list rows), `Cell` (byte of the character under the point), `Caret` (nearest boundary) and `Inside` (false when clamped). They read the last presented layout and the previous frame's texts, so re-splitting the current frame does not move hits. Between texts a hit snaps to the nearer edge; left of all marked texts (over a gutter) it is the start of the leftmost one, right of all the end of the rightmost. `Rows.TextAt` clamps y to the visible rows, and a row without marked text gives `Cell` 0.
- `rows.Press()` is the gesture started on a row of a `VirtualList` (Table rows do not report here): `Pressed`, `Clicks` (1, 2, 3, then 1 again; each press within 500 ms and 4 px of the previous one), `Modifiers`, `Held`, `Dragging`, `DragEnded`, `Released`, `SecondaryPressed`, `Pointer`, `Origin`. Every press ends with `Released` (release, focus loss, input reset), a drag with `DragEnded` too, also after the pressed row scrolled out. Buttons inside rows keep their own events. `Modifiers` is set only while the press is reported (pressed, held, released, secondary). A `Pressable` reports `Pressed`, `Clicks`, `Released` and `Modifiers` too; keyboard activation carries no modifiers.
- `rows.DragScroll(y)` scrolls the list while y is past its top or bottom edge, faster the farther past (capped), timed by the frame clock. Call it every frame while dragging.
- `TextDrag` is the selection state: `Press(src, pos, clicks)` selects by character, word or row (`TextChar`, `TextWord`, `TextRow`); `Move` snaps to that unit and, when it crosses the start, keeps the whole first word or row; `Extend` starts from an app anchor (Shift+click); `Release` keeps the selection; `Clear` drops it; `Range` returns it in order, and `Anchor`, `Head`, `Unit`, `Active` and `Empty` read it. `src` is a `TextSource` giving each row's text (`""` for none). `Cells: true` makes both ends characters included in the selection (block cursor): pass `h.Cell`; otherwise ends are carets: pass `h.Caret`. `Word` replaces the default Unicode words.

Hits split a ligature's width evenly among its characters and keep combining marks with their base, so a caret inside a ligature is an approximation.

```go
press := rows.Press()
at := func(h nf.TextHit) nf.TextPos {
	if m.drag.Cells {
		return nf.TextPos{Row: h.Row, Offset: h.Cell}
	}
	return nf.TextPos{Row: h.Row, Offset: h.Caret}
}
switch {
case press.Pressed():
	if h, ok := rows.TextAt(press.Pointer()); ok {
		m.drag.Press(m, at(h), press.Clicks())
	}
case press.Dragging():
	x, y := press.Pointer()
	rows.DragScroll(y)
	if h, ok := rows.TextAt(x, y); ok {
		m.drag.Move(m, at(h))
	}
}
if press.Released() {
	m.drag.Release()
}
```

## Scrolling and keyboard

Wheel notches animate by `viewport^(2/3)` pixels (at least 40). A touchpad finger moves content 1:1 and flings on lift; other continuous sources move 1:1. A press inside a scroller stops its motion. Offsets are snapped to device pixels.

Every scroller whose content overflows paints an overlay bar inside its padding box, over its content: a rounded thumb 6 px wide (4 px with `scrollbar-width: thin`), inset 2 px from the right or bottom edge, at least 24 px long. It does not change layout. A virtual list sizes the thumb from all its rows, also past the capped height. The thumb is `currentColor` at 35% alpha with no track, or the `scrollbar-color` thumb and track. `scrollbar-width: none` hides the bar and disables it. The bar strip takes pointer presses before the elements under it: pressing the thumb drags it (the content follows the pointer), pressing the track pages toward the press. Hovering or dragging widens the bar to 10 px (6 px when thin) and raises the default thumb to 55% alpha; the cursor over it is the default arrow.

A key press that no focused control, open menu or editor consumes scrolls the active scroller: the nearest scrollable ancestor of the focus, else the one under the pointer. Up/Down and Left/Right move `ScrollLineStep` (40 px), Page Up/Down and Space/Shift+Space move 90% of the viewport, Home/End go to either end; virtual lists measure these distances in row pixels, so a page is a page of rows also on capped lists. A scroller already at its end that way passes the key to the next scroller out. The scroller under the pointer is used only when the focus is not inside a scroller that overflows. A key nothing can move reaches `Keys`. Keys with Ctrl, Alt or Super never scroll. `NoKeyScroll(true)` on a scroll container (Scroll, VirtualList, Table, `overflow: auto`/`scroll`) stops the search there: the key reaches `Keys` and no outer scroller takes it; selection keys of a list with a selection and Space on an activatable focus are still consumed first. Repeated presses add to the destination of the running motion.

`f.Keys()` returns, in arrival order, the key presses since the last frame that nothing consumed, including scrolling: the hook for app shortcuts. Each `KeyPress` has `Name` (key names, `f1`–`f12`, letters and digits), `Text`, `Shift`, `Ctrl`, `Alt`, `Super` and `Repeat`; pure modifier keys are not reported. While a menu or a dialog is on top, `Keys` is empty: they own the keyboard. The slice is valid until the next frame.

```go
for _, k := range f.Keys() {
	if k.Ctrl && k.Name == "s" {
		m.save()
	}
}
```

## Tree

`Tree(&sel, ...)` returns a tree and a `TreeEvent`. `TreeItem(label, value, ...)` adds a leaf; `TreeBranch(label, value, expanded, ...)` adds a branch with a chevron and returns its child group and a `BranchEvent`. Items are keyed by `value` and may sit under a `Tree` or a branch group; elsewhere they are inert. Selection follows depth-first visible order, across levels.

```go
tree, _ := root.Tree(&m.sel)
group, ev := tree.TreeBranch("src", "src", m.open["src"])
if ev.Toggled() { m.open["src"] = !m.open["src"] }
if m.open["src"] {
	group.TreeItem("main.go", "src/main.go")
}
```

- `Toggled()` reports a chevron click or a key; the app flips its own expanded state.
- A collapsed branch returns a detached group, so skip building its children.
- Right expands a collapsed branch, or selects the first child of an expanded one. Left collapses an expanded branch, or selects the parent row. Shift and Ctrl do the same.
- The chevron points right when collapsed and down when expanded, in `color`. `treegroup` indents children by 16 px.

## Table

`Table(columns, &sort, count, rowHeight, &sel, ...)` adds a header row and a virtual body of `count` rows. The body works like `VirtualList`: same range, keys, selection and follow-up frame. The returned `Table` is valid for the current frame only; `Row(i)` returns a `TableRow`, and `Cell(...)` adds its next cell.

```go
t := root.Table(m.cols, &m.sort, len(m.files), 24, &m.sel)
if t.SortChanged() { sortFiles(m.files, m.sort) }
for i := t.First(); i < t.Last(); i++ {
	row := t.Row(i)
	row.Cell().Text(m.files[i].Name)
	row.Cell().Text(m.files[i].Size)
}
```

- **Widths**: `TableColumn.Width` is at least `MinWidth`; `MinWidth ≤ 0` means 40. The last column fills the rest of the table. Header and cell widths always match. Cells past the last column are inert. There is no horizontal scrolling: overflow is clipped.
- **Sort**: a `Sortable` header is a Tab stop. A click, or Enter/Space while focused, sorts by that column: the same column flips `Descending`, another column sets `Column` and sorts ascending. `SortChanged()` reports it and the app sorts its data. The `IndexSelection` is not remapped: clear or remap it if needed. A ▲ or ▼ indicator in `color` shows the sorted column. `TableSort.Column` −1 is unsorted; a nil `sort` makes headers inert.
- **Resize**: dragging the resizer at a header's right edge changes `Width` in place, never below `MinWidth`. Like `sort`, `columns` is app-owned state: keep the same slice across frames so widths persist. `Resized()` reports a change. A resizer press never sorts and leaves focus where it was. The last column has no resizer.
