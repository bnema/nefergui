package main

import (
	"fmt"
	"time"

	"bnema.dev/nefergui"
)

type Model struct {
	Page, Name, Status string
	Notes              string
	NewPending         bool
	DarkMode           bool
	About              bool
	Density            string
	Volume             float64
	Tab                string
	WordWrap           bool
	FontSize           float64
	SaveUntil          time.Time // a fake save runs until then; zero when idle
	Saved              bool      // the "saved" alert is shown
	EditorWidth        float64   // editor pane width; the inspector takes the rest
	Files              nefergui.Selection
	Folders            [len(folders)]bool // expanded state per folder
	Data               dataSet
}

// sidebarFile is a sidebar tree leaf: page opens a demo page; an empty page
// is a sample document that only reports in the status bar.
type sidebarFile struct{ label, value, page string }

var folders = [...]struct {
	label, value string
	files        []sidebarFile
}{
	{"Documents", "documents", []sidebarFile{
		{"Untitled.txt", "home", "home"},
		{"notes.txt", "notes.txt", ""},
		{"todo.md", "todo.md", ""},
	}},
	{"Workspace", "workspace", []sidebarFile{
		{"Files table", "data", "data"},
		{"Preferences", "settings", "settings"},
	}},
}

// sidebarTree draws the folders and files; Activated opens the item, and a
// plain click on a page item opens it too, like the former navigation buttons.
func sidebarTree(parent nefergui.Node, m *Model) {
	tree, ev := parent.Tree(&m.Files, nefergui.Key("files"), nefergui.Class("files"))
	for i := range folders {
		f := &folders[i]
		group, branch := tree.TreeBranch(f.label, f.value, m.Folders[i], nefergui.Key(f.value))
		if branch.Toggled() {
			m.Folders[i] = !m.Folders[i]
		}
		if !m.Folders[i] {
			continue
		}
		for _, file := range f.files {
			group.TreeItem(file.label, file.value, nefergui.Key(file.value))
		}
	}
	if v, ok := ev.Activated(); ok {
		m.openFile(v)
	} else if ev.Changed() {
		m.openSingle()
	}
}

// openSingle opens the selected value when exactly one is selected. The lead
// is not used: Ctrl+click makes the toggled value the lead even when it
// removes it from the selection.
func (m *Model) openSingle() {
	if m.Files.Len() != 1 {
		return
	}
	for v := range m.Files.All() {
		m.openFile(v)
	}
}

// openFile opens the page of a sidebar value; sample documents only report.
func (m *Model) openFile(v string) {
	for i := range folders {
		for _, file := range folders[i].files {
			if file.value != v {
				continue
			}
			if file.page != "" {
				m.Page = file.page
			} else {
				m.Status = "Sample documents are not stored · " + file.label
			}
			return
		}
	}
}

// saveDuration is how long the fake save shows its progress bar.
const saveDuration = 2 * time.Second

// startSave begins a fake save; the progress bar requests frames until it ends.
func (m *Model) startSave(now time.Time) {
	m.SaveUntil = now.Add(saveDuration)
	m.Saved = false
	m.Status = "Saving…"
}

// tickSave finishes the fake save once its time has passed.
func (m *Model) tickSave(now time.Time) {
	if !m.SaveUntil.IsZero() && !now.Before(m.SaveUntil) {
		m.SaveUntil = time.Time{}
		m.Saved = true
		m.Status = "Saved · session only"
	}
}

