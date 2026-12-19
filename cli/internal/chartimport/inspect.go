// Package chartimport inspects chart files without executing templates or hooks.
package chartimport

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

type Report struct {
	Name            string               `json:"name"`
	Version         string               `json:"version"`
	AppVersion      string               `json:"appVersion,omitempty"`
	Dependencies    []string             `json:"dependencies,omitempty"`
	HasValues       bool                 `json:"hasValues"`
	HasValuesSchema bool                 `json:"hasValuesSchema"`
	HasLockfile     bool                 `json:"hasLockfile"`
	Files           int                  `json:"files"`
	Templates       []string             `json:"templates"`
	Blockers        []string             `json:"blockers"`
	Risks           []string             `json:"risks"`
	Digest          string               `json:"digest,omitempty"`
	Rendered        bool                 `json:"rendered"`
	Approved        bool                 `json:"approved"`
	Workloads       int                  `json:"workloads"`
	Images          []string             `json:"images,omitempty"`
	PVCs            int                  `json:"pvcs"`
	Ports           int                  `json:"ports"`
	RBAC            int                  `json:"rbac"`
	CRDs            int                  `json:"crds"`
	Hooks           int                  `json:"hooks"`
	Resources       []ContainerResources `json:"resources,omitempty"`
}

func Inspect(dir string) (Report, error) {
	var r Report
	root, e := filepath.Abs(dir)
	if e != nil {
		return r, e
	}
	root, e = filepath.EvalSymlinks(root)
	if e != nil {
		return r, e
	}
	info, e := os.Stat(root)
	if e != nil {
		return r, e
	}
	if !info.IsDir() {
		return r, fmt.Errorf("chart must be a directory")
	}
	chartPath := filepath.Join(root, "Chart.yaml")
	chartInfo, e := os.Lstat(chartPath)
	if e != nil {
		return r, e
	}
	if !chartInfo.Mode().IsRegular() || chartInfo.Size() > 1<<20 {
		return r, fmt.Errorf("invalid chart metadata file")
	}
	b, e := os.ReadFile(chartPath)
	if e != nil {
		return r, e
	}
	if len(b) > 1<<20 {
		return r, fmt.Errorf("chart metadata exceeds size limit")
	}
	var chart struct {
		Name         string `yaml:"name"`
		Version      string `yaml:"version"`
		Type         string `yaml:"type"`
		AppVersion   string `yaml:"appVersion"`
		Dependencies []struct {
			Name    string `yaml:"name"`
			Version string `yaml:"version"`
		} `yaml:"dependencies"`
	}
	if e = yaml.Unmarshal(b, &chart); e != nil || chart.Name == "" || chart.Version == "" {
		return r, fmt.Errorf("invalid Chart.yaml")
	}
	r.Name, r.Version, r.AppVersion = chart.Name, chart.Version, chart.AppVersion
	for _, dependency := range chart.Dependencies {
		if chartName.MatchString(dependency.Name) && len(dependency.Version) < 128 {
			r.Dependencies = append(r.Dependencies, dependency.Name+"@"+dependency.Version)
		}
	}
	var total int64
	e = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("chart contains a symbolic link")
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("chart contains a non-regular file")
		}
		r.Files++
		total += info.Size()
		if r.Files > 10000 || total > 100<<20 {
			return fmt.Errorf("chart exceeds inspection limits")
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		switch rel {
		case "values.yaml":
			r.HasValues = true
		case "values.schema.json", "settings.schema.json":
			r.HasValuesSchema = true
		case "Chart.lock":
			r.HasLockfile = true
		}
		if strings.HasSuffix(strings.ToLower(rel), ".gotmpl") {
			r.Blockers = append(r.Blockers, "chart contains a forbidden gotmpl file")
		}
		if strings.HasPrefix(rel, "templates/") {
			r.Templates = append(r.Templates, rel)
			if info.Size() <= 2<<20 {
				data, err := os.ReadFile(path)
				if err != nil {
					return err
				}
				lower := strings.ToLower(string(data))
				for _, rule := range []struct{ pattern, description string }{
					{`(?im)^\s*(hostNetwork|hostPID|hostIPC)\s*:\s*(true|{{)`, "host namespace requested"},
					{`(?im)^\s*privileged\s*:\s*(true|{{)`, "privileged container requested"},
					{`(?im)^\s*hostPath\s*:`, "hostPath requested"},
					{`(?im)^\s*kind\s*:\s*ClusterRoleBinding\s*$`, "cluster-wide role binding requested"},
				} {
					if regexp.MustCompile(rule.pattern).Match(data) {
						r.Blockers = append(r.Blockers, rel+": "+rule.description)
					}
				}
				if strings.Contains(lower, "hostpath:") {
					r.Blockers = append(r.Blockers, rel+": hostPath requested")
				}
				if strings.Contains(lower, "privileged: true") {
					r.Blockers = append(r.Blockers, rel+": privileged container requested")
				}
				if strings.Contains(lower, "kind: clusterrolebinding") {
					r.Risks = append(r.Risks, rel+": cluster-wide binding")
				}
				if strings.Contains(lower, "helm.sh/hook") {
					r.Risks = append(r.Risks, rel+": Helm hook")
				}
			}
		}
		return nil
	})
	if e != nil {
		return r, e
	}
	sort.Strings(r.Templates)
	sort.Strings(r.Blockers)
	sort.Strings(r.Risks)
	if len(r.Templates) > 0 {
		r.Risks = append(r.Risks, "templates have not been rendered; review is required before registration and deployment remains blocked")
	}
	return r, nil
}

