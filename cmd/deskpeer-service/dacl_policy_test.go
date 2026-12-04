package main

import "testing"

func TestBuildSharedServiceSDDLDeduplicatesAndValidatesSIDs(t *testing.T) {
	got := buildSharedServiceSDDL(
		"",
		"invalid-sid",
		" S-1-5-21-100-200-300-1001 ",
		"S-1-5-21-100-200-300-1001",
		"S-1-5-21-100-200-300-1002",
		"S-1-5-(bad)",
	)
	want := "D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;FA;;;S-1-5-21-100-200-300-1001)(A;OICI;FA;;;S-1-5-21-100-200-300-1002)"
	if got != want {
		t.Fatalf("buildSharedServiceSDDL = %q, want %q", got, want)
	}
	if priv := buildPrivateServiceLogSDDL(); priv != "D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)" {
		t.Fatalf("buildPrivateServiceLogSDDL = %q", priv)
	}
}
