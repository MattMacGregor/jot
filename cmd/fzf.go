package cmd

import (
	"fmt"
	"os/exec"
	"strings"

	"github.com/MattMacGregor/jot/internal/app"
	"github.com/MattMacGregor/jot/internal/note"
	"github.com/spf13/cobra"
)

var fzfAll bool

var fzfCmd = &cobra.Command{
	Use:     "fzf [query...]",
	Aliases: []string{"f"},
	Short:   "Interactive fuzzy search — select a note to copy to clipboard",
	Long: `Opens an interactive fzf search over notes.
If a query is provided, results are pre-filtered by search.
Select a note and press enter to copy its content to the clipboard.

Examples:
  jot fzf                     # all notes
  jot fzf anakin               # search for anakin, browse results in fzf
  jot fzf anakin versions      # search results for fzf
  jot fzf -a kenobi            # include completed tasks`,
	Args: cobra.ArbitraryArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		if _, err := exec.LookPath("fzf"); err != nil {
			return fmt.Errorf("fzf not found — install it: brew install fzf")
		}

		a, err := app.New(app.JotDir())
		if err != nil {
			return err
		}
		defer a.Close()

		var notes []note.Note
		if len(args) > 0 {
			query := strings.Join(args, " ")
			notes, err = a.Store.Search(query, 200, fzfAll)
		} else {
			notes, err = a.Store.List("", "", 1000, fzfAll)
		}
		if err != nil {
			return err
		}
		if len(notes) == 0 {
			fmt.Println("No notes found.")
			return nil
		}

		n := selectNote(notes, "jot>")
		if n == nil {
			return nil
		}

		if err := copyToClipboard(n.Content); err != nil {
			return fmt.Errorf("clipboard: %w", err)
		}

		fmt.Printf("Copied: %s\n", n.Content)
		return nil
	},
}

func init() {
	fzfCmd.Flags().BoolVarP(&fzfAll, "all", "a", false, "include completed tasks")
	rootCmd.AddCommand(fzfCmd)
}
