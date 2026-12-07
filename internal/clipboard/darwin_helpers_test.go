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
	envWithoutUTF8 := ensureUTF8Env([]string{"PATH=/usr/bin:/bin", "LANG=C"})
	foundUTF8 := false
	for _, kv := range envWithoutUTF8 {
		if kv == "LC_CTYPE=UTF-8" {
			foundUTF8 = true
		}
	}
	if !foundUTF8 {
		t.Fatalf("ensureUTF8Env did not inject LC_CTYPE=UTF-8: %v", envWithoutUTF8)
	}
	envWithUTF8 := ensureUTF8Env([]string{"LANG=en_US.UTF-8"})
	if len(envWithUTF8) != 1 {
		t.Fatalf("ensureUTF8Env duplicated UTF-8 locale: %v", envWithUTF8)
	}
}
