package cluster

import (
	"fmt"
	"regexp"
)

var objectName = regexp.MustCompile("^[a-z0-9][a-z0-9.-]*$")

func (c *Client) Certificates(namespace, name string, details bool) (string, error) {
	args := []string{"get", "certificates"}
	if details {
		args = []string{"describe", "certificate"}
	}
	if name != "" {
		if !objectName.MatchString(name) {
			return "", fmt.Errorf("invalid certificate name")
		}
		args = append(args, name)
	}
	if namespace != "" {
		if !objectName.MatchString(namespace) {
			return "", fmt.Errorf("invalid namespace")
		}
		args = append(args, "-n", namespace)
	} else {
		args = append(args, "-A")
	}
	return c.kubectl(args...)
}
func (c *Client) GatewayStatus() (string, error) {
	return c.kubectl("get", "pods", "-n", "infrastructure", "-l", "app.kubernetes.io/name=pangolin")
}

// Refuse to display a successor pod's logs when a release reuses a name.
func (c *Client) PodDetail(namespace, name, uid string, events bool) (string, error) {
	if !objectName.MatchString(namespace) || !objectName.MatchString(name) || !objectName.MatchString(uid) {
		return "", fmt.Errorf("invalid pod selection")
	}
	if events {
		return c.kubectl("get", "events", "-n", namespace, "--field-selector=involvedObject.uid="+uid, "--sort-by=.lastTimestamp")
	}
	matches := func() error {
		actual, e := c.kubectl("get", "pod", name, "-n", namespace, "-o", "jsonpath={.metadata.uid}")
		if e != nil {
			return e
		}
		if actual != uid {
			return fmt.Errorf("selected pod was replaced")
		}
		return nil
	}
	if e := matches(); e != nil {
		return "", e
	}
	text, e := c.kubectl("logs", "-n", namespace, name, "--tail=200", "--limit-bytes=262144")
	if e != nil {
		return "", e
	}
	if e = matches(); e != nil {
		return "", e
	}
	return text, nil
}
