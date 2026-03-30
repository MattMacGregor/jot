package classifier

import (
	"strings"
	"unicode"

	"github.com/MattMacGregor/jot/internal/config"
)

// Result holds the classification output.
type Result struct {
	Bucket    string
	SubBucket string
	Cleaned   string // input with matched keywords removed
}

// Classify determines the best bucket and sub-bucket for the given text.
func Classify(text string, buckets []config.Bucket) Result {
	tokens := tokenize(text)
	bigrams := makeBigrams(tokens)

	bestBucket := ""
	bestScore := 0

	// If the first word exactly matches a bucket name, give it a heavy bonus.
	// This lets users type "todo fix the thing" and reliably hit the todo bucket.
	firstWordBonus := 10

	for _, b := range buckets {
		if len(b.Keywords) == 0 {
			continue
		}
		score := scoreKeywords(tokens, bigrams, b.Keywords)
		if len(tokens) > 0 && tokens[0] == strings.ToLower(b.Name) {
			score += firstWordBonus
		}
		if score > bestScore {
			bestScore = score
			bestBucket = b.Name
		}
	}

	if bestBucket == "" {
		return Result{Bucket: "inbox", Cleaned: text}
	}

	// Find sub-bucket within winning bucket.
	var bucket *config.Bucket
	for i := range buckets {
		if buckets[i].Name == bestBucket {
			bucket = &buckets[i]
			break
		}
	}

	bestSub := ""
	bestSubScore := 0
	if bucket != nil {
		for _, sb := range bucket.SubBuckets {
			score := scoreKeywords(tokens, bigrams, sb.Keywords)
			if score > bestSubScore {
				bestSubScore = score
				bestSub = sb.Name
			}
		}
	}

	// Strip matched keywords from text.
	cleaned := stripKeywords(text, bucket, bestSub)

	return Result{
		Bucket:    bestBucket,
		SubBucket: bestSub,
		Cleaned:   cleaned,
	}
}

// tokenize splits text into lowercase tokens, stripping punctuation.
func tokenize(text string) []string {
	words := strings.Fields(text)
	tokens := make([]string, 0, len(words))
	for _, w := range words {
		t := strings.TrimFunc(strings.ToLower(w), func(r rune) bool {
			return unicode.IsPunct(r)
		})
		if t != "" {
			tokens = append(tokens, t)
		}
	}
	return tokens
}

// makeBigrams creates space-joined pairs of adjacent tokens.
func makeBigrams(tokens []string) []string {
	if len(tokens) < 2 {
		return nil
	}
	bigrams := make([]string, 0, len(tokens)-1)
	for i := 0; i < len(tokens)-1; i++ {
		bigrams = append(bigrams, tokens[i]+" "+tokens[i+1])
	}
	return bigrams
}

// scoreKeywords returns a score for how well tokens match the keywords.
func scoreKeywords(tokens, bigrams, keywords []string) int {
	score := 0
	for _, kw := range keywords {
		kwLower := strings.ToLower(kw)
		// Check multi-word / hyphenated keywords.
		if strings.Contains(kwLower, " ") || strings.Contains(kwLower, "-") {
			kwNorm := strings.ReplaceAll(kwLower, "-", " ")
			// Check bigrams (e.g. "d rebase" as two separate tokens).
			for _, bg := range bigrams {
				if bg == kwNorm {
					score += 2
				}
			}
			// Also check single tokens that match the hyphenated form directly
			// (e.g. "d-rebase" as one token).
			for _, t := range tokens {
				tNorm := strings.ReplaceAll(t, "-", " ")
				if t == kwLower || tNorm == kwNorm {
					score += 2
				}
			}
			continue
		}
		// Check unigrams.
		for _, t := range tokens {
			if t == kwLower {
				score += 2
			} else if len(t) >= 3 && len(kwLower) >= 3 && (strings.Contains(t, kwLower) || strings.Contains(kwLower, t)) {
				score += 1
			}
		}
	}
	return score
}

// stripKeywords removes bucket and sub-bucket keywords from the text.
// Only removes whole-word matches to preserve content like "iv10.1.2-dev-test"
// when "iv10" is a keyword.
func stripKeywords(text string, bucket *config.Bucket, subBucket string) string {
	if bucket == nil {
		return text
	}

	allKeywords := make([]string, 0, len(bucket.Keywords))
	allKeywords = append(allKeywords, bucket.Keywords...)

	for _, sb := range bucket.SubBuckets {
		if sb.Name == subBucket {
			allKeywords = append(allKeywords, sb.Keywords...)
			break
		}
	}

	// Build a set of keyword phrases (lowered) to remove.
	kwSet := make(map[string]bool, len(allKeywords))
	for _, kw := range allKeywords {
		kwSet[strings.ToLower(kw)] = true
	}

	// Process word-by-word, removing tokens that exactly match a keyword.
	// Multi-word keywords (like "d rebase") are handled by checking bigrams.
	words := strings.Fields(text)
	var result []string
	skip := false
	for i, w := range words {
		if skip {
			skip = false
			continue
		}
		wLower := strings.TrimFunc(strings.ToLower(w), func(r rune) bool {
			return unicode.IsPunct(r)
		})

		// Check if this word + next word form a multi-word keyword.
		if i+1 < len(words) {
			nextLower := strings.TrimFunc(strings.ToLower(words[i+1]), func(r rune) bool {
				return unicode.IsPunct(r)
			})
			bigram := wLower + " " + nextLower
			if kwSet[bigram] {
				skip = true
				continue
			}
		}

		// Check single-word keyword (exact match only).
		if kwSet[wLower] {
			continue
		}
		result = append(result, w)
	}

	return strings.Join(result, " ")
}
