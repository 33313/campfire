package auth

import (
	"crypto/rand"
	"encoding/base32"
	"strings"
)

const recoveryCodeLen = 16

func NewRecoveryCode() (string, error) {
	raw := make([]byte, recoveryCodeLen*5/8)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	s := strings.ToLower(base32.StdEncoding.EncodeToString(raw))
	return s[:4] + "-" + s[4:8] + "-" + s[8:12] + "-" + s[12:], nil
}

func HashRecoveryCode(code string) (hash string, ok bool) {
	code = strings.ToLower(strings.NewReplacer("-", "", " ", "").Replace(strings.TrimSpace(code)))
	if len(code) != recoveryCodeLen {
		return "", false
	}
	return HashToken(code), true
}