func home(parent nefergui.Node, m *Model) {
	left, right, _ := parent.SplitPane(nefergui.Horizontal, &m.EditorWidth, 240, 1600, nefergui.Key("workspace"), nefergui.Class("workspace"))
	editor := left.Column(nefergui.Class("editor-pane"))
	tab := editor.Row(nefergui.Class("pane-bar"))
	tab.Text("Untitled.txt", nefergui.Class("document-title"))
	tab.Spacer(nefergui.Class("stretch"))
	tab.Text("Plain text", nefergui.Class("hint"))
	if editor.Textarea("Document", &m.Notes, nefergui.Key("document"), nefergui.Class("document-editor"), nefergui.Placeholder("Start writing…")).Changed() {
		m.NewPending = false
		m.Status = "Unsaved changes · session only"
	}
	if m.Saved && editor.Alert(nefergui.AlertSuccess, "Saved", "The document is kept for this session.", true, nefergui.Key("saved"), nefergui.Class("save-alert")).Dismissed() {
		m.Saved = false
	}
	aside := right.Aside(nefergui.Class("inspector"))
	aside.Text("PROPERTIES", nefergui.Class("eyebrow"))
	tabs := aside.Tabs(nefergui.Key("property-tabs"))
	tabs.Tab("General", "general", &m.Tab, nefergui.Key("general"))
	tabs.Tab("Advanced", "advanced", &m.Tab, nefergui.Key("advanced"))
	inspector := aside.TabPanel(m.Tab, nefergui.Class("property-panel"))
	if m.Tab == "advanced" {
		advanced(inspector, m)
	} else {
		general(inspector, m)
	}
	aside.Spacer(nefergui.Class("stretch"))
	aside.Text("Changes stay in this session.", nefergui.Class("hint"))
}

func general(inspector nefergui.Node, m *Model) {
	inspector.Text("Author", nefergui.Class("field-label"))
	inspector.Input("Author", &m.Name, nefergui.Key("name"), nefergui.Placeholder("Your name"))
	if inspector.Button("Apply", nefergui.Key("continue"), nefergui.Disabled(m.Name == "")).Activated() {
		m.Status = "Author set to " + m.Name + " · session only"
	}
	inspector.Separator()
	inspector.Text("Interface density", nefergui.Class("field-label"))
	inspector.Select("Interface density", densities, &m.Density, nefergui.Key("density"))
}

func advanced(inspector nefergui.Node, m *Model) {
	inspector.Text("Editor", nefergui.Class("field-label"))
	inspector.Switch("Word wrap", &m.WordWrap, nefergui.Key("word-wrap"))
	inspector.Text("Font size", nefergui.Class("field-label"))
	inspector.Number("Font size", &m.FontSize, 8, 32, 1, nefergui.Key("font-size"))
	inspector.Separator()
	inspector.Slider(fmt.Sprintf("Volume %.0f %%", m.Volume), &m.Volume, 0, 100, 5, nefergui.Key("volume"))
}

var densities = []string{"Comfortable", "Compact"}

// densityClass maps a density option to its CSS class without allocating.
func densityClass(density string) string {
	if density == "Compact" {
		return "compact"
	}
	return "comfortable"
}

func fileMenu(header nefergui.Node, m *Model) {
	menu, open := header.MenuButton("File", nefergui.Key("file"))
	if !open {
		return
	}
	if menu.Item("New").Activated() {
		m.requestNew()
	}
	if recent, ok := menu.Submenu("Recent"); ok {
		for _, name := range []string{"notes.txt", "todo.md", "draft.txt"} {
			if recent.Item(name).Activated() {
				m.Status = "Recent files are not stored · " + name
			}
		}
	}
	if menu.Item("Preferences").Activated() {
		m.Page = "settings"
		m.Files.Set("settings")
	}
	menu.Separator()
	if menu.Item("About").Activated() {
		m.About = true
	}
}

func about(f *nefergui.Frame, m *Model) {
	d, ok := f.Dialog(&m.About, nefergui.Class("about"))
	if !ok {
		return
	}
	d.Heading("NeferGUI demo", nefergui.Level(2))
	d.Text("An immediate-mode GUI drawn with Vulkan on Wayland.", nefergui.Class("muted"))
	if d.Button("Close", nefergui.Key("close-about")).Activated() {
		m.About = false
	}
}

