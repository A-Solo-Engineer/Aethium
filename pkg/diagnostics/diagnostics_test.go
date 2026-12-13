package diagnostics

import (
	"errors"
	"strings"
	"testing"
)

func TestExtractPosition(t *testing.T) {
	pos, ok := ExtractPosition("/tmp/a.aeth:3:7: no prefix parse function")
	if !ok {
		t.Fatal("expected a position")
	}
	if pos.Line != 3 || pos.Column != 7 {
		t.Fatalf("got %+v, want line 3 column 7", pos)
	}
	if _, ok := ExtractPosition("NameError: name 'x' is not defined"); ok {
		t.Fatal("expected no position")
	}
}

func TestSnippetRendersCaret(t *testing.T) {
	src := "x = 1\ny = (2 +\n"
	got := Snippet(src, Position{Line: 2, Column: 9})
	if !strings.Contains(got, "2 | y = (2 +") {
		t.Fatalf("snippet missing source line:\n%s", got)
	}
	if !strings.Contains(got, "^") {
		t.Fatalf("snippet missing caret:\n%s", got)
	}
	// The caret must sit under column 9 of the source text.
	lines := strings.Split(strings.TrimRight(got, "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines, got %d:\n%s", len(lines), got)
	}
	caretIdx := strings.Index(lines[1], "^")
	textIdx := strings.Index(lines[0], "y")
	if caretIdx-textIdx != 8 {
		t.Fatalf("caret offset %d does not match column 9 (text starts at %d):\n%s", caretIdx-textIdx, textIdx, got)
	}
}

func TestSnippetOutOfRange(t *testing.T) {
	if got := Snippet("a\nb\n", Position{Line: 99, Column: 1}); got != "" {
		t.Fatalf("expected empty snippet, got %q", got)
	}
	if got := Snippet("a\n", Position{Line: 0, Column: 1}); got != "" {
		t.Fatalf("expected empty snippet for line 0, got %q", got)
	}
}

func TestFormatIncludesSnippet(t *testing.T) {
	src := "x = 1\ny = (2 +\n"
	err := errors.New("SyntaxError in a.aeth: a.aeth:2:9: unexpected token")
	got := Format(err, src, "a.aeth")
	if !strings.Contains(got, "unexpected token") || !strings.Contains(got, "^") {
		t.Fatalf("expected message plus caret, got:\n%s", got)
	}
}

func TestFormatWithoutPosition(t *testing.T) {
	err := errors.New("NameError: name 'x' is not defined")
	if got := Format(err, "x\n", "a.aeth"); got != err.Error() {
		t.Fatalf("expected the raw message, got %q", got)
	}
}

func TestLevenshtein(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"", "", 0},
		{"abc", "", 3},
		{"", "abc", 3},
		{"abc", "abc", 0},
		{"kitten", "sitting", 3},
		{"print", "pritn", 2},
	}
	for _, c := range cases {
		if got := Levenshtein(c.a, c.b); got != c.want {
			t.Errorf("Levenshtein(%q,%q)=%d, want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestSuggest(t *testing.T) {
	candidates := []string{"print", "prnt", "length", "append"}
	if got := Suggest("pritn", candidates); got != "print" {
		t.Errorf("expected 'print', got %q", got)
	}
	if got := Suggest("zzzzzzzz", candidates); got != "" {
		t.Errorf("expected no suggestion, got %q", got)
	}
	if got := Suggest("", candidates); got != "" {
		t.Errorf("expected no suggestion for empty name, got %q", got)
	}
}

func TestEnrichAddsDidYouMean(t *testing.T) {
	err := errors.New("NameError: name 'pritn' is not defined")
	got := Enrich(err, []string{"print", "len"})
	if !strings.Contains(got.Error(), "did you mean 'print'?") {
		t.Fatalf("expected a did-you-mean hint, got %q", got.Error())
	}
}

func TestEnrichLeavesUnrelatedErrorsAlone(t *testing.T) {
	err := errors.New("NameError: name 'zzzzzzzz' is not defined")
	if got := Enrich(err, []string{"print"}); got.Error() != err.Error() {
		t.Fatalf("expected the original error, got %q", got.Error())
	}
	if got := Enrich(nil, nil); got != nil {
		t.Fatal("expected nil for nil error")
	}
}

func TestFormatStack(t *testing.T) {
	got := FormatStack([]Frame{
		{Function: "inner", File: "a.aeth", Line: 3},
		{Function: "outer", File: "a.aeth", Line: 7},
	})
	if !strings.Contains(got, "Traceback (most recent call last):") {
		t.Fatalf("missing traceback header:\n%s", got)
	}
	if !strings.Contains(got, `File "a.aeth", line 3, in inner`) {
		t.Fatalf("missing inner frame:\n%s", got)
	}
	if !strings.Contains(got, `File "a.aeth", line 7, in outer`) {
		t.Fatalf("missing outer frame:\n%s", got)
	}
	if FormatStack(nil) != "" {
		t.Fatal("expected empty output for no frames")
	}
}
