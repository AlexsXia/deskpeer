package clipboard

import "strings"

func appleScriptString(value string) string {
	value = strings.ReplaceAll(value, "\\", "\\\\")
	value = strings.ReplaceAll(value, "\"", "\\\"")
	value = strings.ReplaceAll(value, "\n", "\\n")
	value = strings.ReplaceAll(value, "\r", "\\r")
	return "\"" + value + "\""
}

func clipboardInfoHasPNG(info string) bool {
	return strings.Contains(info, "PNGf") || strings.Contains(strings.ToLower(info), "image/png")
}
