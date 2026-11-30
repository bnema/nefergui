package ui

import (
	"context"
	"errors"
	"testing"

	"bnema.dev/nefergui/internal/edit"
	"bnema.dev/nefergui/internal/text"
	"github.com/stretchr/testify/mock"
)

func TestAsyncPasteFrameAndCancellation(t *testing.T) {
	r := newRuntime()
	c := NewMockAsyncClipboard(t) // synchronous ReadText is not expected
	var contexts []context.Context
	var callbacks []func([]byte, error)
	c.EXPECT().ReadTextAsync(mock.Anything, edit.MaxClipboardBytes, mock.Anything).
		RunAndReturn(func(ctx context.Context, _ int, deliver func([]byte, error)) error {
			contexts = append(contexts, ctx)
			callbacks = append(callbacks, deliver)
			return nil
		})
	r.clipboard = asyncClipboard{c}
	name := ""
	var changed bool
	var diagnostics []string
	view := func(f *Frame) {
		changed = f.Root().Input("name", &name, Key("name")).Changed()
		diagnostics = f.Diagnostics()
	}
	r.Build(view)
	paste := func() {
		r.Queue(inputEvent{Target: r.Target(0), Kind: "edit-key", Text: "v", Ctrl: true})
		if !r.Build(view) {
			t.Fatal("no frame")
		}
		if changed {
			t.Fatal("paste changed before delivery")
		}
	}
	paste()
	paste()
	if contexts[0].Err() != context.Canceled {
		t.Fatal("old read not cancelled")
	}
	callbacks[0]([]byte("old"), nil)
	callbacks[1]([]byte("Ada"), nil)
	if !r.Build(view) || !changed || name != "Ada" {
		t.Fatalf("paste: changed=%v value=%q", changed, name)
	}
	paste()
	callbacks[2]([]byte{0xff}, nil)
	r.Build(view)
	if name != "Ada" || changed {
		t.Fatal("invalid UTF-8 accepted")
	}
	paste()
	callbacks[3](make([]byte, edit.MaxClipboardBytes+1), nil)
	r.Build(view)
	if name != "Ada" || changed {
		t.Fatal("oversize accepted")
	}
	paste()
	callbacks[4](nil, errors.New("transfer failed"))
	r.Build(view)
	if debugDiagnostics && len(diagnostics) != 1 {
		t.Fatalf("missing error diagnostic: %v", diagnostics)
	}
}

func TestPasteKeepsRootContextAlive(t *testing.T) {
	c := NewMockAsyncClipboard(t)
	tg := newMocktarget(t)
	rd, err := newRenderer(RendererConfig{Clipboard: c}, tg, text.DirectorySource("../../testdata/fonts"))
	if err != nil {
		t.Fatal(err)
	}
	r := rd.rt
	var contexts []context.Context
	var errsAtCall []error
	var callbacks []func([]byte, error)
	c.EXPECT().ReadTextAsync(mock.Anything, edit.MaxClipboardBytes, mock.Anything).
		RunAndReturn(func(ctx context.Context, _ int, deliver func([]byte, error)) error {
			contexts = append(contexts, ctx)
			errsAtCall = append(errsAtCall, ctx.Err())
			callbacks = append(callbacks, deliver)
			return nil
		})
	name := ""
	view := func(f *Frame) { f.Root().Input("name", &name, Key("name")) }
	r.Build(view)
	paste := func() {
		r.Queue(inputEvent{Target: r.Target(0), Kind: "edit-key", Text: "v", Ctrl: true})
		if !r.Build(view) {
			t.Fatal("no frame")
		}
	}
	paste()
	if errsAtCall[0] != nil {
		t.Fatalf("first paste born cancelled: %v", errsAtCall[0])
	}
	callbacks[0]([]byte("Ada"), nil)
	if !r.Build(view) || name != "Ada" {
		t.Fatalf("first paste not inserted: %q", name)
	}
	paste()
	paste()
	if errsAtCall[1] != nil || errsAtCall[2] != nil {
		t.Fatalf("later paste born cancelled: %v %v", errsAtCall[1], errsAtCall[2])
	}
	if contexts[1].Err() != context.Canceled {
		t.Fatal("previous paste not cancelled")
	}
	if contexts[2].Err() != nil {
		t.Fatal("current paste cancelled by its own start")
	}
	tg.EXPECT().Close().Return(nil)
	if err := rd.Close(); err != nil {
		t.Fatal(err)
	}
	if contexts[2].Err() != context.Canceled || r.pasteCtx.Err() != context.Canceled {
		t.Fatal("close did not cancel the in-flight paste and root")
	}
}
