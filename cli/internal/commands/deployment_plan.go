package commands

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/ZeiZel/self-hosted/cli/internal/catalog"
	"github.com/ZeiZel/self-hosted/cli/internal/chartimport"
	"github.com/ZeiZel/self-hosted/cli/internal/dependencies"
	"github.com/ZeiZel/self-hosted/cli/internal/instances"
	"github.com/ZeiZel/self-hosted/cli/internal/profiles"
	"github.com/ZeiZel/self-hosted/cli/internal/settings"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

type planFile struct {
	Path     string `json:"path"`
	Checksum string `json:"checksum"`
}
type planRelease struct {
	Name        string     `json:"name"`
	Namespace   string     `json:"namespace"`
	Needs       []string   `json:"needs"`
	Values      []planFile `json:"valueFiles"`
	Chart       string     `json:"chart,omitempty"`
	ChartDigest string     `json:"chartDigest,omitempty"`
	ChartOrigin *planFile  `json:"chartOrigin,omitempty"`
}
type deploymentInput struct {
	Options     *instances.ClusterOptions `json:"options,omitempty"`
	Environment string                    `json:"environment"`
	Revision    string                    `json:"revision"`
	Context     string                    `json:"context"`
	Lockfile    string                    `json:"lockfile"`
	Checksum    string                    `json:"checksum"`
	Releases    []planRelease             `json:"releases"`
}

