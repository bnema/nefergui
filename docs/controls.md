# Controls

Import `bnema.dev/nefergui`. Public `Frame`, `Node` and event types alias their implementation types, so `go doc` does not list their methods at the root. Inspect signatures with `go doc bnema.dev/nefergui/internal/ui.Node` (or `.Frame`, `.ButtonEvent`, `.EditEvent`, `.ChangeEvent`). Applications still use the public package; do not import `internal/ui`.

`ButtonEvent.Activated()` reports activation; `EditEvent.Changed()` and `.Submitted()` report edits and submission; `ChangeEvent.Changed()` reports value changes. These snapshots can be queried repeatedly without consuming an event.

`Text`, `Heading`, `Image`, `Icon`, `Separator`, `Spacer`, `Button`, `Checkbox`, `Radio`, `Slider`, `Input` and `Textarea` build semantic nodes in the immediate frame. `Key` identifies reorderable controls; `ID` and `Class` are CSS metadata. `Image` accepts an existing `image.Image` with bounded intrinsic dimensions. Style is computed via the existing CSS cascade; the caller owns images. CSS types and default accessibility roles are assigned even though a platform accessibility adapter is not yet connected.

`Button`, `Checkbox`, `Radio` and `Slider` paint their label as text in the control's content box, using its font, `color` and `text-align` (buttons center by default).

Checkbox and radio paint a one-em indicator, centered vertically, in their left padding (UA `padding-left: 1.5em`). Unchecked, it is an outline in `color` at 45% alpha. Checked, it is filled with `accent-color` and carries a white mark: a rounded square for checkboxes, a dot for radios. The slider paints, in its bottom padding (UA `padding-bottom: 1.25em`), a rail across the content width the pointer maps to, filled with `accent-color` up to the value, plus a round `accent-color` thumb. The indicator size follows `font-size`; `accent-color` (UA default `#3584e4`), `color`, `opacity` and `:checked` let author CSS restyle them, for example `checkbox:checked { accent-color: green }`. The painter fixes the rest: shapes and proportions, the white mark and the 45% outline alpha. Indicators stay visible when the control clips its content. The indicator always sits at the left, including for RTL labels. A slider with no bottom padding paints no track; checkbox and radio indicators still paint at the left edge, so keep their left padding. Disabled checkboxes, radios and sliders are dimmed by UA `opacity: 0.5`.

The pointer cursor follows the CSS `cursor` of the hovered element (`pointer`, `text`, `not-allowed`; `auto` and `default` use the default arrow). While a primary button is held, the pressed element keeps its cursor. The UA sheet sets `pointer` on buttons, checkboxes, radios and sliders, `text` on inputs and textareas, and `not-allowed` on disabled controls. `Renderer` reports the shape in `Output.Cursor`; the application applies it, for example through `wp_cursor_shape_manager_v1`. `Placeholder` paints dimmed text (half opacity) in an empty `Input` or `Textarea` until a value or preedit exists; it never enters the bound value. The `label` argument of `Input` and `Textarea` is not painted; place a visible label with `Text`.

`Checkbox` toggles `*bool`; `Radio(label, option, *string, ...)` selects an option in a string-valued group; `Slider(label, *float64, min, max, step, ...)` changes its pointer-backed value on arrow, Home/End and PageUp/Down keys. These controls never retain the model pointer. `Disabled(true)` blocks interaction. `Input` and `Textarea` bind `*string`; `Password(true)` masks the displayed string per Unicode grapheme and blocks copy/cut, but not paste. The editor stores cursor and anchor in UTF-8 byte offsets at extended-grapheme boundaries. Left/Right and selections are **logical**, not visual. Primary pointer press places the caret at the nearest shaped grapheme boundary, Shift+press extends from the existing anchor, and captured dragging extends even outside the control. A second press on the same control within 500 ms and 4 logical pixels selects exactly the word-iterator segment under that boundary; at a boundary the segment to the right wins, including whitespace or punctuation segments. An unrelated press resets this sequence. Pointer hit testing requires a measured text layout. Textarea Up/Down traverse wrapped visual lines at a retained preferred x; horizontal movement and edits reset it. The per-identity editor viewport scrolls vertically in Textarea and horizontally in unwrapped Input to keep the caret visible, clamping at the measured extent. Focused editors emit visual cluster highlight rectangles and a one-pixel caret inside the editor clip. At LTR/RTL run boundaries and soft wraps, caret painting, scrolling and preedit positioning use the preceding character's trailing edge. Up/Down navigation treats a shared soft-wrap offset as belonging to the following line. Password geometry maps offsets by grapheme, like the displayed mask. No undo/redo is implemented.

