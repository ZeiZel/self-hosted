package personal

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"time"
)

// Personal API keys are never a fallback for failed OAuth. A Plane CE
// connection must explicitly opt in and pin its provider subject.
func (s *Server) credential(ctx context.Context, c Connection) (string, error) {
	id := c.Identity
	if !c.PersonalAPIKey {
		if s.oauth == nil {
			return "", errors.New("OAuth unavailable")
		}
		return s.oauth.Token(ctx, id.Issuer, id.Subject, c.CredentialAudience, c.CredentialTarget, c.ProviderSubject)
	}
	if c.Service != "plane" {
		return "", errors.New("unsupported personal token")
	}
	v, _, err := s.vault.Read(ctx, id.Issuer, id.Subject, c.CredentialTarget)
	expires, invalid := time.Parse(time.RFC3339, v.ExpiresAt)
	if err != nil || invalid != nil || !time.Now().Before(expires) || v.Revoked || v.AccessToken == "" || v.Issuer != id.Issuer || v.Subject != id.Subject || v.Audience != c.CredentialAudience || v.ProviderSubject != c.ProviderSubject {
		return "", errors.New("personal delegation unavailable")
	}
	return v.AccessToken, nil
}

type planeCall struct {
	Base, Workspace, Project, Item, Subject, Key string
}
type planeResponse struct {
	Status int
	Data   json.RawMessage
}

// RunPlane reads one pre-authorized operation from a private pipe, checks
// the account behind the token and exits. No server, shell or shared cache.
func RunPlane(in io.Reader, out io.Writer) error {
	var c planeCall
	if json.NewDecoder(io.LimitReader(in, 1<<16)).Decode(&c) != nil {
		return errors.New("invalid request")
	}
	u, e := url.Parse(c.Base)
	if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || !segment.MatchString(c.Workspace) || !segment.MatchString(c.Project) || !segment.MatchString(c.Item) || c.Subject == "" || c.Key == "" {
		return errors.New("invalid Plane scope")
	}
	client := http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	read := func(path string) ([]byte, int) {
		req, e := http.NewRequest("GET", strings.TrimRight(c.Base, "/")+path, nil)
		if e != nil {
			return nil, 502
		}
		req.Header.Set("X-API-Key", c.Key)
		response, e := client.Do(req)
		if e != nil {
			return nil, 502
		}
		defer response.Body.Close()
		if response.StatusCode == 401 || response.StatusCode == 403 || response.StatusCode == 404 {
			return nil, 403
		}
		raw, e := io.ReadAll(io.LimitReader(response.Body, (2<<20)+1))
		if e != nil || response.StatusCode != 200 || len(raw) > 2<<20 || !json.Valid(raw) || bytes.Contains(raw, []byte(c.Key)) {
			return nil, 502
		}
		return raw, 200
	}
	owner, status := read("/api/v1/users/me/")
	var person struct{ ID string }
	if status != 200 || json.Unmarshal(owner, &person) != nil || person.ID != c.Subject {
		if status == 200 {
			status = 403
		}
		return json.NewEncoder(out).Encode(planeResponse{Status: status})
	}
	raw, status := read("/api/v1/workspaces/" + c.Workspace + "/projects/" + c.Project + "/work-items/" + c.Item + "/")
	if status == 200 {
		var item struct {
			ID          string `json:"id"`
			Name        string `json:"name"`
			State       string `json:"state"`
			Description string `json:"description_html"`
			Sequence    int    `json:"sequence_id"`
		}
		if json.Unmarshal(raw, &item) != nil || item.ID != c.Item {
			return errors.New("unexpected Plane document")
		}
		raw, _ = json.Marshal(item)
	}
	return json.NewEncoder(out).Encode(planeResponse{status, raw})
}
func planeRead(parent context.Context, c Connection, project, item, key string) (planeResponse, error) {
	ctx, cancel := context.WithTimeout(parent, 18*time.Second)
	defer cancel()
	exe, e := os.Executable()
	if e != nil {
		return planeResponse{}, e
	}
	cmd := exec.CommandContext(ctx, exe, "plane-stdio")
	cmd.Env = []string{"LANG=C"}
	data, e := json.Marshal(planeCall{c.BaseURL, c.Workspace, project, item, c.ProviderSubject, key})
	if e != nil {
		return planeResponse{}, e
	}
	cmd.Stdin = bytes.NewReader(data)
	output, e := cmd.Output()
	if e != nil {
		return planeResponse{}, errors.New("Plane unavailable")
	}
	var result planeResponse
	if json.Unmarshal(output, &result) != nil || result.Status != 200 && result.Status != 403 && result.Status != 502 {
		return planeResponse{}, errors.New("invalid Plane response")
	}
	return result, nil
}
