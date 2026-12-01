package securemsg

import (
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"fmt"
	"sort"
	"strings"

	"syngnat.top/deskpeer/internal/identity"
)

const sdpFingerprintDomain = "deskpeer.sdp.fingerprint.v1"

// ExtractSDPFingerprints returns sorted, deduplicated canonical DTLS fingerprint lines from an SDP.
func ExtractSDPFingerprints(sdp string) ([]string, error) {
	seen := make(map[string]struct{})
	for _, rawLine := range strings.Split(sdp, "\n") {
		line := strings.TrimSpace(strings.TrimRight(rawLine, "\r"))
		if len(line) < len("a=fingerprint:") || !strings.EqualFold(line[:len("a=fingerprint:")], "a=fingerprint:") {
			continue
		}
		fields := strings.Fields(line[len("a=fingerprint:"):])
		if len(fields) != 2 || fields[0] == "" || fields[1] == "" {
			return nil, errors.New("malformed SDP fingerprint attribute")
		}
		canonical := "a=fingerprint:" + strings.ToLower(fields[0]) + " " + strings.ToUpper(fields[1])
		seen[canonical] = struct{}{}
	}
	if len(seen) == 0 {
		return nil, errors.New("sdp contains no DTLS fingerprint")
	}
	out := make([]string, 0, len(seen))
	for fp := range seen {
		out = append(out, fp)
	}
	sort.Strings(out)
	return out, nil
}

// HasEd25519PublicKey reports whether publicBundle encodes a valid Ed25519 public key.
func HasEd25519PublicKey(publicBundle string) bool {
	bundle, err := identity.ParsePublicBundle(publicBundle)
	if err != nil {
		return false
	}
	_, err = bundle.Ed25519PublicKey()
	return err == nil
}

func sdpFingerprintSigningInput(sessionID, fromDeviceID, toDeviceID, role, sdp string) ([]byte, error) {
	sessionID = strings.TrimSpace(sessionID)
	fromDeviceID = strings.TrimSpace(fromDeviceID)
	toDeviceID = strings.TrimSpace(toDeviceID)
	role = strings.ToLower(strings.TrimSpace(role))
	if sessionID == "" || fromDeviceID == "" || toDeviceID == "" {
		return nil, errors.New("session and device identifiers are required")
	}
	if role != "offer" && role != "answer" {
		return nil, fmt.Errorf("unsupported SDP role %q", role)
	}
	fps, err := ExtractSDPFingerprints(sdp)
	if err != nil {
		return nil, err
	}
	parts := make([]string, 0, 5+len(fps))
	parts = append(parts, sdpFingerprintDomain, sessionID, fromDeviceID, toDeviceID, role)
	parts = append(parts, fps...)
	return []byte(strings.Join(parts, "\n")), nil
}

// SignSDPFingerprint signs the canonical SDP DTLS fingerprint transcript with id's Ed25519 key.
func SignSDPFingerprint(id *identity.Identity, sessionID, fromDeviceID, toDeviceID, role, sdp string) (string, error) {
	if id == nil {
		return "", errors.New("identity is required")
	}
	priv, err := id.SigningKey()
	if err != nil {
		return "", err
	}
	input, err := sdpFingerprintSigningInput(sessionID, fromDeviceID, toDeviceID, role, sdp)
	if err != nil {
		return "", err
	}
	sig := ed25519.Sign(priv, input)
	return base64.RawStdEncoding.EncodeToString(sig), nil
}

// VerifySDPFingerprint verifies the Ed25519 signature over the canonical SDP DTLS fingerprint transcript.
func VerifySDPFingerprint(publicBundle, sessionID, fromDeviceID, toDeviceID, role, sdp, signature string) error {
	signature = strings.TrimSpace(signature)
	if signature == "" {
		return errors.New("missing DTLS fingerprint signature")
	}
	bundle, err := identity.ParsePublicBundle(publicBundle)
	if err != nil {
		return err
	}
	pub, err := bundle.Ed25519PublicKey()
	if err != nil {
		return err
	}
	rawSig, err := base64.RawStdEncoding.DecodeString(strings.TrimRight(signature, "="))
	if err != nil {
		return fmt.Errorf("decode DTLS fingerprint signature: %w", err)
	}
	if len(rawSig) != ed25519.SignatureSize {
		return fmt.Errorf("invalid DTLS fingerprint signature length: %d", len(rawSig))
	}
	input, err := sdpFingerprintSigningInput(sessionID, fromDeviceID, toDeviceID, role, sdp)
	if err != nil {
		return err
	}
	if !ed25519.Verify(pub, input, rawSig) {
		return errors.New("DTLS fingerprint signature mismatch")
	}
	return nil
}
