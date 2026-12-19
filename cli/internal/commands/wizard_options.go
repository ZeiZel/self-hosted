package commands

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/ZeiZel/self-hosted/cli/internal/instances"
	"github.com/charmbracelet/huh"
)

func wizardBool(title string, value *bool) error {
	return huh.NewConfirm().Title(title).Value(value).Run()
}
func wizardText(title string, value *string, validate func(string) error) error {
	input := huh.NewInput().Title(title).Value(value)
	if validate != nil {
		input = input.Validate(validate)
	}
	return input.Run()
}
func requiredText(v string) error {
	if strings.TrimSpace(v) == "" || strings.ContainsAny(v, "\x00\r\n") {
		return fmt.Errorf("a nonempty value is required")
	}
	return nil
}
func absolutePath(v string) error {
	if e := requiredText(v); e != nil {
		return e
	}
	if !strings.HasPrefix(v, "/") {
		return fmt.Errorf("an absolute controller path is required")
	}
	return nil
}
func pinnedVersion(v string) error {
	if !regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`).MatchString(v) {
		return fmt.Errorf("enter an exact major.minor.patch version")
	}
	return nil
}
func wizardNetwork(o *instances.ClusterOptions) error {
	n := o.Network
	if e := wizardBool("Enable the Remnawave Xray proxy?", &n.XrayProxyEnabled); e != nil {
		return e
	}
	if n.XrayProxyEnabled {
		if e := wizardText("Absolute Xray Helm values file", &n.XrayProxyValuesFile, absolutePath); e != nil {
			return e
		}
		if e := wizardText("Absolute reviewed Xray routing profile file", &n.XrayProxyProfileFile, absolutePath); e != nil {
			return e
		}
		n.XrayProxyRoutesReviewed = false
		if e := wizardBool("Have the Xray proxy routes been reviewed?", &n.XrayProxyRoutesReviewed); e != nil {
			return e
		}
		if !n.XrayProxyRoutesReviewed {
			return fmt.Errorf("Xray routing review is required")
		}
	}
	if e := wizardBool("Enable Istio ambient mesh?", &n.IstioEnabled); e != nil {
		return e
	}
	if n.IstioEnabled {
		if e := wizardText("Pinned Istio chart version", &n.IstioChartVersion, pinnedVersion); e != nil {
			return e
		}
		if e := wizardText("Istio CNI values file", &n.IstioCNIValuesFile, requiredText); e != nil {
			return e
		}
		fmt.Println("CNI compatibility must be verified in trusted site inventory before deployment.")
	}
	o.Network = n
	return nil
}
func wizardTelemetry(o *instances.ClusterOptions) error {
	t := o.Telemetry
	if e := wizardBool("Enable independently managed observability components?", &t.ObservabilityEnabled); e != nil {
		return e
	}
	if t.ObservabilityEnabled {
		names := []string{"prometheus", "prometheus_operator", "alertmanager", "grafana", "loki", "alloy", "pyroscope", "tempo"}
		choices := []huh.Option[string]{}
		selected := []string{}
		for _, name := range names {
			choices = append(choices, huh.NewOption(name, name))
			if t.Components[name].Enabled {
				selected = append(selected, name)
			}
		}
		if e := huh.NewMultiSelect[string]().Title("Select observability components").Options(choices...).Value(&selected).Run(); e != nil {
			return e
		}
		if len(selected) == 0 {
			return fmt.Errorf("select at least one observability component")
		}
		next := map[string]instances.ObservabilityComponent{}
		for _, name := range selected {
			component := t.Components[name]
			component.Enabled = true
			if e := wizardText("Pinned "+name+" chart version", &component.Version, pinnedVersion); e != nil {
				return e
			}
			if e := wizardText(name+" values file", &component.ValuesFile, requiredText); e != nil {
				return e
			}
			next[name] = component
		}
		t.Components = next
	}
	if e := wizardBool("Enable independent Elastic logging?", &t.ElasticLoggingEnabled); e != nil {
		return e
	}
	if t.ElasticLoggingEnabled {
		mode, e := askSelect("Elastic logging mode", []string{"elastic", "hybrid"})
		if e != nil {
			return e
		}
		t.ElasticLoggingMode = mode
		if e = wizardText("Elastic logging values file", &t.ElasticLoggingValuesFile, requiredText); e != nil {
			return e
		}
		if mode == "hybrid" {
			fmt.Println("Hybrid log routes must be reviewed in trusted site inventory before deployment.")
		}
	}
	o.Telemetry = t
	return nil
}
func wizardSecurity(o *instances.ClusterOptions) error {
	s := o.Security
	if e := wizardBool("Enable security admission?", &s.SecurityAdmissionEnabled); e != nil {
		return e
	}
	if s.SecurityAdmissionEnabled {
		mode, e := askSelect("Admission mode", []string{"Audit", "Enforce"})
		if e != nil {
			return e
		}
		s.SecurityPolicyMode = mode
		if mode == "Enforce" {
			fmt.Println("Audit findings must be reviewed in trusted site inventory before enforcement.")
		}
	}
	if e := wizardBool("Enable the signature verification gate?", &s.SecurityGateEnabled); e != nil {
		return e
	}
	if s.SecurityGateEnabled {
		fmt.Println("Signing identity and issuer must be configured in trusted site inventory.")
	}
	if e := wizardBool("Enable a security profile?", &s.SecurityProfileEnabled); e != nil {
		return e
	}
	if s.SecurityProfileEnabled {
		if !s.SecurityAdmissionEnabled || !s.SecurityGateEnabled {
			return fmt.Errorf("security profiles require admission and the signature gate")
		}
		profile, e := askSelect("Security profile", []string{"minimal", "custom", "maximum"})
		if e != nil {
			return e
		}
		s.SecurityProfile = profile
		if profile == "maximum" {
			fmt.Println("MFA, audit, mTLS and egress verification must be recorded in trusted site inventory.")
		}
	}
	o.Security = s
	return nil
}
func wizardBackup(o *instances.ClusterOptions) error {
	b := o.Backup
	if e := wizardBool("Enable a Velero backup schedule?", &b.VeleroScheduleEnabled); e != nil {
		return e
	}
	if b.VeleroScheduleEnabled {
		fmt.Println("An existing approved Velero backup location and credentials are required.")
		for _, input := range []struct {
			title string
			value *string
		}{{"Schedule name", &b.VeleroScheduleName}, {"Velero namespace", &b.VeleroScheduleNamespace}, {"Existing backup location", &b.VeleroScheduleLocation}, {"Five-field cron schedule", &b.VeleroScheduleCron}, {"Retention TTL in hours, e.g. 168h", &b.VeleroScheduleTTL}} {
			if e := wizardText(input.title, input.value, requiredText); e != nil {
				return e
			}
		}
		names := strings.Join(b.VeleroScheduleNamespaces, ",")
		if e := wizardText("Namespaces (comma-separated, or *)", &names, requiredText); e != nil {
			return e
		}
		b.VeleroScheduleNamespaces = splitCSV(names)
		if e := wizardBool("Include cluster-scoped resources?", &b.VeleroScheduleClusterResources); e != nil {
			return e
		}
	}
	o.Backup = b
	return nil
}
func wizardUpdates(o *instances.ClusterOptions) error {
	u := o.Updates
	if e := wizardBool("Enable scheduled approved-plan execution?", &u.ScheduledPlanEnabled); e != nil {
		return e
	}
	if u.ScheduledPlanEnabled {
		if e := wizardText("Reviewed schedule configuration file", &u.ScheduledPlanConfig, requiredText); e != nil {
			return e
		}
		fmt.Println("The schedule must reference an approved plan and a recent independent backup.")
	}
	o.Updates = u
	return nil
}
