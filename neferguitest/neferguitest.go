//go:build linux

// Package neferguitest provides a GPU-less Renderer for application tests.
//
// NewRenderer returns the real nefergui.Renderer, so Resize, Input, Render,
// Measure and Close run the same code as in the application: views are built,
// laid out with a bundled font and hit-tested, and focus, keys and pointer
// input behave as on screen. Nothing is drawn. Each Output reports only Buffer,
// Width, Height, Damage, Cursor and the input region; it holds no planes or
// file descriptors (all FDs are -1) and must never be handed to a Wayland
// transport. Released accepts any buffer until Close and Pending is always
// false. Animations and hover delays follow Deadline: drive time with
// testing/synctest rather than calling Render in an unbounded loop.
//
// The package embeds Noto Sans Regular (OFL-1.1, see LICENSE-Noto.txt), so
// tests need no installed fonts and render the same text metrics everywhere.
// Only importers of this package carry the font.
package neferguitest

import (
	_ "embed"

	"bnema.dev/nefergui"
	"bnema.dev/nefergui/internal/text"
	"bnema.dev/nefergui/internal/ui"
)

//go:embed NotoSans-Regular.ttf
var notoSans []byte

// NewRenderer returns a Renderer that draws nothing and needs no GPU or system
// fonts. It honours cfg.Styles, cfg.Clipboard and cfg.IME and ignores
// cfg.MainDevice, cfg.Formats and cfg.Transparent.
func NewRenderer(cfg nefergui.RendererConfig) (*nefergui.Renderer, error) {
	return ui.NewHeadlessRenderer(cfg, text.MemorySource{"NotoSans-Regular.ttf": notoSans})
}
