// Command selfhost is the Go rewrite of the self-hosted infrastructure CLI.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"github.com/ZeiZel/self-hosted/cli/internal/catalog"
	"github.com/ZeiZel/self-hosted/cli/internal/commands"
)

func main() {
	if err := commands.NewRoot().Execute(); err != nil {
		jsonOutput := false
		for _, arg := range os.Args[1:] {
			if arg == "--json" || arg == "--json=true" {
				jsonOutput = true
			}
		}
		var diagnostic *catalog.Diagnostic
		if jsonOutput && errors.As(err, &diagnostic) {
			_ = json.NewEncoder(os.Stderr).Encode(diagnostic)
		} else if jsonOutput {
			_ = json.NewEncoder(os.Stderr).Encode(map[string]string{"message": err.Error()})
		} else {
			fmt.Fprintln(os.Stderr, err)
		}
		os.Exit(1)
	}
}
