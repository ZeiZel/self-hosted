package commands

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strings"

	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

type backstageSource struct {
	Name        string `json:"name"`
	Owner       string `json:"owner"`
	Description string `json:"description"`
	GitLabURL   string `json:"gitlabURL"`
	ProjectSlug string `json:"projectSlug"`
	Visibility  string `json:"visibility"`
}

var backstageName = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9._-]*[a-z0-9])?$`)

func init() { extraCommands = append(extraCommands, newBackstageInventoryCmd) }
func newBackstageInventoryCmd(_ *Global) *cobra.Command {
	return &cobra.Command{Use: "backstage-inventory FILE", Short: "Generate Backstage entities from explicitly public service inventory", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		f, err := os.Open(args[0])
		if err != nil {
			return err
		}
		defer f.Close()
		var sources []backstageSource
		decoder := json.NewDecoder(f)
		decoder.DisallowUnknownFields()
		if err = decoder.Decode(&sources); err != nil {
			return err
		}
		entities := make([]any, 0, len(sources))
		seen := map[string]bool{}
		for _, item := range sources {
			if item.Visibility != "public" {
				return fmt.Errorf("catalog entries require public visibility")
			}
			u, e := url.Parse(item.GitLabURL)
			if e != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || !backstageName.MatchString(item.Name) || item.Owner == "" || item.ProjectSlug == "" || seen[item.Name] {
				return fmt.Errorf("invalid catalog entry")
			}
			for _, part := range strings.Split(item.ProjectSlug, "/") {
				if !backstageName.MatchString(part) {
					return fmt.Errorf("invalid GitLab project slug")
				}
			}
			seen[item.Name] = true
			entities = append(entities, map[string]any{"apiVersion": "backstage.io/v1alpha1", "kind": "Component", "metadata": map[string]any{"name": item.Name, "description": item.Description, "annotations": map[string]string{"gitlab.com/project-slug": item.ProjectSlug, "backstage.io/source-location": "url:" + strings.TrimRight(item.GitLabURL, "/") + "/" + item.ProjectSlug}}, "spec": map[string]string{"type": "service", "lifecycle": "production", "owner": item.Owner}})
		}
		encoder := yaml.NewEncoder(cmd.OutOrStdout())
		encoder.SetIndent(2)
		for _, entity := range entities {
			if err := encoder.Encode(entity); err != nil {
				return err
			}
		}
		return encoder.Close()
	}}
}
