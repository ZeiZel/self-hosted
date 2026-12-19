// Package chartimport inspects chart files without executing templates or hooks.
package chartimport

import (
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
	Name      string   `json:"name"`
	Version   string   `json:"version"`
	Files     int      `json:"files"`
	Templates []string `json:"templates"`
	Blockers  []string `json:"blockers"`
	Risks     []string `json:"risks"`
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
	b, e := os.ReadFile(filepath.Join(root, "Chart.yaml"))
	if e != nil {
		return r, e
	}
	if len(b) > 1<<20 {
		return r, fmt.Errorf("chart metadata exceeds size limit")
	}
	var chart struct {
		Name    string `yaml:"name"`
		Version string `yaml:"version"`
		Type    string `yaml:"type"`
	}
	if e = yaml.Unmarshal(b, &chart); e != nil || chart.Name == "" || chart.Version == "" {
		return r, fmt.Errorf("invalid Chart.yaml")
	}
	r.Name, r.Version = chart.Name, chart.Version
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
func Register(repository, source string, reviewed bool) (string, error) {
	report, e := Inspect(source)
	if e != nil {
		return "", e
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
			return fmt.Errorf("chart already contains a descriptor")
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
			Name    string `yaml:"name"`
			Version string `yaml:"version"`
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
	manifest.Spec.Level, manifest.Spec.Source.Type, manifest.Spec.Source.Path = "Basic", "local", "."
	data, e := yaml.Marshal(manifest)
	if e != nil {
		return "", e
	}
	if e = os.WriteFile(filepath.Join(tmp, "selfhost.yaml"), data, 0644); e != nil {
		return "", e
	}
	if e = os.Rename(tmp, dest); e != nil {
		return "", e
	}
	return dest, nil
}
