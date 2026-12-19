package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/ZeiZel/self-hosted/cli/internal/catalog"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/ZeiZel/self-hosted/cli/internal/instances"
	"github.com/ZeiZel/self-hosted/cli/internal/resources"
	"github.com/ZeiZel/self-hosted/cli/internal/settings"
)

type FieldChange struct {
	Before any `json:"before"`
	After  any `json:"after"`
}
type Field struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Value    any    `json:"value"`
	Choices  []any  `json:"choices,omitempty"`
	Minimum  any    `json:"minimum,omitempty"`
	Maximum  any    `json:"maximum,omitempty"`
	ReadOnly bool   `json:"readOnly"`
}
type VersionApproval struct {
	Action, From, To, Backup, Revision string
	Compatible                         bool
	ExpiresAt                          time.Time
}
type InstancePolicy struct {
	Versions []VersionApproval

	Instance       string   `json:"instance"`
	Locked         []string `json:"locked"`
	MaxReplicas    int      `json:"maxReplicas"`
	MaxMemoryBytes int64    `json:"maxMemoryBytes"`
	MaxMilliCPU    int64    `json:"maxMilliCPU"`
}

func (a *control) resolved(i instances.Instance, p *settings.Package) (instances.Instance, error) {
	profile, e := settings.ProfileValues(a.Repository, i.Profile, i.PackageRef)
	if e != nil {
		return i, e
	}
	i.Settings, e = settings.Resolve(p, profile, i.Settings)
	return i, e
}
func (a *control) fields(i instances.Instance, p *settings.Package) []Field {
	var result []Field
	var walk func(settings.Schema, string)
	walk = func(s settings.Schema, prefix string) {
		for _, name := range settings.Names(s) {
			if strings.Contains(name, ".") {
				continue
			}
			h, e := settings.Field(s, name)
			if e != nil {
				continue
			}
			key := prefix + name
			ext, _ := h["x-selfhost"].(map[string]any)
			if h["writeOnly"] == true || ext["sensitive"] == true || ext["widget"] == "secretRef" {
				continue
			}
			typ, _ := h["type"].(string)
			locked := ext["locked"] == true || h["readOnly"] == true || i.Optimization != nil && slices.Contains(i.Optimization.Locked, key)
			for _, policy := range a.InstancePolicies {
				if policy.Instance == instanceID(i) && slices.Contains(policy.Locked, key) {
					locked = true
				}
			}
			if typ == "object" {
				if !locked {
					walk(h, key+".")
				}
				continue
			}
			if !slices.Contains([]string{"integer", "number", "boolean", "string"}, typ) || p.Bindings[key] == "" {
				continue
			}
			value, ok := settings.Get(i.Settings, key)
			if !ok {
				value = h["default"]
			}
			if key == "replicas" {
				if i.Replicas != nil {
					value = *i.Replicas
				}
				if i.HPAOwned == nil || *i.HPAOwned {
					locked = true
				}
			}
			choices, _ := h["enum"].([]any)
			result = append(result, Field{key, typ, value, choices, h["minimum"], h["maximum"], locked})
		}
	}
	walk(p.Schema, "")
	return result
}
func (a *control) change(i *instances.Instance, changes map[string]any) (map[string]FieldChange, error) {
	p, err := settings.Load(a.Repository, i.PackageRef)
	if err != nil {
		return nil, ErrUnavailable
	}
	data, err := json.Marshal(i.Settings)
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal(data, &i.Settings); err != nil {
		return nil, err
	}
	if i.Settings == nil {
		i.Settings = map[string]any{}
	}
	var policy InstancePolicy
	for _, item := range a.InstancePolicies {
		if item.Instance == instanceID(*i) {
			policy = item
		}
	}
	visible := map[string]Field{}
	current, err := a.resolved(*i, p)
	if err != nil {
		return nil, ErrUnavailable
	}
	for _, f := range a.fields(current, p) {
		visible[f.Name] = f
	}
	diff := map[string]FieldChange{}
	for key, value := range changes {
		f, ok := visible[key]
		if !ok || f.ReadOnly {
			return nil, ErrDenied
		}
		schema, err := settings.Field(p.Schema, key)
		if err != nil || settings.Validate(schema, value, key) != nil {
			return nil, fmt.Errorf("invalid value for %s", key)
		}
		lower := strings.ToLower(key)
		switch {
		case strings.HasSuffix(lower, "replicas"):
			count, ok := value.(float64)
			if !ok || count < 1 || count > 10000 || policy.MaxReplicas <= 0 || count > float64(policy.MaxReplicas) || i.HPAOwned == nil || *i.HPAOwned {
				return nil, errors.New("replica ownership or capacity does not permit the change")
			}
			if key == "replicas" {
				n := int(count)
				i.Replicas = &n
				i.StoppedReplicas = nil
			}
		case strings.HasSuffix(lower, "memoryrequest") || strings.HasSuffix(lower, "memorylimit"), strings.HasSuffix(lower, "cpurequest") || strings.HasSuffix(lower, "cpulimit"):
			cpu := strings.HasSuffix(lower, "cpurequest") || strings.HasSuffix(lower, "cpulimit")
			v, ok := value.(string)
			if !ok {
				return nil, errors.New("expected a resource quantity")
			}
			q, e := resources.Quantity(v, cpu)
			if e != nil || q < 1 || cpu && q > policy.MaxMilliCPU || !cpu && q > policy.MaxMemoryBytes {
				return nil, errors.New("resource exceeds the approved capacity")
			}
		}
		settings.Set(i.Settings, key, value, false)
		if !reflect.DeepEqual(f.Value, value) {
			diff[key] = FieldChange{f.Value, value}
		}
	}
	after, err := a.resolved(*i, p)
	if err != nil {
		return nil, ErrUnavailable
	}
	for name := range visible {
		if !strings.HasSuffix(name, "Request") {
			continue
		}
		req, r := settings.Get(after.Settings, name)
		lim, l := settings.Get(after.Settings, strings.TrimSuffix(name, "Request")+"Limit")
		if r && l {
			cpu := strings.HasSuffix(strings.ToLower(name), "cpurequest")
			x, xe := resources.Quantity(fmt.Sprint(req), cpu)
			y, ye := resources.Quantity(fmt.Sprint(lim), cpu)
			if xe != nil || ye != nil || x > y {
				return nil, errors.New("request exceeds limit")
			}
		}
	}
	if len(diff) == 0 {
		return nil, errors.New("no changes")
	}
	if settings.Validate(p.Schema, after.Settings, "settings") != nil {
		return nil, errors.New("settings violate package schema")
	}
	return diff, nil
}
func (a *control) prepare(ctx context.Context, p Plan) (*instances.State, map[string]FieldChange, error) {
	s, exists, err := instances.Load(a.Repository, p.Scope.Environment)
	if err != nil || !exists {
		return nil, nil, ErrUnavailable
	}
	for n := range s.Instances {
		i := &s.Instances[n]
		if i.Cluster != a.Cluster || i.Namespace != p.Scope.Namespace || instanceID(*i) != p.Scope.Instance {
			continue
		}
		if p.Scope.Action == "update" || p.Scope.Action == "rollback" {
			version, ok := p.Changes["version"].(string)
			if !ok || len(p.Changes) != 1 || version == i.Version {
				return nil, nil, ErrConflict
			}
			c, e := catalog.Load(a.Repository)
			if e != nil {
				return nil, nil, ErrUnavailable
			}
			available := false
			for _, pkg := range c.Packages {
				if pkg.ID == i.PackageRef && pkg.Version == version {
					available = true
				}
			}
			if !available {
				return nil, nil, ErrUnavailable
			}
			for _, policy := range a.InstancePolicies {
				if policy.Instance != p.Scope.Instance {
					continue
				}
				if slices.Contains(policy.Locked, "version") {
					return nil, nil, ErrDenied
				}
				for _, v := range policy.Versions {
					if v.Action != p.Scope.Action || v.Revision != p.Revision || v.From != i.Version || v.To != version || !v.Compatible || !time.Now().Before(v.ExpiresAt) || !regexp.MustCompile("^[a-z0-9][a-z0-9.-]{0,62}$").MatchString(v.Backup) {
						continue
					}
					diff := map[string]FieldChange{"version": {Before: i.Version, After: version}, "backup": {After: v.Backup}}
					i.Version = version
					return s, diff, nil
				}
			}
			return nil, nil, ErrDenied
		}
		diff, e := a.change(i, p.Changes)
		return s, diff, e
	}
	return nil, nil, ErrDenied
}

