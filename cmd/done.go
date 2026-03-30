package cmd

import (
	"fmt"
	"os"
	"strings"

	"github.com/MattMacGregor/jot/internal/app"
	"github.com/MattMacGregor/jot/internal/display"
	"github.com/spf13/cobra"
)

var doneCmd = &cobra.Command{
	Use:     "done <query>",
	Aliases: []string{"d"},
	Short:   "Mark a task as complete",
	Args:    cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		query := strings.Join(args, " ")

		a, err := app.New(app.JotDir())
		if err != nil {
			return err
		}
		defer a.Close()

		notes, err := a.Store.Search(query, 20, false)
		if err != nil {
			return fmt.Errorf("search: %w", err)
		}

		if len(notes) == 0 {
			fmt.Println("No results found.")
			return nil
		}

		toComplete := selectNotes(notes, "Complete>")
		if len(toComplete) == 0 {
			fmt.Println("Cancelled.")
			return nil
		}

		for _, n := range toComplete {
			if err := a.Store.MarkDone(n.ID); err != nil {
				fmt.Fprintf(os.Stderr, "error completing note %d: %v\n", n.ID, err)
				continue
			}
			n.Done = true
			fmt.Printf("%sDone:%s ", display.Green, display.Reset)
			display.Single(*n)
		}

		return nil
	},
}

func init() {
	rootCmd.AddCommand(doneCmd)
}
