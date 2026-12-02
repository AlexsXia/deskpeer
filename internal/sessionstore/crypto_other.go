//go:build !windows

package sessionstore

func tokenProtected() bool {
	return false
}

func protectToken(token []byte) ([]byte, error) {
	return protectTokenWithScope(token, false)
}

func protectTokenWithScope(token []byte, _ bool) ([]byte, error) {
	return append([]byte(nil), token...), nil
}

func unprotectToken(token []byte) ([]byte, error) {
	return append([]byte(nil), token...), nil
}
