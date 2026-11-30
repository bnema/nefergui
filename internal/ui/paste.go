package ui

import (
	"bnema.dev/nefergui/internal/edit"
	"context"
)

// startPaste is invoked during Build. A worker may only queue its completion;
// it must not touch the editor or any other frame-owned state.
func (r *runtime) startPaste(clipboard edit.AsyncClipboard, target *identity) error {
	if r.pasteCancel != nil {
		r.pasteCancel()
	}
	parent := r.pasteCtx
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithCancel(parent)
	r.pasteCancel = cancel
	r.mu.Lock()
	r.pasteID++
	id := r.pasteID
	r.mu.Unlock()
	err := clipboard.ReadTextAsync(ctx, edit.MaxClipboardBytes, func(data []byte, err error) {
		r.mu.Lock()
		current := r.pasteID == id && ctx.Err() == nil
		r.mu.Unlock()
		if current {
			r.Queue(inputEvent{Target: target, Kind: "paste-result", Text: string(data), Err: err})
		}
	})
	if err != nil {
		cancel()
	}
	return err
}

// cancelPastes cancels the in-flight paste and the root, so no paste can start
// after Close.
func (r *runtime) cancelPastes() {
	if r.pasteCancel != nil {
		r.pasteCancel()
	}
	if r.pasteRootCancel != nil {
		r.pasteRootCancel()
	}
}