`internal/edit` supplies the headless clipboard (`ReadText(limit)`, `WriteText`) and IME (`Enable`, `Disable`, `Surrounding`, `CursorRect`, `ContentType`) ports. A read is limited to 1 MiB and rejected unless UTF-8. IME batches represent preedit, commit and delete-surrounding relative to the UTF-8 cursor, processed at done. The preedit is shaped inline at the model cursor with an underline and its own cursor commands, without changing the model or its normal text run until commit. Password preedit is masked per grapheme before shaping or entering the display list. Ordinary keyboard text is inserted while an IME port is active, except while a preedit is shown; an input method that grabs the keyboard receives its keys instead of the editor. The ports do not negotiate MIME types or own FDs; the application implements them and passes them in `RendererConfig`.

Controls are implemented in `internal/ui`; the root package re-exports their types. Display-list JSON snapshots under `internal/ui/testdata/control-display` cover every control's normal and hover states, interactive focus-visible and disabled states, checkbox/radio checked states, and Input LTR/Arabic selections and preedit. They are deterministic command snapshots, not raster screenshots. `Renderer` uses the same control tree and display list.

The additive UA rules for `checkbox`, `radio`, `slider`, `separator`, `spacer`, and `icon` live in `internal/css/ua.css`. Their dimensions and colors are regular computed CSS and can be overridden by author styles. The control helpers hard-code no paint values; only the indicator painter fixes the shape details listed above.

Sliders are left-to-right: minimum is at the left edge. CSS `direction` is not part of the supported CSS dialect; this is an explicit limitation, not an inferred text direction. Primary-pointer press/drag/release maps the computed content-box track to the min+n*step grid, clamps at both ends (a partial final step is not a stop) and keeps capture while dragging outside the slider. Keyboard steps use the same grid; NaN/Inf values normalize to the minimum.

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

`Menu.Submenu(label, options...)` adds an item that opens a nested menu to its right (to its left when there is no room). It opens when the pointer rests on the item for 300 ms, on a click, or with Right; Left or Escape closes it. The delay uses `Renderer.Deadline` (see [runtime](runtime.md)).

Keyboard: Down or Up on a focused trigger opens its menu. In an open menu, Up/Down move the highlight over enabled items and wrap, Home/End jump to the first/last one, Enter/Space activate, Escape closes the top menu level and Tab closes every menu and moves focus as usual. A click outside closes the menu.

`Open(&b)` hands the open state to the application: the menu reads `b` every frame and writes it back when it opens or closes itself. `MenuButton` and `Select` accept `Open`, `Disabled`, `Tooltip` and the CSS options; a disabled trigger never opens. `ContextMenu` options are listed below.

## Select

`Node.Select(label, options, &selected, opts...)` adds a drop-down that shows `selected` and lists `options` as checked menu items. It returns a `ChangeEvent` that reports a different pick. The menu opens on the current option. `label` names the control for accessibility and is not painted. A value not in `options` shows as empty; a nil `selected` never opens.

## Context menu

`Node.ContextMenu(options...)` on a `Pressable` opens a menu at the pointer on a secondary press; a new secondary press reopens it at the new point. It returns a `Menu` and true while it is open. It accepts `Open`, `Disabled`, `ID`, `Class` and `Inline`; the CSS options style the menu panel. `Key` and `Tooltip` are ignored (a diagnostic in debug builds). `Open(&b)` with `b` true before any secondary press shows the menu below the pressable. On any node other than a `Pressable` it does nothing (a diagnostic in debug builds).

## Dialog

`Frame.Dialog(&open, options...)` adds a modal dialog above everything built so far while `open` is true, and returns the dialog panel and true. A backdrop covers the viewport and blocks input below; pressing it does nothing. Escape sets `open` to false. Focus moves into the dialog, Tab cycles inside it, and focus returns to the previous control when it closes. Without `Key`, dialogs are identified by call order. Hiding the panel with CSS keeps the backdrop; set `open` to false to close the dialog.

```go
if d, ok := f.Dialog(&m.about); ok {
	d.Text("NeferGUI demo")
	if d.Button("Close").Activated() {
		m.about = false
	}
}
```

## Tooltip

`Tooltip(text)` belongs to every option family. The text shows below the element after the pointer rests on it, or on a descendant, for 500 ms. A press hides it until the pointer leaves. The tooltip never takes input. Like submenus, the delay needs a loop that honours `Renderer.Deadline`.
