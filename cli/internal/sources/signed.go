package sources

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

// FetchSignedIndex verifies the index and chart signatures before publishing a
// new cache index. The trusted key must be provisioned by the operator.
func FetchSignedIndex(ctx context.Context, root string, s Source, digest, image, key string, approve bool) (Index, error) {
	if err := Validate(s); err != nil {
		return Index{}, err
	}
	if s.Type != "oci" {
		return Index{}, fmt.Errorf("signed index fetch requires an OCI source")
	}
	credential := ""
	if s.CredentialsRef != "" {
		if !regexp.MustCompile(`^vault://[a-zA-Z0-9/_-]+$`).MatchString(s.CredentialsRef) {
			return Index{}, fmt.Errorf("invalid source credentials reference")
		}
		credential = fmt.Sprintf("%x", sha256.Sum256([]byte(s.CredentialsRef)))
	}
	if !ociDigest.MatchString(digest) || !pinnedImage.MatchString(image) {
		return Index{}, fmt.Errorf("signed index and sandbox require pinned digests")
	}
	approved, err := os.ReadFile("/etc/selfhost/catalog-fetch-image")
	if err != nil || strings.TrimSpace(string(approved)) != image {
		return Index{}, fmt.Errorf("configure the approved catalog verification image on this controller")
	}
	location := strings.TrimPrefix(s.Location, "oci://")
	if location == s.Location || !strings.HasSuffix(location, "/selfhost-index") {
		return Index{}, fmt.Errorf("OCI source must point to a selfhost-index repository")
	}
	if !filepath.IsAbs(key) || strings.ContainsAny(key, ",\r\n") {
		return Index{}, fmt.Errorf("an absolute trusted public key path is required")
	}
	info, err := os.Lstat(key)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 1<<20 {
		return Index{}, fmt.Errorf("invalid trusted public key")
	}
	keyBytes, err := os.ReadFile(key)
	if err != nil {
		return Index{}, err
	}
	stage, err := os.MkdirTemp("", "selfhost-signed-index-")
	if err != nil {
		return Index{}, err
	}
	defer os.RemoveAll(stage)
	key = filepath.Join(stage, "trust.pub")
	if err = os.WriteFile(key, keyBytes, 0644); err != nil {
		return Index{}, err
	}
	output := filepath.Join(stage, "output")
	if err = os.Mkdir(output, 0777); err != nil {
		return Index{}, err
	}
	if err = os.Chmod(output, 0777); err != nil {
		return Index{}, err
	}
	verify := func(ref string, pull bool) error {
		vars := map[string]any{"selfhost_verify_image": image, "selfhost_verify_ref": ref, "selfhost_verify_key": key, "selfhost_verify_output": output, "selfhost_verify_pull": pull, "selfhost_verify_credential": credential, "selfhost_verify_location": s.Location}
		data, err := json.Marshal(vars)
		if err != nil {
			return err
		}
		path := filepath.Join(stage, "verify.json")
		if err = os.WriteFile(path, data, 0600); err != nil {
			return err
		}
		cmd := exec.CommandContext(ctx, "ansible-playbook", "-i", "localhost,", "--connection=local", filepath.Join(root, "ansible", "verify_catalog_oci.yml"), "--extra-vars", "@"+path)
		cmd.Dir = filepath.Join(root, "ansible")
		if err = cmd.Run(); err != nil {
			return fmt.Errorf("OCI signature verification failed: %w", err)
		}
		return nil
	}
	if err = verify(location+"@"+digest, true); err != nil {
		return Index{}, err
	}
	entries, err := os.ReadDir(output)
	if err != nil || len(entries) != 1 || entries[0].Name() != "index.json" || entries[0].IsDir() || entries[0].Type()&os.ModeSymlink != 0 {
		return Index{}, fmt.Errorf("invalid signed catalog index payload")
	}
	data, err := os.ReadFile(filepath.Join(output, "index.json"))
	if err != nil || len(data) > 1<<20 {
		return Index{}, fmt.Errorf("invalid signed catalog index")
	}
	var entry struct {
		Package  string `json:"package"`
		Version  string `json:"version"`
		Digest   string `json:"digest"`
		Revision string `json:"revision"`
	}
	if json.Unmarshal(data, &entry) != nil || !idPattern.MatchString(entry.Package) || !chartVersion.MatchString(entry.Version) || !ociDigest.MatchString(entry.Digest) || !gitCommit.MatchString(entry.Revision) {
		return Index{}, fmt.Errorf("invalid signed catalog index entry")
	}
	chartRef := strings.TrimSuffix(location, "/selfhost-index") + "/" + entry.Package
	if err = verify(chartRef+"@"+entry.Digest, false); err != nil {
		return Index{}, err
	}
	chartSource := s
	chartSource.Location = "oci://" + chartRef
	expected := &signedExpectation{name: entry.Package, version: entry.Version, indexDigest: digest, keyDigest: fmt.Sprintf("%x", sha256.Sum256(keyBytes)), source: s}
	return fetch(ctx, root, chartSource, entry.Digest, "", image, "", approve, expected)
}
