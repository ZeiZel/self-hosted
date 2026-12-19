// Package scaffold creates local chart-base application packages.
package scaffold

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

type Options struct {
	ID, Image, HealthPath, CPURequest, CPULimit, MemoryRequest, MemoryLimit string
	Port                                                                    int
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
	values := map[string]any{"chart-base": map[string]any{"workloads": []any{map[string]any{"kind": "Deployment", "replicas": 1, "containers": []any{container}}}, "services": []any{map[string]any{"ports": []any{map[string]any{"name": "http", "port": o.Port, "targetPort": "http", "protocol": "TCP"}}}}, "networkPolicy": map[string]any{"enabled": true}, "serviceMonitor": map[string]any{"enabled": false}, "serviceAccount": map[string]any{"create": true, "automount": false}, "tests": map[string]any{"enabled": true, "port": o.Port}}}
	manifest := map[string]any{"apiVersion": "selfhost.io/v1alpha1", "kind": "Application", "metadata": map[string]any{"name": o.ID, "version": "0.1.0"}, "spec": map[string]any{"level": "Native", "source": map[string]any{"type": "local", "path": "."}, "settings": map[string]any{"schema": "settings.schema.json"}, "bindings": map[string]any{"replicas": map[string]any{"target": "/chart-base/workloads/0/replicas"}}}}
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
