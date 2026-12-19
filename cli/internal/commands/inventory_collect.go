package commands

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/ZeiZel/self-hosted/cli/internal/inventory"
	"github.com/spf13/cobra"
)

func inventoryCollectCmd() *cobra.Command {
	var inventoryFile, kubeconfig, context string
	cmd := &cobra.Command{Use: "collect", Short: "Collect sanitized machine facts through Ansible", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		if inventoryFile == "" {
			return fmt.Errorf("--inventory is required")
		}
		if (kubeconfig == "") != (context == "") {
			return fmt.Errorf("--kubeconfig and --context must be provided together")
		}
		p, e := repoRoot()
		if e != nil {
			return e
		}
		inventoryFile, e = filepath.Abs(inventoryFile)
		if e != nil {
			return e
		}
		info, e := os.Lstat(inventoryFile)
		if e != nil || !info.Mode().IsRegular() {
			return fmt.Errorf("invalid Ansible inventory file")
		}
		temp, e := os.MkdirTemp("", "selfhost-observations-")
		if e != nil {
			return e
		}
		defer os.RemoveAll(temp)
		vars := map[string]string{"selfhost_observation_dir": temp}
		if kubeconfig != "" {
			kubeconfig, e = filepath.Abs(kubeconfig)
			if e != nil {
				return e
			}
			vars["selfhost_observer_kubeconfig"] = kubeconfig
			vars["selfhost_observer_context"] = context
		}
		varsPath := filepath.Join(temp, "variables.json")
		encoded, e := json.Marshal(vars)
		if e != nil {
			return e
		}
		if e = os.WriteFile(varsPath, encoded, 0600); e != nil {
			return e
		}
		d, e := openDB()
		if e != nil {
			return e
		}
		defer d.Close()
		machines, e := d.ListMachines()
		if e != nil {
			return e
		}
		known := map[string]bool{}
		for _, m := range machines {
			known[m.Label] = true
		}
		run := exec.CommandContext(cmd.Context(), "ansible-playbook", "-i", inventoryFile, filepath.Join(p.Ansible, "all.yml"), "--tags", "selfhost_observe", "--extra-vars", "@"+varsPath)
		run.Dir = p.Ansible
		if e = run.Run(); e != nil {
			if markErr := d.MarkMachineObservationsUnknown(); markErr != nil {
				return fmt.Errorf("observation failed and reachability could not be cleared: %w", markErr)
			}
			return fmt.Errorf("Ansible observation failed; node reachability is now unknown")
		}
		if e = d.MarkMachineObservationsUnknown(); e != nil {
			return e
		}
		entries, e := os.ReadDir(temp)
		if e != nil {
			return e
		}
		observed := map[string]string{}
		for _, entry := range entries {
			if entry.Name() == "variables.json" || filepath.Ext(entry.Name()) != ".json" {
				continue
			}
			label := entry.Name()[:len(entry.Name())-len(".json")]
			if !known[label] {
				return fmt.Errorf("observation contains an unknown machine")
			}
			path := filepath.Join(temp, entry.Name())
			info, e := os.Lstat(path)
			if e != nil || !info.Mode().IsRegular() || info.Size() > 1<<20 {
				return fmt.Errorf("invalid machine observation file")
			}
			raw, e := os.ReadFile(path)
			if e != nil {
				return e
			}
			facts, e := inventory.Parse(raw)
			if e != nil {
				return fmt.Errorf("%s: %w", label, e)
			}
			if facts.External || facts.Stale(time.Now()) {
				return fmt.Errorf("%s: observation is external or stale", label)
			}
			safe, e := json.Marshal(facts)
			if e != nil {
				return e
			}
			observed[label] = string(safe)
		}
		if len(observed) == 0 {
			return fmt.Errorf("Ansible produced no machine observations")
		}
		if e = d.ApplyMachineObservations(observed); e != nil {
			return e
		}
		fmt.Printf("Recorded %d machine observation(s); %d machines remain unknown.\n", len(observed), len(machines)-len(observed))
		return nil
	}}
	cmd.Flags().StringVar(&inventoryFile, "inventory", "", "Ansible inventory file")
	cmd.Flags().StringVar(&kubeconfig, "kubeconfig", "", "Optional read-only observer kubeconfig")
	cmd.Flags().StringVar(&context, "context", "", "Optional Kubernetes context")
	return cmd
}
func inventoryRolesCmd() *cobra.Command {
	var roles []string
	cmd := &cobra.Command{Use: "roles <label>", Short: "Set the independent roles assigned to a node", Args: cobra.ExactArgs(1), RunE: func(_ *cobra.Command, args []string) error {
		normalized, e := inventory.NormalizeRoles(roles)
		if e != nil {
			return e
		}
		d, e := openDB()
		if e != nil {
			return e
		}
		defer d.Close()
		return d.SetMachineRoles(args[0], normalized)
	}}
	cmd.Flags().StringSliceVar(&roles, "set", nil, "Roles: control, applications, databases, storage, ci, observability, gateway")
	return cmd
}
