# NeferGUI

> [!IMPORTANT]
> **Deprecated: use [`bnema.dev/libnefer/gui`](https://git.bnema.dev/libnefer).** The renderer, its test helpers and the examples are in `bnema.dev/libnefer/gui`. The package that hosts it on a Wayland surface is `bnema.dev/libnefer/gui/host`. This module gets no more changes; its published versions stay available.

A pure-Go GUI renderer for Linux: build your view from the current model, style it with CSS, and draw it with Vulkan into DMA-BUF buffers. Controls return events during the view call. No cgo required.

NeferGUI imports no Wayland library. Your application owns the Wayland client (connection, surface, linux-dmabuf feedback, buffer import, seat events) and drives a `Renderer`. [bnema.dev/neferclient](https://github.com/bnema/neferclient) is a client toolkit built for this, and its `bnema.dev/neferclient/gui` package hosts a `Renderer` on a neferclient surface: it builds the renderer from dmabuf feedback, presents frames and forwards input, the cursor and the input region.

> [!WARNING]
> **Early development.** Pre-1.0: expect bugs and breaking changes between minor versions. Platform accessibility is not connected.

## A small example

The view is plain Go. The model type is yours.

```go
type Model struct{ Count int }

view := func(f *nefergui.Frame, m *Model) {
	root := f.Root().Column()
	root.Text("Hello, Wayland!")
	if root.Button("Count", nefergui.Key("count")).Activated() {
		m.Count++
	}
	root.Text(fmt.Sprintf("Clicked %d times", m.Count))
}
```

The client loop, on one owner goroutine:

```go
r, err := nefergui.NewRenderer(nefergui.RendererConfig{MainDevice: dev, Formats: formats})
r.Resize(320, 200, 1)          // on configure and scale changes
r.Input(&nefergui.Input{...})  // for each pointer, key and focus event

var out nefergui.Output
if ok, err := r.Render(&out, &model, view); ok && err == nil {
	// import out.Planes as a wl_buffer when out.NewBuffer, attach with the
	// acquire/release points, commit
}
r.Released(buffer) // when out.ReleaseFD becomes readable
```

`RendererConfig.Styles` loads your own CSS; default styles work without it. See `ExampleRenderer` and [runtime](docs/runtime.md) for the full contract.

## Testing views

`neferguitest.NewRenderer` returns a real `Renderer` that needs no GPU and no installed fonts (it embeds Noto Sans). Views are built, laid out and hit-tested as on screen, so tests can drive focus, keys and pointer input with `Input` and `Render` and check the model. It draws nothing: never hand its `Output` to a Wayland transport. See [runtime](docs/runtime.md#testing-without-a-gpu).

## Demo

[`examples/demo`](examples/demo) is a document workspace (toolbar, file tree sidebar, resizable editor/properties split, sortable 10 000-row files table, light and dark themes) in a Wayland window, hosted by `neferclient/gui`. It lives in its own module, so NeferGUI does not depend on neferclient, and it always builds against the NeferGUI code in this checkout:

```sh
cd examples && go run ./demo
```

## Requirements

Go 1.27, `libvulkan.so.1` and usable fonts. The GPU must export DMA-BUF and support DRM syncobj timelines (kernel 6.6 or later for eventfd waits). The compositor, reached through your Wayland client, must offer linux-dmabuf and linux-drm-syncobj; fractional scaling also needs viewporter. No X11 or software-rendering fallback.

```sh
go get bnema.dev/nefergui
```

## Documentation

- [Controls](docs/controls.md) and [layout](docs/layout.md)
- [CSS properties and limitations](docs/css.md)
- [Runtime requirements and behavior](docs/runtime.md) and [troubleshooting](docs/troubleshooting.md)
- [Performance](docs/performance.md)

## License

[GNU GPL v3](LICENSE). Third-party code and test fonts retain their own licenses and attribution.
