package client

import (
	"errors"
	"net"
	"testing"
)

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

func TestRepairFakeTurnDNS(t *testing.T) {
	creds := ICECredentials{URLs: []string{
		"stun:stun.syngnat.top:3478",
		"turn:turn.syngnat.top:3478?transport=udp",
		"turns:turn.syngnat.top:5349?transport=tcp",
	}}
	lookup := func(host string) ([]net.IP, error) {
		switch host {
		case "turn.syngnat.top":
			return []net.IP{net.ParseIP("198.18.0.31")}, nil
		case "stun.syngnat.top":
			return []net.IP{net.ParseIP("23.132.252.108")}, nil
		default:
			return nil, errors.New("unexpected host")
		}
	}
	got := repairFakeTurnDNS(creds, lookup)
	if got.URLs[0] != creds.URLs[0] {
		t.Fatalf("STUN URL = %q", got.URLs[0])
	}
	if got.URLs[1] != "turn:23.132.252.108:3478?transport=udp" {
		t.Fatalf("TURN UDP URL = %q", got.URLs[1])
	}
	if got.URLs[2] != creds.URLs[2] {
		t.Fatalf("TURN TLS URL = %q", got.URLs[2])
	}
}
