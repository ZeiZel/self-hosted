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
	if !info.IsDir() && (!info.Mode().IsRegular() || !(strings.HasSuffix(strings.ToLower(resolved), ".tgz") || strings.HasSuffix(strings.ToLower(resolved), ".tar.gz"))) {
		return fmt.Errorf("local source must be a directory or gzip chart archive")
	}
	return nil
}

func readMetadata(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > 1<<20 {
		return nil, fmt.Errorf("invalid chart metadata file")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, (1<<20)+1))
	if err != nil {
		return nil, err
	}
	if len(b) > 1<<20 {
		return nil, fmt.Errorf("chart metadata exceeds size limit")
	}
	return b, nil
}

type ChartLock struct {
	Name         string            `json:"name"`
	Version      string            `json:"version"`
	AppVersion   string            `json:"appVersion,omitempty"`
	Path         string            `json:"path"`
	Dependencies []ChartDependency `json:"dependencies,omitempty"`
}
type ChartDependency struct {
	Name       string `yaml:"name" json:"name"`
	Version    string `yaml:"version" json:"version"`
	Repository string `yaml:"repository" json:"repository,omitempty"`
}
type Index struct {
	Source         string      `json:"source"`
	Digest         string      `json:"digest"`
	Files          int         `json:"files"`
	Charts         []ChartLock `json:"charts,omitempty"`
	Cache          string      `json:"cache"`
	SourceType     string      `json:"sourceType"`
	Reference      string      `json:"reference,omitempty"`
	Subdir         string      `json:"subdir,omitempty"`
	SignedIndex    string      `json:"signedIndex,omitempty"`
	TrustKeyDigest string      `json:"trustKeyDigest,omitempty"`
	Authentication string      `json:"authentication,omitempty"`
}

// UpdateLocal indexes a bounded directory, refusing symlinks and unapproved changes.
func UpdateLocal(root string, s Source, approve bool) (Index, error) {
	return updateLocal(root, s, approve, s.Type, "", "", nil)
}

// UpdateFetched indexes an Ansible-fetched archive, preserving its immutable origin.
func UpdateFetched(root string, origin Source, archive, reference, subdir string, approve bool) (Index, error) {
	if err := Validate(origin); err != nil {
		return Index{}, err
	}
	local := Source{ID: origin.ID, Kind: "local", Type: "local", Location: archive}
	return updateLocal(root, local, approve, origin.Type, reference, subdir, nil)
}

type signedExpectation struct {
	name, version, indexDigest, keyDigest string
	source                                Source
}

