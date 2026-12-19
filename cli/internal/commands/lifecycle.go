package commands

import (
	"fmt"
	"github.com/ZeiZel/self-hosted/cli/internal/instances"
	"github.com/spf13/cobra"
	"strconv"
)

func serviceLifecycleCommands(g *Global) []*cobra.Command {
	commands := []*cobra.Command{}
	for _, action := range []string{"status", "diff", "scale", "stop", "start"} {
		action := action
		var noHPA bool
		args := cobra.ExactArgs(1)
		use := action + " <release>"
		if action == "scale" {
			args = cobra.ExactArgs(2)
			use += " <replicas>"
		}
		cmd := &cobra.Command{Use: use, Args: args, RunE: func(_ *cobra.Command, args []string) error {
			state, exists, e := desired(g)
			if e != nil {
				return e
			}
			item, e := instances.Find(state, g.Cluster, args[0])
			if e != nil {
				return e
			}
			if action == "status" || action == "diff" {
				return printJSON(map[string]any{"cluster": item.Cluster, "environment": item.Environment, "namespace": item.Namespace, "release": item.Release, "enabled": item.Enabled, "replicas": item.Replicas, "stoppedReplicas": item.StoppedReplicas, "observed": "unknown", "deployment": "not observed"})
			}
			if noHPA && item.HPAOwned != nil && *item.HPAOwned {
				return fmt.Errorf("HPA-owned replicas cannot be overridden by attestation")
			}
			if noHPA {
				owned := false
				item.HPAOwned = &owned
			}
			if item.HPAOwned == nil || *item.HPAOwned {
				return fmt.Errorf("replica ownership is unknown or HPA-managed; confirm no HPA before changing replicas")
			}
			switch action {
			case "scale":
				n, err := strconv.Atoi(args[1])
				if err != nil || n < 1 {
					return fmt.Errorf("replicas must be a positive integer; use stop for zero")
				}
				item.Replicas = &n
				item.StoppedReplicas = nil
			case "stop":
				if item.StoppedReplicas != nil {
					return fmt.Errorf("instance is already stopped")
				}
				if item.Replicas == nil || *item.Replicas < 1 {
					return fmt.Errorf("current desired replicas are unknown; set scale explicitly before stopping")
				}
				old := *item.Replicas
				zero := 0
				item.StoppedReplicas = &old
				item.Replicas = &zero
			case "start":
				if item.StoppedReplicas == nil {
					return fmt.Errorf("no saved pre-stop replica count")
				}
				n := *item.StoppedReplicas
				item.Replicas = &n
				item.StoppedReplicas = nil
			}
			if e = saveDesired(g, state, exists); e != nil {
				return e
			}
			fmt.Println("Desired state updated. Commit it and run selfhost deployment-plan --context TARGET before deployment.")
			return nil
		}}
		if action == "scale" || action == "stop" || action == "start" {
			cmd.Flags().BoolVar(&noHPA, "confirm-no-hpa", false, "Confirm this instance is not managed by an HPA")
		}
		commands = append(commands, cmd)
	}
	return commands
}
