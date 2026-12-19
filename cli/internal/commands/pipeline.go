package commands

import (
	"github.com/ZeiZel/self-hosted/cli/internal/pipeline"
	"github.com/spf13/cobra"
)

func packagePipelineCommands() []*cobra.Command {
	out := []*cobra.Command{}
	for _, action := range []string{"test", "package", "publish"} {
		action := action
		var req pipeline.Request
		cmd := &cobra.Command{Use: action + " <package>", Short: "Start the corresponding GitLab catalog pipeline", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
			req.Action = action
			req.Package = args[0]
			result, e := pipeline.Trigger(cmd.Context(), req)
			if e != nil {
				return e
			}
			return printJSON(result)
		}}
		cmd.Flags().StringVar(&req.URL, "gitlab-url", "", "HTTPS GitLab base URL")
		cmd.Flags().StringVar(&req.Project, "project", "", "Numeric GitLab project ID")
		cmd.Flags().StringVar(&req.Ref, "ref", "", "GitLab branch or tag")
		cmd.Flags().StringVar(&req.Revision, "revision", "", "Expected full Git commit ID")
		if action == "publish" {
			cmd.Flags().StringVar(&req.Destination, "destination", "", "Explicit OCI repository destination")
		}
		out = append(out, cmd)
	}
	return out
}
