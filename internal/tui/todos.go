package tui

import (
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strings"

	"github.com/MattMacGregor/jot/internal/app"
	"github.com/MattMacGregor/jot/internal/note"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

var (
	titleStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("6"))
	countStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))

	selectedStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("0")).
			Background(lipgloss.Color("6")).
			Bold(true)
	doneStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("8")).Strikethrough(true)
	normalStyle = lipgloss.NewStyle()
	bucketStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("4"))
	helpStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	statusStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("3"))
	matchStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("3")).Bold(true) // yellow bold for matches

	previewBorder = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("8")).
			Padding(1)
	previewHeader = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("6"))
	previewMeta   = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	previewLink   = lipgloss.NewStyle().Foreground(lipgloss.Color("5")).Underline(true)

	confirmStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("1")).
			Background(lipgloss.Color("0"))
)

type sortMode int

const (
	sortNewest sortMode = iota
	sortOldest
	sortAlpha
	sortAlphaReverse
	sortModeCount // sentinel for cycling
)

func (s sortMode) String() string {
	switch s {
	case sortNewest:
		return "newest"
	case sortOldest:
		return "oldest"
	case sortAlpha:
		return "A→Z"
	case sortAlphaReverse:
		return "Z→A"
	}
	return ""
}

type model struct {
	app           *app.App
	notes         []note.Note
	allNotes      []note.Note
	cursor        int
	scrollX       int
	showDone      bool
	confirmDelete bool
	searching     bool
	searchQuery   string
	searchCursor  int // cursor position within search input
	sortBy        sortMode
	groupBuckets  bool // group notes by bucket
	status        string
	width         int
	height        int
}

type refreshMsg struct{}

func initialModel(a *app.App) model {
	m := model{app: a, showDone: false, groupBuckets: true, sortBy: sortNewest}
	m.loadNotes()
	return m
}

func (m *model) loadNotes() {
	notes, _ := m.app.Store.List("", "", 500, m.showDone)
	m.allNotes = notes
	m.applyFilter()
}

func (m *model) applyFilter() {
	var notes []note.Note
	if m.searchQuery == "" {
		notes = make([]note.Note, len(m.allNotes))
		copy(notes, m.allNotes)
	} else {
		terms := searchTerms(m.searchQuery)
		for _, n := range m.allNotes {
			text := strings.ToLower(n.Content + " " + n.Bucket + " " + n.SubBucket)
			match := true
			for _, t := range terms {
				if !strings.Contains(text, t) {
					match = false
					break
				}
			}
			if match {
				notes = append(notes, n)
			}
		}
	}

	m.sortNotes(notes)
	m.notes = notes

	if m.cursor >= len(m.notes) {
		m.cursor = max(0, len(m.notes)-1)
	}
}

func (m *model) sortNotes(notes []note.Note) {
	if m.groupBuckets {
		// First, sort within each bucket by the active sort.
		sort.SliceStable(notes, func(i, j int) bool {
			return m.compareFn(notes[i], notes[j])
		})

		// Compute bucket order: rank each bucket by its best (first) note.
		bucketRank := make(map[string]int)
		rank := 0
		for _, n := range notes {
			bp := bucketPath(n)
			if _, seen := bucketRank[bp]; !seen {
				bucketRank[bp] = rank
				rank++
			}
		}

		// Stable sort by bucket rank, preserving within-bucket order.
		sort.SliceStable(notes, func(i, j int) bool {
			bi := bucketPath(notes[i])
			bj := bucketPath(notes[j])
			return bucketRank[bi] < bucketRank[bj]
		})
	} else {
		sort.SliceStable(notes, func(i, j int) bool {
			return m.compareFn(notes[i], notes[j])
		})
	}
}

func (m *model) compareFn(a, b note.Note) bool {
	switch m.sortBy {
	case sortNewest:
		return a.UpdatedAt.After(b.UpdatedAt)
	case sortOldest:
		return a.UpdatedAt.Before(b.UpdatedAt)
	case sortAlpha:
		return strings.ToLower(a.Content) < strings.ToLower(b.Content)
	case sortAlphaReverse:
		return strings.ToLower(a.Content) > strings.ToLower(b.Content)
	}
	return false
}

func searchTerms(query string) []string {
	return strings.Fields(strings.ToLower(query))
}

