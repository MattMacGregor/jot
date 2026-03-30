package display

import (
	"fmt"
	"strings"

	"github.com/MattMacGregor/jot/internal/note"
)

// ANSI color codes.
const (
	Reset   = "\033[0m"
	Dim     = "\033[2m"
	Bold    = "\033[1m"
	Cyan    = "\033[36m"
	Green   = "\033[32m"
	Yellow  = "\033[33m"
	Magenta = "\033[35m"
	Red     = "\033[31m"
	Strike  = "\033[9m"
)

// columns holds precomputed widths for alignment.
type columns struct {
	bucket  int
	content int
	linear  int
	pr      int
}

func computeColumns(notes []note.Note) columns {
	var c columns
	for _, n := range notes {
		if w := len(bucketPath(n)); w > c.bucket {
			c.bucket = w
		}
		if w := len(n.Content); w > c.content {
			c.content = w
		}
		if n.LinearURL != "" {
			if w := len(note.FormatLinearID(n.LinearURL)); w > c.linear {
				c.linear = w
			}
		}
		if n.PRURL != "" {
			if w := len(note.FormatPRID(n.PRURL)); w > c.pr {
				c.pr = w
			}
		}
	}
	return c
}

// Table prints notes in an aligned, colorized table.
func Table(notes []note.Note) {
	if len(notes) == 0 {
		return
	}
	cols := computeColumns(notes)
	for _, n := range notes {
		printRow(n, cols)
	}
}

// Numbered prints notes in a numbered list for interactive selection.
func Numbered(notes []note.Note) {
	if len(notes) == 0 {
		return
	}
	cols := computeColumns(notes)
	width := numWidth(len(notes))
	for i, n := range notes {
		fmt.Printf("  %s%*d)%s ", Dim, width, i+1, Reset)
		printRow(n, cols)
	}
}

// Single prints a single note inline (for capture confirmation, done, etc).
func Single(n note.Note) {
	cols := computeColumns([]note.Note{n})
	printRow(n, cols)
}

func printRow(n note.Note, cols columns) {
	ts := Dim + n.CreatedAt.Local().Format("2006-01-02 15:04") + Reset

	loc := bucketPath(n)
	locColor := Cyan
	if n.Done {
		locColor = Green
	}
	locStr := locColor + pad(loc, cols.bucket) + Reset

	content := n.Content
	if n.Done {
		content = Strike + Dim + content + Reset
	}

	status := ""
	if n.Done {
		status = Green + " done" + Reset
	}

	// Build the line with aligned columns.
	line := fmt.Sprintf("  %s  %s%s  %s", ts, locStr, status, content)

	// Pad content column if there are link columns to align.
	if cols.linear > 0 || cols.pr > 0 {
		contentPad := cols.content - len(n.Content)
		if contentPad > 0 {
			line += strings.Repeat(" ", contentPad)
		}
	}

	if cols.linear > 0 {
		if n.LinearURL != "" {
			label := note.FormatLinearID(n.LinearURL)
			padded := note.Hyperlink(n.LinearURL, label) + strings.Repeat(" ", cols.linear-len(label))
			line += "  " + Magenta + padded + Reset
		} else {
			line += "  " + strings.Repeat(" ", cols.linear)
		}
	}

	if cols.pr > 0 {
		if n.PRURL != "" {
			label := note.FormatPRID(n.PRURL)
			padded := note.Hyperlink(n.PRURL, label) + strings.Repeat(" ", cols.pr-len(label))
			line += "  " + Yellow + padded + Reset
		} else {
			line += "  " + strings.Repeat(" ", cols.pr)
		}
	}

	fmt.Println(line)
}

func bucketPath(n note.Note) string {
	if n.SubBucket != "" {
		return n.Bucket + "/" + n.SubBucket
	}
	return n.Bucket
}

func pad(s string, width int) string {
	if len(s) >= width {
		return s
	}
	return s + strings.Repeat(" ", width-len(s))
}

func numWidth(n int) int {
	w := 1
	for n >= 10 {
		w++
		n /= 10
	}
	return w
}
