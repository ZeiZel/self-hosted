// Package sources stores catalog source definitions without embedding credentials.
package sources

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

type Source struct {
	ID             string `yaml:"id" json:"id"`
	Kind           string `yaml:"kind" json:"kind"`
	Type           string `yaml:"type" json:"type"`
	Location       string `yaml:"location" json:"location"`
	CredentialsRef string `yaml:"credentialsRef,omitempty" json:"credentialsRef,omitempty"`
}
type Registry struct {
	Sources []Source `yaml:"sources" json:"sources"`
}

var idPattern = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)

func Validate(s Source) error {
	if !idPattern.MatchString(s.ID) {
		return fmt.Errorf("invalid source ID")
	}
	switch s.Kind {
	case "official", "organization", "local", "community", "external":
	default:
		return fmt.Errorf("invalid source kind")
	}
	switch s.Type {
	case "local":
		if s.Location == "" {
			return fmt.Errorf("local path is required")
		}
	case "helm", "oci", "git":
		u, e := url.Parse(s.Location)
		if e != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			return fmt.Errorf("invalid source address")
		}
		switch u.Scheme {
		case "https", "oci":
		default:
			return fmt.Errorf("source requires https or oci")
		}
	default:
		return fmt.Errorf("invalid source type")
	}
	if s.CredentialsRef != "" && !strings.HasPrefix(s.CredentialsRef, "vault://") {
		return fmt.Errorf("credentialsRef must use vault://")
	}
	return nil
}
func path(root string) string { return filepath.Join(root, "kubernetes", "catalog-sources.yaml") }
func Load(root string) (Registry, error) {
	var r Registry
	b, e := os.ReadFile(path(root))
	if os.IsNotExist(e) {
		return r, nil
	}
	if e != nil {
		return r, e
	}
	if e = yaml.Unmarshal(b, &r); e != nil {
		return r, fmt.Errorf("invalid catalog sources file")
	}
	seen := map[string]bool{}
	for _, s := range r.Sources {
		if e = Validate(s); e != nil {
			return r, fmt.Errorf("source %q: %w", s.ID, e)
		}
		if seen[s.ID] {
			return r, fmt.Errorf("duplicate source %q", s.ID)
		}
		seen[s.ID] = true
	}
	return r, nil
}
func Save(root string, r Registry) error {
	seen := map[string]bool{}
	for _, s := range r.Sources {
		if e := Validate(s); e != nil {
			return e
		}
		if seen[s.ID] {
			return fmt.Errorf("duplicate source %q", s.ID)
		}
		seen[s.ID] = true
	}
	sort.Slice(r.Sources, func(i, j int) bool { return r.Sources[i].ID < r.Sources[j].ID })
	data, e := yaml.Marshal(r)
	if e != nil {
		return e
	}
	file, e := os.CreateTemp(filepath.Dir(path(root)), ".sources-*")
	if e != nil {
		return e
	}
	defer os.Remove(file.Name())
	if e = file.Chmod(0600); e != nil {
		file.Close()
		return e
	}
	if _, e = file.Write(data); e != nil {
		file.Close()
		return e
	}
	if e = file.Sync(); e != nil {
		file.Close()
		return e
	}
	if e = file.Close(); e != nil {
		return e
	}
	return os.Rename(file.Name(), path(root))
}
func ValidateLocal(root string, s Source) error {
	if e := Validate(s); e != nil {
		return e
	}
	if s.Type != "local" {
		return fmt.Errorf("remote source verification requires isolated Ansible fetch, which is not configured")
	}
	base, e := filepath.Abs(root)
	if e != nil {
		return e
	}
	base, e = filepath.EvalSymlinks(base)
	if e != nil {
		return e
	}
	path := s.Location
	if !filepath.IsAbs(path) {
		path = filepath.Join(base, path)
	}
	resolved, e := filepath.EvalSymlinks(path)
	if e != nil {
		return e
	}
	rel, e := filepath.Rel(base, resolved)
	if e != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("local source escapes repository")
	}
	info, e := os.Stat(resolved)
	if e != nil {
		return e
	}
	if !info.IsDir() {
		return fmt.Errorf("local source must be a directory")
	}
	return nil
}

type Index struct {
	Source string `json:"source"`
	Digest string `json:"digest"`
	Files  int    `json:"files"`
}

// UpdateLocal indexes a bounded directory, refusing symlinks and unapproved changes.
func UpdateLocal(root string, s Source, approve bool) (Index, error) {
	if err := ValidateLocal(root, s); err != nil {
		return Index{}, err
	}
	base := s.Location
	if !filepath.IsAbs(base) {
		base = filepath.Join(root, base)
	}
	base, err := filepath.EvalSymlinks(base)
	if err != nil {
		return Index{}, err
	}
	h := sha256.New()
	count := 0
	var total int64
	err = filepath.WalkDir(base, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("links are not allowed in source trees")
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("non-regular source file")
		}
		count++
		total += info.Size()
		if count > 10000 || total > 100<<20 {
			return fmt.Errorf("source exceeds indexing limits")
		}
		rel, err := filepath.Rel(base, path)
		if err != nil {
			return err
		}
		io.WriteString(h, filepath.ToSlash(rel))
		h.Write([]byte{0})
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		_, err = io.Copy(h, f)
		closeErr := f.Close()
		if err != nil {
			return err
		}
		return closeErr
	})
	if err != nil {
		return Index{}, err
	}
	index := Index{Source: s.ID, Digest: hex.EncodeToString(h.Sum(nil)), Files: count}
	dir := filepath.Join(root, "kubernetes", ".selfhost-cache")
	dest := filepath.Join(dir, s.ID+".json")
	if old, e := os.ReadFile(dest); e == nil {
		var previous Index
		if json.Unmarshal(old, &previous) != nil {
			return Index{}, fmt.Errorf("invalid previous source index")
		}
		if previous.Digest != index.Digest && !approve {
			return Index{}, fmt.Errorf("source content changed; rerun with --approve-change")
		}
	} else if !os.IsNotExist(e) {
		return Index{}, e
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return Index{}, err
	}
	b, err := json.MarshalIndent(index, "", "  ")
	if err != nil {
		return Index{}, err
	}
	f, err := os.CreateTemp(dir, ".index-*")
	if err != nil {
		return Index{}, err
	}
	defer os.Remove(f.Name())
	if err = f.Chmod(0600); err != nil {
		f.Close()
		return Index{}, err
	}
	if _, err = f.Write(b); err != nil {
		f.Close()
		return Index{}, err
	}
	if err = f.Sync(); err != nil {
		f.Close()
		return Index{}, err
	}
	if err = f.Close(); err != nil {
		return Index{}, err
	}
	if err = os.Rename(f.Name(), dest); err != nil {
		return Index{}, err
	}
	return index, nil
}
