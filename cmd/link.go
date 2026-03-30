package cmd

import (
	"fmt"
	"strings"

	"github.com/MattMacGregor/jot/internal/app"
	"github.com/MattMacGregor/jot/internal/display"
	"github.com/spf13/cobra"
)

var (
	linkLinear string
	linkPR     string
)

var linkCmd = &cobra.Command{
	Use:     "link <query>",
	Aliases: []string{"ln"},
	Short:   "Attach a Linear ticket or PR URL to an existing note",
	Long: `Search for a note and attach links to it.

Examples:
  jot link kenobi --linear https://linear.app/team/ENG-123
  jot link kenobi --pr https://github.com/org/repo/pull/42`,
	Args: cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if linkLinear == "" && linkPR == "" {
			return fmt.Errorf("provide --linear and/or --pr")
		}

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

		n := selectNote(notes, "Link>")
		if n == nil {
			fmt.Println("Cancelled.")
			return nil
		}

		if err := a.Store.SetLinks(n.ID, linkLinear, linkPR); err != nil {
			return err
		}

		if linkLinear != "" {
			n.LinearURL = linkLinear
		}
		if linkPR != "" {
			n.PRURL = linkPR
		}
		fmt.Printf("%sLinked:%s ", display.Magenta, display.Reset)
		display.Single(*n)
		return nil
	},
}

func init() {
	linkCmd.Flags().StringVar(&linkLinear, "linear", "", "Linear ticket URL")
	linkCmd.Flags().StringVar(&linkPR, "pr", "", "pull request URL")
	rootCmd.AddCommand(linkCmd)
}
