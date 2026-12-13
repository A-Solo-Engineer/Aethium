// Package diagnostics turns raw Aethium errors into developer-facing messages:
// a source snippet with a caret under the offending column, "did you mean"
// suggestions for misspelled names, and full stack traces.
package diagnostics

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// posPattern matches the "<file>:<line>:<col>:" prefix the lexer and parser
// emit, e.g. "/tmp/a.aeth:3:1: no prefix parse function".
var posPattern = regexp.MustCompile(`:(\d+):(\d+):`)

// Position is a 1-based source location.
type Position struct {
	Line   int
	Column int
}

// ExtractPosition pulls a line/column out of an error message.
func ExtractPosition(msg string) (Position, bool) {
	m := posPattern.FindStringSubmatch(msg)
	if m == nil {
		return Position{}, false
	}
	line, err1 := strconv.Atoi(m[1])
	col, err2 := strconv.Atoi(m[2])
	if err1 != nil || err2 != nil {
		return Position{}, false
	}
	return Position{Line: line, Column: col}, true
}

// Snippet renders the source line at pos with a caret under the column.
//
//	3 | y = (2 +
//	  |          ^
func Snippet(source string, pos Position) string {
	if pos.Line <= 0 {
		return ""
	}
	lines := strings.Split(source, "\n")
	if pos.Line > len(lines) {
		return ""
	}
	text := strings.TrimRight(lines[pos.Line-1], "\r")
	gutter := fmt.Sprintf("%d", pos.Line)
	pad := strings.Repeat(" ", len(gutter))

	var b strings.Builder
	fmt.Fprintf(&b, "%s | %s\n", gutter, text)
	col := pos.Column
	if col < 1 {
		col = 1
	}
	// Tabs are rendered as a single caret column to keep alignment predictable.
	fmt.Fprintf(&b, "%s | %s^\n", pad, strings.Repeat(" ", col-1))
	return b.String()
}

// Format renders err with a caret snippet when the message carries a position.
func Format(err error, source, filename string) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	pos, ok := ExtractPosition(msg)
	if !ok {
		return msg
	}
	snippet := Snippet(source, pos)
	if snippet == "" {
		return msg
	}
	return fmt.Sprintf("%s\n%s", msg, snippet)
}

// FormatWithNames is Format plus a "did you mean" hint for NameErrors, using
// the identifiers that actually appear in the source as candidates.
func FormatWithNames(err error, source, filename string) string {
	if err == nil {
		return ""
	}
	enriched := Enrich(err, SourceIdentifiers(source))
	return Format(enriched, source, filename)
}

// SourceIdentifiers returns every identifier-like word in source, which is a
// good enough candidate set for typo suggestions.
func SourceIdentifiers(source string) []string {
	seen := map[string]bool{}
	var out []string
	start := -1
	for i := 0; i <= len(source); i++ {
		var isIdent bool
		if i < len(source) {
			b := source[i]
			isIdent = b == '_' || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
		}
		if isIdent {
			if start < 0 {
				start = i
			}
			continue
		}
		if start >= 0 {
			word := source[start:i]
			if !seen[word] {
				seen[word] = true
				out = append(out, word)
			}
			start = -1
		}
	}
	return out
}

// Levenshtein returns the edit distance between a and b.
func Levenshtein(a, b string) int {
	ar, br := []rune(a), []rune(b)
	if len(ar) == 0 {
		return len(br)
	}
	if len(br) == 0 {
		return len(ar)
	}
	prev := make([]int, len(br)+1)
	cur := make([]int, len(br)+1)
	for j := 0; j <= len(br); j++ {
		prev[j] = j
	}
	for i := 1; i <= len(ar); i++ {
		cur[0] = i
		for j := 1; j <= len(br); j++ {
			cost := 1
			if ar[i-1] == br[j-1] {
				cost = 0
			}
			cur[j] = min3(cur[j-1]+1, prev[j]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(br)]
}

func min3(a, b, c int) int {
	if b < a {
		a = b
	}
	if c < a {
		a = c
	}
	return a
}

// Suggest returns the closest candidate to name, or "" when nothing is close
// enough. The threshold scales with the name length so short names are not
// matched against unrelated short identifiers.
func Suggest(name string, candidates []string) string {
	if name == "" || len(candidates) == 0 {
		return ""
	}
	// Half the name length, clamped to [1,3]: generous enough to catch a
	// transposition (distance 2) in a short name, tight enough that unrelated
	// identifiers are never suggested.
	threshold := len([]rune(name)) / 2
	if threshold < 1 {
		threshold = 1
	}
	if threshold > 3 {
		threshold = 3
	}

	type scored struct {
		cand string
		dist int
	}
	var matches []scored
	for _, c := range candidates {
		if c == name {
			continue
		}
		if d := Levenshtein(strings.ToLower(name), strings.ToLower(c)); d <= threshold {
			matches = append(matches, scored{c, d})
		}
	}
	if len(matches) == 0 {
		return ""
	}
	sort.Slice(matches, func(i, j int) bool {
		if matches[i].dist != matches[j].dist {
			return matches[i].dist < matches[j].dist
		}
		return matches[i].cand < matches[j].cand
	})
	return matches[0].cand
}

// nameErrorPattern matches "name 'x' is not defined".
var nameErrorPattern = regexp.MustCompile(`name '([^']+)' is not defined`)

// Enrich adds a "did you mean" hint to a NameError when a close candidate
// exists among the names visible at the failure site.
func Enrich(err error, visible []string) error {
	if err == nil {
		return nil
	}
	msg := err.Error()
	m := nameErrorPattern.FindStringSubmatch(msg)
	if m == nil {
		return err
	}
	if s := Suggest(m[1], visible); s != "" {
		return fmt.Errorf("%s\n  did you mean '%s'?", msg, s)
	}
	return err
}

// Frame is one entry in a stack trace.
type Frame struct {
	Function string
	File     string
	Line     int
}

// FormatStack renders frames as a Python-style traceback.
func FormatStack(frames []Frame) string {
	if len(frames) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("Traceback (most recent call last):\n")
	for _, f := range frames {
		name := f.Function
		if name == "" {
			name = "<module>"
		}
		if f.File != "" {
			fmt.Fprintf(&b, "  File \"%s\", line %d, in %s\n", f.File, f.Line, name)
		} else {
			fmt.Fprintf(&b, "  in %s\n", name)
		}
	}
	return b.String()
}
