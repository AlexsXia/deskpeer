package input

// Cursor shape tokens synchronized between host OS and controller UI.
const (
	CursorDefault    = "default"
	CursorPointer    = "pointer"
	CursorText       = "text"
	CursorMove       = "move"
	CursorResizeEW   = "resize-ew"
	CursorResizeNS   = "resize-ns"
	CursorResizeNWSE = "resize-nwse"
	CursorResizeNESW = "resize-nesw"
	CursorNotAllowed = "not-allowed"
	CursorCrosshair  = "crosshair"
	CursorProgress   = "progress"
	CursorWait       = "wait"
	CursorHelp       = "help"
	CursorNone       = "none"
)

// mapCursorHandle resolves a native cursor visibility flag and handle into a
// platform-neutral DeskPeer cursor shape token.
func mapCursorHandle(showing bool, handle uintptr, known map[uintptr]string) string {
	if !showing {
		return CursorNone
	}
	if shape, ok := known[handle]; ok && shape != "" {
		return shape
	}
	return CursorDefault
}
