package commands

import (
	"encoding/json"
	"fmt"
	"github.com/ZeiZel/self-hosted/cli/internal/updates"
	"github.com/spf13/cobra"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

func init() { extraCommands = append(extraCommands, updatesCommand) }
func updatesCommand(g *Global) *cobra.Command {
	root := &cobra.Command{Use: "updates", Short: "Review GitLab proposals, stage approved changes and schedule deployment"}
	for _, op := range []string{"check", "history"} {
		root.AddCommand(&cobra.Command{Use: op, Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, args []string) error {
			rows, e := updates.List(cmd.Context(), op == "history")
			if e != nil {
				return e
			}
			return printJSON(rows)
		}})
	}
	for _, cmd := range releaseActions(g) {
		switch cmd.Name() {
		case "update":
			cmd.Use = "apply RELEASE VERSION"
			cmd.Short = "Stage an exact reviewed version in desired state"
		case "rollback":
			cmd.Short = "Restore a compatible release from a reviewed Git revision"
		default:
			continue
		}
		root.AddCommand(cmd)
	}
	var cron string
	schedule := &cobra.Command{Use: "schedule APPROVED_CONFIG", Args: cobra.ExactArgs(1), Short: "Install a controller cron job for a reviewed maintenance plan", RunE: func(cmd *cobra.Command, args []string) error {
		cfg, e := filepath.Abs(args[0])
		if e != nil || strings.ContainsAny(cfg, "{}%\n\r") {
			return fmt.Errorf("invalid schedule path")
		}
		raw, e := os.ReadFile(cfg)
		var conf struct{ ApprovedPlanSha256, Timezone, Start, End string }
		if e != nil || json.Unmarshal(raw, &conf) != nil || !regexp.MustCompile("^[0-9a-f]{64}$").MatchString(conf.ApprovedPlanSha256) || conf.Timezone == "" || conf.Start == "" || conf.End == "" {
			return fmt.Errorf("expected a plan digest and maintenance window with timezone")
		}
		fields := strings.Fields(cron)
		if len(fields) != 5 {
			return fmt.Errorf("expected five cron fields")
		}
		for _, field := range fields {
			if !regexp.MustCompile("^[0-9*/,\\-]+$").MatchString(field) {
				return fmt.Errorf("invalid cron expression")
			}
		}
		data, _ := json.Marshal(map[string]any{"scheduled_plan_enabled": true, "scheduled_plan_config": cfg, "scheduled_plan_cron": fields})
		return runPlaybook("all.yml", "-i", "inventory/hosts.ini", "--tags", "scheduled_plan", "--extra-vars", string(data))
	}}
	schedule.Flags().StringVar(&cron, "cron", "*/15 * * * *", "Controller poll schedule. Plan timezone governs deployment.")
	root.AddCommand(schedule)
	return root
}
