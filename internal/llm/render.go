package llm

import (
	"regexp"
	"strings"
)

const (
	ansiBold      = "\033[1m"
	ansiDim       = "\033[2m"
	ansiItalic    = "\033[3m"
	ansiUnderline = "\033[4m"
	ansiReset     = "\033[0m"
	ansiCyan      = "\033[36m"
)

var (
	reBold       = regexp.MustCompile(`\*\*(.+?)\*\*`)
	reItalic     = regexp.MustCompile(`\*(.+?)\*`)
	reCode       = regexp.MustCompile("`([^`]+)`")
	reHeader     = regexp.MustCompile(`^(#{1,3})\s+(.+)$`)
	reCodeFence  = regexp.MustCompile("^```")
)

// RenderMarkdown converts markdown formatting in text to ANSI escape codes.
func RenderMarkdown(text string) string {
	lines := strings.Split(text, "\n")
	inCodeBlock := false
	var out []string

	for _, line := range lines {
		if reCodeFence.MatchString(strings.TrimSpace(line)) {
			inCodeBlock = !inCodeBlock
			if inCodeBlock {
				out = append(out, ansiDim+ansiCyan)
			} else {
				out = append(out, ansiReset)
			}
			continue
		}

		if inCodeBlock {
			out = append(out, line)
			continue
		}

		line = renderLine(line)
		out = append(out, line)
	}

	// Close unclosed code block.
	if inCodeBlock {
		out = append(out, ansiReset)
	}

	return strings.Join(out, "\n")
}

func renderLine(line string) string {
	trimmed := strings.TrimSpace(line)

	// Headers: # → bold+underline.
	if m := reHeader.FindStringSubmatch(trimmed); m != nil {
		return ansiBold + ansiUnderline + m[2] + ansiReset
	}

	// Inline formatting.
	line = reBold.ReplaceAllString(line, ansiBold+"$1"+ansiReset)
	line = reItalic.ReplaceAllString(line, ansiItalic+"$1"+ansiReset)
	line = reCode.ReplaceAllString(line, ansiDim+ansiCyan+"$1"+ansiReset)

	return line
}
