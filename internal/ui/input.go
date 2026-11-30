package ui

// InputKind classifies an InputEvent.
type InputKind uint8

const (
	InputPointerMotion InputKind = iota + 1
	InputPointerPress
	InputPointerRelease
	InputPointerAxis
	InputPointerLeave
	InputKey
	InputFocusIn
	InputFocusOut
	InputReset // platform dropped queued input; treat held state as released
)

// Modifiers is a bit set of keyboard modifiers held during a key or pointer
// event. ModShift, ModCtrl, ModAlt and ModSuper report held keys; ModCapsLock
// and ModNumLock report the latched lock state. The Renderer never reads the
// lock bits, so they never change shortcuts or text entry. Views see the held
// keys of a pointer press through PressEvent.Modifiers; an application that
// shows a lock indicator records the lock bits of Input.Modifiers in its own
// model.
type Modifiers uint8

const (
	ModShift Modifiers = 1 << iota
	ModCtrl
	ModAlt
	ModSuper
	ModCapsLock
	ModNumLock
)
