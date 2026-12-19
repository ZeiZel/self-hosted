package commands

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/ZeiZel/self-hosted/cli/internal/catalog"
	"github.com/ZeiZel/self-hosted/cli/internal/dependencies"
	"github.com/ZeiZel/self-hosted/cli/internal/instances"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

func releaseActions(g *Global) []*cobra.Command {
	var commands []*cobra.Command
	for _, verb := range []string{"install", "dependencies", "restart", "update", "rollback", "backup", "restore", "uninstall", "purge"} {
		action := verb
		var operationID, kubecontext, backup, destination, digest, confirmation string
		var compatible bool
		n := 1
		use := verb + " RELEASE"
		if action == "update" {
			n++
			use += " VERSION"
		}
		if action == "rollback" {
			n++
			use += " COMMIT"
		}
		cmd := &cobra.Command{Use: use, Args: cobra.ExactArgs(n), RunE: func(cmd *cobra.Command, args []string) error {
			p, e := repoRoot()
			if e != nil {
				return e
			}
			state, exists, e := desired(g)
			if e != nil {
				return e
			}
			item, e := instances.Find(state, g.Cluster, args[0])
			if e != nil {
				return e
			}
			c, e := catalog.Load(p.Root)
			if e != nil {
				return e
			}
			refs, e := dependencies.Providers(p.Root, g.Environment)
			if e != nil {
				return e
			}
			id := item.Namespace + "/" + item.Release
			target := strings.Join([]string{g.Cluster, g.Environment, item.Namespace, item.Release}, "/")
			if action == "install" || action == "update" {
				if action == "install" {
					item.Enabled = true
				} else {
					if !item.Enabled {
						return fmt.Errorf("install the service before updating")
					}
					found := false
					for _, pkg := range c.Packages {
						if pkg.ID == item.PackageRef && pkg.Version == args[1] {
							found = true
						}
					}
					if !found {
						return fmt.Errorf("update requires an exact reviewed catalog version")
					}
					if !compatible || backup == "" {
						return fmt.Errorf("record the backup and confirm migration compatibility")
					}
					item.Version = args[1]
				}
			}
			if action == "rollback" {
				if !regexp.MustCompile("^[0-9a-f]{40,64}$").MatchString(args[1]) || !compatible || backup == "" {
					return fmt.Errorf("supply a full revision, backup and compatibility confirmation. Restore irreversible migrations into an isolated namespace")
				}
				path, e := instances.Path(p.Root, g.Environment)
				if e != nil {
					return e
				}
				rel, _ := filepath.Rel(p.Root, path)
				data, e := exec.CommandContext(cmd.Context(), "git", "-C", p.Root, "show", args[1]+":"+filepath.ToSlash(rel)).Output()
				if e != nil {
					return fmt.Errorf("desired state unavailable at revision")
				}
				var old instances.State
				if yaml.Unmarshal(data, &old) != nil || instances.Validate(&old, g.Environment) != nil {
					return fmt.Errorf("invalid historical state")
				}
				previous, e := instances.Find(&old, g.Cluster, id)
				if e != nil || previous.Namespace != item.Namespace || previous.PackageRef != item.PackageRef {
					return fmt.Errorf("historical identity mismatch")
				}
				found := false
				for _, pkg := range c.Packages {
					if pkg.ID == item.PackageRef && pkg.Version == previous.Version {
						found = true
					}
				}
				if !found {
					return fmt.Errorf("restore the matching reviewed catalog version before rollback")
				}
				*item = *previous
			}
			ordered, e := dependencies.Resolve(c, state, g.Cluster, refs)
			if e != nil {
				return e
			}
			consumers, needs := []string{}, []string{}
			for _, rel := range ordered {
				if rel.ID == id {
					needs = rel.Needs
				}
				if slices.Contains(rel.Needs, id) {
					consumers = append(consumers, rel.ID)
				}
			}
			switch action {
			case "dependencies":
				return printJSON(map[string]any{"instance": target, "needs": needs, "activeConsumers": consumers})
			case "install", "update", "rollback":
				if e = saveDesired(g, state, exists); e != nil {
					return e
				}
				return printJSON(map[string]any{"instance": target, "version": item.Version, "enabled": item.Enabled, "backup": backup, "deployment": "pending Git commit and approved plan"})
			}
			if !exists || kubecontext == "" || strings.ContainsAny(kubecontext, "{}") {
				return fmt.Errorf("persist desired state and specify --context")
			}
			if action == "purge" || action == "uninstall" {
				if item.Enabled || len(consumers) > 0 {
					return fmt.Errorf("disable %s and detach active consumers before removal: %v", target, consumers)
				}
			}
			if !item.Enabled && action == "restart" {
				return fmt.Errorf("disabled service")
			}
			if action == "restore" && (!strings.HasPrefix(destination, "recovery-") || destination == item.Namespace) {
				return fmt.Errorf("select a new recovery-* namespace")
			}
			for _, value := range []string{backup, destination} {
				if value != "" && !regexp.MustCompile("^[a-z0-9][a-z0-9.-]*$").MatchString(value) {
					return fmt.Errorf("invalid backup or namespace")
				}
			}
			if digest != "" && (confirmation != target || !regexp.MustCompile("^[a-f0-9]{64}$").MatchString(digest)) {
				return fmt.Errorf("confirm the exact instance %s and reviewed digest", target)
			}
			if digest != "" && (action == "purge" || action == "restore" || action == "uninstall") && backup == "" {
				return fmt.Errorf("a verified backup is required")
			}
			rev, e := exec.CommandContext(cmd.Context(), "git", "-C", p.Root, "rev-parse", "HEAD").Output()
			if e != nil {
				return e
			}
			if !regexp.MustCompile("^[a-z0-9][a-z0-9-]{0,62}$").MatchString(operationID) {
				return fmt.Errorf("provide a unique --operation-id, reusing it for the preview and execution")
			}
			vars := map[string]any{"selfhost_operation_id": operationID, "selfhost_action": action, "selfhost_context": kubecontext, "selfhost_identity": target, "selfhost_backup": backup, "selfhost_destination": destination, "selfhost_digest": digest, "selfhost_revision": strings.TrimSpace(string(rev))}
			input, _ := json.Marshal(vars)
			flags := []string{"-i", "inventory/hosts.ini", "--tags", "selfhost_lifecycle", "--extra-vars", string(input)}
			if digest == "" {
				flags = append(flags, "--check")
			}
			return runPlaybook("all.yml", flags...)
		}}
		cmd.Flags().StringVar(&operationID, "operation-id", "", "Stable operation identifier for preview and execution")
		cmd.Flags().StringVar(&kubecontext, "context", "", "Expected controller context")
		cmd.Flags().StringVar(&backup, "backup", "", "Completed backup ID")
		cmd.Flags().StringVar(&destination, "destination", "", "New recovery namespace")
		cmd.Flags().StringVar(&digest, "reviewed-digest", "", "Execute only the reviewed action")
		cmd.Flags().StringVar(&confirmation, "confirm", "", "Exact cluster/environment/namespace/release")
		cmd.Flags().BoolVar(&compatible, "compatible-migration", false, "Confirm that the data format permits this change")
		commands = append(commands, cmd)
	}
	return commands
}

