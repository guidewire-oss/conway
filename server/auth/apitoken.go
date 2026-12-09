package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"strings"
)

// APITokenPrefix marks an access token, so it is told apart from a session
// token and a leaked one can be found by secret scanners.
const APITokenPrefix = "cwy_"

// apiTokenShown is how much of a token identifies it in lists.
const apiTokenShown = len(APITokenPrefix) + 8

// NewAPIToken makes an access token from 256 random bits. It returns the
// token (shown to its owner once), the prefix that identifies it afterwards,
// and the SHA-256 that is stored in its place.
func NewAPIToken() (token, prefix string, hash []byte) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		panic("auth: no system randomness: " + err.Error())
	}
	token = APITokenPrefix + base64.RawURLEncoding.EncodeToString(raw)
	return token, token[:apiTokenShown], HashAPIToken(token)
}

// HashAPIToken is the stored form of a token. A fast hash is enough: the
// token is 256 random bits, so there is nothing to guess.
func HashAPIToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// IsAPIToken reports whether a bearer credential is an access token.
func IsAPIToken(credential string) bool {
	return strings.HasPrefix(credential, APITokenPrefix)
}
