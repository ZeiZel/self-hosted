package chartimport

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
)

var snapshotID = regexp.MustCompile(`^[a-f0-9]{64}$`)

// ResolveVersion returns the reviewed snapshot selected by an exact version.
// A missing index identifies an older, single-version import.
func ResolveVersion(base, version string) (string, bool, error) {
	b, err := os.ReadFile(filepath.Join(base, "versions.json"))
	if os.IsNotExist(err) {
		return "", false, nil
	}
	if err != nil {
		return "", true, err
	}
	var versions map[string]string
	if len(b) > 1<<20 || json.Unmarshal(b, &versions) != nil {
		return "", true, fmt.Errorf("invalid chart versions index")
	}
	id := versions[version]
	if !snapshotID.MatchString(id) {
		return "", true, fmt.Errorf("reviewed chart version %s is unavailable", version)
	}
	versionsDir := filepath.Join(base, "versions")
	parent, err := os.Lstat(versionsDir)
	if err != nil || !parent.IsDir() || parent.Mode()&os.ModeSymlink != 0 {
		return "", true, fmt.Errorf("reviewed chart versions directory is invalid")
	}
	dir := filepath.Join(versionsDir, id)
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return "", true, fmt.Errorf("reviewed chart snapshot is missing")
	}
	if err := VerifyReview(dir); err != nil {
		return "", true, err
	}
	actual, err := SourceDigest(dir)
	if err != nil || actual != id {
		return "", true, fmt.Errorf("reviewed chart snapshot digest mismatch")
	}
	return dir, true, nil
}

// RegisterVersion stores an independently reviewed, content-addressed chart.
func RegisterVersion(repository, source string, report Report, reviewed bool, origin any) (string, error) {
	base := filepath.Join(repository, "kubernetes", "catalog")
	if err := os.MkdirAll(base, 0755); err != nil {
		return "", err
	}
	stage, err := os.MkdirTemp(base, ".version-import-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(stage)
	staged, err := Register(stage, source, report, reviewed)
	if err != nil {
		return "", err
	}
	dest := filepath.Join(base, report.Name)
	index := filepath.Join(dest, "versions.json")
	versions := map[string]string{}
	b, err := os.ReadFile(index)
	if err == nil {
		if len(b) > 1<<20 || json.Unmarshal(b, &versions) != nil {
			return "", fmt.Errorf("invalid chart versions index")
		}
	} else if !os.IsNotExist(err) {
		return "", err
	} else if _, err = os.Lstat(dest); err == nil {
		return "", fmt.Errorf("existing package does not support versioned imports")
	} else if !os.IsNotExist(err) {
		return "", err
	}
	if old, ok := versions[report.Version]; ok {
		if old != report.Digest {
			return "", fmt.Errorf("version already has different reviewed content")
		}
		return "", fmt.Errorf("version is already registered")
	}
	if !snapshotID.MatchString(report.Digest) {
		return "", fmt.Errorf("invalid review digest")
	}
	if err = os.MkdirAll(filepath.Join(dest, "versions"), 0755); err != nil {
		return "", err
	}
	target := filepath.Join(dest, "versions", report.Digest)
	if err = os.Rename(staged, target); err != nil {
		return "", err
	}
	if origin != nil {
		originDir := filepath.Join(dest, "origins")
		if err = os.MkdirAll(originDir, 0755); err != nil {
			return "", err
		}
		data, err := json.MarshalIndent(origin, "", "  ")
		if err != nil {
			return "", err
		}
		if err = os.WriteFile(filepath.Join(originDir, report.Digest+".json"), data, 0644); err != nil {
			return "", err
		}
	}
	versions[report.Version] = report.Digest
	b, err = json.MarshalIndent(versions, "", "  ")
	if err != nil {
		return "", err
	}
	if err = os.WriteFile(index, b, 0644); err != nil {
		return "", err
	}
	manifest := filepath.Join(dest, "selfhost.yaml")
	if _, err = os.Lstat(manifest); os.IsNotExist(err) {
		data := fmt.Sprintf("apiVersion: selfhost.io/v1alpha1\nkind: Application\nmetadata:\n  name: %s\n  version: %q\nspec:\n  level: Basic\n  source:\n    type: local\n    path: versions/%s\n", report.Name, report.Version, report.Digest)
		if err = os.WriteFile(manifest, []byte(data), 0644); err != nil {
			return "", err
		}
	} else if err != nil {
		return "", err
	}
	return target, nil
}
