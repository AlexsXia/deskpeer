package securemsg

import (
	"crypto/ed25519"
	"encoding/base64"
	"strings"
	"testing"

	"syngnat.top/deskpeer/internal/identity"
)

func TestExtractSDPFingerprintsNormalizesDedupesAndSorts(t *testing.T) {
	sdp := strings.Join([]string{
		"v=0",
		"m=video 9 UDP/TLS/RTP/SAVPF 96",
		"A=Fingerprint:SHA-256 aa:bb:cc:dd",
		"m=application 9 UDP/DTLS/SCTP webrtc-datachannel",
		"a=fingerprint:sha-512 11:22:33",
		"a=fingerprint:sha-256 AA:BB:CC:DD",
	}, "\r\n")

	fps, err := ExtractSDPFingerprints(sdp)
	if err != nil {
		t.Fatalf("ExtractSDPFingerprints error: %v", err)
	}
	if len(fps) != 2 {
		t.Fatalf("expected 2 deduplicated fingerprints, got %v", fps)
	}
	if fps[0] != "a=fingerprint:sha-256 AA:BB:CC:DD" || fps[1] != "a=fingerprint:sha-512 11:22:33" {
		t.Fatalf("unexpected normalized fingerprints: %v", fps)
	}

	if _, err := ExtractSDPFingerprints("v=0\r\nm=video 9 UDP 96\r\n"); err == nil {
		t.Fatal("expected error when SDP has no fingerprint")
	}
}

func TestSDPFingerprintSignAndVerifyRoundtripAndRejectsTampering(t *testing.T) {
	id, err := identity.Generate()
	if err != nil {
		t.Fatal(err)
	}
	other, err := identity.Generate()
	if err != nil {
		t.Fatal(err)
	}
	pub, err := id.PublicBundle()
	if err != nil {
		t.Fatal(err)
	}
	otherPub, err := other.PublicBundle()
	if err != nil {
		t.Fatal(err)
	}
	if !HasEd25519PublicKey(pub) {
		t.Fatal("expected HasEd25519PublicKey=true for generated bundle")
	}
	if HasEd25519PublicKey("") || HasEd25519PublicKey("x25519-public") {
		t.Fatal("expected HasEd25519PublicKey=false for invalid bundle")
	}

	sdp := "v=0\r\na=fingerprint:sha-256 01:02:03:04\r\n"
	sig, err := SignSDPFingerprint(id, "sess-1", "dev-a", "dev-b", "offer", sdp)
	if err != nil {
		t.Fatalf("SignSDPFingerprint: %v", err)
	}
	if err := VerifySDPFingerprint(pub, "sess-1", "dev-a", "dev-b", "offer", sdp, sig); err != nil {
		t.Fatalf("VerifySDPFingerprint valid failed: %v", err)
	}

	tamperedSDP := "v=0\r\na=fingerprint:sha-256 FF:EE:DD:CC\r\n"
	if err := VerifySDPFingerprint(pub, "sess-1", "dev-a", "dev-b", "offer", tamperedSDP, sig); err == nil {
		t.Fatal("expected error on tampered fingerprint")
	}
	if err := VerifySDPFingerprint(pub, "sess-2", "dev-a", "dev-b", "offer", sdp, sig); err == nil {
		t.Fatal("expected error on swapped session ID")
	}
	if err := VerifySDPFingerprint(pub, "sess-1", "dev-b", "dev-a", "offer", sdp, sig); err == nil {
		t.Fatal("expected error on swapped device IDs")
	}
	if err := VerifySDPFingerprint(pub, "sess-1", "dev-a", "dev-b", "answer", sdp, sig); err == nil {
		t.Fatal("expected error on mismatched role")
	}
	if err := VerifySDPFingerprint(otherPub, "sess-1", "dev-a", "dev-b", "offer", sdp, sig); err == nil {
		t.Fatal("expected error on wrong public key")
	}
	if err := VerifySDPFingerprint(pub, "sess-1", "dev-a", "dev-b", "offer", sdp, ""); err == nil {
		t.Fatal("expected error on empty signature")
	}
	if err := VerifySDPFingerprint(pub, "sess-1", "dev-a", "dev-b", "offer", sdp, "not!valid!b64"); err == nil {
		t.Fatal("expected error on malformed base64")
	}
}

func TestSDPFingerprintDeterministicCrossPlatformVector(t *testing.T) {
	seed := make([]byte, ed25519.SeedSize)
	for i := range seed {
		seed[i] = byte(i + 1)
	}
	priv := ed25519.NewKeyFromSeed(seed)
	pub := priv.Public().(ed25519.PublicKey)
	id := &identity.Identity{
		Ed25519Private: base64.RawStdEncoding.EncodeToString(seed),
		Ed25519Public:  base64.RawStdEncoding.EncodeToString(pub),
	}
	bundle, err := id.PublicBundle()
	if err != nil {
		t.Fatal(err)
	}
	sdp := "v=0\r\na=fingerprint:sha-256 AA:BB:CC:DD\r\n"
	sig, err := SignSDPFingerprint(id, "sess-vec", "ctrl-1", "agent-1", "offer", sdp)
	if err != nil {
		t.Fatal(err)
	}
	const wantVector = "EcxQM19fxk/GA/IZvPZ4uGMpkbAM6BK5Iai5zxG9pDW9VWeXVsJ5R3OfvYPxbU+Jkx5DGxUjAlpwTrzmOcMhCQ"
	if sig != wantVector {
		t.Fatalf("sig = %q, want %q", sig, wantVector)
	}
	if err := VerifySDPFingerprint(bundle, "sess-vec", "ctrl-1", "agent-1", "offer", sdp, sig); err != nil {
		t.Fatalf("VerifySDPFingerprint failed: %v", err)
	}
}
