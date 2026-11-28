package clipboard

import "testing"

func TestValidate(t *testing.T) {
	if err := Validate(KindText, []byte("hello")); err != nil {
		t.Fatal(err)
	}
	if err := Validate(KindPNG, []byte{1, 2, 3}); err != nil {
		t.Fatal(err)
	}
	if err := Validate(0, []byte("x")); err == nil {
		t.Fatal("unknown kind accepted")
	}
	if err := Validate(KindText, nil); err == nil {
		t.Fatal("empty clipboard accepted")
	}
	if err := Validate(KindPNG, make([]byte, MaxBytes+1)); err == nil {
		t.Fatal("oversized clipboard accepted")
	}
}