// Removing an unused package quarantines its files without touching deployments.
func removePackageCmd() *cobra.Command {
	var confirm string
	cmd := &cobra.Command{Use: "remove PACKAGE", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		root, e := repoRoot()
		if e != nil {
			return e
		}
		name := args[0]
		if !regexp.MustCompile("^[a-z0-9][a-z0-9-]*$").MatchString(name) {
			return fmt.Errorf("invalid package name")
		}
		c, e := catalog.Load(root.Root)
		if e != nil {
			return e
		}
		if _, ok := c.Legacy[name]; ok {
			return fmt.Errorf("legacy release still registered")
		}
		envs, e := os.ReadDir(filepath.Join(root.Root, "kubernetes", "envs"))
		if e != nil {
			return e
		}
		for _, env := range envs {
			if !env.IsDir() {
				continue
			}
			s, _, e := instances.Load(root.Root, env.Name())
			if e != nil {
				return e
			}
			for _, i := range s.Instances {
				if i.PackageRef == name {
					return fmt.Errorf("package still referenced by %s/%s/%s", env.Name(), i.Namespace, i.Release)
				}
			}
		}
		src := filepath.Join(root.Root, "kubernetes", "catalog", name)
		info, e := os.Lstat(src)
		if e != nil || !info.IsDir() {
			return fmt.Errorf("local package not found")
		}
		if confirm != name {
			return fmt.Errorf("no instances found. Use --confirm %s to quarantine package files", name)
		}
		dir := filepath.Join(root.Root, "kubernetes", ".selfhost-generated", "quarantine")
		if e = os.MkdirAll(dir, 0700); e != nil {
			return e
		}
		return os.Rename(src, filepath.Join(dir, fmt.Sprintf("%s-%d", name, time.Now().UnixNano())))
	}}
	cmd.Flags().StringVar(&confirm, "confirm", "", "Exact unused package ID")
	return cmd
}
