package commands

import (
	"encoding/json"
	"fmt"
	"github.com/ZeiZel/self-hosted/cli/internal/inventory"
	"github.com/spf13/cobra"
	"os"
)

func inventoryObservationCmd() *cobra.Command {
	return &cobra.Command{Use: "observe <label> <json-file>", Short: "Record a sanitized node observation", Args: cobra.ExactArgs(2), RunE: func(_ *cobra.Command, args []string) error {
		data, e := os.ReadFile(args[1])
		if e != nil {
			return e
		}
		if len(data) > 1<<20 {
			return fmt.Errorf("observation exceeds size limit")
		}
		f, e := inventory.Parse(data)
		if e != nil {
			return e
		}
		sanitized, e := json.Marshal(f)
		if e != nil {
			return e
		}
		d, e := openDB()
		if e != nil {
			return e
		}
		defer d.Close()
		if e = d.SetMachineFacts(args[0], string(sanitized)); e != nil {
			return fmt.Errorf("cannot update machine observation: %w", e)
		}
		fmt.Println("Observation recorded.")
		return nil
	}}
}
