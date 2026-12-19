package instances

import (
	"fmt"
	"regexp"
	"strings"
)

type NetworkOptions struct {
	XrayProxyEnabled        bool   `yaml:"xrayProxyEnabled" json:"xrayProxyEnabled"`
	XrayProxyValuesFile     string `yaml:"xrayProxyValuesFile" json:"xrayProxyValuesFile"`
	XrayProxyProfileFile    string `yaml:"xrayProxyProfileFile" json:"xrayProxyProfileFile"`
	XrayProxyRoutesReviewed bool   `yaml:"xrayProxyRoutesReviewed" json:"xrayProxyRoutesReviewed"`
	IstioEnabled            bool   `yaml:"istioEnabled" json:"istioEnabled"`
	IstioChartVersion       string `yaml:"istioChartVersion" json:"istioChartVersion"`
	IstioCNIValuesFile      string `yaml:"istioCNIValuesFile" json:"istioCNIValuesFile"`
}
type ObservabilityComponent struct {
	Enabled    bool   `yaml:"enabled" json:"enabled"`
	Version    string `yaml:"version" json:"version"`
	ValuesFile string `yaml:"valuesFile" json:"valuesFile"`
}
type TelemetryOptions struct {
	ObservabilityEnabled     bool                              `yaml:"observabilityEnabled" json:"observabilityEnabled"`
	Components               map[string]ObservabilityComponent `yaml:"components,omitempty" json:"components,omitempty"`
	ElasticLoggingEnabled    bool                              `yaml:"elasticLoggingEnabled" json:"elasticLoggingEnabled"`
	ElasticLoggingMode       string                            `yaml:"elasticLoggingMode" json:"elasticLoggingMode"`
	ElasticLoggingValuesFile string                            `yaml:"elasticLoggingValuesFile" json:"elasticLoggingValuesFile"`
}
type SecurityOptions struct {
	SecurityAdmissionEnabled bool   `yaml:"securityAdmissionEnabled" json:"securityAdmissionEnabled"`
	SecurityPolicyMode       string `yaml:"securityPolicyMode" json:"securityPolicyMode"`
	SecurityProfileEnabled   bool   `yaml:"securityProfileEnabled" json:"securityProfileEnabled"`
	SecurityProfile          string `yaml:"securityProfile" json:"securityProfile"`
	SecurityGateEnabled      bool   `yaml:"securityGateEnabled" json:"securityGateEnabled"`
}
type BackupOptions struct {
	VeleroScheduleEnabled          bool     `yaml:"veleroScheduleEnabled" json:"veleroScheduleEnabled"`
	VeleroScheduleName             string   `yaml:"veleroScheduleName" json:"veleroScheduleName"`
	VeleroScheduleNamespace        string   `yaml:"veleroScheduleNamespace" json:"veleroScheduleNamespace"`
	VeleroScheduleLocation         string   `yaml:"veleroScheduleLocation" json:"veleroScheduleLocation"`
	VeleroScheduleCron             string   `yaml:"veleroScheduleCron" json:"veleroScheduleCron"`
	VeleroScheduleTTL              string   `yaml:"veleroScheduleTTL" json:"veleroScheduleTTL"`
	VeleroScheduleNamespaces       []string `yaml:"veleroScheduleNamespaces" json:"veleroScheduleNamespaces"`
	VeleroScheduleClusterResources bool     `yaml:"veleroScheduleClusterResources" json:"veleroScheduleClusterResources"`
}
type UpdateOptions struct {
	ScheduledPlanEnabled bool   `yaml:"scheduledPlanEnabled" json:"scheduledPlanEnabled"`
	ScheduledPlanConfig  string `yaml:"scheduledPlanConfig" json:"scheduledPlanConfig"`
}
type ClusterOptions struct {
	Network   NetworkOptions   `yaml:"network" json:"network"`
	Telemetry TelemetryOptions `yaml:"telemetry" json:"telemetry"`
	Security  SecurityOptions  `yaml:"security" json:"security"`
	Backup    BackupOptions    `yaml:"backup" json:"backup"`
	Updates   UpdateOptions    `yaml:"updates" json:"updates"`
}

func DefaultClusterOptions() ClusterOptions {
	return ClusterOptions{Telemetry: TelemetryOptions{ElasticLoggingMode: "elastic", Components: map[string]ObservabilityComponent{}}, Security: SecurityOptions{SecurityPolicyMode: "Audit", SecurityProfile: "minimal"}, Backup: BackupOptions{VeleroScheduleNamespace: "velero"}}
}

