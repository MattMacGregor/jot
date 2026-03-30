package cmd

import (
	"fmt"
	"os"
	"strings"

	"github.com/MattMacGregor/jot/internal/app"
	"github.com/MattMacGregor/jot/internal/display"
	"github.com/spf13/cobra"
)

var removeCmd = &cobra.Command{
	Use:     "remove <query>",
	Aliases: []string{"r", "rm"},
	Short:   "Search for notes and interactively select which to delete",
	Args:    cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		query := strings.Join(args, " ")

		a, err := app.New(app.JotDir())
		if err != nil {
			return err
		}
		defer a.Close()

		notes, err := a.Store.Search(query, 20, true)
		if err != nil {
			return fmt.Errorf("search: %w", err)
		}

		if len(notes) == 0 {
			fmt.Println("No results found.")
			return nil
		}

		toDelete := selectNotes(notes, "Delete>")
		if len(toDelete) == 0 {
			fmt.Println("Nothing deleted.")
			return nil
		}

		for _, n := range toDelete {
			if err := a.DeleteNote(n); err != nil {
				fmt.Fprintf(os.Stderr, "error deleting note %d: %v\n", n.ID, err)
				continue
			}
			fmt.Printf("%sDeleted:%s ", display.Red, display.Reset)
			display.Single(*n)
		}

		return nil
	},
}

func init() {
	rootCmd.AddCommand(removeCmd)
}
