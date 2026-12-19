package cluster

import (
	"encoding/json"
	"fmt"
	"github.com/ZeiZel/self-hosted/cli/internal/resources"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// Client runs kubectl against the cluster.
//
// Unlike the Node implementation (which silently returned mock data whenever
// kubectl failed), this client only serves mock data when Mock is explicitly
// enabled; otherwise failures surface as errors.
type Client struct {
	Kubeconfig string
	Mock       bool
	Thresholds AlertThresholds
}

// New returns a client with default thresholds.
func New() *Client { return &Client{Thresholds: DefaultThresholds} }

// kubectl runs a kubectl command and returns trimmed stdout.
func (c *Client) kubectl(args ...string) (string, error) {
	full := args
	if c.Kubeconfig != "" {
		full = append([]string{"--kubeconfig", c.Kubeconfig}, args...)
	}
	cmd := exec.Command("kubectl", full...)
	// Disable proxies for internal cluster IPs (parity with the Node client).
	cmd.Env = append(envWithout("HTTP_PROXY", "HTTPS_PROXY", "http_proxy", "https_proxy"),
		"NO_PROXY=*", "no_proxy=*")
	out, err := cmd.Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return "", fmt.Errorf("kubectl %s: %s", strings.Join(args, " "), strings.TrimSpace(string(ee.Stderr)))
		}
		return "", fmt.Errorf("kubectl %s: %w", strings.Join(args, " "), err)
	}
	return strings.TrimSpace(string(out)), nil
}

// CheckConnection verifies the cluster is reachable.
func (c *Client) CheckConnection() error {
	if c.Mock {
		return nil
	}
	_, err := c.kubectl("cluster-info")
	return err
}

