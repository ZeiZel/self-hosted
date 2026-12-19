package chartimport

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/ZeiZel/self-hosted/cli/internal/resources"
	"github.com/ZeiZel/self-hosted/cli/internal/sources"
	"gopkg.in/yaml.v3"
)

type ContainerResources struct {
	CPURequest    *int64 `json:"cpuRequestMilli"`
	CPULimit      *int64 `json:"cpuLimitMilli"`
	MemoryRequest *int64 `json:"memoryRequestBytes"`
	MemoryLimit   *int64 `json:"memoryLimitBytes"`
}

func quantity(v any, cpu bool) *int64 {
	s, ok := v.(string)
	if !ok {
		return nil
	}
	n, e := resources.Quantity(s, cpu)
	if e != nil {
		return nil
	}
	return &n
}

var sandboxImage = regexp.MustCompile(`^[a-z0-9][a-z0-9._:/-]*@sha256:[a-f0-9]{64}$`)
var safeImage = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._:/-]*(@sha256:[a-f0-9]{64})?$`)

// Render executes Helm only inside the opt-in Ansible sandbox and returns a
// redacted report. It never writes rendered manifests into the catalog.
func Render(ctx context.Context, root, chart, image string) (Report, error) {
	report, err := Inspect(chart)
	if err != nil {
		return report, err
	}
	if len(report.Blockers) > 0 {
		return report, fmt.Errorf("chart has static security blockers and cannot be rendered")
	}
	if !sandboxImage.MatchString(image) {
		return report, fmt.Errorf("a trusted digest-pinned sandbox image is required")
	}
	chart, err = filepath.Abs(chart)
	if err != nil {
		return report, err
	}
	chart, err = filepath.EvalSymlinks(chart)
	if err != nil {
		return report, err
	}
	if strings.ContainsAny(chart, ",\r\n") {
		return report, fmt.Errorf("chart path contains unsupported characters")
	}
	digest, err := SourceDigest(chart)
	if err != nil {
		return report, err
	}
	base := filepath.Join(root, "kubernetes", ".selfhost-cache", "incoming")
	if err = os.MkdirAll(base, 0700); err != nil {
		return report, err
	}
	stage, err := os.MkdirTemp(base, "review-")
	if err != nil {
		return report, err
	}
	defer os.RemoveAll(stage)
	export := filepath.Join(stage, "export")
	if err = os.Mkdir(export, 0777); err != nil {
		return report, err
	}
	if err = os.Chmod(export, 0777); err != nil {
		return report, err
	}
	if strings.ContainsAny(export, ",\r\n") {
		return report, fmt.Errorf("cache path contains unsupported characters")
	}
	vars := map[string]any{"selfhost_review_chart": chart, "selfhost_review_image": image, "selfhost_review_output": export, "selfhost_review_volume": "selfhost-review-" + strings.ToLower(filepath.Base(stage))}
	data, err := json.Marshal(vars)
	if err != nil {
		return report, err
	}
	args := filepath.Join(stage, "vars.json")
	if err = os.WriteFile(args, data, 0600); err != nil {
		return report, err
	}
	cmd := exec.CommandContext(ctx, "ansible-playbook", "-i", "localhost,", "--connection=local", filepath.Join(root, "ansible", "review_chart.yml"), "--extra-vars", "@"+args)
	cmd.Dir = filepath.Join(root, "ansible")
	if err = cmd.Run(); err != nil {
		return report, fmt.Errorf("isolated chart rendering failed: %w", err)
	}
	rendered := filepath.Join(stage, "rendered")
	if err = os.Mkdir(rendered, 0700); err != nil {
		return report, err
	}
	if err = sources.ExtractArchive(filepath.Join(export, "rendered.tgz"), rendered); err != nil {
		return report, err
	}
	if err = analyzeRendered(rendered, &report); err != nil {
		return report, err
	}
	after, err := SourceDigest(chart)
	if err != nil {
		return report, err
	}
	if after != digest {
		return report, fmt.Errorf("chart changed while it was being reviewed")
	}
	report.Digest = digest
	report.Rendered = true
	sort.Strings(report.Blockers)
	sort.Strings(report.Risks)
	return report, nil
}
func object(v any) map[string]any { m, _ := v.(map[string]any); return m }
func list(v any) []any            { a, _ := v.([]any); return a }
func analyzeRendered(root string, report *Report) error {
	hasMonitor := false
	var pods []podIdentity
	var policies []map[string]any
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if d.IsDir() {
			return nil
		}
		if !strings.HasSuffix(strings.ToLower(d.Name()), ".yaml") && !strings.HasSuffix(strings.ToLower(d.Name()), ".yml") {
			return nil
		}
		f, e := os.Open(path)
		if e != nil {
			return e
		}
		defer f.Close()
		decoder := yaml.NewDecoder(io.LimitReader(f, 100<<20))
		for {
			var obj map[string]any
			e := decoder.Decode(&obj)
			if e == io.EOF {
				break
			}
			if e != nil {
				return fmt.Errorf("rendered manifests contain invalid YAML")
			}
			if len(obj) == 0 {
				continue
			}
			kind, _ := obj["kind"].(string)
			spec := object(obj["spec"])
			meta := object(obj["metadata"])
			switch kind {
			case "List":
				report.Blockers = append(report.Blockers, "render individual resources instead of a nested List")
			case "Secret":
				report.Blockers = append(report.Blockers, "rendered Kubernetes Secret is prohibited")
			case "ClusterRole", "ClusterRoleBinding":
				report.Blockers = append(report.Blockers, "rendered cluster-wide RBAC requires policy denial")
			case "CustomResourceDefinition":
				report.CRDs++
				report.Risks = append(report.Risks, "chart contains a CRD")
			case "NetworkPolicy":
				policies = append(policies, obj)
			case "ServiceMonitor":
				hasMonitor = true
			case "PersistentVolumeClaim":
				report.PVCs++
			case "Role", "RoleBinding":
				report.RBAC++
				report.Risks = append(report.Risks, "chart creates namespaced RBAC")
			case "Service":
				report.Ports += len(list(spec["ports"]))
			}
			if _, ok := object(meta["annotations"])["helm.sh/hook"]; ok {
				report.Hooks++
				report.Risks = append(report.Risks, "chart contains a hook")
			}
			var pod map[string]any
			switch kind {
			case "Pod":
				report.Workloads++
				pod = spec
			case "Deployment", "ReplicaSet", "ReplicationController", "StatefulSet", "DaemonSet", "Job":
				report.Workloads++
				pod = object(object(spec["template"])["spec"])
			case "CronJob":
				report.Workloads++
				pod = object(object(object(object(spec["jobTemplate"])["spec"])["template"])["spec"])
			}
			if pod == nil {
				continue
			}
			template := object(spec["template"])
			if kind == "CronJob" {
				template = object(object(object(spec["jobTemplate"])["spec"])["template"])
			}
			if kind == "Pod" {
				template = obj
			}
			ns, _ := meta["namespace"].(string)
			name, _ := meta["name"].(string)
			pods = append(pods, podIdentity{ns, kind + "/" + name, object(object(template["metadata"])["labels"])})
			for _, key := range []string{"hostNetwork", "hostPID", "hostIPC"} {
				if pod[key] == true {
					report.Blockers = append(report.Blockers, "workload requests host namespace access")
				}
			}
			for _, v := range list(pod["volumes"]) {
				if _, exists := object(v)["hostPath"]; exists {
					report.Blockers = append(report.Blockers, "workload requests hostPath")
				}
			}
			for _, group := range []string{"containers", "initContainers"} {
				for _, raw := range list(pod[group]) {
					container := object(raw)
					image, _ := container["image"].(string)
					last := image
					if cut := strings.LastIndex(image, "/"); cut >= 0 {
						last = image[cut+1:]
					}
					if !strings.Contains(last, ":") || strings.HasSuffix(last, ":latest") {
						report.Blockers = append(report.Blockers, "container image is not pinned")
					}
					if !safeImage.MatchString(image) {
						report.Blockers = append(report.Blockers, "container has an invalid or credential-bearing image reference")
					} else {
						report.Images = append(report.Images, image)
					}
					sec := object(container["securityContext"])
					podSec := object(pod["securityContext"])
					if sec["runAsNonRoot"] != true && podSec["runAsNonRoot"] != true {
						report.Blockers = append(report.Blockers, "container does not declare runAsNonRoot")
					}
					if sec["readOnlyRootFilesystem"] != true {
						report.Blockers = append(report.Blockers, "container does not use a read-only root filesystem")
					}
					if podSec["runAsUser"] == 0 {
						report.Blockers = append(report.Blockers, "pod explicitly requests root")
					}
					if sec["privileged"] == true || sec["allowPrivilegeEscalation"] == true {
						report.Blockers = append(report.Blockers, "container requests elevated privileges")
					}
					if sec["runAsUser"] == 0 || sec["runAsNonRoot"] == false {
						report.Blockers = append(report.Blockers, "container explicitly requests root")
					}
					limits := object(object(container["resources"])["limits"])
					requests := object(object(container["resources"])["requests"])
					report.Resources = append(report.Resources, ContainerResources{quantity(requests["cpu"], true), quantity(limits["cpu"], true), quantity(requests["memory"], false), quantity(limits["memory"], false)})
					if limits["cpu"] == nil || limits["memory"] == nil || requests["cpu"] == nil || requests["memory"] == nil {
						report.Blockers = append(report.Blockers, "container lacks complete CPU or memory requests and limits")
					}
					if group == "containers" {
						for _, probe := range []string{"livenessProbe", "readinessProbe", "startupProbe"} {
							if container[probe] == nil {
								report.Blockers = append(report.Blockers, "container lacks "+probe)
							}
						}
					}
					report.Ports += len(list(container["ports"]))
				}
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	checkPolicies(pods, policies, report)
	if report.Workloads > 0 && !hasMonitor {
		report.Blockers = append(report.Blockers, "no ServiceMonitor was rendered")
	}
	return nil
}
