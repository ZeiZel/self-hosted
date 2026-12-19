package sources

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
)

// cacheAuthentication binds the index to the controller's protected key and
// configured source. The key is provisioned out of band and never exported.
func cacheAuthentication(index Index, source Source) (string, error) {
	const keyPath = "/etc/selfhost/catalog-cache-key"
	info, err := os.Lstat(keyPath)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() < 32 || info.Size() > 4096 {
		return "", fmt.Errorf("a protected catalog cache key is required at %s", keyPath)
	}
	key, err := os.ReadFile(keyPath)
	if err != nil {
		return "", fmt.Errorf("cannot read protected catalog cache key")
	}
	index.Authentication = ""
	data, err := json.Marshal(struct {
		Index  Index  `json:"index"`
		Source Source `json:"source"`
	}{index, source})
	if err != nil {
		return "", err
	}
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write(data)
	return hex.EncodeToString(mac.Sum(nil)), nil
}

func verifyCacheAuthentication(index Index, source Source) error {
	want, err := cacheAuthentication(index, source)
	if err != nil {
		return err
	}
	actual, err := hex.DecodeString(index.Authentication)
	if err != nil {
		return fmt.Errorf("invalid signed catalog cache authentication")
	}
	expected, _ := hex.DecodeString(want)
	if !hmac.Equal(actual, expected) {
		return fmt.Errorf("signed catalog cache authentication failed")
	}
	return nil
}
