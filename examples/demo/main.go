// Command demo shows a desktop document workspace (toolbar, file tree sidebar,
// a resizable split between the text editor and the properties pane, a
// sortable 10 000-row files table, light and dark themes) in a Wayland window.
//
// NeferGUI draws and neferclient owns the Wayland window. NeferGUI imports no
// Wayland library; bnema.dev/neferclient/gui hosts the renderer on the
// window: gui.Surface builds it, presents frames and forwards input, and
// gui.Router sends each event to it and the rest to this program.
//
// Everything runs on one owner goroutine: the loop in run waits for a wake-up,
// calls Conn.Dispatch, then Surface.Draw.
package main

import (
	"context"
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"bnema.dev/neferclient"
	"bnema.dev/neferclient/gui"
	"bnema.dev/nefergui"
)

//go:embed app.css
var stylesheet []byte

// demo handles the events the window's Surface does not take, plus the
// frame count.
type demo struct {
	neferclient.NopHandler // methods this program does not need

	s             *gui.Surface[Model]
	frames, shown int // -frames limit and frames acknowledged so far
	done          bool
	err           error
}

func main() {
	frames := flag.Int("frames", 0, "redraw continuously and exit after this many frames (0: run until closed)")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, *frames); err != nil {
		fmt.Fprintln(os.Stderr, "demo:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, frames int) (err error) {
	styles, err := writeStyles()
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(styles) }() // a temporary file

	conn, err := neferclient.Connect(ctx, "") // WAYLAND_DISPLAY
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	model := &Model{
		Page: "home", Status: "Ready", Density: "Comfortable", Volume: 40, Tab: "general", WordWrap: true, FontSize: 14,
		EditorWidth: 480, Files: nefergui.Selection{Multiple: true}, Folders: [len(folders)]bool{true, true},
		Data:  newDataSet(dataRows),
		Notes: "Project notes\n\nA native text workspace built with NeferGUI.\n\nSelect text, edit a paragraph, or paste from your clipboard.\nUse the properties pane to try radio buttons and the slider.\n\nEverything stays in memory for this session.",
	}
	model.Files.Set("home")
	d := &demo{frames: frames}
	// Close the connection first (it destroys every Wayland object), then
	// free the renderer and its GPU resources.
	defer func() {
		err = errors.Join(err, conn.Close())
		if d.s != nil {
			err = errors.Join(err, d.s.CloseAfterConn())
		}
	}()
	surf, err := conn.NewToplevel("NeferGUI — Untitled.txt", 960, 640)
	if err != nil {
		return fmt.Errorf("window: %w", err)
	}
	d.s = gui.NewSurface(conn, surf, gui.Config{Renderer: nefergui.RendererConfig{Styles: styles}}, model, app)
	router := gui.NewRouter(d)
	router.Add(d.s)

	for !d.done {
		select {
		case <-ctx.Done():
			return nil // interrupt or SIGTERM: a clean exit
		case <-conn.Wake():
			if err = conn.Dispatch(router); err != nil {
				return fmt.Errorf("dispatch: %w", err)
			}
		case <-d.s.Wake(): // another goroutine asked for a frame
		case <-d.s.Timer(): // a frame waits for a buffer, or a delayed redraw (tooltip, submenu)
		}
		if d.err != nil {
			return d.err
		}
		if err = d.s.Draw(); err != nil {
			return err
		}
	}
	return nil
}

// writeStyles writes the embedded stylesheet to a private temporary file:
// RendererConfig.Styles takes a path.
func writeStyles() (string, error) {
	f, err := os.CreateTemp("", "nefergui-demo-*.css")
	if err != nil {
		return "", fmt.Errorf("stylesheet: %w", err)
	}
	_, err = f.Write(stylesheet)
	if err = errors.Join(err, f.Close()); err != nil {
		_ = os.Remove(f.Name()) // the write error matters more
		return "", fmt.Errorf("stylesheet: %w", err)
	}
	return f.Name(), nil
}

// Frame runs after the window's Surface saw the frame callback: with -frames
// it asks for the next frame until the limit.
func (d *demo) Frame(neferclient.SurfaceID) {
	d.shown++
	if d.frames > 0 {
		if d.shown >= d.frames {
			d.done = true
			return
		}
		d.s.Invalidate()
	}
}

func (d *demo) Closed(neferclient.SurfaceID) { d.done = true }

func (d *demo) Error(err error) {
	if d.err == nil {
		d.err = err
	}
}