func (m model) Init() tea.Cmd {
	return nil
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height

	case refreshMsg:
		m.loadNotes()

	case tea.KeyMsg:
		// Up/down always navigate, even in search mode.
		switch msg.String() {
		case "up":
			if m.cursor > 0 {
				m.cursor--
				m.scrollX = 0
			}
			return m, nil
		case "down":
			if m.cursor < len(m.notes)-1 {
				m.cursor++
				m.scrollX = 0
			}
			return m, nil
		}

		// Search input mode.
		if m.searching {
			switch msg.String() {
			case "esc":
				m.searching = false
				m.searchQuery = ""
				m.searchCursor = 0
				m.applyFilter()
			case "enter":
				m.searching = false
			case "backspace":
				if m.searchCursor > 0 {
					m.searchQuery = m.searchQuery[:m.searchCursor-1] + m.searchQuery[m.searchCursor:]
					m.searchCursor--
					m.cursor = 0
					m.scrollX = 0
					m.applyFilter()
				}
			case "left":
				if m.searchCursor > 0 {
					m.searchCursor--
				}
			case "right":
				if m.searchCursor < len(m.searchQuery) {
					m.searchCursor++
				}
			case "ctrl+a":
				m.searchCursor = 0
			case "ctrl+e":
				m.searchCursor = len(m.searchQuery)
			case "ctrl+u":
				m.searchQuery = ""
				m.searchCursor = 0
				m.cursor = 0
				m.scrollX = 0
				m.applyFilter()
			default:
				ch := msg.String()
				if len(ch) == 1 || ch == " " {
					m.searchQuery = m.searchQuery[:m.searchCursor] + ch + m.searchQuery[m.searchCursor:]
					m.searchCursor++
					m.cursor = 0
					m.scrollX = 0
					m.applyFilter()
				}
			}
			return m, nil
		}

		// Delete confirmation.
		if m.confirmDelete {
			switch msg.String() {
			case "y", "Y":
				if len(m.notes) > 0 {
					n := &m.notes[m.cursor]
					m.app.DeleteNote(n)
					m.status = fmt.Sprintf("Deleted: %s", truncate(n.Content, 50))
					m.loadNotes()
				}
				m.confirmDelete = false
			default:
				m.confirmDelete = false
				m.status = "Delete cancelled"
			}
			return m, nil
		}

		// Normal mode.
		switch msg.String() {
		case "q", "esc":
			if m.searchQuery != "" {
				m.searchQuery = ""
				m.searchCursor = 0
				m.applyFilter()
			} else {
				return m, tea.Quit
			}

		case "/":
			m.searching = true
			m.searchCursor = len(m.searchQuery)

		case "g":
			m.cursor = 0
			m.scrollX = 0
		case "G":
			m.cursor = max(0, len(m.notes)-1)
			m.scrollX = 0
		case "ctrl+d":
			m.cursor = min(m.cursor+10, max(0, len(m.notes)-1))
			m.scrollX = 0
		case "ctrl+u":
			m.cursor = max(m.cursor-10, 0)
			m.scrollX = 0

		case "right":
			m.scrollX += 10
		case "left":
			m.scrollX = max(0, m.scrollX-10)

		case "enter", "x":
			if len(m.notes) > 0 {
				n := &m.notes[m.cursor]
				nowDone, err := m.app.Store.ToggleDone(n.ID)
				if err == nil {
					if nowDone {
						m.status = fmt.Sprintf("Completed: %s", truncate(n.Content, 50))
					} else {
						m.status = fmt.Sprintf("Reopened: %s", truncate(n.Content, 50))
					}
					m.loadNotes()
				}
			}

		case "e":
			if len(m.notes) > 0 {
				return m, m.editNote()
			}

		case "d":
			if len(m.notes) > 0 {
				m.confirmDelete = true
				m.status = ""
			}

		case "a":
			m.showDone = !m.showDone
			if m.showDone {
				m.status = "Showing all (including done)"
			} else {
				m.status = "Hiding completed"
			}
			m.loadNotes()

		case "s":
			m.sortBy = (m.sortBy + 1) % sortModeCount
			m.applyFilter()

		case "b":
			m.groupBuckets = !m.groupBuckets
			m.applyFilter()

		case "c":
			if len(m.notes) > 0 {
				n := m.notes[m.cursor]
				cmd := exec.Command("pbcopy")
				cmd.Stdin = strings.NewReader(n.Content)
				if err := cmd.Run(); err == nil {
					m.status = "Copied to clipboard"
				}
			}
		}
	}

	return m, nil
}

func (m model) editNote() tea.Cmd {
	n := &m.notes[m.cursor]
	editor := os.Getenv("EDITOR")
	if editor == "" {
		editor = "nvim"
	}

	tmp, _ := os.CreateTemp("", "jot-edit-*.md")
	tmp.WriteString(n.Content)
	tmpPath := tmp.Name()
	tmp.Close()

	c := exec.Command(editor, tmpPath)
	return tea.ExecProcess(c, func(err error) tea.Msg {
		defer os.Remove(tmpPath)
		if err != nil {
			return refreshMsg{}
		}
		data, _ := os.ReadFile(tmpPath)
		newContent := strings.TrimSpace(string(data))
		if newContent != "" && newContent != n.Content {
			n.Content = newContent
			md := n.ToMarkdown()
			m.app.Repo.WriteAndCommit(n.FilePath, []byte(md), "jot: edit "+n.FilePath)
			m.app.Store.UpdateContent(n.ID, newContent)
		}
		return refreshMsg{}
	})
}

