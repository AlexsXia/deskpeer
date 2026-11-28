package clipboard

import "testing"

func TestDarwinClipboardHelpers(t *testing.T) {
	if got := appleScriptString("/tmp/a\"b\\c"); got != "\"/tmp/a\\\"b\\\\c\"" {
		t.Fatalf("quoted = %q", got)
	}
	if !clipboardInfoHasPNG("«class PNGf», 42") {
		t.Fatal("PNGf was not detected")
	}
	if clipboardInfoHasPNG("«class utf8», 3") {
		t.Fatal("text was detected as PNG")
	}
}
