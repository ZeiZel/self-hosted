package commands

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"time"

	"github.com/spf13/cobra"
)

type fliptEnvironment struct {
	Namespace string   `json:"namespace"`
	URL       string   `json:"url"`
	TokenEnv  string   `json:"tokenEnv"`
	Flags     []string `json:"flags"`
}
type fliptConfig struct {
	Environments []fliptEnvironment `json:"environments"`
}

func init() { extraCommands = append(extraCommands, newFliptEvaluateCmd) }
func newFliptEvaluateCmd(_ *Global) *cobra.Command {
	return &cobra.Command{Use: "flipt-evaluate CONFIG NAMESPACE FLAG ENTITY", Short: "Evaluate an explicitly allowed Flipt flag", Args: cobra.ExactArgs(4), RunE: func(cmd *cobra.Command, args []string) error {
		f, err := os.Open(args[0])
		if err != nil {
			return err
		}
		defer f.Close()
		var cfg fliptConfig
		d := json.NewDecoder(f)
		d.DisallowUnknownFields()
		if err = d.Decode(&cfg); err != nil {
			return err
		}
		var env *fliptEnvironment
		for i := range cfg.Environments {
			v := &cfg.Environments[i]
			if v.Namespace == args[1] {
				if env != nil {
					return fmt.Errorf("duplicate namespace")
				}
				env = v
			}
		}
		if env == nil {
			return fmt.Errorf("namespace not allowed")
		}
		allowed := false
		for _, flag := range env.Flags {
			if flag == args[2] {
				allowed = true
			}
		}
		if !allowed || args[3] == "" {
			return fmt.Errorf("flag or entity not allowed")
		}
		u, err := url.Parse(env.URL)
		if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			return fmt.Errorf("HTTPS endpoint required")
		}
		token := os.Getenv(env.TokenEnv)
		if token == "" {
			return fmt.Errorf("credential unavailable")
		}
		body, err := json.Marshal(map[string]string{"namespaceKey": args[1], "flagKey": args[2], "entityId": args[3]})
		if err != nil {
			return err
		}
		request, err := http.NewRequestWithContext(cmd.Context(), http.MethodPost, env.URL, bytes.NewReader(body))
		if err != nil {
			return err
		}
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Authorization", "Bearer "+token)
		client := &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		response, err := client.Do(request)
		if err != nil {
			return fmt.Errorf("evaluation unavailable")
		}
		defer response.Body.Close()
		data, err := io.ReadAll(io.LimitReader(response.Body, (1<<20)+1))
		if err != nil || len(data) > 1<<20 || response.StatusCode != 200 || !json.Valid(data) || bytes.Contains(data, []byte(token)) {
			return fmt.Errorf("evaluation unavailable")
		}
		_, err = cmd.OutOrStdout().Write(data)
		return err
	}}
}
