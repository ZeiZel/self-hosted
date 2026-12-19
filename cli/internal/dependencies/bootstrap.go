package dependencies

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/ZeiZel/self-hosted/cli/internal/instances"
)

// InitialBinding is a non-secret client contract for a new installation.
// Existing sites must go through CutoverValues, including recovery evidence.
type InitialBinding struct {
	Provider      string         `json:"provider"`
	Endpoint      string         `json:"endpoint"`
	Mode          string         `json:"mode"`
	Usage         string         `json:"usage,omitempty"`
	CredentialRef string         `json:"credentialRef"`
	Owner         string         `json:"owner"`
	TLS           bool           `json:"tls"`
	Values        map[string]any `json:"values"`
}

func InitialValues(root string, i instances.Instance, name string) (InitialBinding, error) {
	var b InitialBinding
	for _, part := range []string{i.Cluster, i.Environment, i.Namespace, i.Release, name} {
		if !componentID.MatchString(part) {
			return b, fmt.Errorf("invalid client scope")
		}
	}
	rel := filepath.Join(i.Environment, "bootstrap", i.Cluster, i.Namespace, i.Release, name+".json")
	dir, err := os.OpenRoot(filepath.Join(root, "kubernetes", "envs"))
	if err != nil {
		return b, err
	}
	defer dir.Close()
	data, err := dir.ReadFile(rel)
	if err != nil || len(data) > 1<<20 {
		return b, fmt.Errorf("supply a reviewed new-install client binding at envs/%s", rel)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if dec.Decode(&b) != nil || dec.Decode(new(any)) != io.EOF || b.Provider != name || !b.TLS || strings.TrimSpace(b.Owner) == "" || !serverName.MatchString(b.Endpoint) || strings.Contains(b.Endpoint, "..") || !regexp.MustCompile(`^vault://[a-zA-Z0-9_-]+/data/[a-zA-Z0-9_-]+(/[a-zA-Z0-9_-]+)*$`).MatchString(b.CredentialRef) || len(b.Values) == 0 || !safeOverrides(b.Values) {
		return b, fmt.Errorf("invalid or unscoped client binding %s", rel)
	}
	switch name {
	case "redis":
		if b.Mode != "external" && b.Mode != "standalone" && b.Mode != "sentinel" && (b.Mode != "cluster" || i.PackageRef == "gitlab") {
			return b, fmt.Errorf("unsupported topology for %s", rel)
		}
		if b.Usage != "durable" && (b.Usage != "cache" || i.PackageRef == "gitlab" || i.PackageRef == "n8n") {
			return b, fmt.Errorf("invalid Redis workload class in %s", rel)
		}
	case "seaweedfs":
		if b.Mode != "external" && b.Mode != "single" && b.Mode != "distributed" && b.Mode != "ha" {
			return b, fmt.Errorf("invalid storage topology for %s", rel)
		}
	default:
		return b, fmt.Errorf("unsupported bootstrap provider")
	}
	raw, _ := json.Marshal(b.Values)
	if !bytes.Contains(raw, []byte(b.Endpoint)) {
		return b, fmt.Errorf("missing reviewed endpoint in %s", rel)
	}
	return b, nil
}
