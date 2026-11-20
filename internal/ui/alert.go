package ui

// AlertKind selects an alert's reserved class and role.
type AlertKind uint8

const (
	AlertInfo AlertKind = iota
	AlertSuccess
	AlertWarning
	AlertError
)

var alertKinds = [...]struct{ class, role string }{
	AlertInfo:    {"info", "status"},
	AlertSuccess: {"success", "status"},
	AlertWarning: {"warning", "alert"},
	AlertError:   {"error", "alert"},
}

// AlertEvent reports what happened to an Alert this frame.
type AlertEvent struct{ dismissed bool }

// Dismissed reports a click (or Enter/Space) on the dismiss button.
func (e AlertEvent) Dismissed() bool { return e.dismissed }

// Alert shows an inline banner with an optional bold title, a message and,
// when dismissible, a "×" button. The kind class (info, success, warning,
// error) precedes author classes; an unknown kind is info.
func (n Node) Alert(kind AlertKind, title, message string, dismissible bool, options ...ContainerOption) AlertEvent {
	if int(kind) >= len(alertKinds) {
		kind = AlertInfo
	}
	k := alertKinds[kind]
	box := childPreset(n, "alert", k.role, "", false, k.class, options)
	if !box.valid() {
		return AlertEvent{}
	}
	if title != "" {
		t := childPreset(box, "text", "", "", false, "title", []ContainerOption(nil))
		t.element.text = title
	}
	box.Text(message)
	if !dismissible {
		return AlertEvent{}
	}
	b := childPreset(box, "button", "button", "\x00dismiss", true, "dismiss", []ButtonOption(nil))
	b.element.text = "×"
	return AlertEvent{activated(b)}
}
