package updates

import (
	"context"
	"crypto/ed25519"
	"crypto/x509"
	_ "embed"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
)

//go:embed release-key.pem
var releaseKey []byte

func parseKey(raw []byte) (ed25519.PublicKey, error) {
	block, _ := pem.Decode(raw)
	if block == nil {
		return nil, errors.New("this build has no key to check releases with")
	}
	parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	key, ok := parsed.(ed25519.PublicKey)
	if !ok {
		return nil, errors.New("the release key is not an Ed25519 public key")
	}
	return key, nil
}

func signedChecksums(ctx context.Context, rawKey []byte, base, version string) ([]byte, error) {
	key, err := parseKey(rawKey)
	if err != nil {
		return nil, err
	}
	sums, err := downloadSmall(ctx, base+"SHA256SUMS")
	if err != nil {
		return nil, err
	}
	signature, err := downloadSmall(ctx, base+"SHA256SUMS.sig")
	if err != nil {
		return nil, fmt.Errorf("%s was not installed, because its signature could not be read: %w", version, err)
	}
	if !ed25519.Verify(key, sums, signature) {
		return nil, fmt.Errorf("%s was not installed, because its signature does not match the key in this version of Campfire; see \"Check a release\" in the README", version)
	}
	return sums, nil
}

func downloadSmall(ctx context.Context, url string) ([]byte, error) {
	body, err := download(ctx, url)
	if err != nil {
		return nil, err
	}
	defer body.Close()
	return io.ReadAll(io.LimitReader(body, 64<<10))
}
