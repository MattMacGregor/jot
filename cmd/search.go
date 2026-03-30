package cmd

import (
	"fmt"
	"strings"

	"github.com/MattMacGregor/jot/internal/app"
	"github.com/MattMacGregor/jot/internal/display"
	"github.com/spf13/cobra"
)

var searchAll bool

var searchCmd = &cobra.Command{
	Use:     "search <query>",
	Aliases: []string{"s"},
	Short:   "Search notes by content",
	Args:    cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		query := strings.Join(args, " ")

		a, err := app.New(app.JotDir())
		if err != nil {
			return err
		}
		defer a.Close()

		notes, err := a.Store.Search(query, 20, searchAll)
		if err != nil {
			return fmt.Errorf("search: %w", err)
		}

		if len(notes) == 0 {
			fmt.Println("No results found.")
			return nil
		}

		display.Table(notes)
		return nil
	},
}

func init() {
	searchCmd.Flags().BoolVarP(&searchAll, "all", "a", false, "include completed tasks")
	rootCmd.AddCommand(searchCmd)
}
