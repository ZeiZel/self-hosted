// Package scaffold creates local chart-base application packages.
package scaffold

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/ZeiZel/self-hosted/cli/internal/resources"
	"gopkg.in/yaml.v3"
)

type Options struct {
	ID, Image, HealthPath, CPURequest, CPULimit, MemoryRequest, MemoryLimit           string
	Port                                                                              int
	Workload, Hostname, MetricsPath, StorageSize, StorageMount, StorageClass, License string
	SSO                                                                               bool
	Dependencies                                                                      []string
}

var namePattern = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)
var digestPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._:/-]*@sha256:[a-f0-9]{64}$`)

func Create(root string, o Options) (string, error) {
	if !namePattern.MatchString(o.ID) || !digestPattern.MatchString(o.Image) || strings.ContainsAny(o.Image, " 	\r\n") || o.Port < 1 || o.Port > 65535 || !strings.HasPrefix(o.HealthPath, "/") || strings.ContainsAny(o.HealthPath, "\r\n") {
		return "", fmt.Errorf("valid ID, digest-pinned image, port and health path are required")
	}
	for _, v := range []string{o.CPURequest, o.CPULimit, o.MemoryRequest, o.MemoryLimit} {
		if !regexp.MustCompile(`^[0-9]+(\.[0-9]+)?(m|Ki|Mi|Gi|Ti)?$`).MatchString(v) {
			return "", fmt.Errorf("valid CPU and memory requests and limits are required")
		}
	}
	if o.Workload == "" {
		o.Workload = "Deployment"
	}
	if o.Workload != "Deployment" && o.Workload != "StatefulSet" {
		return "", fmt.Errorf("workload must be Deployment or StatefulSet")
	}
	cpuReq, e := resources.Quantity(o.CPURequest, true)
	if e != nil {
		return "", e
	}
	cpuLimit, e := resources.Quantity(o.CPULimit, true)
	if e != nil {
		return "", e
	}
	memReq, e := resources.Quantity(o.MemoryRequest, false)
	if e != nil {
		return "", e
	}
	memLimit, e := resources.Quantity(o.MemoryLimit, false)
	if e != nil {
		return "", e
	}
	if cpuReq <= 0 || memReq <= 0 || cpuReq > cpuLimit || memReq > memLimit {
		return "", fmt.Errorf("requests and limits must be positive and requests cannot exceed limits")
	}
	if o.Hostname != "" && !regexp.MustCompile(`^[a-z0-9]([a-z0-9.-]*[a-z0-9])?$`).MatchString(o.Hostname) {
		return "", fmt.Errorf("invalid hostname")
	}
	if o.SSO && o.Hostname == "" {
		return "", fmt.Errorf("SSO requires an explicit hostname")
	}
	if o.MetricsPath != "" && (!strings.HasPrefix(o.MetricsPath, "/") || strings.ContainsAny(o.MetricsPath, "\r\n")) {
		return "", fmt.Errorf("invalid metrics path")
	}
	if o.StorageSize != "" || o.StorageMount != "" {
		size, e := resources.Quantity(o.StorageSize, false)
		if e != nil || size <= 0 || o.Workload != "StatefulSet" || !strings.HasPrefix(o.StorageMount, "/") || strings.Contains(o.StorageMount, "..") || strings.ContainsAny(o.StorageMount, "\r\n") {
			return "", fmt.Errorf("persistent storage requires StatefulSet, positive size and an absolute mount path")
		}
	}
	ports := map[string]int{"postgresql": 5432, "redis": 6379, "s3": 9000}
	allowed := map[string]bool{"postgresql": true, "redis": true, "s3": true, "smtp": true, "oidc": true, "secrets": true, "metrics": true, "tracing": true, "vpn": true, "mcp": true, "openai-compatible": true}
	seen := map[string]bool{}
	dependencies := []any{}
	egress := []any{}
	if o.SSO {
		o.Dependencies = append(o.Dependencies, "oidc")
	}
	for _, capability := range o.Dependencies {
		if !allowed[capability] {
			return "", fmt.Errorf("unsupported dependency capability %q", capability)
		}
		if seen[capability] {
			continue
		}
		seen[capability] = true
		dependencies = append(dependencies, map[string]any{"capability": capability, "required": true, "mode": "auto"})
		if port, ok := ports[capability]; ok {
			egress = append(egress, map[string]any{"to": []any{map[string]any{"namespaceSelector": map[string]any{"matchLabels": map[string]any{"name": "db"}}}}, "ports": []any{map[string]any{"protocol": "TCP", "port": port}}})
		}
	}
	base := filepath.Join(root, "kubernetes", "catalog")
	if e := os.MkdirAll(base, 0755); e != nil {
		return "", e
	}
	dest := filepath.Join(base, o.ID)
	if _, e := os.Lstat(dest); e == nil {
		return "", fmt.Errorf("package already exists")
	} else if !os.IsNotExist(e) {
		return "", e
	}
	dir, e := os.MkdirTemp(base, ".scaffold-")
	if e != nil {
		return "", e
	}
	defer os.RemoveAll(dir)
	chart := map[string]any{"apiVersion": "v2", "name": o.ID, "version": "0.1.0", "type": "application", "dependencies": []any{map[string]any{"name": "chart-base", "version": "0.1.0", "repository": "file://../../chart-base"}}}
	probe := map[string]any{"httpGet": map[string]any{"path": o.HealthPath, "port": o.Port}, "periodSeconds": 10}
	container := map[string]any{"name": o.ID, "image": o.Image, "ports": []any{map[string]any{"name": "http", "containerPort": o.Port}}, "resources": map[string]any{"requests": map[string]any{"cpu": o.CPURequest, "memory": o.MemoryRequest}, "limits": map[string]any{"cpu": o.CPULimit, "memory": o.MemoryLimit}}, "livenessProbe": probe, "readinessProbe": probe, "startupProbe": probe}
	values := map[string]any{"chart-base": map[string]any{"workloads": []any{map[string]any{"kind": o.Workload, "replicas": 1, "containers": []any{container}}}, "services": []any{map[string]any{"ports": []any{map[string]any{"name": "http", "port": o.Port, "targetPort": "http", "protocol": "TCP"}}}}, "networkPolicy": map[string]any{"enabled": true}, "serviceMonitor": map[string]any{"enabled": false}, "serviceAccount": map[string]any{"create": true, "automount": false}, "tests": map[string]any{"enabled": true, "port": o.Port}}}
	baseValues := values["chart-base"].(map[string]any)
	if len(egress) > 0 {
		baseValues["networkPolicy"].(map[string]any)["extraEgress"] = egress
	}
	if o.MetricsPath != "" {
		baseValues["serviceMonitor"] = map[string]any{"enabled": true, "port": "http", "path": o.MetricsPath}
	}
	if o.Hostname != "" {
		baseValues["routing"] = map[string]any{"httpRoutes": []any{map[string]any{"host": o.Hostname, "port": o.Port, "authentik": map[string]any{"enabled": o.SSO}}}}
	}
	if o.StorageSize != "" {
		container["volumeMounts"] = []any{map[string]any{"name": "data", "mountPath": o.StorageMount}}
		claim := map[string]any{"metadata": map[string]any{"name": "data"}, "spec": map[string]any{"accessModes": []string{"ReadWriteOnce"}, "resources": map[string]any{"requests": map[string]any{"storage": o.StorageSize}}}}
		if o.StorageClass != "" {
			claim["spec"].(map[string]any)["storageClassName"] = o.StorageClass
		}
		workload := baseValues["workloads"].([]any)[0].(map[string]any)
		workload["volumeClaimTemplates"] = []any{claim}
	}
	manifest := map[string]any{"apiVersion": "selfhost.io/v1alpha1", "kind": "Application", "metadata": map[string]any{"name": o.ID, "version": "0.1.0"}, "spec": map[string]any{"level": "Native", "source": map[string]any{"type": "local", "path": "."}, "settings": map[string]any{"schema": "settings.schema.json"}, "bindings": map[string]any{"replicas": map[string]any{"target": "/chart-base/workloads/0/replicas"}}}}
	if len(dependencies) > 0 {
		manifest["spec"].(map[string]any)["dependencies"] = dependencies
	}
	if o.License != "" {
		if !regexp.MustCompile(`^[A-Za-z0-9.+-]+$`).MatchString(o.License) {
			return "", fmt.Errorf("invalid SPDX identifier")
		}
		manifest["metadata"].(map[string]any)["license"] = o.License
	}
	schema := map[string]any{"type": "object", "properties": map[string]any{"replicas": map[string]any{"type": "integer", "minimum": 1, "default": 1}}}
	for name, data := range map[string]any{"Chart.yaml": chart, "values.yaml": values, "selfhost.yaml": manifest} {
		b, e := yaml.Marshal(data)
		if e != nil {
			return "", e
		}
		if e = os.WriteFile(filepath.Join(dir, name), b, 0644); e != nil {
			return "", e
		}
	}
	b, e := json.MarshalIndent(schema, "", "  ")
	if e != nil {
		return "", e
	}
	if e = os.WriteFile(filepath.Join(dir, "settings.schema.json"), b, 0644); e != nil {
		return "", e
	}
	readme := fmt.Sprintf("# %s\n\nGenerated chart-base application. Review image, network policy and resource requirements before deployment.\n", o.ID)
	if e = os.WriteFile(filepath.Join(dir, "README.md"), []byte(readme), 0644); e != nil {
		return "", e
	}
	if e = os.Rename(dir, dest); e != nil {
		return "", e
	}
	return dest, nil
}
