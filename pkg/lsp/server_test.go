package lsp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// frame wraps a JSON payload in an LSP Content-Length frame.
func frame(v interface{}) string {
	data, _ := json.Marshal(v)
	return fmt.Sprintf("Content-Length: %d\r\n\r\n%s", len(data), data)
}

// serve runs the server over the given messages and returns the raw output.
func serve(t *testing.T, msgs ...interface{}) string {
	t.Helper()
	var in bytes.Buffer
	for _, m := range msgs {
		in.WriteString(frame(m))
	}
	var out bytes.Buffer
	srv := NewServer(&out)
	if err := srv.Serve(&in); err != nil {
		t.Fatalf("serve: %v", err)
	}
	return out.String()
}

func TestInitializeAdvertisesCapabilities(t *testing.T) {
	out := serve(t, map[string]interface{}{
		"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": map[string]interface{}{},
	})
	for _, want := range []string{"completionProvider", "definitionProvider", "hoverProvider", "textDocumentSync"} {
		if !strings.Contains(out, want) {
			t.Errorf("initialize response missing %s:\n%s", want, out)
		}
	}
}

func TestDidOpenPublishesDiagnostics(t *testing.T) {
	out := serve(t,
		map[string]interface{}{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": map[string]interface{}{}},
		map[string]interface{}{
			"jsonrpc": "2.0", "method": "textDocument/didOpen",
			"params": map[string]interface{}{
				"textDocument": map[string]interface{}{
					"uri": "file:///a.aeth", "version": 1, "text": "x = (1 +\n",
				},
			},
		},
	)
	if !strings.Contains(out, "textDocument/publishDiagnostics") {
		t.Fatalf("no diagnostics published:\n%s", out)
	}
	if !strings.Contains(out, "file:///a.aeth") {
		t.Fatalf("diagnostics missing the document URI:\n%s", out)
	}
}

func TestValidDocumentHasNoDiagnostics(t *testing.T) {
	out := serve(t,
		map[string]interface{}{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": map[string]interface{}{}},
		map[string]interface{}{
			"jsonrpc": "2.0", "method": "textDocument/didOpen",
			"params": map[string]interface{}{
				"textDocument": map[string]interface{}{
					"uri": "file:///ok.aeth", "version": 1, "text": "x = 1\nprint(x)\n",
				},
			},
		},
	)
	if !strings.Contains(out, `"diagnostics":[]`) {
		t.Fatalf("expected an empty diagnostics array:\n%s", out)
	}
}

func TestCompletionReturnsKeywordsAndIdentifiers(t *testing.T) {
	out := serve(t,
		map[string]interface{}{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": map[string]interface{}{}},
		map[string]interface{}{
			"jsonrpc": "2.0", "method": "textDocument/didOpen",
			"params": map[string]interface{}{
				"textDocument": map[string]interface{}{
					"uri": "file:///c.aeth", "version": 1, "text": "my_variable = 1\n",
				},
			},
		},
		map[string]interface{}{
			"jsonrpc": "2.0", "id": 2, "method": "textDocument/completion",
			"params": map[string]interface{}{
				"textDocument": map[string]interface{}{"uri": "file:///c.aeth"},
				"position":     map[string]interface{}{"line": 0, "character": 3},
			},
		},
	)
	if !strings.Contains(out, "my_variable") {
		t.Errorf("completion missing the document identifier:\n%s", out)
	}
	if !strings.Contains(out, `"def"`) {
		t.Errorf("completion missing keywords:\n%s", out)
	}
}

func TestDefinitionFindsAssignment(t *testing.T) {
	out := serve(t,
		map[string]interface{}{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": map[string]interface{}{}},
		map[string]interface{}{
			"jsonrpc": "2.0", "method": "textDocument/didOpen",
			"params": map[string]interface{}{
				"textDocument": map[string]interface{}{
					"uri": "file:///d.aeth", "version": 1, "text": "target = 1\nprint(target)\n",
				},
			},
		},
		map[string]interface{}{
			"jsonrpc": "2.0", "id": 2, "method": "textDocument/definition",
			"params": map[string]interface{}{
				"textDocument": map[string]interface{}{"uri": "file:///d.aeth"},
				"position":     map[string]interface{}{"line": 1, "character": 7},
			},
		},
	)
	if !strings.Contains(out, `"line":0`) {
		t.Fatalf("definition did not resolve to line 0:\n%s", out)
	}
}

func TestHoverDescribesSymbol(t *testing.T) {
	out := serve(t,
		map[string]interface{}{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": map[string]interface{}{}},
		map[string]interface{}{
			"jsonrpc": "2.0", "method": "textDocument/didOpen",
			"params": map[string]interface{}{
				"textDocument": map[string]interface{}{
					"uri": "file:///h.aeth", "version": 1, "text": "value = 3\nprint(value)\n",
				},
			},
		},
		map[string]interface{}{
			"jsonrpc": "2.0", "id": 2, "method": "textDocument/hover",
			"params": map[string]interface{}{
				"textDocument": map[string]interface{}{"uri": "file:///h.aeth"},
				"position":     map[string]interface{}{"line": 1, "character": 7},
			},
		},
	)
	if !strings.Contains(out, "value") || !strings.Contains(out, "defined at line 1") {
		t.Fatalf("hover did not describe the symbol:\n%s", out)
	}
}

func TestUnknownMethodReturnsError(t *testing.T) {
	out := serve(t, map[string]interface{}{
		"jsonrpc": "2.0", "id": 9, "method": "textDocument/unknown", "params": map[string]interface{}{},
	})
	if !strings.Contains(out, "method not found") {
		t.Fatalf("expected a method-not-found error:\n%s", out)
	}
}

func TestWordAt(t *testing.T) {
	text := "alpha = beta + 1\n"
	if got := wordAt(text, Position{Line: 0, Character: 2}); got != "alpha" {
		t.Errorf("got %q, want alpha", got)
	}
	if got := wordAt(text, Position{Line: 0, Character: 9}); got != "beta" {
		t.Errorf("got %q, want beta", got)
	}
	if got := wordAt(text, Position{Line: 5, Character: 0}); got != "" {
		t.Errorf("expected empty for out-of-range line, got %q", got)
	}
}