func init() { extraCommands = append(extraCommands, exportDeploymentPlan) }
func exportDeploymentPlan(g *Global) *cobra.Command {
	var target string
	cmd := &cobra.Command{Use: "deployment-plan", Short: "Export the selected environment for Ansible", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, args []string) error {
		p, e := repoRoot()
		if e != nil {
			return e
		}
		state, exists, e := desired(g)
		if e != nil {
			return e
		}
		if !exists || target == "" {
			return fmt.Errorf("persist desired state and specify --context before exporting")
		}
		c, e := catalog.Load(p.Root)
		if e != nil {
			return e
		}
		providers, e := dependencies.Providers(p.Root, g.Environment)
		if e != nil {
			return e
		}
		resolution, e := dependencies.ResolveDetailed(c, state, g.Cluster, providers)
		ordered := resolution.Releases
		if e != nil {
			return e
		}
		if len(ordered) == 0 {
			return fmt.Errorf("no selected releases")
		}
		git := func(args ...string) (string, error) {
			b, err := exec.CommandContext(cmd.Context(), "git", append([]string{"-C", p.Root}, args...)...).Output()
			return strings.TrimSpace(string(b)), err
		}
		status, e := git("status", "--porcelain", "--untracked-files=normal", "--", "kubernetes", "ansible")
		if e != nil || status != "" {
			return fmt.Errorf("commit Kubernetes and Ansible inputs before exporting the deployment plan")
		}
		revision, e := git("rev-parse", "HEAD")
		if e != nil {
			return e
		}
		plan := deploymentInput{Environment: g.Environment, Context: target, Revision: revision}
		if options, selected := state.Options[g.Cluster]; selected {
			plan.Options = &options
		}
		root := filepath.Join(p.Root, "kubernetes")
		dir := filepath.Join(root, ".selfhost-generated")
		if e = os.MkdirAll(dir, 0700); e != nil {
			return e
		}
		if info, e := os.Lstat(dir); e != nil || !info.IsDir() {
			return fmt.Errorf("invalid output directory")
		}
		scratch, e := os.MkdirTemp(dir, "deployment-")
		if e != nil {
			return e
		}
		write := func(name string, v any) (planFile, error) {
			b, e := json.MarshalIndent(v, "", "  ")
			if e != nil {
				return planFile{}, e
			}
			path := filepath.Join(scratch, name+".json")
			if e = os.WriteFile(path, b, 0600); e != nil {
				return planFile{}, e
			}
			rel, e := filepath.Rel(root, path)
			return planFile{filepath.ToSlash(rel), fmt.Sprintf("%x", sha256.Sum256(b))}, e
		}
		pending := map[string]instances.Instance{}
		for _, i := range state.Instances {
			if i.Cluster == g.Cluster {
				pending[i.Namespace+"/"+i.Release] = i
			}
		}
		licenses, e := profiles.Catalog(c)
		if e != nil {
			return e
		}
		approvals := map[string]profiles.Info{}
		for _, info := range licenses {
			approvals[info.ID] = info
		}
		catalogRequired := false
		initial := map[string]map[string]dependencies.InitialBinding{}
		modes := map[string]string{}
		credentials := map[string]string{}
		redisClass := ""
		for _, release := range ordered {
			i, ok := pending[release.ID]
			if !ok || i.PackageRef != release.Package {
				return fmt.Errorf("Helmfile mapping missing for %s", release.ID)
			}
			info, known := approvals[i.PackageRef]
			_, versioned, versionErr := chartimport.ResolveVersion(filepath.Join(root, "catalog", i.PackageRef), i.Version)
			if versionErr != nil {
				return fmt.Errorf("%s: %w", release.ID, versionErr)
			}
			if versioned {
				info.Version = i.Version
			}
			legacy, linked := c.Legacy[i.PackageRef]
			unchanged := !state.FreshClusters[g.Cluster] && linked && i.Profile == "" && i.LicenseApproval == "" && i.Release == i.PackageRef && i.Namespace == legacy.Namespace && i.Version == legacy.Version && (legacy.Installed == nil || *legacy.Installed)
			if !unchanged && (!known || !profiles.Approved(info, i.LicenseApproval) || (info.LicenseClass != profiles.LicenseOpen && i.Version != info.Version)) {
				return fmt.Errorf("review the license and version of %s in the installation wizard before exporting", release.ID)
			}
			descriptor := filepath.Join(root, "catalog", i.PackageRef, "selfhost.yaml")
			var selectedChart, selectedDigest string
			var chartOrigin *planFile
			if data, err := os.ReadFile(descriptor); err == nil {
				var manifest struct {
					Spec struct {
						Source struct {
							Type string `yaml:"type"`
						} `yaml:"source"`
					} `yaml:"spec"`
					Metadata struct {
						Imported bool   `yaml:"imported"`
						Version  string `yaml:"version"`
					} `yaml:"metadata"`
				}
				if yaml.Unmarshal(data, &manifest) != nil {
					return fmt.Errorf("invalid catalog descriptor for %s", i.PackageRef)
				}
				if manifest.Spec.Source.Type == "legacy" {
					if i.Release != i.PackageRef {
						return fmt.Errorf("legacy release %s has no independent chart mapping", release.ID)
					}
				} else {
					if manifest.Spec.Source.Type != "local" {
						return fmt.Errorf("%s: source type %q cannot be deployed; import a reviewed local chart first", release.ID, manifest.Spec.Source.Type)
					}
					versionPath, versioned, err := chartimport.ResolveVersion(filepath.Dir(descriptor), i.Version)
					if err != nil {
						return fmt.Errorf("%s: %w", release.ID, err)
					}
					if versioned {
						selectedChart, err = filepath.Rel(root, versionPath)
						if err != nil {
							return err
						}
						selectedChart = filepath.ToSlash(selectedChart)
						selectedDigest = filepath.Base(versionPath)
						originPath := filepath.Join(filepath.Dir(descriptor), "origins", selectedDigest+".json")
						if info, statErr := os.Lstat(originPath); statErr == nil && !info.Mode().IsRegular() {
							return fmt.Errorf("%s: invalid source origin", release.ID)
						} else if statErr != nil && !os.IsNotExist(statErr) {
							return statErr
						}
						if data, readErr := os.ReadFile(originPath); readErr == nil {
							if len(data) > 1<<20 {
								return fmt.Errorf("%s: source origin is too large", release.ID)
							}
							rel, relErr := filepath.Rel(root, originPath)
							if relErr != nil {
								return relErr
							}
							chartOrigin = &planFile{Path: filepath.ToSlash(rel), Checksum: fmt.Sprintf("%x", sha256.Sum256(data))}
						} else if !os.IsNotExist(readErr) {
							return readErr
						}
					} else if i.Version != manifest.Metadata.Version {
						return fmt.Errorf("%s: selected version %s is not available in the catalog", release.ID, i.Version)
					}
					catalogRequired = true
					if _, collision := c.Legacy[i.Release]; collision && i.PackageRef != i.Release {
						return fmt.Errorf("release %s collides with existing registry entry", release.ID)
					}
				}
				if manifest.Metadata.Imported {
					if err = chartimport.VerifyReview(filepath.Dir(descriptor)); err != nil {
						return fmt.Errorf("%s: %w", i.PackageRef, err)
					}
				}
			} else if !os.IsNotExist(err) {
				return err
			} else if i.PackageRef != i.Release {
				return fmt.Errorf("no catalog chart for %s", release.ID)
			}
			item := planRelease{Name: i.Release, Namespace: i.Namespace, Needs: append([]string{}, release.Needs...), Values: []planFile{}, Chart: selectedChart, ChartDigest: selectedDigest, ChartOrigin: chartOrigin}
			overrides, err := settings.ProfileValues(p.Root, i.Profile, i.PackageRef)
			if err != nil {
				return err
			}
			if len(i.Settings) > 0 || i.Replicas != nil || len(overrides) != 0 || len(release.DisableBundled) > 0 {
				overlay, e := deploymentValues(p.Root, i, release.DisableBundled)
				if e != nil {
					return fmt.Errorf("%s: %w", release.ID, e)
				}
				file, e := write(fmt.Sprintf("values-%04d", len(plan.Releases)), overlay)
				if e != nil {
					return e
				}
				item.Values = append(item.Values, file)
			}
			for _, name := range release.Platform {
				if name == "openbao" {
					continue
				}
				b, err := dependencies.InitialValues(p.Root, i, name)
				if err != nil {
					return err
				}
				if mode := modes[name]; mode != "" && mode != b.Mode {
					return fmt.Errorf("inconsistent %s topology across clients", name)
				}
				modes[name] = b.Mode
				if name == "redis" && b.Mode != "external" {
					if redisClass != "" && redisClass != b.Usage {
						return fmt.Errorf("use separate Redis providers for cache and durable data")
					}
					redisClass = b.Usage
				}
				if prev := credentials[b.CredentialRef]; prev != "" && prev != release.ID {
					return fmt.Errorf("%s and %s need separate provider identities", prev, release.ID)
				}
				credentials[b.CredentialRef] = release.ID
				file, err := write(fmt.Sprintf("bootstrap-%04d-%s", len(plan.Releases), name), b.Values)
				if err != nil {
					return err
				}
				item.Values = append(item.Values, file)
				b.Values = nil
				if initial[release.ID] == nil {
					initial[release.ID] = map[string]dependencies.InitialBinding{}
				}
				initial[release.ID][name] = b
			}
			for _, previous := range legacy.Needs {
				capability := map[string]string{"db/valkey": "redis", "db/minio": "s3"}[previous]
				if capability == "" || i.Providers[capability] == "" {
					continue
				}
				values, _, err := dependencies.CutoverValues(p.Root, i, providers[i.Providers[capability]])
				if err != nil {
					return err
				}
				file, err := write(fmt.Sprintf("provider-%04d-%s", len(plan.Releases), capability), values)
				if err != nil {
					return err
				}
				item.Values = append(item.Values, file)
			}
			plan.Releases = append(plan.Releases, item)
		}
		lock, e := write("lock", map[string]any{"revision": revision, "context": target, "cluster": g.Cluster, "environment": g.Environment, "packages": ordered, "freshInstallation": state.FreshClusters[g.Cluster], "initialBindings": initial, "providers": resolution.Providers, "releases": plan.Releases, "options": plan.Options})
		if e != nil {
			return e
		}
		plan.Lockfile = lock.Path
		plan.Checksum = lock.Checksum
		file, e := write("plan", plan)
		if e != nil {
			return e
		}
		return printJSON(map[string]any{"catalog_adapter_enabled": catalogRequired, "selfhost_plan_path": filepath.Join(root, file.Path), "selfhost_plan_state_path": filepath.Join(scratch, "resume.json"), "selfhost_plan_digest": file.Checksum})
	}}
	cmd.Flags().StringVar(&target, "context", "", "Expected Kubernetes context on the Ansible controller")
	return cmd
}

