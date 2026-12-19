// Package pipeline starts explicitly requested GitLab catalog pipelines.
package pipeline

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
)

var idPattern = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)
var projectPattern = regexp.MustCompile(`^[1-9][0-9]*$`)
var revisionPattern = regexp.MustCompile(`^[a-f0-9]{40,64}$`)
var refPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]*$`)

type Request struct{ URL, Project, Ref, Revision, Package, Action, Destination string }
type Result struct {
	ID     int64  `json:"id"`
	Status string `json:"status"`
	WebURL string `json:"webUrl,omitempty"`
}

func Trigger(ctx context.Context, r Request) (Result, error) {
	var out Result
	u, e := url.Parse(r.URL)
	if e != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return out, fmt.Errorf("GitLab URL must be an HTTPS address without credentials or query")
	}
	if !projectPattern.MatchString(r.Project) || !revisionPattern.MatchString(r.Revision) || !refPattern.MatchString(r.Ref) || strings.Contains(r.Ref, "..") || !idPattern.MatchString(r.Package) {
		return out, fmt.Errorf("invalid project, ref, revision or package")
	}
	switch r.Action {
	case "test", "package":
		if r.Destination != "" {
			return out, fmt.Errorf("destination is valid only for publish")
		}
	case "publish":
		d, e := url.Parse(r.Destination)
		if e != nil || d.Scheme != "oci" || d.Host == "" || d.User != nil || d.RawQuery != "" || d.Fragment != "" || strings.Trim(d.Path, "/") == "" {
			return out, fmt.Errorf("publish requires an OCI destination without credentials")
		}
	default:
		return out, fmt.Errorf("invalid pipeline action")
	}
	token := os.Getenv("SELFHOST_GITLAB_TOKEN")
	if token == "" {
		return out, fmt.Errorf("SELFHOST_GITLAB_TOKEN is required")
	}
	values := url.Values{"ref": {r.Ref}}
	for i, v := range [][2]string{{"SELFHOST_ACTION", r.Action}, {"SELFHOST_PACKAGE", r.Package}, {"SELFHOST_EXPECTED_SHA", r.Revision}, {"SELFHOST_DESTINATION", r.Destination}} {
		prefix := fmt.Sprintf("variables[%d]", i)
		values.Set(prefix+"[key]", v[0])
		values.Set(prefix+"[value]", v[1])
	}
	endpoint := strings.TrimRight(u.String(), "/") + "/api/v4/projects/" + r.Project + "/pipeline"
	req, e := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(values.Encode()))
	if e != nil {
		return out, e
	}
	req.Header.Set("PRIVATE-TOKEN", token)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	client := &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, e := client.Do(req)
	if e != nil {
		return out, fmt.Errorf("GitLab pipeline request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return out, fmt.Errorf("GitLab rejected pipeline request (HTTP %d)", resp.StatusCode)
	}
	var raw struct {
		ID     int64  `json:"id"`
		Status string `json:"status"`
		WebURL string `json:"web_url"`
	}
	if e = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&raw); e != nil || raw.ID <= 0 {
		return out, fmt.Errorf("GitLab returned an invalid pipeline response")
	}
	out.ID, out.Status = raw.ID, raw.Status
	if link, e := url.Parse(raw.WebURL); e == nil && link.Scheme == u.Scheme && link.Host == u.Host && link.User == nil {
		out.WebURL = link.String()
	}
	return out, nil
}
