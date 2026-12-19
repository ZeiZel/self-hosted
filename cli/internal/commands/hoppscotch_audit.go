package commands

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"strings"

	"github.com/spf13/cobra"
)

type hoppscotchPolicy struct {
	AllowedHosts []string `json:"allowedHosts"`
}
type hoppscotchAudit struct {
	Endpoints           int `json:"endpoints"`
	DisallowedEndpoints int `json:"disallowedEndpoints"`
	EmbeddedCredentials int `json:"embeddedCredentials"`
}

func init() { extraCommands = append(extraCommands, newHoppscotchAuditCmd) }
func newHoppscotchAuditCmd(_ *Global) *cobra.Command {
	return &cobra.Command{Use: "hoppscotch-audit POLICY COLLECTION", Short: "Audit an exported Hoppscotch collection without displaying its contents", Args: cobra.ExactArgs(2), RunE: func(cmd *cobra.Command, args []string) error {
		f, err := os.Open(args[0])
		if err != nil {
			return err
		}
		var policy hoppscotchPolicy
		decoder := json.NewDecoder(f)
		decoder.DisallowUnknownFields()
		err = decoder.Decode(&policy)
		f.Close()
		if err != nil {
			return err
		}
		hosts := map[string]bool{}
		for _, host := range policy.AllowedHosts {
			if host == "" || host != strings.ToLower(host) || strings.ContainsAny(host, "/:@* ") {
				return fmt.Errorf("invalid allowed host")
			}
			hosts[host] = true
		}
		if len(hosts) == 0 {
			return fmt.Errorf("at least one allowed host is required")
		}
		f, err = os.Open(args[1])
		if err != nil {
			return err
		}
		defer f.Close()
		var collection any
		decoder = json.NewDecoder(f)
		if err = decoder.Decode(&collection); err != nil {
			return err
		}
		report := hoppscotchAudit{}
		var visit func(any, int)
		visit = func(value any, depth int) {
			if depth > 64 {
				report.EmbeddedCredentials++
				return
			}
			switch v := value.(type) {
			case []any:
				for _, item := range v {
					visit(item, depth+1)
				}
			case map[string]any:
				if name, ok := v["key"].(string); ok {
					n := strings.ToLower(name)
					if n == "authorization" || n == "x-api-key" || n == "cookie" {
						if value, ok := v["value"].(string); ok && value != "" {
							report.EmbeddedCredentials++
						}
					}
				}
				for key, item := range v {
					lower := strings.ToLower(key)
					if text, ok := item.(string); ok {
						if lower == "endpoint" || lower == "url" {
							report.Endpoints++
							u, e := url.Parse(text)
							if e != nil || u.Scheme != "https" || u.User != nil || !hosts[strings.ToLower(u.Hostname())] {
								report.DisallowedEndpoints++
							}
						}
						if (lower == "password" || lower == "token" || lower == "apikey" || lower == "api_key" || lower == "clientsecret") && text != "" {
							report.EmbeddedCredentials++
						}
						if (lower == "request" || lower == "collection") && strings.HasPrefix(strings.TrimSpace(text), "{") {
							var embedded any
							if json.Unmarshal([]byte(text), &embedded) == nil {
								visit(embedded, depth+1)
							}
						}
					}
					visit(item, depth+1)
				}
			}
		}
		visit(collection, 0)
		if err = json.NewEncoder(cmd.OutOrStdout()).Encode(report); err != nil {
			return err
		}
		if report.DisallowedEndpoints > 0 || report.EmbeddedCredentials > 0 {
			return fmt.Errorf("collection violates the configured policy")
		}
		return nil
	}}
}
