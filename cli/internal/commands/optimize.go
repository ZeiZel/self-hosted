package commands

import (
	"encoding/json"
	"fmt"
	"github.com/ZeiZel/self-hosted/cli/internal/inventory"
	"github.com/ZeiZel/self-hosted/cli/internal/optimizer"
	"github.com/ZeiZel/self-hosted/cli/internal/resources"
	"github.com/spf13/cobra"
	"os"
	"strings"
	"time"
)

func capacityNodes() ([]optimizer.Node, error) {
	d, err := openDB()
	if err != nil {
		return nil, err
	}
	defer d.Close()
	machines, err := d.ListMachines()
	if err != nil {
		return nil, err
	}
	var nodes []optimizer.Node
	for _, m := range machines {
		if m.Status != "reachable" || m.Facts == "" {
			continue
		}
		f, err := inventory.Parse([]byte(m.Facts))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", m.Label, err)
		}
		if f.External || f.Stale(time.Now()) || f.AllocatableMilliCPU == nil || f.AllocatableMemoryBytes == nil {
			continue
		}
		if f.Labels == nil {
			f.Labels = map[string]string{}
		}
		if f.Labels["kubernetes.io/hostname"] == "" {
			f.Labels["kubernetes.io/hostname"] = m.Label
		}
		arch := f.Architecture
		switch arch {
		case "x86_64":
			arch = "amd64"
		case "aarch64":
			arch = "arm64"
		}
		if f.Labels["kubernetes.io/arch"] == "" {
			f.Labels["kubernetes.io/arch"] = arch
		}
		var disk int64
		for _, mount := range f.Disks {
			disk = max(disk, mount.AvailableBytes)
		}
		nodes = append(nodes, optimizer.Node{Name: m.Label, Labels: f.Labels, Taints: f.Taints, CPU: *f.AllocatableMilliCPU, Memory: *f.AllocatableMemoryBytes, Disk: disk})
	}
	return nodes, nil
}

type placementInput struct{ File, Strategy, Policy, Add, Remove, Upgrade string }

func (o *placementInput) flags(cmd *cobra.Command) {
	f := cmd.Flags()
	f.StringVar(&o.File, "file", "", "Rendered baseline workload manifests")
	f.StringVar(&o.Strategy, "strategy", "balanced", "minimal, balanced, performance, high-availability or custom")
	f.StringVar(&o.Policy, "policy", "", "JSON sizing policy with per-workload pins, disk and user costs")
	f.StringVar(&o.Add, "add", "", "Rendered manifests to add to the baseline")
	f.StringVar(&o.Remove, "remove", "", "Remove namespace/release from this simulation")
	f.StringVar(&o.Upgrade, "upgrade", "", "Replacement manifests for existing releases")
}
func rendered(path string) ([]resources.Report, error) {
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	return resources.Parse(f, path, nil)
}
func (o placementInput) resolve() ([]resources.Report, optimizer.Policy, error) {
	var policy optimizer.Policy
	if o.Policy != "" {
		f, e := os.Open(o.Policy)
		if e != nil {
			return nil, policy, e
		}
		defer f.Close()
		decoder := json.NewDecoder(f)
		decoder.DisallowUnknownFields()
		if e = decoder.Decode(&policy); e != nil {
			return nil, policy, e
		}
	} else if o.Strategy == "custom" {
		return nil, policy, fmt.Errorf("custom strategy requires --policy")
	}
	if o.File == "" {
		return nil, policy, fmt.Errorf("provide rendered baseline manifests in --file")
	}
	rows, e := rendered(o.File)
	if e != nil {
		return nil, policy, e
	}
	byRelease := map[string]bool{}
	key := func(r resources.Report) string { return r.Namespace + "/" + r.Release }
	for _, r := range rows {
		byRelease[key(r)] = true
	}
	replace := map[string]bool{}
	if o.Remove != "" {
		if !byRelease[o.Remove] || !strings.Contains(o.Remove, "/") {
			return nil, policy, fmt.Errorf("unknown release %s", o.Remove)
		}
		replace[o.Remove] = true
	}
	var additions []resources.Report
	for index, path := range []string{o.Add, o.Upgrade} {
		if path == "" {
			continue
		}
		values, e := rendered(path)
		if e != nil {
			return nil, policy, e
		}
		if len(values) == 0 {
			return nil, policy, fmt.Errorf("%s has no workloads", path)
		}
		for _, r := range values {
			k := key(r)
			if index == 0 && byRelease[k] || index == 1 && (!byRelease[k] || o.Remove == k) {
				return nil, policy, fmt.Errorf("operation conflicts with baseline release %s", k)
			}
			if index == 1 {
				replace[k] = true
			}
			additions = append(additions, r)
		}
	}
	for _, r := range rows {
		if !replace[key(r)] {
			additions = append(additions, r)
		}
	}
	return additions, policy, nil
}
func (o placementInput) preview() error {
	work, policy, e := o.resolve()
	if e != nil {
		return e
	}
	nodes, e := capacityNodes()
	if e != nil {
		return e
	}
	plan, e := optimizer.Recommend(o.Strategy, nodes, work, policy)
	if e != nil {
		return e
	}
	return printJSON(plan)
}

func optimizeCmd(g *Global) *cobra.Command {
	o := placementInput{}
	var dryRun bool
	var mode string
	cmd := &cobra.Command{Use: "optimize", Short: "Model workload placement without changing desired state", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, args []string) error {
		switch mode {
		case "observe":
			nodes, e := capacityNodes()
			if e != nil {
				return e
			}
			return printJSON(nodes)
		case "recommend":
			return o.preview()
		default:
			return fmt.Errorf("choose observe or recommend. Use settings auto for bounded instance changes")
		}
	}}
	o.flags(cmd)
	cmd.Flags().StringVar(&mode, "mode", "recommend", "observe or recommend")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "Explicit preview, also the default")
	return cmd
}
