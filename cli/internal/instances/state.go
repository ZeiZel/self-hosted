// Package instances manages environment-scoped desired state in Git.
package instances

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/ZeiZel/self-hosted/cli/internal/catalog"
	"gopkg.in/yaml.v3"
)

type Optimization struct {
	Enabled            bool     `yaml:"enabled" json:"enabled"`
	Locked             []string `yaml:"locked,omitempty" json:"locked,omitempty"`
	CooldownHours      int      `yaml:"cooldownHours" json:"cooldownHours"`
	LastChange         string   `yaml:"lastChange,omitempty" json:"lastChange,omitempty"`
	MaxIncreasePercent int64    `yaml:"maxIncreasePercent" json:"maxIncreasePercent"`
	MaxMemoryBytes     int64    `yaml:"maxMemoryBytes" json:"maxMemoryBytes"`
	MaxMilliCPU        int64    `yaml:"maxMilliCPU" json:"maxMilliCPU"`
}
type Instance struct {
	LicenseApproval string        `yaml:"licenseApproval,omitempty" json:"licenseApproval,omitempty"`
	Optimization    *Optimization `yaml:"optimization,omitempty" json:"optimization,omitempty"`

	Cluster         string            `yaml:"cluster" json:"cluster"`
	Environment     string            `yaml:"environment" json:"environment"`
	Namespace       string            `yaml:"namespace" json:"namespace"`
	Release         string            `yaml:"release" json:"release"`
	Profile         string            `yaml:"profile,omitempty" json:"profile,omitempty"`
	PackageRef      string            `yaml:"packageRef" json:"packageRef"`
	Version         string            `yaml:"version" json:"version"`
	Enabled         bool              `yaml:"enabled" json:"enabled"`
	Providers       map[string]string `yaml:"providers,omitempty" json:"providers,omitempty"`
	Settings        map[string]any    `yaml:"settings,omitempty" json:"settings,omitempty"`
	Lockfile        string            `yaml:"lockfile,omitempty" json:"lockfile,omitempty"`
	Replicas        *int              `yaml:"replicas,omitempty" json:"replicas,omitempty"`
	StoppedReplicas *int              `yaml:"stoppedReplicas,omitempty" json:"stoppedReplicas,omitempty"`
	HPAOwned        *bool             `yaml:"hpaOwned,omitempty" json:"hpaOwned,omitempty"`
}
type State struct {
	FreshClusters map[string]bool           `yaml:"freshClusters,omitempty" json:"freshClusters,omitempty"`
	APIVersion    string                    `yaml:"apiVersion" json:"apiVersion"`
	Instances     []Instance                `yaml:"instances" json:"instances"`
	Options       map[string]ClusterOptions `yaml:"options,omitempty" json:"options,omitempty"`
	revision      [32]byte
	persisted     bool
}

var safe = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)

