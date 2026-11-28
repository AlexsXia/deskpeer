package client

import "testing"

func TestOverrideTurnIP(t *testing.T) {
	creds := ICECredentials{URLs: []string{
		"turn:turn.syngnat.top:3478?transport=udp",
		"turn:turn.syngnat.top:3478?transport=tcp",
		"turns:turn.syngnat.top:5349?transport=tcp",
	}}
	got := OverrideTurnIP(creds, "23.132.252.108")
	if got.URLs[0] != "turn:23.132.252.108:3478?transport=udp" {
		t.Fatalf("udp URL = %q", got.URLs[0])
	}
	if got.URLs[1] != "turn:23.132.252.108:3478?transport=tcp" {
		t.Fatalf("tcp URL = %q", got.URLs[1])
	}
	if got.URLs[2] != creds.URLs[2] {
		t.Fatalf("TLS URL should keep its hostname: %q", got.URLs[2])
	}
	if unchanged := OverrideTurnIP(creds, ""); unchanged.URLs[0] != creds.URLs[0] {
		t.Fatal("empty IP should leave credentials unchanged")
	}
}
