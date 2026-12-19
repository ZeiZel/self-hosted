package commands

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/huh"
	"github.com/spf13/cobra"
)

func init() { extraCommands = append(extraCommands, accessClientCmd) }

type accessClient struct{ endpoint, tokenFile string }

func (c accessClient) request(ctx context.Context, path string, q url.Values, payload any) (json.RawMessage, error) {
	u, e := url.Parse(c.endpoint)
	if e != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, fmt.Errorf("configure the HTTPS Selfhost API base")
	}
	info, e := os.Lstat(c.tokenFile)
	if e != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		return nil, fmt.Errorf("private token file required")
	}
	token, e := os.ReadFile(c.tokenFile)
	if e != nil || len(token) > 16384 {
		return nil, fmt.Errorf("cannot read access token")
	}
	u.Path = strings.TrimRight(u.Path, "/") + "/api/v1/" + path
	u.RawQuery = q.Encode()
	method := "GET"
	var body []byte
	if payload != nil {
		method = "POST"
		body, e = json.Marshal(payload)
		if e != nil {
			return nil, e
		}
	}
	req, e := http.NewRequestWithContext(ctx, method, u.String(), bytes.NewReader(body))
	if e != nil {
		return nil, e
	}
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(token)))
	req.Header.Set("X-Selfhost-Request", "1")
	req.Header.Set("Content-Type", "application/json")
	client := http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, e := client.Do(req)
	if e != nil {
		return nil, fmt.Errorf("access API unavailable")
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		return nil, fmt.Errorf("access request rejected (HTTP %d)", res.StatusCode)
	}
	var raw json.RawMessage
	if e = json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(&raw); e != nil {
		return nil, fmt.Errorf("invalid access response")
	}
	return raw, nil
}
func accessClientCmd(_ *Global) *cobra.Command {
	var c accessClient
	root := &cobra.Command{Use: "access", Short: "Manage scoped identities, groups and access requests"}
	root.PersistentFlags().StringVar(&c.endpoint, "endpoint", os.Getenv("SELFHOST_API"), "Selfhost base URL including the proxy prefix")
	root.PersistentFlags().StringVar(&c.tokenFile, "token-file", os.Getenv("SELFHOST_TOKEN_FILE"), "Private file containing a personal OAuth token")
	views := []string{"users", "groups", "directory", "roles", "matrix", "service-accounts", "databases", "mcp", "requests", "sessions", "offboard", "audit"}
	run := func(cmd *cobra.Command, path string, params url.Values, payload any) error {
		if path != "audit" {
			path = "access/" + path
		}
		data, e := c.request(cmd.Context(), path, params, payload)
		if e != nil {
			return e
		}
		return printJSON(data)
	}
	ad := &cobra.Command{Use: "ad", Short: "Manage the delegated directory connector"}
	for _, op := range []string{"status", "test", "sync", "search", "membership", "edit", "create"} {
		var file string
		action := &cobra.Command{Use: op, Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, args []string) error {
			if op == "status" {
				return run(cmd, "directory", nil, nil)
			}
			body := map[string]any{}
			if op != "test" && op != "sync" {
				raw, err := os.ReadFile(file)
				if err != nil || len(raw) > 16384 || json.Unmarshal(raw, &body) != nil || body == nil {
					return fmt.Errorf("provide a JSON object in --request")
				}
			}
			return run(cmd, "ad/"+op, nil, body)
		}}
		action.Flags().StringVar(&file, "request", "", "Path to a directory action JSON object")
		ad.AddCommand(action)
	}
	root.AddCommand(ad)
	var query string
	list := &cobra.Command{Use: "list VIEW", Short: "List records in the current authenticated scope", ValidArgs: views, Args: cobra.ExactValidArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		return run(cmd, args[0], url.Values{"q": {query}}, nil)
	}}
	list.Flags().StringVar(&query, "search", "", "Filter identities by name, ID, email or department")
	root.AddCommand(list, &cobra.Command{Use: "effective SUBJECT RESOURCE ACTION", Args: cobra.ExactArgs(3), RunE: func(cmd *cobra.Command, args []string) error {
		return run(cmd, "effective", url.Values{"subject": {args[0]}, "resource": {args[1]}, "action": {args[2]}}, nil)
	}})
	var digest string
	edit := &cobra.Command{Use: "edit FILE", Short: "Preview an array of scoped changes or apply an exact preview", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		b, e := os.ReadFile(args[0])
		if e != nil {
			return e
		}
		var edits []json.RawMessage
		if len(b) > 16384 || json.Unmarshal(b, &edits) != nil || len(edits) < 1 {
			return fmt.Errorf("provide a JSON array of 1–100 edits")
		}
		return run(cmd, "matrix", nil, map[string]any{"edits": edits, "digest": digest})
	}}
	edit.Flags().StringVar(&digest, "reviewed-digest", "", "Digest of the previously reviewed changes")
	root.AddCommand(edit)
	root.AddCommand(&cobra.Command{Use: "browse", Short: "Browse the directory and preview membership edits interactively", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, args []string) error {
		for {
			choices := []huh.Option[string]{huh.NewOption("Exit", "")}
			for _, v := range append(slices.Clone(views), "edit membership") {
				choices = append(choices, huh.NewOption(v, v))
			}
			var view string
			if e := huh.NewSelect[string]().Title("Access management").Options(choices...).Value(&view).Run(); e != nil {
				return e
			}
			if view == "" {
				return nil
			}
			if view != "edit membership" {
				if e := run(cmd, view, nil, nil); e != nil {
					return e
				}
				continue
			}
			var member, group string
			var remove bool
			if e := huh.NewForm(huh.NewGroup(huh.NewInput().Title("Principal ID").Value(&member), huh.NewInput().Title("Local group ID").Value(&group), huh.NewConfirm().Title("Remove membership?").Value(&remove))).Run(); e != nil {
				return e
			}
			change := map[string]any{"edits": []any{map[string]any{"subject": member, "group": group, "remove": remove}}}
			b, e := c.request(cmd.Context(), "access/matrix", nil, change)
			if e != nil {
				return e
			}
			var preview struct{ Digest string }
			if json.Unmarshal(b, &preview) != nil || preview.Digest == "" {
				return fmt.Errorf("invalid preview")
			}
			if e = printJSON(b); e != nil {
				return e
			}
			yes, e := confirm("Apply these reviewed changes?")
			if e != nil {
				return e
			}
			if yes {
				change["digest"] = preview.Digest
				if e = run(cmd, "matrix", nil, change); e != nil {
					return e
				}
			}
		}
	}})
	return root
}