func Path(root, env string) (string, error) {
	if !safe.MatchString(env) {
		return "", fmt.Errorf("invalid environment %q", env)
	}
	return filepath.Join(root, "kubernetes", "envs", env, "selfhost-instances.yaml"), nil
}
func Validate(s *State, env string) error {
	if s.APIVersion != "selfhost.io/v1alpha1" {
		return fmt.Errorf("unsupported instance state version")
	}
	for cluster, fresh := range s.FreshClusters {
		if !safe.MatchString(cluster) || !fresh {
			return fmt.Errorf("invalid fresh installation marker")
		}
	}
	for cluster, options := range s.Options {
		if !safe.MatchString(cluster) {
			return fmt.Errorf("invalid options cluster")
		}
		if e := ValidateClusterOptions(options); e != nil {
			return fmt.Errorf("cluster %s: %w", cluster, e)
		}
	}
	seen := map[string]bool{}
	for _, i := range s.Instances {
		if !safe.MatchString(i.Cluster) || i.Environment != env || !safe.MatchString(i.Namespace) || !safe.MatchString(i.Release) || !safe.MatchString(i.PackageRef) || i.Version == "" {
			return fmt.Errorf("invalid instance %q in environment %q", i.Release, env)
		}
		for capability, provider := range i.Providers {
			if !safe.MatchString(capability) || !safe.MatchString(provider) {
				return fmt.Errorf("invalid provider selection for %s", i.Release)
			}
		}
		if i.Profile != "" && !safe.MatchString(i.Profile) {
			return fmt.Errorf("invalid profile for %s", i.Release)
		}
		if i.Lockfile != "" {
			clean := filepath.Clean(i.Lockfile)
			if filepath.IsAbs(clean) || filepath.VolumeName(clean) != "" || strings.ContainsAny(i.Lockfile, "\\:") || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
				return fmt.Errorf("invalid lockfile reference for %s", i.Release)
			}
		}
		if i.Replicas != nil && *i.Replicas < 0 {
			return fmt.Errorf("invalid replica count for %s", i.Release)
		}
		if i.StoppedReplicas != nil && (*i.StoppedReplicas < 1 || i.Replicas == nil || *i.Replicas != 0) {
			return fmt.Errorf("invalid stopped state for %s", i.Release)
		}
		key := i.Cluster + "/" + i.Namespace + "/" + i.Release
		if seen[key] {
			return fmt.Errorf("duplicate instance %s", key)
		}
		seen[key] = true
	}
	return nil
}
func Load(root, env string) (*State, bool, error) {
	path, err := Path(root, env)
	if err != nil {
		return nil, false, err
	}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return &State{APIVersion: "selfhost.io/v1alpha1"}, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	var s State
	if err = yaml.Unmarshal(data, &s); err != nil {
		return nil, false, fmt.Errorf("%s: %w", path, err)
	}
	if err = Validate(&s, env); err != nil {
		return nil, false, fmt.Errorf("%s: %w", path, err)
	}
	s.revision = sha256.Sum256(data)
	s.persisted = true
	return &s, true, nil
}
func Defaults(c *catalog.Catalog, env, cluster string) *State {
	s := &State{APIVersion: "selfhost.io/v1alpha1"}
	for _, i := range c.Instances {
		e := c.Legacy[i.PackageID]
		s.Instances = append(s.Instances, Instance{Cluster: cluster, Environment: env, Namespace: i.Key.Namespace, Release: i.Key.Release, PackageRef: i.PackageID, Version: e.Version, Enabled: i.Installed})
	}
	return s
}
func Save(root, env string, s *State) error {
	if err := Validate(s, env); err != nil {
		return err
	}
	sort.Slice(s.Instances, func(i, j int) bool {
		a, b := s.Instances[i], s.Instances[j]
		return a.Cluster+"/"+a.Namespace+"/"+a.Release < b.Cluster+"/"+b.Namespace+"/"+b.Release
	})
	data, err := yaml.Marshal(s)
	if err != nil {
		return err
	}
	path, err := Path(root, env)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	lockPath := path + ".lock"
	lock, err := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if os.IsExist(err) {
		return fmt.Errorf("desired state is being modified by another process")
	}
	if err != nil {
		return err
	}
	lock.Close()
	defer os.Remove(lockPath)
	existing, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		if s.persisted {
			return fmt.Errorf("desired state was removed; reload before saving")
		}
	} else if err != nil {
		return err
	} else if !s.persisted || sha256.Sum256(existing) != s.revision {
		return fmt.Errorf("desired state changed; reload before saving")
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".instances-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = f.Chmod(0600); err != nil {
		f.Close()
		return err
	}
	if _, err = f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err = f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if err = os.Rename(f.Name(), path); err != nil {
		return err
	}
	s.revision = sha256.Sum256(data)
	s.persisted = true
	return nil
}
func Find(s *State, cluster, release string) (*Instance, error) {
	namespace := ""
	if strings.Contains(release, "/") {
		parts := strings.Split(release, "/")
		if len(parts) != 2 || !safe.MatchString(parts[0]) || !safe.MatchString(parts[1]) {
			return nil, fmt.Errorf("invalid instance identity")
		}
		namespace, release = parts[0], parts[1]
	}
	var found *Instance
	for n := range s.Instances {
		i := &s.Instances[n]
		if i.Cluster == cluster && i.Release == release && (namespace == "" || i.Namespace == namespace) {
			if found != nil {
				return nil, fmt.Errorf("release %q is ambiguous; use distinct release names", release)
			}
			found = i
		}
	}
	if found == nil {
		return nil, fmt.Errorf("unknown instance %q", release)
	}
	return found, nil
}

// ApplyLegacyEnvironment overlays explicit Helmfile environment selections.
func ApplyLegacyEnvironment(root, env string, state *State) error {
	if _, err := Path(root, env); err != nil {
		return err
	}
	path := filepath.Join(root, "kubernetes", "envs", env, "env.yaml")
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var doc struct {
		Apps map[string]struct {
			Installed *bool `yaml:"installed"`
		} `yaml:"apps"`
	}
	if err = yaml.Unmarshal(data, &doc); err != nil {
		return fmt.Errorf("%s: invalid environment: %w", path, err)
	}
	for n := range state.Instances {
		i := &state.Instances[n]
		if app, ok := doc.Apps[i.PackageRef]; ok && app.Installed != nil {
			i.Enabled = *app.Installed
		}
	}
	return nil
}
