package delegation

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"
)

var ErrNotFound = errors.New("Vault record not found")

type Record struct {
	Issuer          string `json:"issuer"`
	Subject         string `json:"subject"`
	Audience        string `json:"audience"`
	ProviderSubject string `json:"provider_subject"`
	AccessToken     string `json:"access_token"`
	RefreshToken    string `json:"refresh_token,omitempty"`
	ExpiresAt       string `json:"expires_at"`
	Revoked         bool   `json:"revoked"`
}
type Pending struct {
	RecordVersion   int    `json:"record_version"`
	SessionHash     string `json:"session_hash"`
	ProviderSubject string `json:"provider_subject"`
	Issuer          string `json:"issuer"`
	Subject         string `json:"subject"`
	Audience        string `json:"audience"`
	StateHash       string `json:"state_hash"`
	Verifier        string `json:"verifier"`
	ExpiresAt       string `json:"expires_at"`
}

func (v *Vault) kv(ctx context.Context, method, issuer, subject, target string, payload any) ([]byte, error) {
	if issuer == "" || subject == "" || !segment.MatchString(target) {
		return nil, errors.New("invalid credential scope")
	}
	st, e := os.Stat(v.config.AgentTokenFile)
	if e != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 {
		return nil, errors.New("Vault agent token unavailable")
	}
	b, e := os.ReadFile(v.config.AgentTokenFile)
	if e != nil || len(b) == 0 || len(b) > 8192 {
		return nil, errors.New("Vault agent token unavailable")
	}
	token := strings.TrimSpace(string(b))
	if token == "" {
		return nil, errors.New("Vault agent token unavailable")
	}
	hash := sha256.Sum256([]byte(issuer + "\x00" + subject))
	u, _ := url.Parse(v.config.URL)
	u.Path = path.Join("/v1", v.config.Mount, "data", hex.EncodeToString(hash[:]), target)
	var requestBody io.Reader
	if payload != nil {
		encoded, e := json.Marshal(payload)
		if e != nil {
			return nil, e
		}
		requestBody = bytes.NewReader(encoded)
	}
	req, e := http.NewRequestWithContext(ctx, method, u.String(), requestBody)
	if e != nil {
		return nil, e
	}
	req.Header.Set("X-Vault-Token", token)
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, e := v.client.Do(req)
	if e != nil {
		return nil, errors.New("Vault unavailable")
	}
	defer res.Body.Close()
	data, e := io.ReadAll(io.LimitReader(res.Body, (1<<20)+1))
	if e == nil && res.StatusCode == http.StatusNotFound {
		return nil, ErrNotFound
	}
	if e != nil || len(data) > 1<<20 || res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, errors.New("Vault record unavailable")
	}
	return data, nil
}
func (v *Vault) Read(ctx context.Context, issuer, subject, target string) (Record, int, error) {
	var envelope struct {
		Data struct {
			Data     Record `json:"data"`
			Metadata struct {
				Version int `json:"version"`
			} `json:"metadata"`
		} `json:"data"`
	}
	body, e := v.kv(ctx, http.MethodGet, issuer, subject, target, nil)
	if e != nil {
		return Record{}, 0, e
	}
	if json.Unmarshal(body, &envelope) != nil || envelope.Data.Metadata.Version <= 0 {
		return Record{}, 0, errors.New("invalid Vault record")
	}
	return envelope.Data.Data, envelope.Data.Metadata.Version, nil
}
func (v *Vault) Write(ctx context.Context, issuer, subject, target string, record Record, version int) error {
	_, e := v.kv(ctx, http.MethodPost, issuer, subject, target, map[string]any{"options": map[string]int{"cas": version}, "data": record})
	return e
}
func (v *Vault) WritePending(ctx context.Context, issuer, subject, target string, pending Pending) error {
	_, e := v.kv(ctx, http.MethodPost, issuer, subject, target+"-pending", map[string]any{"data": pending})
	return e
}
func (v *Vault) ReadPending(ctx context.Context, issuer, subject, target string) (Pending, error) {
	var envelope struct {
		Data struct {
			Data Pending `json:"data"`
		} `json:"data"`
	}
	body, e := v.kv(ctx, http.MethodGet, issuer, subject, target+"-pending", nil)
	if e != nil {
		return Pending{}, e
	}
	if json.Unmarshal(body, &envelope) != nil {
		return Pending{}, errors.New("invalid pending record")
	}
	return envelope.Data.Data, nil
}
func (v *Vault) ClearPending(ctx context.Context, issuer, subject, target string) error {
	_, e := v.kv(ctx, http.MethodDelete, issuer, subject, target+"-pending", nil)
	return e
}
