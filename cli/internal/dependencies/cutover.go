package dependencies

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/ZeiZel/self-hosted/cli/internal/instances"
)

// Cutovers are reviewed, environment-specific input, independent of provider
// provisioning. No client silently follows an endpoint changed for another one.
type Cutover struct {
	Provider string          `json:"provider"`
	Version  string          `json:"version"`
	Topology string          `json:"topology"`
	Endpoint string          `json:"endpoint"`
	Owner    string          `json:"owner"`
	Backup   string          `json:"backup"`
	Rollback string          `json:"rollback"`
	Usage    string          `json:"usage"`
	Evidence map[string]bool `json:"evidence"`
	Digest   string          `json:"valuesSHA256"`
}

var digestPattern = regexp.MustCompile("^[a-f0-9]{64}$")
var componentID = regexp.MustCompile("^[a-z0-9][-a-z0-9]*$")
var serverName = regexp.MustCompile("^[a-z0-9][-a-z0-9.]*[a-z0-9]$")

func CutoverValues(root string, i instances.Instance, p Provider) (map[string]any, string, error) {
	fail := func(reason string) (map[string]any, string, error) {
		return nil, "", fmt.Errorf("%s/%s %s cutover: %s", i.Namespace, i.Release, p.Capability, reason)
	}
	for _, part := range []string{i.Cluster, i.Environment, i.Namespace, i.Release, p.Capability} {
		if !componentID.MatchString(part) {
			return fail("invalid scope")
		}
	}
	dir, err := os.OpenRoot(filepath.Join(root, "kubernetes", "envs"))
	if err != nil {
		return fail("environment unavailable")
	}
	defer dir.Close()
	base := filepath.Join(i.Environment, "cutovers", i.Cluster, i.Namespace, i.Release, p.Capability)
	data, err := dir.ReadFile(base + ".json")
	var c Cutover
	if err != nil || len(data) > 65536 || json.Unmarshal(data, &c) != nil || c.Owner == "" || c.Provider != p.ID || c.Version != p.Version || c.Backup == "" || c.Rollback == "" || !digestPattern.MatchString(c.Digest) {
		return fail("supply a reviewed provider, owner, backup, rollback and values digest")
	}
	if !serverName.MatchString(c.Endpoint) || strings.Contains(c.Endpoint, "..") {
		return fail("expected a DNS name")
	}
	required := []string{"clientCompatible", "tlsVerified", "scopedCredentials", "networkPolicy", "restore", "writesPaused"}
	switch p.Capability {
	case "redis":
		if !strings.HasPrefix(strings.TrimPrefix(p.Version, "v"), "8.") {
			return fail("Redis 8 required")
		}
		switch c.Topology {
		case "standalone", "sentinel", "external":
		case "cluster":
			if i.PackageRef == "gitlab" {
				return fail("GitLab does not support cluster mode")
			}
		default:
			return fail("invalid Redis topology")
		}
		if c.Usage != "cache" && c.Usage != "durable" {
			return fail("select durable or cache usage")
		}
		if c.Usage == "durable" {
			required = append(required, "noEviction", "queueReconciled")
		}
		if (i.PackageRef == "n8n" || i.PackageRef == "gitlab") && c.Usage != "durable" {
			return fail("queues require durable non-evicting storage")
		}
	case "s3":
		switch c.Topology {
		case "single", "distributed", "ha", "external":
		default:
			return fail("invalid S3 topology")
		}
		required = append(required, "multipart", "presigned", "pathStyle", "versioningReviewed", "lifecycleReviewed", "countMatched", "checksumsMatched", "bucketIsolation")
	default:
		return fail("unsupported provider")
	}
	for _, test := range required {
		if !c.Evidence[test] {
			return fail("missing readiness evidence for " + test)
		}
	}
	raw, err := dir.ReadFile(base + ".values.json")
	var values map[string]any
	if err != nil || len(raw) > 1<<20 || fmt.Sprintf("%x", sha256.Sum256(raw)) != c.Digest || json.Unmarshal(raw, &values) != nil || len(values) == 0 {
		return fail("reviewed JSON value file missing or changed")
	}
	if !strings.Contains(string(raw), c.Endpoint) || !safeOverrides(values) {
		return fail("expected the reviewed endpoint and reference-only credentials")
	}
	return values, c.Usage, nil
}
func safeOverrides(v any) bool {
	switch item := v.(type) {
	case map[string]any:
		for name, child := range item {
			k := strings.ToLower(strings.ReplaceAll(name, "_", ""))
			switch k {
			case "password", "token", "apikey", "accesskey", "secretkey", "privatekey", "secrets", "stringdata", "legacysecretsallowed", "privileged", "hostnetwork", "hostpid", "hostpath":
				return false
			}
			if !safeOverrides(child) {
				return false
			}
		}
	case []any:
		for _, child := range item {
			if !safeOverrides(child) {
				return false
			}
		}
	case string:
		if strings.Contains(item, "://") && strings.Contains(item, "@") {
			return false
		}
	}
	return true
}
