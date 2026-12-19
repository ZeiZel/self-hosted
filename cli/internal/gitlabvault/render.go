// Package gitlabvault transforms explicitly mapped GitLab 8.8.2 secret volumes.
package gitlabvault

import (
	"bytes"
	"fmt"
	"io"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

type Source struct {
	Path  string `json:"path" yaml:"path"`
	Field string `json:"field" yaml:"field"`
}
type Target struct {
	Kind           string `json:"kind" yaml:"kind"`
	Name           string `json:"name" yaml:"name"`
	ServiceAccount string `json:"serviceAccount" yaml:"serviceAccount"`
	VaultRole      string `json:"vaultRole" yaml:"vaultRole"`
}
type Config struct {
	ChartVersion string                       `json:"chartVersion" yaml:"chartVersion"`
	Namespace    string                       `json:"namespace" yaml:"namespace"`
	InitImage    string                       `json:"initImage" yaml:"initImage"`
	Targets      []Target                     `json:"targets" yaml:"targets"`
	Secrets      map[string]map[string]Source `json:"secrets" yaml:"secrets"`
}

var simple = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
var safePath = regexp.MustCompile(`^[A-Za-z0-9._/-]+$`)
var digestImage = regexp.MustCompile(`^[A-Za-z0-9._:/-]+@sha256:[a-f0-9]{64}$`)
var targetName = regexp.MustCompile(`^gitlab-(webservice-default|sidekiq-all-in-1-v2|gitaly|gitlab-shell|toolbox|migrations-[a-f0-9]+)$`)

func validRelative(s string) bool {
	if s == "" || strings.HasPrefix(s, "/") || !safePath.MatchString(s) {
		return false
	}
	for _, p := range strings.Split(s, "/") {
		if p == "" || p == "." || p == ".." {
			return false
		}
	}
	return true
}
func mapValue(v any) (map[string]any, bool) { m, ok := v.(map[string]any); return m, ok }
func stringValue(v any) string              { s, _ := v.(string); return s }
func object(m map[string]any, key string) (map[string]any, error) {
	v, ok := mapValue(m[key])
	if !ok {
		return nil, fmt.Errorf("missing mapping %s", key)
	}
	return v, nil
}
func sequence(m map[string]any, key string) ([]any, error) {
	if m[key] == nil {
		return nil, nil
	}
	v, ok := m[key].([]any)
	if !ok {
		return nil, fmt.Errorf("invalid sequence %s", key)
	}
	return v, nil
}
func number(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case uint64:
		return int(n)
	}
	return -1
}
func restricted(v any) bool {
	switch x := v.(type) {
	case map[string]any:
		for k, item := range x {
			switch k {
			case "secretKeyRef", "secretRef", "secretName", "imagePullSecrets", "bearerTokenSecret", "clientSecret", "secret":
				if item != nil {
					return true
				}
			}
			if restricted(item) {
				return true
			}
		}
	case []any:
		for _, item := range x {
			if restricted(item) {
				return true
			}
		}
	}
	return false
}
func cfgCheck(c Config) (map[string]Target, error) {
	if c.ChartVersion != "8.8.2" || c.Namespace != "code" || !digestImage.MatchString(c.InitImage) || len(c.Targets) == 0 || len(c.Secrets) == 0 {
		return nil, fmt.Errorf("explicit GitLab 8.8.2 Vault mapping and digest-pinned copier are required")
	}
	targets := map[string]Target{}
	for _, t := range c.Targets {
		if (t.Kind != "Deployment" && t.Kind != "StatefulSet" && t.Kind != "Job") || !targetName.MatchString(t.Name) || !simple.MatchString(t.VaultRole) || !simple.MatchString(t.ServiceAccount) {
			return nil, fmt.Errorf("unsupported GitLab workload")
		}
		key := t.Kind + "/" + t.Name
		if _, ok := targets[key]; ok {
			return nil, fmt.Errorf("duplicate GitLab workload")
		}
		targets[key] = t
	}
	for secret, keys := range c.Secrets {
		if !strings.HasPrefix(secret, "gitlab-") || !simple.MatchString(secret) || len(keys) == 0 {
			return nil, fmt.Errorf("invalid secret mapping")
		}
		for key, source := range keys {
			if !simple.MatchString(key) || !simple.MatchString(source.Field) || !strings.HasPrefix(source.Path, "secret/data/gitlab/") || !validRelative(source.Path) {
				return nil, fmt.Errorf("invalid Vault mapping")
			}
		}
	}
	return targets, nil
}

