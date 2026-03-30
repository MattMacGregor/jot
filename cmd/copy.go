package cmd

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"github.com/MattMacGregor/jot/internal/app"
	"github.com/spf13/cobra"
)

var copyCmd = &cobra.Command{
	Use:     "copy <query>",
	Aliases: []string{"c", "cp"},
	Short:   "Search notes and copy content to clipboard",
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

		n := selectNote(notes, "Copy>")
		if n == nil {
			fmt.Println("Cancelled.")
			return nil
		}

		// Display note content with line numbers.
		lines := strings.Split(n.Content, "\n")
		fmt.Println()
		for i, line := range lines {
			fmt.Printf("  %d) %s\n", i+1, line)
		}

		fmt.Print("\nLines to copy (e.g. 2-5, 1 3, or 'all') [all]: ")
		reader := bufio.NewReader(os.Stdin)
		input, err := reader.ReadString('\n')
		if err != nil {
			return err
		}
		input = strings.TrimSpace(input)

		var toCopy string
		if input == "" || strings.ToLower(input) == "all" {
			toCopy = n.Content
		} else {
			selected, err := parseLineSelection(input, lines)
			if err != nil {
				return err
			}
			toCopy = strings.Join(selected, "\n")
		}

		if err := copyToClipboard(toCopy); err != nil {
			return fmt.Errorf("clipboard: %w", err)
		}

		lineCount := strings.Count(toCopy, "\n") + 1
		if lineCount == 1 {
			fmt.Println("Copied to clipboard.")
		} else {
			fmt.Printf("Copied %d lines to clipboard.\n", lineCount)
		}
		return nil
	},
}

func parseLineSelection(input string, lines []string) ([]string, error) {
	var selected []string
	for _, tok := range strings.Fields(input) {
		if strings.Contains(tok, "-") {
			parts := strings.SplitN(tok, "-", 2)
			start, err := strconv.Atoi(parts[0])
			if err != nil {
				return nil, fmt.Errorf("invalid range: %s", tok)
			}
			end, err := strconv.Atoi(parts[1])
			if err != nil {
				return nil, fmt.Errorf("invalid range: %s", tok)
			}
			if start < 1 || end > len(lines) || start > end {
				return nil, fmt.Errorf("range out of bounds: %s", tok)
			}
			for i := start; i <= end; i++ {
				selected = append(selected, lines[i-1])
			}
		} else {
			idx, err := strconv.Atoi(tok)
			if err != nil || idx < 1 || idx > len(lines) {
				return nil, fmt.Errorf("invalid line number: %s", tok)
			}
			selected = append(selected, lines[idx-1])
		}
	}
	return selected, nil
}

func copyToClipboard(text string) error {
	cmd := exec.Command("pbcopy")
	cmd.Stdin = strings.NewReader(text)
	return cmd.Run()
}

func init() {
	rootCmd.AddCommand(copyCmd)
}
