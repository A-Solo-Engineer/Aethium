package repl

import (
	"bytes"
	"strings"
	"testing"
)

func TestREPLBannerAndStart(t *testing.T) {
	b := Banner()
	if !strings.Contains(b, "Aethium") {
		t.Errorf("banner should contain Aethium, got: %s", b)
	}

	in := strings.NewReader("x = 42\nexit()\n")
	out := &bytes.Buffer{}

	Start(in, out)
	if !strings.Contains(out.String(), "aethium>>>") {
		t.Errorf("expected prompt in REPL output, got: %s", out.String())
	}
}
