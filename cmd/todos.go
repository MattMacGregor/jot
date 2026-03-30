package cmd

import (
	"github.com/MattMacGregor/jot/internal/app"
	"github.com/MattMacGregor/jot/internal/tui"
	"github.com/spf13/cobra"
)

var todosCmd = &cobra.Command{
	Use:     "todos",
	Aliases: []string{"t"},
	Short:   "Interactive todo list TUI",
	Long: `Opens an interactive terminal UI for managing tasks.

Keybindings:
  j/k, arrows    Navigate
  g/G            Jump to top/bottom
  ctrl+d/ctrl+u  Half-page scroll
  enter, x       Mark task as done
  e              Edit in $EDITOR
  d              Delete
  c              Copy to clipboard
  a              Toggle showing completed tasks
  q, esc         Quit`,
	RunE: func(cmd *cobra.Command, args []string) error {
		a, err := app.New(app.JotDir())
		if err != nil {
			return err
		}
		defer a.Close()

		return tui.RunTodos(a)
	},
}

func init() {
	rootCmd.AddCommand(todosCmd)
}
