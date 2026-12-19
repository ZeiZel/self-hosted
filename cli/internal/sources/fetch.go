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

var pinnedImage = regexp.MustCompile(`^[a-z0-9][a-z0-9._:/-]*@sha256:[a-f0-9]{64}$`)
var gitCommit = regexp.MustCompile(`^[a-f0-9]{40}$`)
var ociDigest = regexp.MustCompile(`^sha256:[a-f0-9]{64}$`)
var artifactName = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)
var chartVersion = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+([-+][A-Za-z0-9.-]+)?$`)

// Fetch invokes only the isolated Ansible fetch workflow; raw source credentials
// are never placed in arguments, environment variables, or local index files.
func Fetch(ctx context.Context, root string, s Source, reference, artifact, image, subdir string, approve bool) (Index, error) {
	return fetch(ctx, root, s, reference, artifact, image, subdir, approve, nil)
}
func fetch(ctx context.Context, root string, s Source, reference, artifact, image, subdir string, approve bool, expected *signedExpectation) (Index, error) {
	if err := Validate(s); err != nil {
		return Index{}, err
	}
	if s.Type == "local" {
		return Index{}, fmt.Errorf("use local source update")
	}
	credential := ""
	if s.CredentialsRef != "" {
		if !regexp.MustCompile("^vault://[a-zA-Z0-9/_-]+$").MatchString(s.CredentialsRef) || strings.ContainsAny(s.Location, "{}\r\n") {
			return Index{}, fmt.Errorf("invalid source reference")
		}
		credential = fmt.Sprintf("%x", sha256.Sum256([]byte(s.CredentialsRef)))
		// Only a controller allowlist may authorize an image to receive a private mount.
		approved, err := os.ReadFile("/etc/selfhost/catalog-fetch-image")
		if err != nil || strings.TrimSpace(string(approved)) != image {
			return Index{}, fmt.Errorf("configure the approved fetch image on this controller")
		}
	}
	if !pinnedImage.MatchString(image) {
		return Index{}, fmt.Errorf("a digest-pinned fetch image is required")
	}
	switch s.Type {
	case "git":
		if !gitCommit.MatchString(reference) {
			return Index{}, fmt.Errorf("Git source requires a full commit ID")
		}
	case "helm":
		if !artifactName.MatchString(artifact) || !chartVersion.MatchString(reference) {
			return Index{}, fmt.Errorf("Helm source requires a chart name and exact version")
		}
	case "oci":
		if !ociDigest.MatchString(reference) {
			return Index{}, fmt.Errorf("OCI source requires a sha256 digest")
		}
	default:
		return Index{}, fmt.Errorf("unsupported source type")
	}
	dir := filepath.Join(root, "kubernetes", ".selfhost-cache", "incoming")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return Index{}, err
	}
	stage, err := os.MkdirTemp(dir, "fetch-")
	if err != nil {
		return Index{}, err
	}
	defer os.RemoveAll(stage)
	exportDir := filepath.Join(stage, "export")
	if err = os.Mkdir(exportDir, 0777); err != nil {
		return Index{}, err
	}
	if err = os.Chmod(exportDir, 0777); err != nil {
		return Index{}, err
	}
	if strings.ContainsAny(exportDir, ",\r\n") {
		return Index{}, fmt.Errorf("cache path cannot contain commas or newlines")
	}
	authLocation := s.Location
	if expected != nil {
		authLocation = expected.source.Location
	}
	vars := map[string]any{"selfhost_fetch_credential": credential, "selfhost_fetch_type": s.Type, "selfhost_fetch_url": s.Location, "selfhost_fetch_auth_location": authLocation, "selfhost_fetch_ref": reference, "selfhost_fetch_artifact": artifact, "selfhost_fetch_image": image, "selfhost_fetch_output": exportDir, "selfhost_fetch_volume": "selfhost-fetch-" + strings.ToLower(filepath.Base(stage))}
	data, err := json.Marshal(vars)
	if err != nil {
		return Index{}, err
	}
	varsPath := filepath.Join(stage, "vars.json")
	if err = os.WriteFile(varsPath, data, 0600); err != nil {
		return Index{}, err
	}
	cmd := exec.CommandContext(ctx, "ansible-playbook", "-i", "localhost,", "--connection=local", filepath.Join(root, "ansible", "fetch_catalog.yml"), "--extra-vars", "@"+varsPath)
	cmd.Dir = filepath.Join(root, "ansible")
	cmd.Stdout = nil
	cmd.Stderr = nil
	if err = cmd.Run(); err != nil {
		return Index{}, fmt.Errorf("isolated source fetch failed: %w", err)
	}
	archive := filepath.Join(exportDir, "source.tgz")
	info, err := os.Lstat(archive)
	if err != nil {
		return Index{}, fmt.Errorf("fetch did not produce an archive")
	}
	if !info.Mode().IsRegular() || info.Size() > maxArchiveBytes {
		return Index{}, fmt.Errorf("invalid fetched archive")
	}
	if expected != nil {
		local := Source{ID: s.ID, Kind: "local", Type: "local", Location: archive}
		return updateLocal(root, local, approve, s.Type, reference, subdir, expected)
	}
	return UpdateFetched(root, s, archive, reference, subdir, approve)
}
