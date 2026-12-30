package auth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"strings"
)

type browserKey struct{}

func WithBrowser(ctx context.Context, mark string) context.Context {
	return context.WithValue(ctx, browserKey{}, mark)
}

func Browser(ctx context.Context) string {
	mark, _ := ctx.Value(browserKey{}).(string)
	return mark
}

func NewBrowserMark(passwordHash string) (string, error) {
	id, _, err := NewToken()
	if err != nil {
		return "", err
	}
	return id + "." + signBrowser(passwordHash, id), nil
}

func BrowserID(passwordHash, mark string) (id string, ok bool) {
	id, signature, _ := strings.Cut(mark, ".")
	if !hmac.Equal([]byte(signature), []byte(signBrowser(passwordHash, id))) {
		return "", false
	}
	return id, true
}

func signBrowser(passwordHash, id string) string {
	mac := hmac.New(sha256.New, []byte(passwordHash))
	mac.Write([]byte("browser:" + id))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