// Render accepts only the 8.8.2 projected-secret shape and never emits a
// Secret. Any unsupported reference aborts the whole render before output.
func Render(input io.Reader, output io.Writer, c Config) error {
	targets, err := cfgCheck(c)
	if err != nil {
		return err
	}
	raw, err := io.ReadAll(io.LimitReader(input, (32<<20)+1))
	if err != nil || len(raw) > 32<<20 {
		return fmt.Errorf("Helm manifest is too large or unavailable")
	}
	decoder := yaml.NewDecoder(bytes.NewReader(raw))
	docs := []map[string]any{}
	seenTargets := map[string]bool{}
	used := map[string]bool{}
	for {
		var doc map[string]any
		err = decoder.Decode(&doc)
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("invalid Helm manifest")
		}
		if len(doc) == 0 {
			continue
		}
		kind := stringValue(doc["kind"])
		if (kind == "Role" || kind == "ClusterRole") && permitsSecretWrites(doc) {
			return fmt.Errorf("secret-creating RBAC is not supported")
		}
		meta, ok := mapValue(doc["metadata"])
		if !ok {
			return fmt.Errorf("manifest metadata required")
		}
		name := stringValue(meta["name"])
		if kind == "Job" && strings.Contains(name, "shared-secrets") {
			return fmt.Errorf("GitLab shared-secrets bootstrap must be disabled")
		}
		ns := stringValue(meta["namespace"])
		if ns != "" && ns != c.Namespace {
			return fmt.Errorf("unexpected manifest namespace")
		}
		if kind == "Secret" {
			mapping, ok := c.Secrets[name]
			if !ok {
				return fmt.Errorf("unmapped GitLab Secret %q", name)
			}
			for _, section := range []string{"data", "stringData"} {
				if doc[section] == nil {
					continue
				}
				values, ok := mapValue(doc[section])
				if !ok {
					return fmt.Errorf("invalid Secret shape")
				}
				for k := range values {
					if _, ok := mapping[k]; !ok {
						return fmt.Errorf("unmapped key for GitLab Secret %q", name)
					}
				}
			}
			continue
		}
		key := kind + "/" + name
		target, matched := targets[key]
		if matched {
			if ns != c.Namespace {
				return fmt.Errorf("target namespace mismatch")
			}
			labels, ok := mapValue(meta["labels"])
			if !ok {
				return fmt.Errorf("target chart labels required")
			}
			chart := stringValue(labels["chart"])
			if chart == "" {
				chart = stringValue(labels["helm.sh/chart"])
			}
			if !strings.HasSuffix(chart, "-8.8.2") {
				return fmt.Errorf("target chart version unsupported")
			}
			if err = transform(doc, target, c.Secrets, used, c.InitImage); err != nil {
				return err
			}
			seenTargets[key] = true
		}
		if restricted(doc) {
			return fmt.Errorf("unsupported Secret reference in %s", key)
		}
		docs = append(docs, doc)
	}
	for key := range targets {
		if !seenTargets[key] {
			return fmt.Errorf("configured workload %s not found", key)
		}
	}
	for name := range c.Secrets {
		if !used[name] {
			return fmt.Errorf("mapped Secret %q not found", name)
		}
	}
	if len(docs) == 0 {
		return fmt.Errorf("empty manifest")
	}
	var buffer bytes.Buffer
	enc := yaml.NewEncoder(&buffer)
	enc.SetIndent(2)
	for _, doc := range docs {
		if err = enc.Encode(doc); err != nil {
			return err
		}
	}
	if err = enc.Close(); err != nil {
		return err
	}
	_, err = output.Write(buffer.Bytes())
	return err
}
func transform(doc map[string]any, target Target, secrets map[string]map[string]Source, used map[string]bool, image string) error {
	spec, e := object(doc, "spec")
	if e != nil {
		return e
	}
	template, e := object(spec, "template")
	if e != nil {
		return e
	}
	metadata, e := object(template, "metadata")
	if e != nil {
		return e
	}
	pod, e := object(template, "spec")
	if e != nil {
		return e
	}
	if stringValue(pod["serviceAccountName"]) != target.ServiceAccount {
		return fmt.Errorf("unexpected service account")
	}
	security, e := object(pod, "securityContext")
	if e != nil || number(security["fsGroup"]) != 1000 {
		return fmt.Errorf("workload must already use fsGroup 1000")
	}
	containers, e := sequence(pod, "containers")
	if e != nil || len(containers) == 0 {
		return fmt.Errorf("containers required")
	}
	for _, raw := range containers {
		container, ok := mapValue(raw)
		if !ok {
			return fmt.Errorf("invalid container")
		}
		security, _ := mapValue(container["securityContext"])
		uid := number(security["runAsUser"])
		if uid < 0 {
			uid = number(securityValue(pod, "runAsUser"))
		}
		if uid != 1000 {
			return fmt.Errorf("unsupported container identity")
		}
	}
	annotations := map[string]any{}
	if metadata["annotations"] != nil {
		var ok bool
		annotations, ok = mapValue(metadata["annotations"])
		if !ok {
			return fmt.Errorf("invalid annotations")
		}
	}
	for k := range annotations {
		if strings.HasPrefix(k, "vault.hashicorp.com/") {
			return fmt.Errorf("existing Vault configuration requires manual migration")
		}
	}
	volumes, e := sequence(pod, "volumes")
	if e != nil {
		return e
	}
	mounts := []any{}
	commands := []string{}
	index := 0
	destinations := map[string]bool{}
	for _, raw := range volumes {
		volume, ok := mapValue(raw)
		if !ok {
			return fmt.Errorf("invalid volume")
		}
		volumeName := stringValue(volume["name"])
		if !simple.MatchString(volumeName) || volumeName == "vault-secrets" || volumeName == "selfhost-vault-token" {
			return fmt.Errorf("invalid or reserved volume")
		}
		var refs []any
		if projected, ok := mapValue(volume["projected"]); ok {
			refs, e = sequence(projected, "sources")
			if e != nil {
				return e
			}
			hasSecret := false
			for _, ref := range refs {
				m, ok := mapValue(ref)
				if !ok {
					return fmt.Errorf("invalid projected source")
				}
				if _, ok = m["secret"]; ok {
					hasSecret = true
				}
			}
			if !hasSecret {
				continue
			}
			for _, ref := range refs {
				m, _ := mapValue(ref)
				if len(m) != 1 || m["secret"] == nil {
					return fmt.Errorf("mixed projected volume unsupported")
				}
			}
		} else if direct, ok := mapValue(volume["secret"]); ok {
			refs = []any{map[string]any{"secret": direct}}
		} else {
			continue
		}
		for _, rawRef := range refs {
			ref, _ := mapValue(rawRef)
			source, ok := mapValue(ref["secret"])
			if !ok {
				return fmt.Errorf("invalid secret volume")
			}
			secretName := stringValue(source["name"])
			if secretName == "" {
				secretName = stringValue(source["secretName"])
			}
			mapping, ok := secrets[secretName]
			if !ok {
				return fmt.Errorf("unmapped GitLab Secret %q", secretName)
			}
			items, e := sequence(source, "items")
			if e != nil || len(items) == 0 {
				return fmt.Errorf("explicit projected secret keys required")
			}
			for _, rawItem := range items {
				item, ok := mapValue(rawItem)
				if !ok {
					return fmt.Errorf("invalid projected key")
				}
				key, path := stringValue(item["key"]), stringValue(item["path"])
				sourceConfig, ok := mapping[key]
				if !ok || !validRelative(path) {
					return fmt.Errorf("unmapped projected secret key")
				}
				index++
				injected := fmt.Sprintf("item-%d", index)
				annotations["vault.hashicorp.com/agent-inject-secret-"+injected] = sourceConfig.Path
				annotations["vault.hashicorp.com/agent-inject-template-"+injected] = fmt.Sprintf("{{ with secret %q }}{{ with index .Data.data %q }}{{ . }}{{ end }}{{ end }}", sourceConfig.Path, sourceConfig.Field)
				annotations["vault.hashicorp.com/agent-inject-perms-"+injected] = "0400"
				annotations["vault.hashicorp.com/error-on-missing-key-"+injected] = "true"
				destination := "/output/" + volumeName + "/" + path
				if destinations[destination] {
					return fmt.Errorf("duplicate projected secret path")
				}
				destinations[destination] = true
				parent := destination[:strings.LastIndex(destination, "/")]
				commands = append(commands, "test -s /vault/secrets/"+injected+"; mkdir -p "+parent+"; cp /vault/secrets/"+injected+" "+destination+"; chmod 0400 "+destination)
				used[secretName] = true
			}
		}
		delete(volume, "secret")
		delete(volume, "projected")
		volume["emptyDir"] = map[string]any{"medium": "Memory"}
		mounts = append(mounts, map[string]any{"name": volumeName, "mountPath": "/output/" + volumeName})
	}
	if index == 0 {
		return fmt.Errorf("configured target contains no supported secrets")
	}
	annotations["vault.hashicorp.com/agent-inject"] = "true"
	annotations["vault.hashicorp.com/agent-init-first"] = "true"
	annotations["vault.hashicorp.com/agent-pre-populate-only"] = "true"
	annotations["vault.hashicorp.com/role"] = target.VaultRole
	annotations["vault.hashicorp.com/agent-run-as-user"] = "1000"
	annotations["vault.hashicorp.com/agent-service-account-token-volume-name"] = "selfhost-vault-token"
	annotations["vault.hashicorp.com/agent-inject-containers"] = stringValue(mustMap(containers[0])["name"])
	metadata["annotations"] = annotations
	mounts = append(mounts, map[string]any{"name": "vault-secrets", "mountPath": "/vault/secrets", "readOnly": true})
	init := map[string]any{"name": "selfhost-vault-copy", "image": image, "command": []string{"/bin/sh", "-ec"}, "args": []string{"umask 077; " + strings.Join(commands, "; ")}, "securityContext": map[string]any{"runAsNonRoot": true, "runAsUser": 1000, "allowPrivilegeEscalation": false, "readOnlyRootFilesystem": true, "capabilities": map[string]any{"drop": []string{"ALL"}}}, "resources": map[string]any{"requests": map[string]any{"cpu": "25m", "memory": "32Mi"}, "limits": map[string]any{"cpu": "200m", "memory": "128Mi"}}, "volumeMounts": mounts}
	original, e := sequence(pod, "initContainers")
	if e != nil {
		return e
	}
	pod["initContainers"] = append([]any{init}, original...)
	pod["automountServiceAccountToken"] = false
	volumes = append(volumes, map[string]any{"name": "selfhost-vault-token", "projected": map[string]any{"sources": []any{map[string]any{"serviceAccountToken": map[string]any{"path": "token", "audience": "vault", "expirationSeconds": 600}}}}})
	pod["volumes"] = volumes
	return nil
}
func securityValue(pod map[string]any, key string) any {
	security, _ := mapValue(pod["securityContext"])
	return security[key]
}
func mustMap(v any) map[string]any { m, _ := mapValue(v); return m }

func permitsSecretWrites(doc map[string]any) bool {
	if doc["aggregationRule"] != nil {
		return true
	}
	rules, err := sequence(doc, "rules")
	if err != nil {
		return true
	}
	for _, raw := range rules {
		rule, ok := mapValue(raw)
		if !ok {
			return true
		}
		resources, err := sequence(rule, "resources")
		if err != nil {
			return true
		}
		verbs, err := sequence(rule, "verbs")
		if err != nil {
			return true
		}
		secret := false
		for _, r := range resources {
			name := stringValue(r)
			if name == "secrets" || name == "*" {
				secret = true
			}
		}
		if !secret {
			continue
		}
		for _, v := range verbs {
			switch stringValue(v) {
			case "*", "create", "update", "patch", "delete", "deletecollection":
				return true
			}
		}
	}
	return false
}
