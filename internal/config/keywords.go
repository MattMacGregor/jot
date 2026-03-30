package config

import (
	"strings"
	"unicode"
)

var stopWords = map[string]bool{
	"a": true, "an": true, "and": true, "are": true, "as": true, "at": true,
	"be": true, "by": true, "for": true, "from": true, "has": true, "he": true,
	"in": true, "is": true, "it": true, "its": true, "of": true, "on": true,
	"or": true, "that": true, "the": true, "to": true, "was": true, "were": true,
	"will": true, "with": true, "this": true, "but": true, "they": true,
	"have": true, "had": true, "not": true, "what": true, "all": true,
	"can": true, "her": true, "do": true, "if": true, "my": true, "no": true,
	"so": true, "up": true, "other": true, "about": true, "out": true,
	"into": true, "than": true, "then": true, "these": true, "those": true,
	"during": true, "before": true, "after": true, "between": true,
	"don't": true, "fit": true, "things": true, "follow": true,
	"uncategorized": true, "don": true, "t": true,
}

// GenerateKeywords extracts keywords from a bucket name and description.
// Returns deduped, lowercased keywords with stop words removed.
func GenerateKeywords(name, description string) []string {
	seen := make(map[string]bool)
	var keywords []string

	add := func(kw string) {
		kw = strings.ToLower(kw)
		if kw == "" || len(kw) < 2 || stopWords[kw] || seen[kw] {
			return
		}
		seen[kw] = true
		keywords = append(keywords, kw)
	}

	// Add the name itself and variants.
	add(name)
	if strings.Contains(name, "-") {
		// "d-rebase" → also add "d rebase" and "drebase"
		add(strings.ReplaceAll(name, "-", " "))
		add(strings.ReplaceAll(name, "-", ""))
	}

	// Extract words from name.
	for _, w := range splitWords(name) {
		add(w)
	}

	// Extract words from description.
	for _, w := range splitWords(description) {
		add(w)
	}

	return keywords
}

func splitWords(text string) []string {
	// Split on whitespace, hyphens, and punctuation.
	return strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return unicode.IsSpace(r) || r == ',' || r == '.' || r == ';' || r == ':'
	})
}
