package commands

import (
	"fmt"
	"github.com/ZeiZel/self-hosted/cli/internal/instances"
	"github.com/ZeiZel/self-hosted/cli/internal/optimizer"
	"github.com/ZeiZel/self-hosted/cli/internal/resources"
	"github.com/ZeiZel/self-hosted/cli/internal/settings"
	"github.com/spf13/cobra"
	"math"
	"slices"
	"strings"
	"time"
)

func automaticSettings(g *Global) *cobra.Command {
	var o placementInput
	var endpoint, token, mode string
	var hours int
	var dryRun bool
	cmd := &cobra.Command{Use: "auto RELEASE", Short: "Tune a single-container instance from measured P95 within its approved bounds", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		if mode != "observe" && mode != "recommend" && mode != "auto" {
			return fmt.Errorf("invalid optimization mode")
		}
		if endpoint == "" || hours < 24 {
			return fmt.Errorf("a trusted Prometheus endpoint and at least 24 hours of history are required")
		}
		state, exists, e := desired(g)
		if e != nil {
			return e
		}
		item, e := instances.Find(state, g.Cluster, args[0])
		if e != nil {
			return e
		}
		if !item.Enabled || !exists {
			return fmt.Errorf("choose an enabled saved instance")
		}
		if o.Add != "" || o.Remove != "" || o.Upgrade != "" {
			return fmt.Errorf("supply the complete rendered baseline without simulations")
		}
		rows, policy, e := o.resolve()
		if e != nil {
			return e
		}
		found := -1
		for i, r := range rows {
			if r.Namespace != item.Namespace || r.Release != item.Release {
				continue
			}
			if found >= 0 || len(r.Components) != 1 || r.Kind != "Deployment" || r.Replicas == nil || *r.Replicas <= 0 || r.PeakReplicas == nil {
				return fmt.Errorf("automatic changes require one running deployment and one container. Use per-container recommendations for composite services")
			}
			found = i
		}
		if found < 0 {
			return fmt.Errorf("no matching workload in the baseline")
		}
		r := &rows[found]
		if e = resources.Observe(cmd.Context(), rows[found:found+1], endpoint, token, "", hours); e != nil {
			return e
		}
		if mode == "observe" {
			return printJSON(r)
		}
		if r.Observed != "available" || r.Metrics == nil {
			return fmt.Errorf("missing actual usage, P95 or OOM evidence")
		}
		root, e := repoRoot()
		if e != nil {
			return e
		}
		pkg, e := settings.Load(root.Root, item.PackageRef)
		if e != nil {
			return e
		}
		if item.Settings == nil {
			item.Settings = map[string]any{}
		}
		profile, e := settings.ProfileValues(root.Root, item.Profile, item.PackageRef)
		if e != nil {
			return e
		}
		current, e := settings.Resolve(pkg, profile, item.Settings)
		if e != nil {
			return e
		}
		recommended := resources.Recommendation(r.Metrics)
		updates := map[string]any{}
		reasons := map[string]string{}
		n := *r.Replicas
		bounds := item.Optimization
		if mode == "auto" {
			if bounds == nil || !bounds.Enabled || bounds.CooldownHours < 1 || bounds.CooldownHours > 8760 || bounds.MaxIncreasePercent < 1 || bounds.MaxIncreasePercent > 50 {
				return fmt.Errorf("enable bounded automation and configure a cooldown and maximum increase of 1–50 percent")
			}
			if bounds.LastChange != "" {
				at, err := time.Parse(time.RFC3339, bounds.LastChange)
				if err != nil || time.Since(at) < time.Duration(bounds.CooldownHours)*time.Hour {
					return fmt.Errorf("instance cooldown is active")
				}
			}
		}
		for _, metric := range []string{"cpu", "memory"} {
			key := metric + "Request"
			cpu := metric == "cpu"
			schema, e := settings.Field(pkg.Schema, key)
			if e != nil || !pkg.Native || pkg.Bindings[key] == "" || !strings.HasSuffix(pkg.Bindings[key], "/requests/"+metric) {
				reasons[key] = "missing native resource binding"
				continue
			}
			ext, _ := schema["x-selfhost"].(map[string]any)
			if schema["readOnly"] == true || ext["locked"] == true || bounds != nil && slices.Contains(bounds.Locked, key) {
				reasons[key] = "locked"
				continue
			}
			old, limit, target := r.Components[0].Requests.Memory, r.Components[0].Limits.Memory, recommended.Memory
			step := int64(1 << 20)
			unit := "Mi"
			if cpu {
				old, limit, target = r.Components[0].Requests.CPU, r.Components[0].Limits.CPU, recommended.CPU
				step = 1
				unit = "m"
			}
			if old == nil || *old <= 0 || limit == nil || target == nil || *target <= 0 || *target >= math.MaxInt64-step {
				reasons[key] = "insufficient evidence"
				continue
			}
			if v, ok := settings.Get(current, key); ok {
				q, err := resources.Quantity(fmt.Sprint(v), cpu)
				if err != nil || q != *old {
					return fmt.Errorf("%s differs from the rendered baseline", key)
				}
			}
			value := ((*target-1)/n/step + 1) * step
			if value <= *old {
				reasons[key] = "already at or above measured demand"
				continue
			}
			ceiling := *limit
			if mode == "auto" {
				cap := bounds.MaxMemoryBytes
				if cpu {
					cap = bounds.MaxMilliCPU
				}
				if cap <= 0 || *old > math.MaxInt64/150 {
					return fmt.Errorf("missing or invalid %s bound", key)
				}
				ceiling = min(ceiling, cap, *old*(100+bounds.MaxIncreasePercent)/100)
			}
			value = min(value, ceiling/step*step)
			if value <= *old {
				reasons[key] = "no headroom inside approved limits"
				continue
			}
			next := fmt.Sprintf("%d%s", value/step, unit)
			if settings.Validate(schema, next, key) != nil {
				return fmt.Errorf("recommendation violates %s schema", key)
			}
			updates[key] = map[string]any{"previous": *old, "next": next, "perReplicaIncrease": value - *old}
			settings.Set(item.Settings, key, next, false)
			base := r.PerPod.Memory
			if cpu {
				base = r.PerPod.CPU
			}
			if base == nil || *base > math.MaxInt64-(value-*old) {
				return fmt.Errorf("invalid pod baseline")
			}
			adjusted := *base + (value - *old)
			if cpu {
				r.PerPod.CPU = &adjusted
			} else {
				r.PerPod.Memory = &adjusted
			}
		}
		effective, e := settings.Resolve(pkg, profile, item.Settings)
		if e != nil || settings.Validate(pkg.Schema, effective, "settings") != nil {
			return fmt.Errorf("effective settings fail schema validation")
		}
		nodes, e := capacityNodes()
		if e != nil {
			return e
		}
		placement, e := optimizer.Recommend(o.Strategy, nodes, rows, policy)
		if e != nil {
			return e
		}
		stage := mode == "auto" && !dryRun && len(updates) > 0
		if stage {
			bounds.LastChange = time.Now().UTC().Format(time.RFC3339)
			if e = saveDesired(g, state, exists); e != nil {
				return e
			}
		}
		return printJSON(map[string]any{"measurements": r.Metrics, "changes": updates, "unchanged": reasons, "placement": placement, "desiredStateWritten": stage, "deployed": false})
	}}
	o.flags(cmd)
	cmd.Flags().StringVar(&endpoint, "prometheus", "", "Trusted Prometheus HTTPS URL")
	cmd.Flags().StringVar(&token, "prometheus-token-file", "", "Private read credential file")
	cmd.Flags().IntVar(&hours, "window-hours", 168, "Observation window")
	cmd.Flags().StringVar(&mode, "mode", "recommend", "observe, recommend or auto")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "Preview without saving changes")
	return cmd
}