// Emit only explicit bindings. Never copy chart defaults into deployment overrides.
func deploymentValues(root string, i instances.Instance, disabled []string) (map[string]any, error) {
	pkg, e := settings.Load(root, i.PackageRef)
	if e != nil {
		return nil, e
	}
	raw, e := json.Marshal(i.Settings)
	if e != nil {
		return nil, e
	}
	var fields map[string]any
	if e = json.Unmarshal(raw, &fields); e != nil {
		return nil, e
	}
	profile, e := settings.ProfileValues(root, i.Profile, i.PackageRef)
	if e != nil {
		return nil, e
	}
	fields, e = settings.Resolve(pkg, profile, fields)
	if e != nil {
		return nil, e
	}
	if i.Replicas != nil {
		if i.HPAOwned == nil || *i.HPAOwned || *i.Replicas < 0 || pkg.Bindings["replicas"] == "" {
			return nil, fmt.Errorf("scaling needs a replicas binding and explicit non-HPA ownership")
		}
		if fields == nil {
			fields = map[string]any{}
		}
		n := *i.Replicas
		if n == 0 {
			if i.StoppedReplicas == nil || *i.StoppedReplicas < 1 || (!pkg.Native && pkg.Bindings["replicas"] != "/chart-base/workloads/0/replicas") {
				return nil, fmt.Errorf("cannot safely stop this workload")
			}
			n = *i.StoppedReplicas
		}
		fields["replicas"] = float64(n)
	}
	if e = settings.Validate(pkg.Schema, fields, "settings"); e != nil {
		return nil, e
	}
	if i.Replicas != nil && *i.Replicas == 0 {
		fields["replicas"] = float64(0)
	}
	if pkg.Native {
		if len(disabled) > 0 {
			return nil, fmt.Errorf("native bundled dependency overrides need an explicit chart binding")
		}
		return pkg.NativeValues(fields)
	}
	base := filepath.Join(root, "kubernetes", "catalog", i.PackageRef)
	if versionPath, versioned, err := chartimport.ResolveVersion(base, i.Version); versioned || err != nil {
		if err != nil {
			return nil, err
		}
		base = versionPath
	}
	manifest, e := os.ReadFile(filepath.Join(base, "selfhost.yaml"))
	if e != nil && !os.IsNotExist(e) {
		return nil, e
	}
	var spec struct {
		Spec struct {
			Source struct {
				Path string `yaml:"path"`
			} `yaml:"source"`
		} `yaml:"spec"`
	}
	if len(manifest) > 0 {
		if e = yaml.Unmarshal(manifest, &spec); e != nil {
			return nil, e
		}
	}
	if spec.Spec.Source.Path == "" {
		spec.Spec.Source.Path = "."
	}
	restricted, e := os.OpenRoot(base)
	if e != nil {
		return nil, e
	}
	defer restricted.Close()
	defaults, e := restricted.ReadFile(filepath.Join(spec.Spec.Source.Path, "values.yaml"))
	if e != nil {
		return nil, e
	}
	var values map[string]any
	if e = yaml.Unmarshal(defaults, &values); e != nil {
		return nil, fmt.Errorf("invalid chart values")
	}
	if e = settings.Bind(pkg, values, fields); e != nil {
		return nil, e
	}
	output := map[string]any{}
	var visit func(map[string]any, string) error
	visit = func(m map[string]any, prefix string) error {
		keys := make([]string, 0, len(m))
		for name := range m {
			keys = append(keys, name)
		}
		sort.Strings(keys)
		for _, key := range keys {
			if strings.Contains(key, ".") {
				return fmt.Errorf("ambiguous setting name")
			}
			field := prefix + key
			if child, ok := m[key].(map[string]any); ok {
				if e := visit(child, field+"."); e != nil {
					return e
				}
				continue
			}
			def, e := settings.Field(pkg.Schema, field)
			if e != nil {
				return e
			}
			ext, _ := def["x-selfhost"].(map[string]any)
			if def["writeOnly"] == true || ext["sensitive"] == true || ext["widget"] == "secretRef" {
				return fmt.Errorf("%s requires a separate secret injector", field)
			}
			ptr := pkg.Bindings[field]
			if !strings.HasPrefix(ptr, "/") {
				return fmt.Errorf("no binding for %s", field)
			}
			path := strings.Split(ptr[1:], "/")
			cursor := output
			source := values
			for n, part := range path {
				part = strings.NewReplacer("~1", "/", "~0", "~").Replace(part)
				// Helm replaces lists in full. Emit the already-bound list once,
				// so sibling containers and probes survive a single-setting edit.
				if list, ok := source[part].([]any); ok {
					if containsInlineSecret(list) {
						return fmt.Errorf("binding %s would copy sensitive chart defaults into the plan", field)
					}
					cursor[part] = list
					break
				}
				if n < len(path)-1 {
					next, ok := source[part].(map[string]any)
					if !ok {
						return fmt.Errorf("unknown object for %s", field)
					}
					source = next
				}
				if n == len(path)-1 {
					if _, ok := cursor[part]; ok {
						return fmt.Errorf("overlapping bindings for %s", field)
					}
					cursor[part] = m[key]
					break
				}
				if _, ok := cursor[part]; !ok {
					cursor[part] = map[string]any{}
				}
				next, ok := cursor[part].(map[string]any)
				if !ok {
					return fmt.Errorf("ambiguous target for %s", field)
				}
				cursor = next
			}
		}
		return nil
	}
	if e = visit(fields, ""); e != nil {
		return nil, e
	}
	if e = disableBundled(values, output, disabled); e != nil {
		return nil, e
	}
	return output, nil
}

var sensitiveValueKey = regexp.MustCompile(`(?i)(password|passwd|secret|token|credential|private.?key|api.?key)`)

func containsInlineSecret(v any) bool {
	switch x := v.(type) {
	case []any:
		for _, item := range x {
			if containsInlineSecret(item) {
				return true
			}
		}
	case map[string]any:
		if name, ok := x["name"].(string); ok && sensitiveValueKey.MatchString(name) {
			if value, ok := x["value"]; ok && value != nil && value != "" {
				return true
			}
		}
		for key, value := range x {
			if sensitiveValueKey.MatchString(key) {
				switch item := value.(type) {
				case string:
					if item != "" {
						return true
					}
				case map[string]any, []any: // Structured Kubernetes secret references do not contain literal values.
				default:
					if value != nil {
						return true
					}
				}
			}
			if containsInlineSecret(value) {
				return true
			}
		}
	}
	return false
}
