package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"github.com/MattMacGregor/jot/internal/note"
)

// selectNote opens fzf to let the user pick one note from the list.
// Returns nil if the user cancels (esc).
func selectNote(notes []note.Note, prompt string) *note.Note {
	if len(notes) == 0 {
		return nil
	}
	if len(notes) == 1 {
		return &notes[0]
	}

	n, _ := selectNotesFzf(notes, prompt, false)
	if len(n) == 0 {
		return nil
	}
	return n[0]
}

// selectNotes opens fzf to let the user pick one or more notes.
// If multi is true, allows multi-select with tab.
func selectNotes(notes []note.Note, prompt string) []*note.Note {
	if len(notes) == 0 {
		return nil
	}
	result, _ := selectNotesFzf(notes, prompt, true)
	return result
}

func selectNotesFzf(notes []note.Note, prompt string, multi bool) ([]*note.Note, error) {
	// Check if fzf is available, fall back to simple prompt if not.
	if _, err := exec.LookPath("fzf"); err != nil {
		return selectNotesFallback(notes, prompt, multi)
	}

	var buf strings.Builder
	for i, n := range notes {
		loc := n.Bucket
		if n.SubBucket != "" {
			loc = n.Bucket + "/" + n.SubBucket
		}
		ts := n.CreatedAt.Local().Format("2006-01-02 15:04")
		status := ""
		if n.Done {
			status = " [done]"
		}
		links := ""
		if n.LinearURL != "" {
			links += "  " + note.FormatLinearID(n.LinearURL)
		}
		if n.PRURL != "" {
			links += "  " + note.FormatPRID(n.PRURL)
		}
		content := strings.ReplaceAll(n.Content, "\n", " ↵ ")
		buf.WriteString(fmt.Sprintf("%d\t[%s]%s  %s  %s%s", i, loc, status, ts, content, links))
		buf.WriteByte(0)
	}

	args := []string{
		"--read0",
		"--print0",
		"--height=40%",
		"--layout=reverse",
		"--border",
		"--prompt=" + prompt + " ",
		"--delimiter=\t",
		"--with-nth=2..",
	}
	if multi {
		args = append(args, "--multi", "--header=tab: select multiple | enter: confirm | esc: cancel")
	} else {
		args = append(args, "--header=enter: select | esc: cancel")
	}

	fzf := exec.Command("fzf", args...)
	fzf.Stdin = strings.NewReader(buf.String())
	fzf.Stderr = os.Stderr

	out, err := fzf.Output()
	if err != nil {
		return nil, nil // user cancelled
	}

	var result []*note.Note
	entries := strings.Split(strings.TrimRight(string(out), "\x00"), "\x00")
	for _, entry := range entries {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		idxStr, _, _ := strings.Cut(entry, "\t")
		idx, err := strconv.Atoi(idxStr)
		if err != nil || idx < 0 || idx >= len(notes) {
			continue
		}
		result = append(result, &notes[idx])
	}
	return result, nil
}

// selectNotesFallback is a simple numbered prompt for when fzf isn't installed.
func selectNotesFallback(notes []note.Note, prompt string, multi bool) ([]*note.Note, error) {
	for i, n := range notes {
		loc := n.Bucket
		if n.SubBucket != "" {
			loc = n.Bucket + "/" + n.SubBucket
		}
		ts := n.CreatedAt.Local().Format("2006-01-02 15:04")
		content := strings.ReplaceAll(n.Content, "\n", " ↵ ")
		fmt.Printf("  %d) [%s]  %s  %s\n", i+1, loc, ts, content)
	}

	fmt.Printf("\n%s [1]: ", prompt)
	var input string
	fmt.Scanln(&input)
	input = strings.TrimSpace(input)
	if input == "" {
		input = "1"
	}

	var result []*note.Note
	for _, tok := range strings.Fields(input) {
		idx, err := strconv.Atoi(tok)
		if err != nil || idx < 1 || idx > len(notes) {
			continue
		}
		result = append(result, &notes[idx-1])
		if !multi {
			break
		}
	}
	return result, nil
}
