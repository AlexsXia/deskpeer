package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestManagedAgentAppBundleRequiresBundleMetadata(t *testing.T) {
	root := t.TempDir()
	bundle := filepath.Join(root, "DeskPeerAgent.app")
	executable := filepath.Join(bundle, "Contents", "MacOS", "deskpeer-agent")
	if err := os.MkdirAll(filepath.Dir(executable), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bundle, "Contents", "Info.plist"), []byte("plist"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := managedAgentAppBundle(executable)
	if err != nil {
		t.Fatal(err)
	}
	if got != bundle {
		t.Fatalf("bundle = %q, want %q", got, bundle)
	}
	if _, err := managedAgentAppBundle(filepath.Join(root, "deskpeer-agent")); err == nil ||
		!strings.Contains(err.Error(), "DeskPeerAgent.app") {
		t.Fatalf("raw executable error = %v", err)
	}
}

func TestPermissionDoctorArgsRepairBeforeRequest(t *testing.T) {
	path := filepath.Join("tmp", "permission.json")
	want := []string{
		"doctor", "--repair", "--request", "--json",
		"--capture=true", "--input=true", "--write-status", path,
	}
	if got := permissionDoctorArgs(true, path); !reflect.DeepEqual(got, want) {
		t.Fatalf("args = %#v, want %#v", got, want)
	}
	check := permissionDoctorArgs(false, path)
	if len(check) != 6 || check[0] != "doctor" || check[1] == "--repair" {
		t.Fatalf("check args = %#v", check)
	}
}
