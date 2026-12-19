package db

import (
	"database/sql"
	"fmt"
	"net/url"
	"regexp"
	"time"
)

type Endpoint struct {
	Name                  string `json:"name"`
	Kind                  string `json:"kind"`
	URL                   string `json:"url"`
	CredentialsRef        string `json:"-"`
	CredentialsConfigured bool   `json:"credentialsConfigured"`
}

var endpointName = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)

func ValidateEndpoint(e Endpoint) error {
	if !endpointName.MatchString(e.Name) {
		return fmt.Errorf("invalid endpoint name")
	}
	switch e.Kind {
	case "openai-compatible", "ollama", "mcp", "gpu":
	default:
		return fmt.Errorf("invalid endpoint kind")
	}
	u, err := url.Parse(e.URL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return fmt.Errorf("endpoint URL must not contain credentials, query or fragment")
	}
	if e.CredentialsRef != "" {
		ref, err := url.Parse(e.CredentialsRef)
		if err != nil || ref.Scheme != "vault" || ref.Host == "" || ref.User != nil || ref.RawQuery != "" || ref.Fragment != "" {
			return fmt.Errorf("endpoint credentials must be a Vault reference")
		}
		if u.Scheme != "https" {
			return fmt.Errorf("credential-backed endpoints require HTTPS")
		}
	}
	return nil
}
func (d *DB) AddEndpoint(e Endpoint) error {
	if err := ValidateEndpoint(e); err != nil {
		return err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := d.conn.Exec(`INSERT INTO external_endpoints(name,kind,url,credentials_ref,created_at,updated_at) VALUES(?,?,?,?,?,?)`, e.Name, e.Kind, e.URL, nullable(e.CredentialsRef), now, now)
	return err
}
func (d *DB) ListEndpoints() ([]Endpoint, error) {
	rows, e := d.conn.Query(`SELECT name,kind,url,COALESCE(credentials_ref,'') FROM external_endpoints ORDER BY name`)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Endpoint{}
	for rows.Next() {
		var item Endpoint
		if e = rows.Scan(&item.Name, &item.Kind, &item.URL, &item.CredentialsRef); e != nil {
			return nil, e
		}
		item.CredentialsConfigured = item.CredentialsRef != ""
		out = append(out, item)
	}
	return out, rows.Err()
}
func (d *DB) DeleteEndpoint(name string) error {
	result, e := d.conn.Exec(`DELETE FROM external_endpoints WHERE name=?`, name)
	if e != nil {
		return e
	}
	n, e := result.RowsAffected()
	if e != nil {
		return e
	}
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}
