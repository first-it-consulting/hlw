package cmd

import (
	"fmt"
	"io"
	"os"

	"github.com/first-it-consulting/hlw/internal/config"
	"github.com/spf13/cobra"
)

// configCmd groups the commands about the config file itself.
var configCmd = &cobra.Command{
	Use:   "config",
	Short: "Work with the hlw config file",
}

var configCheckCmd = &cobra.Command{
	Use:   "check [file]",
	Short: "Check the config file and list every problem",
	Long: `Check the config file and list every problem in it.

Without an argument it checks the file hlw uses, ~/.config/hlw/config.json.
Name another file to check it before you put it in place.

Errors make hlw reject the whole file; the exit code is then 1. Warnings point
out what hlw accepts but is probably a mistake: unknown options, executables
that are not installed, and environment variables that are not set.

Nothing is changed, started or contacted.`,
	Args: cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		path := config.ConfigPath()
		if len(args) > 0 {
			path = args[0]
		}
		return checkConfigFile(cmd.OutOrStdout(), path)
	},
}

func checkConfigFile(w io.Writer, path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("failed to read config file: %w", err)
	}
	r := config.Check(data)
	fmt.Fprintf(w, "Checking %s\n\n", path)
	for _, e := range r.Errors {
		fmt.Fprintf(w, "  error: %s\n", e)
	}
	for _, m := range r.Warnings {
		fmt.Fprintf(w, "  warning: %s\n", m)
	}
	if len(r.Errors)+len(r.Warnings) > 0 {
		fmt.Fprintln(w)
	}
	fmt.Fprintf(w, "%s, %s, %s\n", count(r.Harnesses, "harness", "harnesses"),
		count(len(r.Errors), "error", "errors"), count(len(r.Warnings), "warning", "warnings"))
	if len(r.Errors) > 0 {
		return fmt.Errorf("hlw cannot use this config file")
	}
	return nil
}

func count(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

func init() {
	configCmd.AddCommand(configCheckCmd)
	rootCmd.AddCommand(configCmd)
}