func settings(parent nefergui.Node, m *Model) {
	bar := parent.Row(nefergui.Class("pane-bar"))
	bar.Text("Preferences", nefergui.Class("document-title"))
	pane := parent.Column(nefergui.Class("preferences-pane"))
	pane.Text("Appearance", nefergui.Class("field-label"))
	pane.Checkbox("Dark mode", &m.DarkMode, nefergui.Key("appearance"))
	pane.Text("Rendering", nefergui.Class("field-label"))
	pane.Text("Wayland · Vulkan · UTF-8", nefergui.Class("muted"))
	pane.Text("Document properties are available in the editor's right pane.", nefergui.Class("hint"))
}

// requestNew arms confirmation without changing the document. A second request
// discards it; editing or Cancel disarms the pending request.
func (m *Model) requestNew() {
	if m.Notes != "" && !m.NewPending {
		m.NewPending = true
		m.Status = "Click Discard & new to replace the current document"
		return
	}
	m.Notes = ""
	m.NewPending = false
	m.Page = "home"
	m.Files.Set("home")
	m.Status = "New document · session only"
}

func app(f *nefergui.Frame, m *Model) {
	theme := "light"
	if m.DarkMode {
		theme = "dark"
	}
	root := f.Root(nefergui.Class("app"), nefergui.Class(theme), nefergui.Class(densityClass(m.Density)))
	header := root.Header(nefergui.Class("header"))
	header.Heading("NeferGUI", nefergui.Level(1), nefergui.Class("logo"))
	fileMenu(header, m)
	newLabel := "New"
	if m.NewPending {
		newLabel = "Discard & new"
	}
	if header.Button(newLabel, nefergui.Key("new-document"), nefergui.Tooltip("Start an empty document")).Activated() {
		m.requestNew()
	}
	if m.NewPending && header.Button("Cancel", nefergui.Key("cancel-new")).Activated() {
		m.NewPending = false
		m.Status = "Ready"
	}
	m.tickSave(time.Now())
	if m.SaveUntil.IsZero() {
		if header.Button("Save", nefergui.Key("save"), nefergui.Tooltip("Pretend to save the document")).Activated() {
			m.startSave(time.Now())
		}
	} else if header.Button("Stop saving", nefergui.Key("stop-save")).Activated() {
		m.SaveUntil = time.Time{}
		m.Status = "Save cancelled"
	}
	header.Text("Untitled.txt", nefergui.Class("muted"))
	header.Spacer(nefergui.Class("stretch"))
	label := "Dark mode"
	if m.DarkMode {
		label = "Light mode"
	}
	if header.Button(label, nefergui.Key("dark-mode"), nefergui.Class("theme-toggle")).Activated() {
		m.DarkMode = !m.DarkMode
	}
	body := root.Row(nefergui.Class("body"))
	sidebar := body.Aside(nefergui.Class("sidebar"))
	sidebar.Text("DOCUMENTS", nefergui.Class("eyebrow"))
	sidebarTree(sidebar, m)
	sidebar.Spacer(nefergui.Class("stretch"))
	sidebar.Text("Local workspace", nefergui.Class("sidebar-note"))
	sidebar.Text("3 documents · in memory", nefergui.Class("hint"))
	content := body.Main(nefergui.Class("content"))
	switch m.Page {
	case "home":
		home(content, m)
	case "settings":
		settings(content, m)
	case "data":
		dataPage(content, m)
	}
	footer := root.Footer(nefergui.Class("status-bar"))
	footer.Text(m.Status)
	// The status bar is on every page, so the save animation (and the frames
	// it requests) runs until the save ends wherever the user goes.
	if !m.SaveUntil.IsZero() {
		footer.ProgressIndeterminate("", nefergui.Key("saving"), nefergui.Class("save-progress"))
	}
	footer.Spacer(nefergui.Class("stretch"))
	footer.Text("UTF-8   •   Plain text", nefergui.Class("hint"))
	about(f, m)
}
