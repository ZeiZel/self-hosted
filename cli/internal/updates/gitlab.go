// Package updates reads GitLab update proposals without credentials in repository state.
package updates

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode"
)

type Proposal struct {
	ID          int      `json:"iid"`
	Title       string   `json:"title"`
	State       string   `json:"state"`
	Branch      string   `json:"source_branch"`
	Labels      []string `json:"labels"`
	URL         string   `json:"web_url"`
	Updated     string   `json:"updated_at"`
	SHA         string   `json:"sha"`
	MergeStatus string   `json:"detailed_merge_status"`
}

func List(ctx context.Context, history bool) ([]Proposal, error) {
	base, err := url.Parse(os.Getenv("SELFHOST_GITLAB_URL"))
	project, invalid := strconv.Atoi(os.Getenv("SELFHOST_GITLAB_PROJECT_ID"))
	if err != nil || base.Scheme != "https" || base.Hostname() == "" || base.User != nil || base.RawQuery != "" || base.Fragment != "" || invalid != nil || project <= 0 {
		return nil, fmt.Errorf("configure SELFHOST_GITLAB_URL and SELFHOST_GITLAB_PROJECT_ID")
	}
	file := os.Getenv("SELFHOST_GITLAB_TOKEN_FILE")
	info, err := os.Lstat(file)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() > 8192 {
		return nil, fmt.Errorf("a private SELFHOST_GITLAB_TOKEN_FILE is required")
	}
	token, err := os.ReadFile(file)
	if err != nil || strings.TrimSpace(string(token)) == "" {
		return nil, fmt.Errorf("GitLab token unavailable")
	}
	client := &http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	base = base.JoinPath("api/v4/projects", strconv.Itoa(project), "merge_requests")
	params := url.Values{"scope": {"all"}, "state": {"opened"}, "labels": {"selfhost-update"}, "order_by": {"updated_at"}, "per_page": {"100"}}
	if history {
		params.Set("state", "all")
	}
	list := []Proposal{}
	for page := 1; page <= 10; page++ {
		params.Set("page", strconv.Itoa(page))
		base.RawQuery = params.Encode()
		req, err := http.NewRequestWithContext(ctx, "GET", base.String(), nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("PRIVATE-TOKEN", strings.TrimSpace(string(token)))
		res, err := client.Do(req)
		if err != nil {
			return nil, fmt.Errorf("GitLab unavailable")
		}
		var items []Proposal
		err = json.NewDecoder(io.LimitReader(res.Body, 8<<20)).Decode(&items)
		res.Body.Close()
		if res.StatusCode != 200 || err != nil {
			return nil, fmt.Errorf("cannot read GitLab updates (HTTP %d)", res.StatusCode)
		}
		for _, item := range items {
			if strings.HasPrefix(item.Branch, "renovate/") && (!history || item.State != "opened") {
				item.Title = strings.Map(func(r rune) rune {
					if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
						return -1
					}
					return r
				}, item.Title)
				list = append(list, item)
			}
		}
		if res.Header.Get("X-Next-Page") == "" {
			return list, nil
		}
	}
	return nil, fmt.Errorf("update result exceeds 1000 proposals")
}
