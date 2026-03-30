package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/MattMacGregor/jot/internal/app"
	"github.com/MattMacGregor/jot/internal/display"
	"github.com/spf13/cobra"
)

var (
	bucketFlag string
	linearFlag string
	prFlag     string
)

var rootCmd = &cobra.Command{
	Use:   "jot [text...]",
	Short: "Quick notes from the command line",
	Long:  "Jot captures free-form text, classifies it into buckets, and stores it in a local git repo with SQLite indexing.",
	Args:                  cobra.ArbitraryArgs,
	DisableFlagParsing:    false,
	DisableFlagsInUseLine: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		var text string

		if len(args) == 0 {
			// No args — open editor for multiline note.
			var err error
			text, err = openEditor()
			if err != nil {
				return err
			}
			if text == "" {
				fmt.Println("Empty note, nothing saved.")
				return nil
			}
		} else {
			text = strings.Join(args, " ")
		}

		a, err := app.New(app.JotDir())
		if err != nil {
			return err
		}
		defer a.Close()

		n, err := a.CaptureNote(text, bucketFlag)
		if err != nil {
			return err
		}

		if linearFlag != "" || prFlag != "" {
			n.LinearURL = linearFlag
			n.PRURL = prFlag
			if err := a.Store.SetLinks(n.ID, linearFlag, prFlag); err != nil {
				return err
			}
		}

		display.Single(*n)
		return nil
	},
	SilenceUsage: true,
}

func openEditor() (string, error) {
	editor := os.Getenv("EDITOR")
	if editor == "" {
		editor = "nvim"
	}

	tmp, err := os.CreateTemp("", "jot-*.md")
	if err != nil {
		return "", fmt.Errorf("create temp file: %w", err)
	}
	tmpPath := tmp.Name()
	tmp.Close()
	defer os.Remove(tmpPath)

	cmd := exec.Command(editor, tmpPath)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("editor failed: %w", err)
	}

	data, err := os.ReadFile(tmpPath)
	if err != nil {
		return "", err
	}

	return strings.TrimSpace(string(data)), nil
}

func init() {
	rootCmd.PersistentFlags().StringVar(&bucketFlag, "bucket", "", "override bucket classification")
	rootCmd.Flags().StringVar(&linearFlag, "linear", "", "attach a Linear ticket URL")
	rootCmd.Flags().StringVar(&prFlag, "pr", "", "attach a pull request URL")
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}