// Only the operator worker writes the dedicated Git checkout. Ansible deployment
// remains a separate approved action against the resulting immutable revision.
func (a *control) persist(ctx context.Context, p Plan, id string) (string, error) {
	path, e := instances.Path(a.Repository, p.Scope.Environment)
	if e != nil {
		return "", e
	}
	rel, e := filepath.Rel(a.Repository, path)
	if e != nil {
		return "", e
	}
	git := func(args ...string) (string, error) {
		b, e := exec.CommandContext(ctx, "git", append([]string{"-C", a.Repository}, args...)...).Output()
		return strings.TrimSpace(string(b)), e
	}
	root, e := git("rev-parse", "--show-toplevel")
	if e != nil || filepath.Clean(root) != filepath.Clean(a.Repository) {
		return "", ErrConflict
	}
	if status, e := git("status", "--porcelain", "--untracked-files=normal"); e != nil || status != "" {
		return "", ErrConflict
	}
	if rev, e := a.revision(ctx); e != nil || rev != p.Revision {
		return "", ErrStalePlan
	}
	if _, e = git("ls-files", "--error-unmatch", "--", rel); e != nil {
		return "", ErrConflict
	}
	state, diff, e := a.prepare(ctx, p)
	if e != nil {
		return "", e
	}
	b, _ := json.Marshal(diff)
	expected, _ := json.Marshal(p.Diff)
	if string(b) != string(expected) {
		return "", ErrStalePlan
	}
	info, e := os.Lstat(path)
	if e != nil || !info.Mode().IsRegular() {
		return "", ErrConflict
	}
	if e = instances.Save(a.Repository, p.Scope.Environment, state); e != nil {
		return "", e
	}
	if _, e = git("commit", "--only", "-m", "Apply reviewed Selfhost operation "+id, "--", rel); e != nil {
		return "", e
	}
	return a.revision(ctx)
}
