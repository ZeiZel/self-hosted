package api

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/ZeiZel/self-hosted/cli/internal/instances"
	"gopkg.in/yaml.v3"
)

type PanelLink struct {
	Feature, Environment, Namespace, Title, URL string
	Subject                                     string
}
type panelItem struct {
	Title  string `json:"title"`
	Detail string `json:"detail"`
	URL    string `json:"url,omitempty"`
}

func (a *control) panel(w http.ResponseWriter, r *http.Request, g SessionGrant) {
	feature := r.PathValue("feature")
	if !slices.Contains([]string{"vpn", "ai", "ci", "updates", "logs", "profiles"}, feature) || !slices.Contains(g.Features, feature) || !slices.Contains(g.Permissions, feature+":read") {
		problem(w, 403, "Panel not available in this scope")
		return
	}
	list, e := a.scoped(g)
	if e != nil {
		problem(w, 503, "Inventory unavailable")
		return
	}
	rows := []panelItem{}
	for _, link := range a.PanelLinks {
		if link.Environment != g.Environment || link.Namespace != g.Namespace || link.Feature != feature || link.Subject != "" && link.Subject != g.DirectoryID {
			continue
		}
		u, e := url.Parse(link.URL)
		if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			continue
		}
		rows = append(rows, panelItem{link.Title, "Open with personal sign-in", u.String()})
	}
	var routing struct {
		Cluster string                                               `yaml:"selfhostVPNCluster"`
		Clients map[string]struct{ Namespace, Mode, Gateway string } `yaml:"selfhostVPN"`
	}
	if feature == "vpn" {
		path, e := instances.Path(a.Repository, g.Environment)
		if e != nil {
			problem(w, 503, "Invalid environment")
			return
		}
		data, e := os.ReadFile(filepath.Join(filepath.Dir(path), "vpn-routing.yaml"))
		if !os.IsNotExist(e) && (e != nil || yaml.Unmarshal(data, &routing) != nil || routing.Cluster != a.Cluster) {
			problem(w, 503, "Routing configuration unavailable")
			return
		}
	}
	for _, i := range list {
		if !i.Enabled {
			continue
		}
		switch feature {
		case "vpn":
			if c, ok := routing.Clients[i.Release]; ok && c.Namespace == g.Namespace {
				rows = append(rows, panelItem{i.Release, "Desired route · " + c.Mode + " · " + c.Gateway, ""})
			}
		case "ai", "ci":
			allowed := map[string][]string{"ai": {"ai-gateway", "mcp-broker", "contextforge", "n8n", "ollama", "vllm"}, "ci": {"gitlab", "gitlab-runner", "harbor", "backstage", "flipt", "plane"}}
			if slices.Contains(allowed[feature], i.PackageRef) {
				rows = append(rows, panelItem{i.Release, i.PackageRef + " · " + i.Version, ""})
			}
		case "updates":
			for _, policy := range a.InstancePolicies {
				if policy.Instance != instanceID(i) {
					continue
				}
				for _, v := range policy.Versions {
					if v.From == i.Version && v.Compatible && time.Now().Before(v.ExpiresAt) {
						rows = append(rows, panelItem{i.Release, v.Action + " · " + v.From + " → " + v.To + " · expires " + v.ExpiresAt.UTC().Format(time.RFC3339), ""})
					}
				}
			}
		}
	}
	respond(w, 200, rows)
}
