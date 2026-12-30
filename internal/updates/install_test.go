package updates

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testAsset = "campfire-linux-amd64"

func newKey(t *testing.T) ([]byte, ed25519.PrivateKey) {
	t.Helper()
	public, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(public)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}), private
}

func releaseFiles(version, binary string, private ed25519.PrivateKey) map[string]string {
	sums := fmt.Sprintf("%x  VERSION\n%x  %s\n", sha256.Sum256([]byte(version+"\n")), sha256.Sum256([]byte(binary)), testAsset)
	return map[string]string{
		"SHA256SUMS":     sums,
		"SHA256SUMS.sig": string(ed25519.Sign(private, []byte(sums))),
		testAsset:        binary,
	}
}

func stageRelease(t *testing.T, key []byte, files map[string]string) (exe, staged string, err error) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := files[strings.TrimPrefix(r.URL.Path, "/v1.2.3/")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, body)
	}))
	defer srv.Close()
	exe = filepath.Join(t.TempDir(), "campfire")
	if err := os.WriteFile(exe, []byte("old binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	staged, err = stage(context.Background(), key, srv.URL+"/", exe, "v1.2.3", testAsset)
	return exe, staged, err
}

func checkFile(t *testing.T, path, want string) {
	t.Helper()
	if got, err := os.ReadFile(path); err != nil || string(got) != want {
		t.Fatalf("%s: %q, %v; want %q", path, got, err, want)
	}
}

func TestStageAndReplace(t *testing.T) {
	key, private := newKey(t)
	exe, staged, err := stageRelease(t, key, releaseFiles("v1.2.3", "new binary", private))
	if err != nil {
		t.Fatal(err)
	}
	checkFile(t, exe, "old binary")
	if err := Replace(exe, staged); err != nil {
		t.Fatal(err)
	}
	checkFile(t, exe, "new binary")
	checkFile(t, exe+".previous", "old binary")
}

func TestStageRefusesAReleaseItCannotTrust(t *testing.T) {
	key, private := newKey(t)
	_, stranger := newKey(t)
	for name, c := range map[string]struct {
		key    []byte
		signer ed25519.PrivateKey
		from   string
		change func(map[string]string)
		want   string
	}{
		"damaged binary":          {want: "checksum", change: func(f map[string]string) { f[testAsset] = "damaged" }},
		"no signature":            {want: "signature", change: func(f map[string]string) { delete(f, "SHA256SUMS.sig") }},
		"empty signature":         {want: "signature", change: func(f map[string]string) { f["SHA256SUMS.sig"] = "" }},
		"checksums changed":       {want: "signature", change: func(f map[string]string) { f["SHA256SUMS"] += "\n" }},
		"another key":             {want: "signature", signer: stranger},
		"an older signed release": {want: "another release", from: "v1.0.0"},
		"a build without a key":   {want: "no key", key: []byte("There is no release key yet.")},
	} {
		t.Run(name, func(t *testing.T) {
			if c.key == nil {
				c.key = key
			}
			if c.signer == nil {
				c.signer = private
			}
			if c.from == "" {
				c.from = "v1.2.3"
			}
			files := releaseFiles(c.from, "new binary", c.signer)
			if c.change != nil {
				c.change(files)
			}
			exe, _, err := stageRelease(t, c.key, files)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("got %v, want an error about %q", err, c.want)
			}
			checkFile(t, exe, "old binary")
			if left, err := os.ReadDir(filepath.Dir(exe)); err != nil || len(left) != 1 {
				t.Fatalf("staged file was not cleaned up: %v, %v", left, err)
			}
		})
	}
}

func TestReleaseKeyIsAPublicKey(t *testing.T) {
	if !bytes.Contains(releaseKey, []byte("-----BEGIN")) {
		t.Skip("the release key hasn't been added")
	}
	if _, err := parseKey(releaseKey); err != nil {
		t.Fatal(err)
	}
}
