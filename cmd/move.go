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

var moveCmd = &cobra.Command{
	Use:     "move [query]",
	Aliases: []string{"m", "mv"},
	Short:   "Move a note to a different bucket",
	Long: `Search for a note and move it to a different bucket.
If no query is given, moves the most recently created note.

Examples:
  jot move kenobi              # search, pick, then pick destination
  jot move                     # move the latest note`,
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

		target := selectNote(notes, "Move>")
		if target == nil {
			fmt.Println("Cancelled.")
			return nil
		}

		loc := target.Bucket
		if target.SubBucket != "" {
			loc = target.Bucket + "/" + target.SubBucket
		}

		// Build destination list.
		var destinations []string
		for _, b := range a.Config.Buckets {
			destinations = append(destinations, b.Name)
			for _, sb := range b.SubBuckets {
				destinations = append(destinations, b.Name+"/"+sb.Name)
			}
		}

		// Pick destination via fzf.
		dest, err := selectBucket(destinations, "Move to>")
		if err != nil || dest == "" {
			fmt.Println("Cancelled.")
			return nil
		}

		parts := strings.SplitN(dest, "/", 2)
		destBucket := parts[0]
		destSubBucket := ""
		if len(parts) == 2 {
			destSubBucket = parts[1]
		}

		// Validate.
		b := a.Config.FindBucket(destBucket)
		if b == nil {
			return fmt.Errorf("bucket %q not found", destBucket)
		}
		if destSubBucket != "" {
			found := false
			for _, sb := range b.SubBuckets {
				if sb.Name == destSubBucket {
					found = true
					break
				}
			}
			if !found {
				return fmt.Errorf("sub-bucket %q not found in %q", destSubBucket, destBucket)
			}
		}

		if err := a.MoveNote(target, destBucket, destSubBucket); err != nil {
			return err
		}

		newLoc := dest
		fmt.Printf("%sMoved:%s %s → %s\n", display.Green, display.Reset, loc, newLoc)
		display.Single(*target)
		return nil
	},
}

func selectBucket(destinations []string, prompt string) (string, error) {
	if _, err := exec.LookPath("fzf"); err != nil {
		// Fallback: numbered list.
		for i, d := range destinations {
			fmt.Printf("  %d) %s\n", i+1, d)
		}
		fmt.Printf("\n%s: ", prompt)
		var input string
		fmt.Scanln(&input)
		input = strings.TrimSpace(input)
		if input == "" {
			return "", nil
		}
		return input, nil
	}

	input := strings.Join(destinations, "\n")
	fzf := exec.Command("fzf",
		"--height=40%",
		"--layout=reverse",
		"--border",
		"--prompt="+prompt+" ",
		"--header=enter: select | esc: cancel",
	)
	fzf.Stdin = strings.NewReader(input)
	fzf.Stderr = os.Stderr

	out, err := fzf.Output()
	if err != nil {
		return "", nil
	}
	return strings.TrimSpace(string(out)), nil
}

func init() {
	rootCmd.AddCommand(moveCmd)
}