// NodeMetricsList returns per-node metrics.
func (c *Client) NodeMetricsList() ([]NodeMetrics, error) {
	if c.Mock {
		return mockNodes(), nil
	}
	raw, err := c.kubectl("get", "nodes", "-o", "json")
	if err != nil {
		return nil, err
	}
	var nodesData struct {
		Items []struct {
			Metadata struct {
				Name   string            `json:"name"`
				Labels map[string]string `json:"labels"`
			} `json:"metadata"`
			Status struct {
				Capacity   map[string]string                `json:"capacity"`
				Addresses  []struct{ Type, Address string } `json:"addresses"`
				Conditions []struct {
					Type, Status, Reason, Message string
				} `json:"conditions"`
			} `json:"status"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(raw), &nodesData); err != nil {
		return nil, err
	}

	// Best-effort usage via `kubectl top nodes`.
	usage := map[string]struct{ cpu, mem float64 }{}
	if top, err := c.kubectl("top", "nodes", "--no-headers"); err == nil {
		for _, line := range strings.Split(top, "\n") {
			parts := strings.Fields(line)
			if len(parts) >= 5 {
				cpu, cpuErr := resources.Quantity(parts[1], true)
				mem, memErr := resources.Quantity(parts[3], false)
				if cpuErr == nil && memErr == nil {
					usage[parts[0]] = struct{ cpu, mem float64 }{float64(cpu), float64(mem)}
				}
			}
		}
	}

	now := time.Now().UTC().Format(time.RFC3339)
	var nodes []NodeMetrics
	for _, n := range nodesData.Items {
		rawCPU, cpuKnown := n.Status.Capacity["cpu"]
		rawMem, memKnown := n.Status.Capacity["memory"]
		parsedCPU, cpuErr := resources.Quantity(rawCPU, true)
		parsedMem, memErr := resources.Quantity(rawMem, false)
		cpuKnown = cpuKnown && cpuErr == nil
		memKnown = memKnown && memErr == nil
		totalCPU := float64(parsedCPU)
		totalMem := float64(parsedMem)
		u, usageKnown := usage[n.Metadata.Name]
		var ip string
		for _, a := range n.Status.Addresses {
			if a.Type == "InternalIP" {
				ip = a.Address
			}
		}
		var conds []NodeCondition
		for _, cd := range n.Status.Conditions {
			conds = append(conds, NodeCondition{cd.Type, cd.Status, cd.Reason, cd.Message})
		}
		roles := []string{}
		l := n.Metadata.Labels
		if _, ok := l["node-role.kubernetes.io/master"]; ok {
			roles = append(roles, "master")
		} else if _, ok := l["node-role.kubernetes.io/control-plane"]; ok {
			roles = append(roles, "master")
		}
		if _, ok := l["node-role.kubernetes.io/worker"]; ok || len(roles) == 0 {
			roles = append(roles, "worker")
		}
		cpuPct, memPct := pct(u.cpu, totalCPU), pct(u.mem, totalMem)
		health := HealthUnknown
		if usageKnown && cpuKnown && memKnown {
			health = CalculateHealth(float64(cpuPct), float64(memPct), c.thresholds())
		}
		nodes = append(nodes, NodeMetrics{
			Name:        n.Metadata.Name,
			IP:          ip,
			Roles:       roles,
			Health:      health,
			CPU:         Resource{Total: totalCPU, Used: u.cpu, Percent: cpuPct, TotalKnown: cpuKnown, UsageKnown: usageKnown},
			Memory:      Resource{Total: totalMem, Used: u.mem, Percent: memPct, TotalKnown: memKnown, UsageKnown: usageKnown},
			Conditions:  conds,
			LastUpdated: now,
		})
	}
	c.enrichPodCounts(nodes)
	return nodes, nil
}

func (c *Client) enrichPodCounts(nodes []NodeMetrics) {
	out, err := c.kubectl("get", "pods", "-A", "-o",
		`jsonpath={range .items[*]}{.spec.nodeName}{" "}{.status.phase}{"\n"}{end}`)
	if err != nil {
		return
	}
	type counts struct{ running, pending, failed int }
	byNode := map[string]*counts{}
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		c := byNode[f[0]]
		if c == nil {
			c = &counts{}
			byNode[f[0]] = c
		}
		switch f[1] {
		case "Running":
			c.running++
		case "Pending":
			c.pending++
		case "Failed":
			c.failed++
		}
	}
	for i := range nodes {
		if c := byNode[nodes[i].Name]; c != nil {
			nodes[i].Pods = PodCounts{c.running + c.pending + c.failed, c.running, c.pending, c.failed}
		}
	}
}

// ServiceMetricsList returns per-workload metrics, optionally namespace-scoped.
func (c *Client) ServiceMetricsList(namespace string) ([]ServiceMetrics, error) {
	if c.Mock {
		return mockServices(), nil
	}
	var args []string
	if namespace != "" {
		args = []string{"get", "pods", "-n", namespace, "-o", "json"}
	} else {
		args = []string{"get", "pods", "-A", "-o", "json"}
	}
	raw, err := c.kubectl(args...)
	if err != nil {
		return nil, err
	}
	var pods struct {
		Items []podItem `json:"items"`
	}
	if err := json.Unmarshal([]byte(raw), &pods); err != nil {
		return nil, err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	var out []ServiceMetrics
	for _, p := range pods.Items {
		name := firstNonEmpty(
			p.Metadata.Labels["app.kubernetes.io/name"],
			p.Metadata.Labels["app"],
			p.Metadata.Name, "unknown")
		status := mapPodStatus(p.Status.Phase, p.Status.ContainerStatuses)
		ready := 0
		for _, cs := range p.Status.ContainerStatuses {
			if cs.Ready {
				ready++
			}
		}
		avail := 0
		if status == PodRunning {
			avail = 1
		}
		cpu := ResourceRL{RequestedKnown: len(p.Spec.Containers) > 0, LimitKnown: len(p.Spec.Containers) > 0}
		mem := cpu
		for _, container := range p.Spec.Containers {
			for _, kind := range []struct {
				name   string
				values map[string]string
				target *float64
				known  *bool
				isCPU  bool
			}{
				{"cpu", container.Resources.Requests, &cpu.Requested, &cpu.RequestedKnown, true},
				{"cpu", container.Resources.Limits, &cpu.Limit, &cpu.LimitKnown, true},
				{"memory", container.Resources.Requests, &mem.Requested, &mem.RequestedKnown, false},
				{"memory", container.Resources.Limits, &mem.Limit, &mem.LimitKnown, false},
			} {
				raw, ok := kind.values[kind.name]
				if !ok {
					*kind.known = false
					continue
				}
				amount, err := resources.Quantity(raw, kind.isCPU)
				if err != nil {
					*kind.known = false
					continue
				}
				*kind.target += float64(amount)
			}
		}
		if len(p.Spec.InitContainers) > 0 || len(p.Spec.Overhead) > 0 {
			cpu.RequestedKnown = false
			cpu.LimitKnown = false
			mem.RequestedKnown = false
			mem.LimitKnown = false
		}
		restarts := 0
		if len(p.Status.ContainerStatuses) > 0 {
			restarts = p.Status.ContainerStatuses[0].RestartCount
		}
		out = append(out, ServiceMetrics{
			UID: p.Metadata.UID, PodName: p.Metadata.Name, Kind: "pod",
			Name:        name,
			Namespace:   orDefault(p.Metadata.Namespace, "default"),
			Node:        orDefault(p.Spec.NodeName, "unknown"),
			Status:      status,
			Health:      mapStatusToHealth(status),
			Replicas:    Replicas{Desired: 1, Ready: ready, Available: avail},
			CPU:         cpu,
			Memory:      mem,
			Restarts:    restarts,
			Age:         calcAge(p.Metadata.CreationTimestamp),
			LastUpdated: now,
		})
	}
	return out, nil
}

// Summary aggregates cluster-wide metrics.
func (c *Client) Summary() (ClusterSummary, error) {
	nodes, err := c.NodeMetricsList()
	if err != nil {
		return ClusterSummary{}, err
	}
	svcs, err := c.ServiceMetricsList("")
	if err != nil {
		return ClusterSummary{}, err
	}
	nsCount := 11
	if !c.Mock {
		if raw, err := c.kubectl("get", "namespaces", "-o", "json"); err == nil {
			var ns struct {
				Items []json.RawMessage `json:"items"`
			}
			if json.Unmarshal([]byte(raw), &ns) == nil && len(ns.Items) > 0 {
				nsCount = len(ns.Items)
			}
		}
	}
	var s ClusterSummary
	s.CPU.TotalKnown = len(nodes) > 0
	s.CPU.UsageKnown = len(nodes) > 0
	s.Memory.TotalKnown = len(nodes) > 0
	s.Memory.UsageKnown = len(nodes) > 0
	for _, n := range nodes {
		s.CPU.TotalKnown = s.CPU.TotalKnown && n.CPU.TotalKnown
		s.CPU.UsageKnown = s.CPU.UsageKnown && n.CPU.UsageKnown
		s.Memory.TotalKnown = s.Memory.TotalKnown && n.Memory.TotalKnown
		s.Memory.UsageKnown = s.Memory.UsageKnown && n.Memory.UsageKnown
		s.CPU.Total += n.CPU.Total
		s.CPU.Used += n.CPU.Used
		s.Memory.Total += n.Memory.Total
		s.Memory.Used += n.Memory.Used
		switch n.Health {
		case HealthHealthy:
			s.Nodes.Healthy++
		case HealthWarning:
			s.Nodes.Warning++
		case HealthCritical:
			s.Nodes.Critical++
		}
	}
	s.Nodes.Total = len(nodes)
	s.CPU.Percent = pct(s.CPU.Used, s.CPU.Total)
	s.Memory.Percent = pct(s.Memory.Used, s.Memory.Total)
	s.Pods.Total = len(svcs)
	for _, sv := range svcs {
		switch sv.Status {
		case PodRunning:
			s.Pods.Running++
		case PodPending:
			s.Pods.Pending++
		case PodFailed, PodCrashLoop, PodError:
			s.Pods.Failed++
		}
	}
	s.Namespaces = nsCount
	s.LastUpdated = time.Now().UTC().Format(time.RFC3339)
	return s, nil
}

func (c *Client) thresholds() AlertThresholds {
	if c.Thresholds == (AlertThresholds{}) {
		return DefaultThresholds
	}
	return c.Thresholds
}

// ---- kubectl JSON shapes ----

type podItem struct {
	Metadata struct {
		Name              string            `json:"name"`
		UID               string            `json:"uid"`
		Namespace         string            `json:"namespace"`
		Labels            map[string]string `json:"labels"`
		CreationTimestamp string            `json:"creationTimestamp"`
	} `json:"metadata"`
	Spec struct {
		InitContainers []json.RawMessage `json:"initContainers"`
		Overhead       map[string]string `json:"overhead"`
		NodeName       string            `json:"nodeName"`
		Containers     []struct {
			Resources struct {
				Requests map[string]string `json:"requests"`
				Limits   map[string]string `json:"limits"`
			} `json:"resources"`
		} `json:"containers"`
	} `json:"spec"`
	Status struct {
		Phase             string `json:"phase"`
		ContainerStatuses []struct {
			Ready        bool `json:"ready"`
			RestartCount int  `json:"restartCount"`
			State        struct {
				Waiting    *struct{ Reason string } `json:"waiting"`
				Terminated *struct{ Reason string } `json:"terminated"`
			} `json:"state"`
		} `json:"containerStatuses"`
	} `json:"status"`
}

type containerStatus = struct {
	Ready        bool `json:"ready"`
	RestartCount int  `json:"restartCount"`
	State        struct {
		Waiting    *struct{ Reason string } `json:"waiting"`
		Terminated *struct{ Reason string } `json:"terminated"`
	} `json:"state"`
}

func mapPodStatus(phase string, cs []containerStatus) PodStatus {
	for _, c := range cs {
		if c.State.Waiting != nil {
			switch c.State.Waiting.Reason {
			case "CrashLoopBackOff":
				return PodCrashLoop
			case "ImagePullBackOff":
				return PodImagePull
			}
		}
		if c.State.Terminated != nil && c.State.Terminated.Reason == "Error" {
			return PodError
		}
	}
	switch phase {
	case "Running":
		return PodRunning
	case "Pending":
		return PodPending
	case "Succeeded":
		return PodSucceeded
	case "Failed":
		return PodFailed
	case "Terminating":
		return PodTerminating
	default:
		return PodUnknown
	}
}

func mapStatusToHealth(s PodStatus) NodeHealth {
	switch s {
	case PodRunning, PodSucceeded:
		return HealthHealthy
	case PodPending:
		return HealthWarning
	case PodFailed, PodCrashLoop, PodImagePull, PodError:
		return HealthCritical
	default:
		return HealthUnknown
	}
}

// ---- parsing helpers ----

func parseCPU(s string) float64 {
	if s == "" {
		return 0
	}
	if strings.HasSuffix(s, "m") {
		v, _ := strconv.Atoi(strings.TrimSuffix(s, "m"))
		return float64(v)
	}
	v, _ := strconv.ParseFloat(s, 64)
	return v * 1000
}

func parseMemory(s string) float64 {
	if s == "" {
		return 0
	}
	units := []struct {
		suffix string
		mult   float64
	}{
		{"Ki", 1024}, {"Mi", 1 << 20}, {"Gi", 1 << 30}, {"Ti", 1 << 40},
		{"K", 1000}, {"M", 1e6}, {"G", 1e9},
	}
	for _, u := range units {
		if strings.HasSuffix(s, u.suffix) {
			v, _ := strconv.ParseFloat(strings.TrimSuffix(s, u.suffix), 64)
			return v * u.mult
		}
	}
	v, _ := strconv.ParseFloat(s, 64)
	return v
}

func calcAge(ts string) string {
	if ts == "" {
		return "unknown"
	}
	t, err := time.Parse(time.RFC3339, ts)
	if err != nil {
		return "unknown"
	}
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	}
}

func pct(used, total float64) int {
	if total <= 0 {
		return 0
	}
	return int(used/total*100 + 0.5)
}

func orDefault(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}
