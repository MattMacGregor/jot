package cmd

import (
	"fmt"

	"github.com/MattMacGregor/jot/internal/app"
	"github.com/spf13/cobra"
)

var initCmd = &cobra.Command{
	Use:     "init",
	Aliases: []string{"i"},
	Short:   "Initialize the jot directory",
	RunE: func(cmd *cobra.Command, args []string) error {
		dir := app.JotDir()
		if err := app.Initialize(dir); err != nil {
			return err
		}
		fmt.Printf("Initialized jot at %s\n", dir)
		return nil
	},
}

func init() {
	rootCmd.AddCommand(initCmd)
}
