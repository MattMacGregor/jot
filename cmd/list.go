package cmd

import (
	"fmt"
	"strings"

	"github.com/MattMacGregor/jot/internal/app"
	"github.com/MattMacGregor/jot/internal/display"
	"github.com/spf13/cobra"
)

var (
	listLimit int
	listAll   bool
)

var listCmd = &cobra.Command{
	Use:     "list [bucket[/sub-bucket]]",
	Aliases: []string{"l", "ls"},
	Short:   "List all notes, optionally filtered by bucket path",
	Long: `List notes with an optional bucket filter.

Examples:
  jot list                     # all notes
  jot list versions            # notes in the versions bucket
  jot list versions/d-rebase   # notes in versions/d-rebase
  jot list -a                  # include completed tasks`,
	Args: cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		a, err := app.New(app.JotDir())
		if err != nil {
			return err
		}
		defer a.Close()

		var bucket, subBucket string
		if len(args) == 1 {
			parts := strings.SplitN(args[0], "/", 2)
			bucket = parts[0]
			if len(parts) == 2 {
				subBucket = parts[1]
			}
		}

		notes, err := a.Store.List(bucket, subBucket, listLimit, listAll)
		if err != nil {
			return fmt.Errorf("list: %w", err)
		}

		if len(notes) == 0 {
			if bucket != "" {
				fmt.Printf("No notes in %s.\n", args[0])
			} else {
				fmt.Println("No notes yet.")
			}
			return nil
		}

		display.Table(notes)
		return nil
	},
}

func init() {
	listCmd.Flags().IntVarP(&listLimit, "limit", "n", 100, "max notes to show")
	listCmd.Flags().BoolVarP(&listAll, "all", "a", false, "include completed tasks")
	rootCmd.AddCommand(listCmd)
}
