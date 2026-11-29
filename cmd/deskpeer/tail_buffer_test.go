package main

import "testing"

func TestTailBufferKeepsMostRecentBytes(t *testing.T) {
	buffer := newTailBuffer(4)
	if _, err := buffer.Write([]byte("abcdef")); err != nil {
		t.Fatal(err)
	}
	if got := buffer.String(); got != "cdef" {
		t.Fatalf("String() = %q, want cdef", got)
	}
	if _, err := buffer.Write([]byte("g")); err != nil {
		t.Fatal(err)
	}
	if got := buffer.String(); got != "defg" {
		t.Fatalf("String() = %q, want defg", got)
	}
}