var chartName = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)

// Register copies reviewed chart files into a new catalog package without rendering.
func Register(repository, source string, report Report, reviewed bool) (string, error) {
	current, e := Inspect(source)
	if e != nil {
		return "", e
	}
	digest, e := SourceDigest(source)
	if e != nil {
		return "", e
	}
	if !report.Rendered || report.Digest != digest || report.Name != current.Name || report.Version != current.Version {
		return "", fmt.Errorf("fresh isolated review is required")
	}
	if len(current.Blockers) > 0 {
		return "", fmt.Errorf("chart has unresolved security blockers")
	}
	if len(report.Blockers) > 0 {
		return "", fmt.Errorf("chart has unresolved security blockers")
	}
	if !reviewed {
		return "", fmt.Errorf("manual chart review is required; pass --approve-review to register")
	}
	if !chartName.MatchString(report.Name) {
		return "", fmt.Errorf("chart name is not a valid catalog ID")
	}
	base := filepath.Join(repository, "kubernetes", "catalog")
	if e = os.MkdirAll(base, 0755); e != nil {
		return "", e
	}
	dest := filepath.Join(base, report.Name)
	if _, e = os.Lstat(dest); e == nil {
		return "", fmt.Errorf("package already exists")
	} else if !os.IsNotExist(e) {
		return "", e
	}
	tmp, e := os.MkdirTemp(base, ".import-")
	if e != nil {
		return "", e
	}
	defer os.RemoveAll(tmp)
	root, e := filepath.Abs(source)
	if e != nil {
		return "", e
	}
	root, e = filepath.EvalSymlinks(root)
	if e != nil {
		return "", e
	}
	e = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if rel == "selfhost.yaml" {
			// Imported charts receive a separate locally generated descriptor.
			return nil
		}
		if rel == ".selfhost-review.json" {
			return fmt.Errorf("chart already contains a review record")
		}
		target := filepath.Join(tmp, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0755)
		}
		if d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("chart contains a symbolic link")
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("chart contains a non-regular file")
		}
		src, err := os.Open(path)
		if err != nil {
			return err
		}
		defer src.Close()
		out, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
		if err != nil {
			return err
		}
		_, err = io.Copy(out, io.LimitReader(src, 100<<20))
		if err != nil {
			out.Close()
			return err
		}
		return out.Close()
	})
	if e != nil {
		return "", e
	}
	manifest := struct {
		APIVersion string `yaml:"apiVersion"`
		Kind       string `yaml:"kind"`
		Metadata   struct {
			Name     string `yaml:"name"`
			Version  string `yaml:"version"`
			Imported bool   `yaml:"imported"`
		} `yaml:"metadata"`
		Spec struct {
			Level  string `yaml:"level"`
			Source struct {
				Type string `yaml:"type"`
				Path string `yaml:"path"`
			} `yaml:"source"`
		} `yaml:"spec"`
	}{APIVersion: "selfhost.io/v1alpha1", Kind: "Application"}
	manifest.Metadata.Name, manifest.Metadata.Version = report.Name, report.Version
	manifest.Metadata.Imported = true
	manifest.Spec.Level, manifest.Spec.Source.Type, manifest.Spec.Source.Path = "Basic", "local", "."
	data, e := yaml.Marshal(manifest)
	if e != nil {
		return "", e
	}
	if e = os.WriteFile(filepath.Join(tmp, "selfhost.yaml"), data, 0644); e != nil {
		return "", e
	}
	copied, e := SourceDigest(tmp)
	if e != nil {
		return "", e
	}
	if copied != report.Digest {
		return "", fmt.Errorf("chart changed during registration")
	}
	report.Approved = reviewed
	encoded, e := json.MarshalIndent(report, "", "  ")
	if e != nil {
		return "", e
	}
	if e = os.WriteFile(filepath.Join(tmp, ".selfhost-review.json"), encoded, 0600); e != nil {
		return "", e
	}
	if e = os.Rename(tmp, dest); e != nil {
		return "", e
	}
	return dest, nil
}
