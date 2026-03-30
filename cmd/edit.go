package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/MattMacGregor/jot/internal/app"
	"github.com/MattMacGregor/jot/internal/display"
	"github.com/MattMacGregor/jot/internal/note"
	"github.com/spf13/cobra"
)

var editCmd = &cobra.Command{
	Use:     "edit [query]",
	Aliases: []string{"e"},
	Short:   "Edit a note in your editor",
	Long: `Search for a note and open it in $EDITOR (default: nvim).
If no query is given, edits the most recently created note.`,
	Args: cobra.ArbitraryArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		a, err := app.New(app.JotDir())
		if err != nil {
			return err
		}
		defer a.Close()

		var notes []note.Note
		if len(args) == 0 {
			recent, err := a.Store.Recent(1, true)
			if err != nil {
				return err
			}
			if len(recent) == 0 {
				fmt.Println("No notes yet.")
				return nil
			}
			notes = recent
		} else {
			query := strings.Join(args, " ")
			results, err := a.Store.Search(query, 20, true)
			if err != nil {
				return fmt.Errorf("search: %w", err)
			}
			if len(results) == 0 {
				fmt.Println("No results found.")
				return nil
			}
			notes = results
		}

		target := selectNote(notes, "Edit>")
		if target == nil {
			fmt.Println("Cancelled.")
			return nil
		}

		// Write content to a temp file.
		tmp, err := os.CreateTemp("", "jot-edit-*.md")
		if err != nil {
			return err
		}
		tmpPath := tmp.Name()
		tmp.WriteString(target.Content)
		tmp.Close()
		defer os.Remove(tmpPath)

		// Open editor.
		editor := os.Getenv("EDITOR")
		if editor == "" {
			editor = "nvim"
		}
		editorCmd := exec.Command(editor, tmpPath)
		editorCmd.Stdin = os.Stdin
		editorCmd.Stdout = os.Stdout
		editorCmd.Stderr = os.Stderr
		if err := editorCmd.Run(); err != nil {
			return fmt.Errorf("editor failed: %w", err)
		}

		// Read back.
		data, err := os.ReadFile(tmpPath)
		if err != nil {
			return err
		}
		newContent := strings.TrimSpace(string(data))

		if newContent == "" {
			fmt.Println("Empty content, note unchanged.")
			return nil
		}
		if newContent == target.Content {
			fmt.Println("No changes.")
			return nil
		}

		// Update the note.
		target.Content = newContent
		md := target.ToMarkdown()
		if err := a.Repo.WriteAndCommit(target.FilePath, []byte(md), "jot: edit "+target.FilePath); err != nil {
			return fmt.Errorf("write: %w", err)
		}
		if err := a.Store.UpdateContent(target.ID, newContent); err != nil {
			return fmt.Errorf("update index: %w", err)
		}

		fmt.Printf("%sEdited:%s ", display.Cyan, display.Reset)
		display.Single(*target)
		return nil
	},
}

func init() {
	rootCmd.AddCommand(editCmd)
}