func updateLocal(root string, s Source, approve bool, sourceType, reference, subdir string, expected *signedExpectation) (Index, error) {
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
	info, err := os.Stat(base)
	if err != nil {
		return Index{}, err
	}
	if !info.IsDir() {
		tmp, err := os.MkdirTemp("", "selfhost-archive-")
		if err != nil {
			return Index{}, err
		}
		defer os.RemoveAll(tmp)
		if err = ExtractArchive(base, tmp); err != nil {
			return Index{}, err
		}
		base = tmp
		// The fetch sandbox exports its work volume as an outer archive. A
		// single contained chart archive is unpacked once under the same bounds.
		entries, e := os.ReadDir(tmp)
		if e != nil {
			return Index{}, e
		}
		if len(entries) == 1 && !entries[0].IsDir() && (strings.HasSuffix(entries[0].Name(), ".tgz") || strings.HasSuffix(entries[0].Name(), ".tar.gz")) {
			nested, e := os.MkdirTemp("", "selfhost-chart-")
			if e != nil {
				return Index{}, e
			}
			defer os.RemoveAll(nested)
			if e = ExtractArchive(filepath.Join(tmp, entries[0].Name()), nested); e != nil {
				return Index{}, e
			}
			base = nested
		}
	}
	if subdir != "" {
		if sourceType != "git" || filepath.IsAbs(subdir) || strings.ContainsAny(subdir, "\\:") {
			return Index{}, fmt.Errorf("invalid source subdirectory")
		}
		clean := filepath.Clean(filepath.FromSlash(subdir))
		if clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
			return Index{}, fmt.Errorf("source subdirectory escapes root")
		}
		base = filepath.Join(base, clean)
		info, e := os.Lstat(base)
		if e != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return Index{}, fmt.Errorf("source subdirectory is missing or invalid")
		}
	}
	cacheDir := filepath.Join(root, "kubernetes", ".selfhost-cache", "objects")
	staged, err := snapshot(base, cacheDir)
	if err != nil {
		return Index{}, err
	}
	defer os.RemoveAll(staged)
	base = staged
	h := sha256.New()
	count := 0
	var total int64
	charts := []ChartLock{}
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
		if filepath.Base(path) == "Chart.yaml" {
			if info.Size() > 1<<20 {
				return fmt.Errorf("chart metadata exceeds size limit")
			}
			data, e := readMetadata(path)
			if e != nil {
				return e
			}
			var meta struct {
				Name         string            `yaml:"name"`
				Version      string            `yaml:"version"`
				AppVersion   string            `yaml:"appVersion"`
				Dependencies []ChartDependency `yaml:"dependencies"`
			}
			if yaml.Unmarshal(data, &meta) != nil || meta.Name == "" || meta.Version == "" {
				return fmt.Errorf("invalid chart metadata in %s", filepath.ToSlash(rel))
			}
			locked := meta.Dependencies
			lockPath := filepath.Join(filepath.Dir(path), "Chart.lock")
			if raw, e := readMetadata(lockPath); e == nil {
				if len(raw) > 1<<20 {
					return fmt.Errorf("chart lock exceeds size limit")
				}
				var lock struct {
					Dependencies []ChartDependency `yaml:"dependencies"`
				}
				if yaml.Unmarshal(raw, &lock) != nil {
					return fmt.Errorf("invalid chart lock in %s", filepath.ToSlash(rel))
				}
				locked = lock.Dependencies
			} else if !os.IsNotExist(e) {
				return e
			}
			for _, dep := range locked {
				if dep.Repository != "" {
					u, e := url.Parse(dep.Repository)
					if e != nil || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
						return fmt.Errorf("chart dependency repository contains invalid or sensitive data")
					}
				}
			}
			charts = append(charts, ChartLock{Name: meta.Name, Version: meta.Version, AppVersion: meta.AppVersion, Path: filepath.ToSlash(filepath.Dir(rel)), Dependencies: locked})
		}
		io.WriteString(h, filepath.ToSlash(rel))
		h.Write([]byte{0})
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		fileHash := sha256.New()
		copied, err := io.Copy(fileHash, io.LimitReader(f, info.Size()+1))
		if err == nil && copied != info.Size() {
			err = fmt.Errorf("source changed while indexing")
		}
		h.Write(fileHash.Sum(nil))
		closeErr := f.Close()
		if err != nil {
			return err
		}
		return closeErr
	})
	if err != nil {
		return Index{}, err
	}
	index := Index{Source: s.ID, Digest: hex.EncodeToString(h.Sum(nil)), Files: count, Charts: charts, SourceType: sourceType, Reference: reference, Subdir: subdir}
	if expected != nil {
		if len(charts) != 1 || charts[0].Name != expected.name || charts[0].Version != expected.version {
			return Index{}, fmt.Errorf("signed index does not match fetched chart")
		}
		index.SignedIndex, index.TrustKeyDigest = expected.indexDigest, expected.keyDigest
	}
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
	objectPath := filepath.Join(cacheDir, index.Digest)
	if _, err = os.Lstat(objectPath); os.IsNotExist(err) {
		if err = os.Rename(staged, objectPath); err != nil {
			return Index{}, err
		}
	} else if err != nil {
		return Index{}, err
	} else {
		info, err := os.Lstat(objectPath)
		if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return Index{}, fmt.Errorf("invalid cached object")
		}
		actual, err := DigestTree(objectPath)
		if err != nil || actual != index.Digest {
			return Index{}, fmt.Errorf("cached object digest mismatch")
		}
	}
	index.Cache = filepath.ToSlash(filepath.Join(".selfhost-cache", "objects", index.Digest))
	if expected != nil {
		index.Authentication, err = cacheAuthentication(index, expected.source)
		if err != nil {
			return Index{}, err
		}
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

// VerifyIndex verifies a cached snapshot before it is consumed.
func VerifyIndex(root string, s Source) (Index, error) {
	if err := Validate(s); err != nil {
		return Index{}, err
	}
	path := filepath.Join(root, "kubernetes", ".selfhost-cache", s.ID+".json")
	data, err := os.ReadFile(path)
	if err != nil {
		return Index{}, fmt.Errorf("source index unavailable: %w", err)
	}
	if len(data) > 4<<20 {
		return Index{}, fmt.Errorf("source index exceeds size limit")
	}
	var index Index
	if err = json.Unmarshal(data, &index); err != nil {
		return Index{}, fmt.Errorf("invalid source index")
	}
	if index.Source != s.ID || index.SourceType != s.Type || !regexp.MustCompile(`^[a-f0-9]{64}$`).MatchString(index.Digest) {
		return Index{}, fmt.Errorf("source index identity mismatch")
	}
	if index.SignedIndex != "" {
		if !ociDigest.MatchString(index.SignedIndex) || !regexp.MustCompile(`^[a-f0-9]{64}$`).MatchString(index.TrustKeyDigest) {
			return Index{}, fmt.Errorf("invalid signed catalog identity")
		}
		if err := verifyCacheAuthentication(index, s); err != nil {
			return Index{}, err
		}
	} else if index.Authentication != "" || index.TrustKeyDigest != "" {
		return Index{}, fmt.Errorf("incomplete signed catalog identity")
	}
	expected := filepath.ToSlash(filepath.Join(".selfhost-cache", "objects", index.Digest))
	if index.Cache != expected {
		return Index{}, fmt.Errorf("invalid cache object path")
	}
	switch s.Type {
	case "git":
		if !gitCommit.MatchString(index.Reference) {
			return Index{}, fmt.Errorf("Git source is not pinned")
		}
	case "oci":
		if !ociDigest.MatchString(index.Reference) {
			return Index{}, fmt.Errorf("OCI source is not pinned")
		}
	case "helm":
		if !chartVersion.MatchString(index.Reference) {
			return Index{}, fmt.Errorf("Helm source is not pinned")
		}
	}
	base := filepath.Join(root, "kubernetes", filepath.FromSlash(index.Cache))
	info, err := os.Lstat(base)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return Index{}, fmt.Errorf("cache object is missing or invalid")
	}
	digest, err := DigestTree(base)
	if err != nil {
		return Index{}, err
	}
	if digest != index.Digest {
		return Index{}, fmt.Errorf("cached source digest mismatch")
	}
	return index, nil
}
