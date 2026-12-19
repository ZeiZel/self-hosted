package commands

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/ZeiZel/self-hosted/cli/internal/instances"
	"github.com/spf13/cobra"
)

func serviceObservationCommands(g *Global) []*cobra.Command {
	var file, context, kubeconfig string
	observe := &cobra.Command{Use: "observe", Short: "Collect a read-only release observation through Ansible", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		if file == "" || context == "" || kubeconfig == "" || !regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`).MatchString(g.Cluster) {
			return fmt.Errorf("--file, --context, --kubeconfig and a valid cluster are required")
		}
		p, e := repoRoot()
		if e != nil {
			return e
		}
		if _, e = instances.Path(p.Root, g.Environment); e != nil {
			return e
		}
		output, e := filepath.Abs(file)
		if e != nil {
			return e
		}
		config, e := filepath.Abs(kubeconfig)
		if e != nil {
			return e
		}
		if strings.ContainsAny(output+config, "\r\n") {
			return fmt.Errorf("invalid observation path")
		}
		f, e := os.CreateTemp("", "selfhost-observe-*.json")
		if e != nil {
			return e
		}
		defer os.Remove(f.Name())
		vars := map[string]string{"selfhost_observe_output": output, "selfhost_observe_kubeconfig": config, "selfhost_observe_context": context, "selfhost_observe_cluster": g.Cluster, "selfhost_observe_environment": g.Environment}
		if e = json.NewEncoder(f).Encode(vars); e != nil {
			f.Close()
			return e
		}
		if e = f.Close(); e != nil {
			return e
		}
		run := exec.CommandContext(cmd.Context(), "ansible-playbook", "-i", "localhost,", "--connection=local", filepath.Join(p.Ansible, "observe_releases.yml"), "--tags", "selfhost_observe", "--extra-vars", "@"+f.Name())
		run.Dir = p.Ansible
		if e = run.Run(); e != nil {
			return fmt.Errorf("release observation failed: %w", e)
		}
		fmt.Println("Release observation recorded.")
		return nil
	}}
	observe.Flags().StringVar(&file, "file", "", "Destination observation file")
	observe.Flags().StringVar(&context, "context", "", "Kubernetes context to observe")
	observe.Flags().StringVar(&kubeconfig, "kubeconfig", "", "Read-only observer kubeconfig")
	var observedFile, observedContext string
	drift := &cobra.Command{Use: "drift", Short: "Compare desired state with a recent release observation", Args: cobra.NoArgs, RunE: func(_ *cobra.Command, _ []string) error {
		if observedFile == "" || observedContext == "" {
			return fmt.Errorf("--file and --context are required")
		}
		state, _, e := desired(g)
		if e != nil {
			return e
		}
		o, e := instances.ReadObservation(observedFile, g.Cluster, g.Environment, observedContext)
		if e != nil {
			return e
		}
		return printJSON(map[string]any{"observedAt": o.ObservedAt, "context": o.Context, "instances": instances.Compare(state, g.Cluster, o)})
	}}
	drift.Flags().StringVar(&observedFile, "file", "", "Sanitized release observation JSON")
	drift.Flags().StringVar(&observedContext, "context", "", "Expected observation context")
	return []*cobra.Command{observe, drift}
}
