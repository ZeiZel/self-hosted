package chartimport

import "fmt"

type podIdentity struct {
	namespace, name string
	labels          map[string]any
}

func (p podIdentity) selectedBy(selector map[string]any) bool {
	if selector == nil {
		return false
	}
	for k, v := range object(selector["matchLabels"]) {
		text, ok := v.(string)
		if !ok || p.labels[k] != text {
			return false
		}
	}
	for _, v := range list(selector["matchExpressions"]) {
		e := object(v)
		k, _ := e["key"].(string)
		value, exists := p.labels[k]
		found := false
		for _, raw := range list(e["values"]) {
			if s, ok := raw.(string); ok && value == s {
				found = true
			}
		}
		switch e["operator"] {
		case "Exists":
			if !exists {
				return false
			}
		case "DoesNotExist":
			if exists {
				return false
			}
		case "In":
			if !found {
				return false
			}
		case "NotIn":
			if found {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func checkPolicies(pods []podIdentity, policies []map[string]any, report *Report) {
	for _, pod := range pods {
		covered := map[string]bool{}
		for _, policy := range policies {
			ns, _ := object(policy["metadata"])["namespace"].(string)
			spec := object(policy["spec"])
			if ns != pod.namespace || !pod.selectedBy(object(spec["podSelector"])) {
				continue
			}
			types := list(spec["policyTypes"])
			if len(types) == 0 {
				covered["Ingress"] = true
				if len(list(spec["egress"])) > 0 {
					covered["Egress"] = true
				}
			}
			for _, direction := range types {
				if s, ok := direction.(string); ok {
					covered[s] = true
				}
			}
			for _, direction := range []string{"ingress", "egress"} {
				for _, rule := range list(spec[direction]) {
					if len(object(rule)) == 0 {
						report.Blockers = append(report.Blockers, fmt.Sprintf("%s has unrestricted %s", pod.name, direction))
					}
				}
			}
		}
		for _, direction := range []string{"Ingress", "Egress"} {
			if !covered[direction] {
				report.Blockers = append(report.Blockers, fmt.Sprintf("%s has no matching %s NetworkPolicy", pod.name, direction))
			}
		}
	}
}
