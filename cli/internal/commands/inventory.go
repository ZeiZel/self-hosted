package commands

import (
	"fmt"
	"net"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/ZeiZel/self-hosted/cli/internal/db"
	"github.com/ZeiZel/self-hosted/cli/internal/inventory"
	"github.com/ZeiZel/self-hosted/cli/internal/ui"
	"github.com/spf13/cobra"
)

func newInventoryCmd(g *Global) *cobra.Command {
	cmd := &cobra.Command{Use: "inventory", Aliases: []string{"inv"}, Short: "Manage machine inventory"}
	cmd.AddCommand(
		invAddCmd(),
		invListCmd(),
		invRemoveCmd(),
		invValidateCmd(),
		invTestCmd(),
		invGenerateCmd(),
		inventoryObservationCmd(),
		inventoryCollectCmd(),
		inventoryRolesCmd(),
		inventoryEndpointsCmd(),
	)
	return cmd
}

func invAddCmd() *cobra.Command {
	var ip, label, roles, sshUser string
	var sshPort int
	var noTest bool
	cmd := &cobra.Command{
		Use:   "add",
		Short: "Add a machine to the inventory",
		RunE: func(c *cobra.Command, _ []string) error {
			// Interactive wizard fallback when required flags are omitted.
			if label == "" || ip == "" {
				wLabel, wIP, wRoles, wUser, wPort, err := machineWizard()
				if err != nil {
					return err
				}
				label, ip, roles, sshUser, sshPort = wLabel, wIP, wRoles, wUser, wPort
			}
			if ip == "" || label == "" {
				return fmt.Errorf("label and IP are required")
			}
			normalized, e := inventory.NormalizeRoles(splitCSV(roles))
			if e != nil {
				return e
			}
			if e = inventory.ValidateMachine(label, ip, sshUser, sshPort, normalized); e != nil {
				return e
			}
			roles = strings.Join(normalized, ",")
			d, err := openDB()
			if err != nil {
				return err
			}
			defer d.Close()
			m := &db.Machine{
				Label: label, IP: ip, SSHHost: ip, SSHPort: sshPort, SSHUser: sshUser,
				Roles: splitCSV(roles),
			}
			if !noTest {
				if err := tcpProbe(ip, sshPort); err == nil {
					m.Status = "reachable"
				} else {
					m.Status = "unreachable"
					ui.Warn("ssh probe failed: %v", err)
				}
			}
			if err := d.UpsertMachine(m); err != nil {
				return err
			}
			ui.OK("added %s (%s) roles=%s status=%s", label, ip, strings.Join(m.Roles, ","), m.Status)
			return nil
		},
	}
	cmd.Flags().StringVar(&ip, "ip", "", "Machine IP address")
	cmd.Flags().StringVar(&label, "label", "", "Unique machine label")
	cmd.Flags().StringVar(&roles, "roles", "applications", "Comma-separated roles: control, applications, databases, storage, ci, observability, gateway")
	cmd.Flags().StringVar(&sshUser, "ssh-user", "root", "SSH username")
	cmd.Flags().IntVar(&sshPort, "ssh-port", 22, "SSH port")
	cmd.Flags().BoolVar(&noTest, "no-test", false, "Skip SSH reachability test")
	return cmd
}

func invListCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use: "list", Aliases: []string{"ls"}, Short: "List machines",
		RunE: func(c *cobra.Command, _ []string) error {
			d, err := openDB()
			if err != nil {
				return err
			}
			defer d.Close()
			machines, err := d.ListMachines()
			if err != nil {
				return err
			}
			if asJSON {
				output := []map[string]any{}
				for _, m := range machines {
					status := "missing"
					var facts any
					if m.Facts != "" {
						f, e := inventory.Parse([]byte(m.Facts))
						if e == nil {
							facts = f
							status = "fresh"
							if f.Stale(time.Now()) {
								status = "stale"
							}
						} else {
							status = "invalid"
						}
					}
					m.Facts = ""
					output = append(output, map[string]any{"machine": m, "facts": facts, "observation": status})
				}
				return printJSON(output)
			}
			if len(machines) == 0 {
				ui.Info("no machines in inventory — add one with 'selfhost inventory add'")
				return nil
			}
			rows := make([][]string, 0, len(machines))
			for _, m := range machines {
				observation, arch, cpu, memory, disks := "missing", "unknown", "unknown", "unknown", "unknown"
				if m.Facts != "" {
					f, e := inventory.Parse([]byte(m.Facts))
					if e != nil {
						observation = "invalid"
					} else {
						observation = "fresh"
						if f.Stale(time.Now()) {
							observation = "stale"
						}
						if f.Architecture != "" {
							arch = f.Architecture
						}
						if f.CPUCores > 0 {
							cpu = fmt.Sprintf("%d", f.CPUCores)
						}
						if f.MemoryBytes > 0 {
							memory = fmt.Sprintf("%.1f GiB", float64(f.MemoryBytes)/(1<<30))
						}
						disks = fmt.Sprintf("%d", len(f.Disks))
					}
				}
				rows = append(rows, []string{m.Label, m.IP, strings.Join(m.Roles, ","), m.Status, observation, arch, cpu, memory, disks})
			}
			ui.Header("Inventory")
			fmt.Println(ui.Table([]string{"Label", "IP", "Roles", "Status", "Observation", "Arch", "CPU", "Memory", "Mounts"}, rows))
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output as JSON")
	return cmd
}

