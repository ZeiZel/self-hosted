package commands

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/ZeiZel/self-hosted/cli/internal/catalog"
	"github.com/ZeiZel/self-hosted/cli/internal/instances"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

type vpnClient struct {
	Gateway   string `yaml:"gateway" json:"gateway"`
	Namespace string `yaml:"namespace" json:"namespace"`
	Mode      string `yaml:"mode" json:"mode"`
}
type vpnConfig struct {
	Cluster string               `yaml:"selfhostVPNCluster" json:"cluster"`
	Clients map[string]vpnClient `yaml:"selfhostVPN" json:"clients"`
}

func addVPNRouting(parent *cobra.Command, g *Global) {
	var gateway, mode, probe, proxy string
	var confirm bool
	load := func() (string, *vpnConfig, error) {
		p, e := repoRoot()
		if e != nil {
			return "", nil, e
		}
		path, e := instances.Path(p.Root, g.Environment)
		if e != nil {
			return "", nil, e
		}
		path = filepath.Join(filepath.Dir(path), "vpn-routing.yaml")
		v := &vpnConfig{Cluster: g.Cluster, Clients: map[string]vpnClient{}}
		raw, e := os.ReadFile(path)
		if os.IsNotExist(e) {
			return path, v, nil
		}
		if e != nil || yaml.Unmarshal(raw, v) != nil || v.Clients == nil || v.Cluster != g.Cluster {
			return "", nil, fmt.Errorf("invalid routing state or wrong cluster")
		}
		return path, v, nil
	}
	for _, change := range []string{"enable", "disable", "kill-switch"} {
		action := change
		command := &cobra.Command{Use: action + " RELEASE", Args: cobra.ExactArgs(1), Short: "Stage workload egress policy in desired state", RunE: func(cmd *cobra.Command, args []string) error {
			path, v, e := load()
			if e != nil {
				return e
			}
			state, _, e := desired(g)
			if e != nil {
				return e
			}
			item, e := instances.Find(state, g.Cluster, args[0])
			if e != nil {
				return e
			}
			p, e := repoRoot()
			if e != nil {
				return e
			}
			c, e := catalog.Load(p.Root)
			if e != nil {
				return e
			}
			entry, ok := c.Legacy[item.PackageRef]
			if !ok || entry.Repo != "charts" || entry.Chart == "xray-egress" {
				return fmt.Errorf("proxy routing requires a chart-base workload")
			}
			chart, e := os.ReadFile(filepath.Join(p.Root, "kubernetes", "charts", entry.Chart, "Chart.yaml"))
			var meta struct {
				Dependencies []struct {
					Name string `yaml:"name"`
				} `yaml:"dependencies"`
			}
			if e != nil || yaml.Unmarshal(chart, &meta) != nil {
				return fmt.Errorf("chart unavailable")
			}
			compatible := false
			for _, d := range meta.Dependencies {
				if d.Name == "chart-base" {
					compatible = true
				}
			}
			if !compatible {
				return fmt.Errorf("chart does not support protected proxy routing")
			}
			if action == "disable" {
				if !confirm {
					return fmt.Errorf("disabling protection requires --allow-direct")
				}
				delete(v.Clients, item.Release)
			} else {
				if action == "kill-switch" {
					mode = "blocked"
				}
				if mode != "vpn" && mode != "selective" && mode != "internal" && mode != "blocked" {
					return fmt.Errorf("choose vpn, selective, internal or blocked")
				}
				if !regexp.MustCompile("^[a-z0-9][a-z0-9-]{0,61}[a-z0-9]$").MatchString(gateway) {
					return fmt.Errorf("invalid gateway release")
				}
				v.Clients[item.Release] = vpnClient{gateway, item.Namespace, mode}
			}
			data, e := yaml.Marshal(v)
			if e != nil {
				return e
			}
			if e = os.MkdirAll(filepath.Dir(path), 0700); e != nil {
				return e
			}
			f, e := os.CreateTemp(filepath.Dir(path), ".vpn-")
			if e != nil {
				return e
			}
			defer os.Remove(f.Name())
			if _, e = f.Write(data); e != nil {
				f.Close()
				return e
			}
			if e = f.Close(); e != nil {
				return e
			}
			if e = os.Rename(f.Name(), path); e != nil {
				return e
			}
			return printJSON(map[string]any{"desired": v, "deployment": "pending", "scope": item.Namespace + "/" + item.Release})
		}}
		if action == "disable" {
			command.Flags().BoolVar(&confirm, "allow-direct", false, "Explicitly restore the original egress policy")
		} else {
			command.Flags().StringVar(&gateway, "gateway", "xray-egress", "Reviewed Xray release in egress")
			if action == "enable" {
				command.Flags().StringVar(&mode, "mode", "vpn", "Gateway routing profile")
			}
		}
		parent.AddCommand(command)
	}
	parent.AddCommand(&cobra.Command{Use: "routes", Short: "Show desired per-service routing and kill switches", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, args []string) error {
		_, v, e := load()
		if e != nil {
			return e
		}
		return printJSON(v)
	}})
	for _, verb := range []string{"test", "exit-ip"} {
		cmd := &cobra.Command{Use: verb, Short: "Observe the exit address through an explicit gateway", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, args []string) error {
			address, e := probeVPN(cmd.Context(), proxy, probe)
			if e != nil {
				return e
			}
			return printJSON(map[string]any{"exitIP": address, "observedAt": time.Now().UTC(), "via": "proxy"})
		}}
		cmd.Flags().StringVar(&probe, "probe", "", "HTTPS operator-controlled IP echo endpoint")
		cmd.Flags().StringVar(&proxy, "proxy", "", "HTTP or SOCKS5 proxy URL reachable from the controller")
		parent.AddCommand(cmd)
	}
}
func probeVPN(ctx context.Context, proxy, probe string) (string, error) {
	gateway, e := url.Parse(proxy)
	if e != nil || gateway.User != nil || gateway.Host == "" || (gateway.Scheme != "socks5" && gateway.Scheme != "http") {
		return "", fmt.Errorf("invalid proxy URL")
	}
	u, e := url.Parse(probe)
	if e != nil || u.Host == "" || u.User != nil || u.Scheme != "https" {
		return "", fmt.Errorf("use an HTTPS probe")
	}
	transport := &http.Transport{Proxy: http.ProxyURL(gateway)}
	defer transport.CloseIdleConnections()
	client := http.Client{Transport: transport, Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, e := http.NewRequestWithContext(ctx, "GET", probe, nil)
	if e != nil {
		return "", e
	}
	response, e := client.Do(req)
	if e != nil {
		return "", fmt.Errorf("gateway unreachable")
	}
	defer response.Body.Close()
	b, e := io.ReadAll(io.LimitReader(response.Body, 512))
	if e != nil || response.StatusCode != 200 {
		return "", fmt.Errorf("probe failed")
	}
	value := strings.TrimSpace(string(b))
	var out struct {
		IP string `json:"ip"`
	}
	if json.Unmarshal(b, &out) == nil {
		value = out.IP
	}
	ip := net.ParseIP(value)
	if ip == nil {
		return "", fmt.Errorf("probe did not return an IP address")
	}
	return ip.String(), nil
}
