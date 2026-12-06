//go:build linux

package ui

import (
	"bnema.dev/nefergui/internal/layout"
	"bnema.dev/nefergui/internal/presentation/session"
	"bnema.dev/nefergui/internal/text"
)

// NewHeadlessRenderer returns a Renderer that builds, lays out and routes
// input like NewRenderer but opens no GPU and draws nothing. Every Render that
// builds a frame reports it with only Buffer, Width and Height set and every
// file descriptor at -1: the Output holds no planes or open descriptors and
// must never reach a transport. It reads fonts from fonts and ignores
// cfg.MainDevice, cfg.Formats and cfg.Transparent.
func NewHeadlessRenderer(cfg RendererConfig, fonts text.FontSource) (*Renderer, error) {
	return newRenderer(cfg, &headlessTarget{}, fonts)
}

// headlessTarget is the GPU-less target: one always-free buffer of the size
// last given to Resize.
type headlessTarget struct{ w, h int32 }

func (t *headlessTarget) Resize(width, height int32) { t.w, t.h = width, height }

func (t *headlessTarget) Draw(_ []layout.Command, _ float64, out *session.Output) (bool, error) {
	*out = session.Output{
		Buffer: 1, Width: t.w, Height: t.h, ReleaseFD: -1,
		Acquire: session.Timeline{FD: -1}, Release: session.Timeline{FD: -1},
	}
	return true, nil
}

func (*headlessTarget) Released(uint64) error { return nil }
func (*headlessTarget) Waiting() bool         { return false }
func (*headlessTarget) Close() error          { return nil }