func invRemoveCmd() *cobra.Command {
	var force bool
	cmd := &cobra.Command{
		Use: "remove <label>", Aliases: []string{"rm"}, Short: "Remove a machine", Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			if !force {
				ok, err := confirm(fmt.Sprintf("Remove machine %q?", args[0]))
				if err != nil {
					return err
				}
				if !ok {
					ui.Info("cancelled")
					return nil
				}
			}
			d, err := openDB()
			if err != nil {
				return err
			}
			defer d.Close()
			n, err := d.DeleteMachine(args[0])
			if err != nil {
				return err
			}
			if n == 0 {
				return fmt.Errorf("no machine labelled %q", args[0])
			}
			ui.OK("removed %s", args[0])
			return nil
		},
	}
	cmd.Flags().BoolVar(&force, "force", false, "Skip confirmation")
	return cmd
}

func invValidateCmd() *cobra.Command {
	return &cobra.Command{
		Use: "validate", Short: "Validate the inventory (roles, duplicate IPs, at least one master)",
		RunE: func(c *cobra.Command, _ []string) error {
			d, err := openDB()
			if err != nil {
				return err
			}
			defer d.Close()
			machines, err := d.ListMachines()
			if err != nil {
				return err
			}
			var problems []string
			ips := map[string]string{}
			masters := 0
			for _, m := range machines {
				if e := inventory.ValidateMachine(m.Label, m.IP, m.SSHUser, m.SSHPort, m.Roles); e != nil {
					problems = append(problems, fmt.Sprintf("%s: %v", m.Label, e))
				}
				if prev, dup := ips[m.IP]; dup {
					problems = append(problems, fmt.Sprintf("duplicate IP %s (%s and %s)", m.IP, prev, m.Label))
				}
				ips[m.IP] = m.Label
				for _, r := range m.Roles {
					if r == "master" || r == "control" {
						masters++
					}
				}
			}
			if len(machines) == 0 {
				problems = append(problems, "inventory is empty")
			} else if masters == 0 {
				problems = append(problems, "no machine has the 'control' role")
			}
			if len(problems) == 0 {
				ui.OK("inventory valid (%d machines, %d masters)", len(machines), masters)
				return nil
			}
			for _, p := range problems {
				ui.Fail("%s", p)
			}
			return fmt.Errorf("%d inventory problem(s)", len(problems))
		},
	}
}

func invTestCmd() *cobra.Command {
	return &cobra.Command{
		Use: "test", Short: "Test SSH reachability of all machines",
		RunE: func(c *cobra.Command, _ []string) error {
			d, err := openDB()
			if err != nil {
				return err
			}
			defer d.Close()
			machines, err := d.ListMachines()
			if err != nil {
				return err
			}
			for _, m := range machines {
				status := "reachable"
				if err := tcpProbe(m.SSHHost, m.SSHPort); err != nil {
					status = "unreachable"
					ui.Fail("%s (%s) — %v", m.Label, m.IP, err)
				} else {
					ui.OK("%s (%s)", m.Label, m.IP)
				}
				_ = d.SetMachineStatus(m.Label, status)
			}
			return nil
		},
	}
}

func invGenerateCmd() *cobra.Command {
	var out string
	cmd := &cobra.Command{
		Use: "generate", Short: "Generate an Ansible inventory (hosts.ini) from the machine DB",
		RunE: func(c *cobra.Command, _ []string) error {
			d, err := openDB()
			if err != nil {
				return err
			}
			defer d.Close()
			machines, err := d.ListMachines()
			if err != nil {
				return err
			}
			content, err := renderAnsibleInventory(machines)
			if err != nil {
				return err
			}
			if out == "" {
				fmt.Print(content)
				return nil
			}
			if err := os.WriteFile(out, []byte(content), 0o644); err != nil {
				return err
			}
			ui.OK("wrote %s (%d machines)", out, len(machines))
			return nil
		},
	}
	cmd.Flags().StringVarP(&out, "output", "o", "", "Output file (default: stdout)")
	return cmd
}

// renderAnsibleInventory groups machines by role into Ansible groups.
func renderAnsibleInventory(machines []db.Machine) (string, error) {
	groups := map[string]map[string]bool{}
	for _, m := range machines {
		roles, e := inventory.NormalizeRoles(m.Roles)
		if e != nil {
			return "", fmt.Errorf("%s: %w", m.Label, e)
		}
		if e = inventory.ValidateMachine(m.Label, m.IP, m.SSHUser, m.SSHPort, roles); e != nil {
			return "", e
		}
		line := fmt.Sprintf("%s ansible_host=%s ansible_port=%d ansible_user=%s", m.Label, m.IP, m.SSHPort, m.SSHUser)
		for _, role := range roles {
			names := []string{role}
			switch role {
			case "control":
				names = append(names, "masters", "master")
			case "storage":
				names = append(names, "storages", "workers", "worker")
			case "applications", "databases", "ci", "observability":
				names = append(names, "workers", "worker")
			}
			for _, name := range names {
				if groups[name] == nil {
					groups[name] = map[string]bool{}
				}
				groups[name][line] = true
			}
		}
	}
	var b strings.Builder
	names := make([]string, 0, len(groups))
	for name := range groups {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		fmt.Fprintf(&b, "[%s]\n", name)
		lines := make([]string, 0, len(groups[name]))
		for line := range groups[name] {
			lines = append(lines, line)
		}
		sort.Strings(lines)
		for _, line := range lines {
			b.WriteString(line + "\n")
		}
		b.WriteString("\n")
	}
	return b.String(), nil
}

func tcpProbe(host string, port int) error {
	if port == 0 {
		port = 22
	}
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("%s:%d", host, port), 3*time.Second)
	if err != nil {
		return err
	}
	return conn.Close()
}

func splitCSV(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
