package cmd

import (
	"fmt"
	"strconv"

	"github.com/MattMacGregor/jot/internal/app"
	"github.com/MattMacGregor/jot/internal/display"
	"github.com/spf13/cobra"
)

var logAll bool

var logCmd = &cobra.Command{
	Use:     "log [count]",
	Aliases: []string{"g"},
	Short:   "Show recent notes",
	Args:    cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		limit := 20
		if len(args) == 1 {
			n, err := strconv.Atoi(args[0])
			if err != nil {
				return fmt.Errorf("invalid count: %s", args[0])
			}
			limit = n
		}

		a, err := app.New(app.JotDir())
		if err != nil {
			return err
		}
		defer a.Close()

		notes, err := a.Store.Recent(limit, logAll)
		if err != nil {
			return fmt.Errorf("log: %w", err)
		}

		if len(notes) == 0 {
			fmt.Println("No notes yet.")
			return nil
		}

		display.Table(notes)
		return nil
	},
}

func init() {
	logCmd.Flags().BoolVarP(&logAll, "all", "a", false, "include completed tasks")
	rootCmd.AddCommand(logCmd)
}