func (m model) View() string {
	if m.width == 0 {
		return "Loading..."
	}

	leftWidth := m.width / 2
	rightWidth := m.width - leftWidth - 1

	leftPane := m.renderList(leftWidth)
	rightPane := m.renderPreview(rightWidth)

	return lipgloss.JoinHorizontal(lipgloss.Top, leftPane, " ", rightPane)
}

func (m model) renderList(width int) string {
	var b strings.Builder
	terms := searchTerms(m.searchQuery)

	// Title.
	label := "Notes"
	if m.showDone {
		label = "Notes (all)"
	}
	b.WriteString(titleStyle.Render(label))
	b.WriteString("  ")
	b.WriteString(countStyle.Render(fmt.Sprintf("%d notes", len(m.notes))))
	// Sort/group indicators.
	groupLabel := "grouped"
	if !m.groupBuckets {
		groupLabel = "ungrouped"
	}
	b.WriteString("  ")
	b.WriteString(countStyle.Render(fmt.Sprintf("[%s · %s]", m.sortBy, groupLabel)))
	if m.searchQuery != "" && !m.searching {
		b.WriteString("  ")
		b.WriteString(statusStyle.Render("filter: " + m.searchQuery))
	}
	b.WriteString("\n")

	// Search bar with cursor.
	if m.searching {
		before := m.searchQuery[:m.searchCursor]
		after := m.searchQuery[m.searchCursor:]
		searchLine := lipgloss.NewStyle().Foreground(lipgloss.Color("3")).Render("/ "+before) +
			lipgloss.NewStyle().Foreground(lipgloss.Color("0")).Background(lipgloss.Color("3")).Render(" ") +
			lipgloss.NewStyle().Foreground(lipgloss.Color("3")).Render(after)
		if m.searchCursor < len(m.searchQuery) {
			// Show cursor on the character.
			searchLine = lipgloss.NewStyle().Foreground(lipgloss.Color("3")).Render("/ "+before) +
				lipgloss.NewStyle().Foreground(lipgloss.Color("0")).Background(lipgloss.Color("3")).Render(string(m.searchQuery[m.searchCursor])) +
				lipgloss.NewStyle().Foreground(lipgloss.Color("3")).Render(after[1:])
		}
		b.WriteString(searchLine)
		b.WriteString("\n")
	} else {
		b.WriteString("\n")
	}

	if len(m.notes) == 0 {
		b.WriteString("  No notes.\n")
	}

	listHeight := m.height - 7
	if listHeight < 5 {
		listHeight = 20
	}

	start := 0
	if m.cursor >= start+listHeight {
		start = m.cursor - listHeight + 1
	}
	end := start + listHeight
	if end > len(m.notes) {
		end = len(m.notes)
	}

	maxBucket := 0
	for i := start; i < end; i++ {
		l := len(bucketPath(m.notes[i]))
		if l > maxBucket {
			maxBucket = l
		}
	}

	contentWidth := width - maxBucket - 8
	if contentWidth < 20 {
		contentWidth = 20
	}

	for i := start; i < end; i++ {
		n := m.notes[i]
		cursor := "  "
		if i == m.cursor {
			cursor = "▸ "
		}

		loc := bucketPath(n)
		paddedLoc := loc + strings.Repeat(" ", maxBucket-len(loc))
		content := truncate(strings.ReplaceAll(n.Content, "\n", " ↵ "), contentWidth)

		check := "○"
		if n.Done {
			check = "●"
		}

		if i == m.cursor {
			line := fmt.Sprintf("%s%s %s  %s", cursor, check, paddedLoc, content)
			b.WriteString(selectedStyle.Render(truncate(line, width)))
		} else {
			style := normalStyle
			if n.Done {
				style = doneStyle
			}
			// Highlight matching terms in content.
			highlighted := highlightTerms(content, terms, style, matchStyle)
			line := fmt.Sprintf("%s%s %s  %s", cursor, check, bucketStyle.Render(paddedLoc), highlighted)
			b.WriteString(line)
		}
		b.WriteString("\n")
	}

	rendered := end - start
	for rendered < listHeight {
		b.WriteString("\n")
		rendered++
	}

	if m.confirmDelete {
		b.WriteString(confirmStyle.Render(" Delete this note? (y/n) "))
	} else if m.status != "" {
		b.WriteString(statusStyle.Render(m.status))
	}
	b.WriteString("\n")

	help := "↑↓:nav  x:toggle  e:edit  d:del  c:copy  a:done  s:sort  b:group  /:search  q:quit"
	b.WriteString(helpStyle.Render(help))

	return b.String()
}

