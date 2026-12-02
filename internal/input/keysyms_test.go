package input

import "testing"

func TestX11KeyMappings(t *testing.T) {
	if keysym, ok := hidToX11Keysym(0x04); !ok || keysym != 'a' {
		t.Fatalf("HID A = %#x, %v", keysym, ok)
	}
	if keysym, ok := hidToX11Keysym(0x27); !ok || keysym != '0' {
		t.Fatalf("HID 0 = %#x, %v (want '0')", keysym, ok)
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
	if keysym, ok := keyNameToX11Keysym("cmd"); !ok || keysym != xkSuperL {
		t.Fatalf("cmd = %#x, %v", keysym, ok)
	}
}
