// Package delegation resolves per-subject delegated credentials from Vault.
package delegation

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"regexp"
	"strings"
	"time"
)

type Config struct {
	URL            string `json:"url"`
	Mount          string `json:"mount"`
	AgentTokenFile string `json:"agentTokenFile"`
}
type Vault struct {
	config Config
	client *http.Client
}

var segment = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

func New(c Config) (*Vault, error) {
	u, e := url.Parse(c.URL)
	if e != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path != "" && u.Path != "/" || !segment.MatchString(c.Mount) || c.AgentTokenFile == "" {
		return nil, errors.New("invalid Vault credential configuration")
	}
	return &Vault{config: c, client: &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

// Token reads a Vault KV v2 record keyed by issuer/sub and target. Vault must
// hold an OAuth token for this exact subject and target; no shared fallback exists.
func (v *Vault) Token(ctx context.Context, issuer, subject, target, audience string) (string, error) {
	if issuer == "" || subject == "" || audience == "" || !segment.MatchString(target) {
		return "", errors.New("invalid credential scope")
	}
	st, e := os.Stat(v.config.AgentTokenFile)
	if e != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 {
		return "", errors.New("Vault agent token unavailable")
	}
	b, e := os.ReadFile(v.config.AgentTokenFile)
	if e != nil || len(b) == 0 || len(b) > 8192 {
		return "", errors.New("Vault agent token unavailable")
	}
	agent := strings.TrimSpace(string(b))
	if agent == "" {
		return "", errors.New("Vault agent token unavailable")
	}
	hash := sha256.Sum256([]byte(issuer + "\x00" + subject))
	u, _ := url.Parse(v.config.URL)
	u.Path = path.Join("/v1", v.config.Mount, "data", hex.EncodeToString(hash[:]), target)
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if e != nil {
		return "", e
	}
	req.Header.Set("X-Vault-Token", agent)
	res, e := v.client.Do(req)
	if e != nil {
		return "", errors.New("Vault unavailable")
	}
	defer res.Body.Close()
	data, e := io.ReadAll(io.LimitReader(res.Body, (1<<20)+1))
	if e != nil || len(data) > 1<<20 || res.StatusCode != 200 {
		return "", errors.New("delegated credential unavailable")
	}
	var record struct {
		Data struct {
			Data struct {
				Issuer      string `json:"issuer"`
				Subject     string `json:"subject"`
				Audience    string `json:"audience"`
				AccessToken string `json:"access_token"`
				ExpiresAt   string `json:"expires_at"`
				Revoked     bool   `json:"revoked"`
			} `json:"data"`
		} `json:"data"`
	}
	if json.Unmarshal(data, &record) != nil {
		return "", errors.New("invalid delegated credential")
	}
	item := record.Data.Data
	expiry, e := time.Parse(time.RFC3339, item.ExpiresAt)
	if e != nil || !time.Now().Before(expiry) || item.Revoked || item.Issuer != issuer || item.Subject != subject || item.Audience != audience || item.AccessToken == "" {
		return "", fmt.Errorf("delegated credential unavailable")
	}
	return item.AccessToken, nil
}