func (m model) renderPreview(width int) string {
	if len(m.notes) == 0 {
		return previewBorder.Width(width - 2).Height(m.height - 4).Render("No note selected")
	}

	n := m.notes[m.cursor]
	boxWidth := width - 2
	innerWidth := boxWidth - 2
	if innerWidth < 10 {
		innerWidth = 10
	}
	innerHeight := m.height - 6
	if innerHeight < 5 {
		innerHeight = 10
	}

	terms := searchTerms(m.searchQuery)
	var preview strings.Builder

	// Header.
	loc := bucketPath(n)
	ts := n.CreatedAt.Local().Format("2006-01-02 15:04")
	left := previewHeader.Render(loc) + "  " + previewMeta.Render(ts)
	if n.Done {
		left += "  " + lipgloss.NewStyle().Foreground(lipgloss.Color("2")).Render("● done")
	}
	if m.scrollX > 0 {
		scrollLabel := previewMeta.Render(fmt.Sprintf("← %d", m.scrollX))
		leftLen := lipgloss.Width(left)
		scrollLen := lipgloss.Width(scrollLabel)
		gap := innerWidth - leftLen - scrollLen
		if gap < 1 {
			gap = 1
		}
		left += strings.Repeat(" ", gap) + scrollLabel
	}
	preview.WriteString(left)
	preview.WriteString("\n")

	// Links.
	if n.LinearURL != "" {
		preview.WriteString(previewMeta.Render("Linear: "))
		preview.WriteString(previewLink.Render(note.FormatLinearID(n.LinearURL)))
		preview.WriteString(previewMeta.Render("  " + n.LinearURL))
		preview.WriteString("\n")
	}
	if n.PRURL != "" {
		preview.WriteString(previewMeta.Render("PR: "))
		preview.WriteString(previewLink.Render(note.FormatPRID(n.PRURL)))
		preview.WriteString(previewMeta.Render("  " + n.PRURL))
		preview.WriteString("\n")
	}

	preview.WriteString(previewMeta.Render(strings.Repeat("─", innerWidth)))
	preview.WriteString("\n")

	// Content with highlight and horizontal scroll.
	lines := strings.Split(n.Content, "\n")
	lineCount := 0
	maxLines := innerHeight - 5
	for _, line := range lines {
		if lineCount >= maxLines {
			preview.WriteString(previewMeta.Render("..."))
			break
		}
		displayed := line
		if m.scrollX > 0 {
			if m.scrollX < len(displayed) {
				displayed = displayed[m.scrollX:]
			} else {
				displayed = ""
			}
		}
		// Highlight matching terms.
		if len(terms) > 0 && displayed != "" {
			preview.WriteString(highlightTerms(displayed, terms, normalStyle, matchStyle))
		} else {
			preview.WriteString(displayed)
		}
		preview.WriteString("\n")
		lineCount++
	}

	return previewBorder.
		Width(boxWidth).
		Height(innerHeight).
		Render(preview.String())
}

// highlightTerms returns text with matching search terms colored.
// It does case-insensitive matching and preserves original casing.
func highlightTerms(text string, terms []string, base lipgloss.Style, highlight lipgloss.Style) string {
	if len(terms) == 0 {
		return base.Render(text)
	}

	lower := strings.ToLower(text)
	// Mark which characters are part of a match.
	matched := make([]bool, len(text))
	for _, term := range terms {
		start := 0
		for {
			idx := strings.Index(lower[start:], term)
			if idx < 0 {
				break
			}
			for i := start + idx; i < start+idx+len(term) && i < len(text); i++ {
				matched[i] = true
			}
			start += idx + len(term)
		}
	}

	// Build output with runs of matched/unmatched text.
	var result strings.Builder
	inMatch := false
	runStart := 0
	for i := 0; i <= len(text); i++ {
		current := i < len(text) && matched[i]
		if i == len(text) || current != inMatch {
			run := text[runStart:i]
			if run != "" {
				if inMatch {
					result.WriteString(highlight.Render(run))
				} else {
					result.WriteString(base.Render(run))
				}
			}
			runStart = i
			inMatch = current
		}
	}

	return result.String()
}

func bucketPath(n note.Note) string {
	if n.SubBucket != "" {
		return n.Bucket + "/" + n.SubBucket
	}
	return n.Bucket
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	if n <= 1 {
		return "…"
	}
	return s[:n-1] + "…"
}

// RunTodos starts the todo TUI.
func RunTodos(a *app.App) error {
	p := tea.NewProgram(initialModel(a), tea.WithAltScreen())
	_, err := p.Run()
	return err
}
