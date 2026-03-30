package note

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

// Note represents a single captured note.
type Note struct {
	ID        int64
	Content   string
	Bucket    string
	SubBucket string
	FilePath  string
	Done      bool
	LinearURL string
	PRURL     string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// frontmatter is the JSON metadata embedded in the markdown file.
type frontmatter struct {
	Bucket    string `json:"bucket"`
	SubBucket string `json:"sub_bucket,omitempty"`
	Created   string `json:"created"`
}

// ToMarkdown formats the note as a markdown file with JSON frontmatter.
func (n *Note) ToMarkdown() string {
	fm := frontmatter{
		Bucket:    n.Bucket,
		SubBucket: n.SubBucket,
		Created:   n.CreatedAt.UTC().Format(time.RFC3339),
	}
	fmJSON, _ := json.Marshal(fm)
	return fmt.Sprintf("<!-- jot: %s -->\n\n%s\n", string(fmJSON), n.Content)
}

// RelativePath returns the path relative to the repo root.
func (n *Note) RelativePath() string {
	ts := n.CreatedAt.UTC().Format("2006-01-02T15-04-05.000Z")
	filename := ts + ".md"
	if n.SubBucket != "" {
		return filepath.Join(n.Bucket, n.SubBucket, filename)
	}
	return filepath.Join(n.Bucket, filename)
}

// FormatLine returns a display string for the note, including links and done status.
func (n *Note) FormatLine() string {
	loc := n.Bucket
	if n.SubBucket != "" {
		loc = n.Bucket + "/" + n.SubBucket
	}
	ts := n.CreatedAt.Local().Format("2006-01-02 15:04")

	status := ""
	if n.Done {
		status = " [done]"
	}

	line := fmt.Sprintf("%s  [%s]%s  %s", ts, loc, status, n.Content)

	var links []string
	if n.LinearURL != "" {
		links = append(links, Hyperlink(n.LinearURL, FormatLinearID(n.LinearURL)))
	}
	if n.PRURL != "" {
		links = append(links, Hyperlink(n.PRURL, FormatPRID(n.PRURL)))
	}
	if len(links) > 0 {
		line += "  " + strings.Join(links, "  ")
	}

	return line
}

// ParseMarkdown extracts note content and metadata from a markdown file.
func ParseMarkdown(data string) (content string, bucket string, subBucket string, created time.Time, err error) {
	const prefix = "<!-- jot: "
	const suffix = " -->"

	lines := strings.SplitN(data, "\n", 3)
	if len(lines) < 1 || !strings.HasPrefix(lines[0], prefix) {
		return data, "", "", time.Time{}, fmt.Errorf("missing jot frontmatter")
	}

	fmStr := strings.TrimPrefix(lines[0], prefix)
	fmStr = strings.TrimSuffix(fmStr, suffix)

	var fm frontmatter
	if err := json.Unmarshal([]byte(fmStr), &fm); err != nil {
		return data, "", "", time.Time{}, fmt.Errorf("invalid frontmatter JSON: %w", err)
	}

	created, err = time.Parse(time.RFC3339, fm.Created)
	if err != nil {
		return data, fm.Bucket, fm.SubBucket, time.Time{}, fmt.Errorf("invalid created time: %w", err)
	}

	// Content is everything after the frontmatter and blank line.
	content = data
	if idx := strings.Index(data, "\n\n"); idx >= 0 {
		content = strings.TrimSpace(data[idx+2:])
	}

	return content, fm.Bucket, fm.SubBucket, created, nil
}

// Hyperlink formats a clickable terminal link using OSC 8.
// Terminals that support it show `text` as clickable; others show just the text.
func Hyperlink(url, text string) string {
	return fmt.Sprintf("\033]8;;%s\033\\%s\033]8;;\033\\", url, text)
}

// FormatLinearID extracts "TEAM-123" from a Linear URL like
// https://linear.app/team/ENG-123 or https://linear.app/team/issue/ENG-123
func FormatLinearID(url string) string {
	parts := strings.Split(strings.TrimRight(url, "/"), "/")
	for i := len(parts) - 1; i >= 0; i-- {
		p := parts[i]
		// Linear ticket IDs match LETTERS-DIGITS pattern.
		if dashIdx := strings.LastIndex(p, "-"); dashIdx > 0 && dashIdx < len(p)-1 {
			prefix := p[:dashIdx]
			suffix := p[dashIdx+1:]
			if isAllLetters(prefix) && isAllDigits(suffix) {
				return strings.ToUpper(prefix) + "-" + suffix
			}
		}
	}
	return url
}

// FormatPRID extracts "org/repo #42" from a GitHub PR URL like
// https://github.com/org/repo/pull/42
func FormatPRID(url string) string {
	// Expected: https://github.com/org/repo/pull/123
	trimmed := strings.TrimPrefix(url, "https://")
	trimmed = strings.TrimPrefix(trimmed, "http://")
	trimmed = strings.TrimRight(trimmed, "/")
	parts := strings.Split(trimmed, "/")
	// github.com/org/repo/pull/123 → 5 parts
	if len(parts) >= 5 && parts[3] == "pull" {
		return parts[1] + "/" + parts[2] + " #" + parts[4]
	}
	return url
}

func isAllLetters(s string) bool {
	for _, r := range s {
		if r < 'A' || (r > 'Z' && r < 'a') || r > 'z' {
			return false
		}
	}
	return len(s) > 0
}

func isAllDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return len(s) > 0
}
