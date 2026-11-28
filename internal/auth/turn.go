package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"time"
)

func TURNCredentials(secret, userID string, ttl time.Duration, now time.Time) (string, string) {
	return TURNCredentialsWithNonce(secret, userID, randomNonce(), ttl, now)
}

func TURNCredentialsWithNonce(secret, userID, nonce string, ttl time.Duration, now time.Time) (string, string) {
	expires := now.Add(ttl).Unix()
	username := fmt.Sprintf("%d:%s:%s", expires, userID, nonce)
	mac := hmac.New(sha1.New, []byte(secret))
	_, _ = mac.Write([]byte(username))
	password := base64.StdEncoding.EncodeToString(mac.Sum(nil))
	return username, password
}

func randomNonce() string {
	var value [8]byte
	if _, err := rand.Read(value[:]); err != nil {
		panic(fmt.Sprintf("crypto/rand failed: %v", err))
	}
	return hex.EncodeToString(value[:])
}
