package cmd

import (
	"strings"

	"github.com/MattMacGregor/jot/internal/app"
	"github.com/MattMacGregor/jot/internal/llm"
	"github.com/spf13/cobra"
)

var (
	askModel string
	askThink bool
)

var askCmd = &cobra.Command{
	Use:     "ask <question>",
	Aliases: []string{"a", "ai"},
	Short:   "Ask a question about your notes using a local LLM",
	Long: `Query your notes using a local LLM via ollama.
The model explores your notes using tools (search, list, etc.)
to find the answer.

Examples:
  jot ask what version is kenobi on
  jot ask summarize my todos
  jot ask what PRs are open --model mistral
  jot ask --think what is in the versions bucket`,
	Args: cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		question := strings.Join(args, " ")

		a, err := app.New(app.JotDir())
		if err != nil {
			return err
		}
		defer a.Close()

		return llm.Ask(a, askModel, question, askThink)
	},
}

func init() {
	askCmd.Flags().StringVar(&askModel, "model", "", "ollama model to use (default: qwen3:4b)")
	askCmd.Flags().BoolVar(&askThink, "think", false, "show the model's reasoning process")
	rootCmd.AddCommand(askCmd)
}
