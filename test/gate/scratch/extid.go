//go:build lbatest

package scratch

import (
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// extensionID returns the ID that Chrome gives an extension with this manifest
// key: the first 32 hex digits of the SHA-256 of the DER key, mapped to a-p.
func extensionID(key string) (string, error) {
	der, err := base64.StdEncoding.DecodeString(key)
	if err != nil {
		return "", fmt.Errorf("scratch: manifest key: %w", err)
	}
	if _, err := x509.ParsePKIXPublicKey(der); err != nil {
		return "", fmt.Errorf("scratch: manifest key: %w", err)
	}
	sum := sha256.Sum256(der)
	id := make([]byte, 0, 32)
	for _, b := range sum[:16] {
		id = append(id, 'a'+b>>4, 'a'+b&0x0f)
	}
	return string(id), nil
}

// manifestID returns the extension ID of the unpacked extension in dir. It fails
// on a manifest with no key, because that ID would depend on the folder.
func manifestID(dir string) (string, error) {
	data, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		return "", fmt.Errorf("scratch: extension: %w", err)
	}
	var m struct {
		Key string `json:"key"`
	}
	if err := json.Unmarshal(data, &m); err != nil {
		return "", fmt.Errorf("scratch: extension manifest: %w", err)
	}
	if m.Key == "" {
		return "", errors.New("scratch: extension manifest has no key")
	}
	return extensionID(m.Key)
}