var optionVersion = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)
var optionCron = regexp.MustCompile(`^([0-9*/,-]+[[:space:]]+){4}[0-9*/,-]+$`)
var optionTTL = regexp.MustCompile(`^[1-9][0-9]*h$`)

func validOptionPath(s string) bool {
	return regexp.MustCompile(`^/[A-Za-z0-9._/-]+$`).MatchString(s) && !strings.Contains("/"+s+"/", "/../")
}
func ValidateClusterOptions(o ClusterOptions) error {
	n := o.Network
	if n.XrayProxyEnabled && (!strings.HasPrefix(n.XrayProxyValuesFile, "/") || !validOptionPath(n.XrayProxyValuesFile) || !strings.HasPrefix(n.XrayProxyProfileFile, "/") || !validOptionPath(n.XrayProxyProfileFile) || !n.XrayProxyRoutesReviewed) {
		return fmt.Errorf("Xray requires absolute values/profile files and reviewed routes")
	}
	if n.IstioEnabled && (!optionVersion.MatchString(n.IstioChartVersion) || !validOptionPath(n.IstioCNIValuesFile)) {
		return fmt.Errorf("Istio requires a pinned chart version and CNI values file")
	}
	t := o.Telemetry
	if t.ElasticLoggingMode != "elastic" && t.ElasticLoggingMode != "hybrid" {
		return fmt.Errorf("invalid Elastic logging mode")
	}
	if t.ElasticLoggingEnabled && !validOptionPath(t.ElasticLoggingValuesFile) {
		return fmt.Errorf("Elastic logging requires a values file")
	}
	active := 0
	for name, c := range t.Components {
		switch name {
		case "prometheus", "prometheus_operator", "alertmanager", "grafana", "loki", "alloy", "pyroscope", "tempo":
		default:
			return fmt.Errorf("invalid observability component")
		}
		if c.Enabled {
			active++
			if !optionVersion.MatchString(c.Version) || !validOptionPath(c.ValuesFile) {
				return fmt.Errorf("observability component %s requires a pinned version and values file", name)
			}
		}
	}
	if t.ObservabilityEnabled && t.Components["prometheus"].Enabled && t.Components["prometheus_operator"].Enabled {
		return fmt.Errorf("select one Prometheus installation")
	}
	if t.ElasticLoggingEnabled && t.ElasticLoggingMode == "hybrid" && (!t.ObservabilityEnabled || !t.Components["loki"].Enabled || !t.Components["alloy"].Enabled) {
		return fmt.Errorf("hybrid logging requires Alloy and Loki")
	}
	if t.ObservabilityEnabled && active == 0 {
		return fmt.Errorf("select at least one observability component")
	}
	sec := o.Security
	if sec.SecurityPolicyMode != "Audit" && sec.SecurityPolicyMode != "Enforce" {
		return fmt.Errorf("invalid security policy mode")
	}
	if sec.SecurityProfile != "minimal" && sec.SecurityProfile != "custom" && sec.SecurityProfile != "maximum" {
		return fmt.Errorf("invalid security profile")
	}
	if sec.SecurityProfileEnabled && (!sec.SecurityAdmissionEnabled || !sec.SecurityGateEnabled) {
		return fmt.Errorf("security profiles require admission and the signature gate")
	}
	b := o.Backup
	if b.VeleroScheduleEnabled {
		if !safe.MatchString(b.VeleroScheduleName) || !safe.MatchString(b.VeleroScheduleNamespace) || !safe.MatchString(b.VeleroScheduleLocation) || !optionCron.MatchString(b.VeleroScheduleCron) || !optionTTL.MatchString(b.VeleroScheduleTTL) || len(b.VeleroScheduleNamespaces) == 0 {
			return fmt.Errorf("Velero schedule requires valid name, namespace, existing location, cron, TTL and namespaces")
		}
		for _, name := range b.VeleroScheduleNamespaces {
			if name != "*" && !safe.MatchString(name) {
				return fmt.Errorf("invalid backup namespace")
			}
		}
	}
	if o.Updates.ScheduledPlanEnabled && !validOptionPath(o.Updates.ScheduledPlanConfig) {
		return fmt.Errorf("scheduled updates require a reviewed schedule configuration")
	}
	return nil
}
