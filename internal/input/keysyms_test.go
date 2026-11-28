package input

import "testing"

func TestX11KeyMappings(t *testing.T) {
	if keysym, ok := hidToX11Keysym(0x04); !ok || keysym != 'a' {
		t.Fatalf("HID A = %#x, %v", keysym, ok)
	}
	if keysym, ok := hidToX11Keysym(0x28); !ok || keysym != xkReturn {
		t.Fatalf("HID Enter = %#x, %v", keysym, ok)
	}
	if keysym, ok := keyNameToX11Keysym("pageup"); !ok || keysym != xkPageUp {
		t.Fatalf("PageUp = %#x, %v", keysym, ok)
	}
	if keysym, ok := asciiToX11Keysym(':'); !ok || keysym != ':' {
		t.Fatalf("colon = %#x, %v", keysym, ok)
	}
}
