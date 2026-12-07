package tcprelay

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/pion/turn/v5"
)

// NewHMACAuthHandler returns a pion/turn AuthHandler byte-for-byte compatible
// with internal/auth.TURNCredentials (<unix-expiry>:<identity>:<nonce> with
// password = base64(HMAC-SHA1(secret, username))).
func NewHMACAuthHandler(secret, realm string, nowFn func() time.Time) turn.AuthHandler {
	if nowFn == nil {
		nowFn = time.Now
	}
	return func(ra *turn.RequestAttributes) (string, []byte, bool) {
		if strings.TrimSpace(secret) == "" || ra == nil || ra.Username == "" {
			return "", nil, false
		}
		effectiveRealm := realm
		if effectiveRealm == "" {
			effectiveRealm = ra.Realm
		} else if ra.Realm != "" && ra.Realm != effectiveRealm {
			return "", nil, false
		}
		if effectiveRealm == "" {
			return "", nil, false
		}

		expiry, userID, ok := parseTURNUsername(ra.Username)
		if !ok || expiry < nowFn().Unix() {
			return "", nil, false
		}

		expectedPass := computeHMACPassword(secret, ra.Username)
		return userID, turn.GenerateAuthKey(ra.Username, effectiveRealm, expectedPass), true
	}
}

func computeHMACPassword(secret, username string) string {
	mac := hmac.New(sha1.New, []byte(secret))
	_, _ = mac.Write([]byte(username))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func parseTURNUsername(username string) (expiry int64, userID string, ok bool) {
	expiryStr, rest, found := strings.Cut(username, ":")
	if !found || expiryStr == "" || rest == "" {
		return 0, "", false
	}
	expiry, err := strconv.ParseInt(expiryStr, 10, 64)
	if err != nil || expiry <= 0 || strconv.FormatInt(expiry, 10) != expiryStr {
		return 0, "", false
	}
	if idx := strings.LastIndex(rest, ":"); idx >= 0 {
		identity := rest[:idx]
		nonce := rest[idx+1:]
		if identity == "" || nonce == "" || !isCleanToken(identity) || !isCleanToken(nonce) {
			return 0, "", false
		}
		return expiry, identity, true
	}
	if !isCleanToken(rest) {
		return 0, "", false
	}
	return expiry, rest, true
}

func isCleanToken(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return false
		}
	}
	return true
}
