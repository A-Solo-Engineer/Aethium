// Package lsp implements a Language Server Protocol server for Aethium.
//
// It speaks JSON-RPC 2.0 over stdio and supports the four capabilities the
// editor extension needs: diagnostics, completion, go-to-definition and hover.
package lsp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"

	"aethium/pkg/lexer"
	"aethium/pkg/parser"
	"aethium/pkg/token"
)

// JSON-RPC message shapes.

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  interface{}     `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type notification struct {
	JSONRPC string      `json:"jsonrpc"`
	Method  string      `json:"method"`
	Params  interface{} `json:"params"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// LSP protocol types (only the fields this server uses).

type Position struct {
	Line      int `json:"line"`
	Character int `json:"character"`
}

type Range struct {
	Start Position `json:"start"`
	End   Position `json:"end"`
}

type Diagnostic struct {
	Range    Range  `json:"range"`
	Severity int    `json:"severity"`
	Source   string `json:"source"`
	Message  string `json:"message"`
}

type TextDocumentItem struct {
	URI     string `json:"uri"`
	Version int    `json:"version"`
	Text    string `json:"text"`
}

type didOpenParams struct {
	TextDocument TextDocumentItem `json:"textDocument"`
}

type didChangeParams struct {
	TextDocument struct {
		URI     string `json:"uri"`
		Version int    `json:"version"`
	} `json:"textDocument"`
	ContentChanges []struct {
		Text string `json:"text"`
	} `json:"contentChanges"`
}

type textDocumentPositionParams struct {
	TextDocument struct {
		URI string `json:"uri"`
	} `json:"textDocument"`
	Position Position `json:"position"`
}

type publishDiagnosticsParams struct {
	URI         string       `json:"uri"`
	Diagnostics []Diagnostic `json:"diagnostics"`
}

// Server is a single LSP session.
type Server struct {
	mu    sync.Mutex
	docs  map[string]string
	out   io.Writer
	write sync.Mutex
}

// NewServer creates a server writing responses to out.
func NewServer(out io.Writer) *Server {
	return &Server{docs: map[string]string{}, out: out}
}

// Serve reads framed JSON-RPC messages from in until EOF.
func (s *Server) Serve(in io.Reader) error {
	r := bufio.NewReader(in)
	for {
		body, err := readMessage(r)
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		var req request
		if err := json.Unmarshal(body, &req); err != nil {
			continue
		}
		s.handle(req)
	}
}

// readMessage reads one "Content-Length: N\r\n\r\n<body>" frame.
func readMessage(r *bufio.Reader) ([]byte, error) {
	length := -1
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return nil, err
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			break
		}
		if strings.HasPrefix(strings.ToLower(line), "content-length:") {
			v := strings.TrimSpace(line[len("content-length:"):])
			n, convErr := strconv.Atoi(v)
			if convErr != nil {
				return nil, fmt.Errorf("invalid Content-Length %q", v)
			}
			length = n
		}
	}
	if length < 0 {
		return nil, fmt.Errorf("missing Content-Length header")
	}
	body := make([]byte, length)
	if _, err := io.ReadFull(r, body); err != nil {
		return nil, err
	}
	return body, nil
}

// writeMessage frames and writes one JSON-RPC message.
func (s *Server) writeMessage(v interface{}) {
	data, err := json.Marshal(v)
	if err != nil {
		return
	}
	s.write.Lock()
	defer s.write.Unlock()
	fmt.Fprintf(s.out, "Content-Length: %d\r\n\r\n", len(data))
	s.out.Write(data)
}

func (s *Server) reply(id json.RawMessage, result interface{}) {
	if id == nil {
		return
	}
	s.writeMessage(response{JSONRPC: "2.0", ID: id, Result: result})
}

func (s *Server) notify(method string, params interface{}) {
	s.writeMessage(notification{JSONRPC: "2.0", Method: method, Params: params})
}

func (s *Server) handle(req request) {
	switch req.Method {
	case "initialize":
		s.reply(req.ID, map[string]interface{}{
			"capabilities": map[string]interface{}{
				"textDocumentSync": 1, // full
				"completionProvider": map[string]interface{}{
					"triggerCharacters": []string{".", "("},
				},
				"definitionProvider": true,
				"hoverProvider":      true,
			},
			"serverInfo": map[string]string{"name": "aethium-lsp", "version": "1.4.0"},
		})

	case "initialized":
		// no-op

	case "shutdown":
		s.reply(req.ID, nil)

	case "exit":
		// handled by the caller closing stdin

	case "textDocument/didOpen":
		var p didOpenParams
		if json.Unmarshal(req.Params, &p) == nil {
			s.setDoc(p.TextDocument.URI, p.TextDocument.Text)
			s.publish(p.TextDocument.URI)
		}

	case "textDocument/didChange":
		var p didChangeParams
		if json.Unmarshal(req.Params, &p) == nil && len(p.ContentChanges) > 0 {
			s.setDoc(p.TextDocument.URI, p.ContentChanges[len(p.ContentChanges)-1].Text)
			s.publish(p.TextDocument.URI)
		}

	case "textDocument/didClose":
		var p struct {
			TextDocument struct {
				URI string `json:"uri"`
			} `json:"textDocument"`
		}
		if json.Unmarshal(req.Params, &p) == nil {
			s.mu.Lock()
			delete(s.docs, p.TextDocument.URI)
			s.mu.Unlock()
		}

	case "textDocument/completion":
		var p textDocumentPositionParams
		if json.Unmarshal(req.Params, &p) == nil {
			s.reply(req.ID, s.completion(p))
		}

	case "textDocument/definition":
		var p textDocumentPositionParams
		if json.Unmarshal(req.Params, &p) == nil {
			s.reply(req.ID, s.definition(p))
		}

	case "textDocument/hover":
		var p textDocumentPositionParams
		if json.Unmarshal(req.Params, &p) == nil {
			s.reply(req.ID, s.hover(p))
		}

	default:
		if req.ID != nil {
			s.writeMessage(response{
				JSONRPC: "2.0",
				ID:      req.ID,
				Error:   &rpcError{Code: -32601, Message: "method not found: " + req.Method},
			})
		}
	}
}

func (s *Server) setDoc(uri, text string) {
	s.mu.Lock()
	s.docs[uri] = text
	s.mu.Unlock()
}

func (s *Server) doc(uri string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.docs[uri]
}

// publish lexes and parses the document, then pushes diagnostics.
func (s *Server) publish(uri string) {
	text := s.doc(uri)
	diags := []Diagnostic{}

	l := lexer.New(uri, text)
	p := parser.New(l)
	p.ParseProgram()
	for _, msg := range p.Errors() {
		diags = append(diags, Diagnostic{
			Range:    rangeForMessage(msg),
			Severity: 1, // error
			Source:   "aethium",
			Message:  msg,
		})
	}

	s.notify("textDocument/publishDiagnostics", publishDiagnosticsParams{
		URI:         uri,
		Diagnostics: diags,
	})
}

// rangeForMessage extracts "line:col" from a parser error message.
func rangeForMessage(msg string) Range {
	line, col := 0, 0
	parts := strings.Split(msg, ":")
	for i := 0; i+1 < len(parts); i++ {
		if l, err := strconv.Atoi(strings.TrimSpace(parts[i])); err == nil {
			if c, err2 := strconv.Atoi(strings.TrimSpace(parts[i+1])); err2 == nil {
				line, col = l, c
				break
			}
		}
	}
	if line > 0 {
		line--
	}
	if col > 0 {
		col--
	}
	return Range{
		Start: Position{Line: line, Character: col},
		End:   Position{Line: line, Character: col + 1},
	}
}

// keywords are offered by completion alongside identifiers found in the file.
var keywords = []string{
	"def", "class", "return", "if", "elif", "else", "while", "for", "in",
	"break", "continue", "import", "from", "as", "try", "except", "finally",
	"raise", "with", "async", "await", "go", "spawn", "chan", "True", "False",
	"None", "and", "or", "not", "is", "lambda", "pass", "del", "global",
}

func (s *Server) completion(p textDocumentPositionParams) interface{} {
	text := s.doc(p.TextDocument.URI)
	seen := map[string]bool{}
	var items []map[string]interface{}

	add := func(name string, kind int) {
		if name == "" || seen[name] {
			return
		}
		seen[name] = true
		items = append(items, map[string]interface{}{
			"label":  name,
			"kind":   kind,
			"detail": "aethium",
		})
	}

	for _, k := range keywords {
		add(k, 14) // Keyword
	}
	for _, name := range identifiers(text) {
		add(name, 6) // Variable
	}
	return items
}

// identifiers returns every identifier-like token in the source.
func identifiers(text string) []string {
	l := lexer.New("", text)
	var out []string
	for {
		tok := l.NextToken()
		if tok.Type == token.EOF {
			break
		}
		if tok.Type == token.IDENT {
			out = append(out, tok.Literal)
		}
	}
	return out
}

// definition returns the location of the first assignment to the identifier
// under the cursor.
func (s *Server) definition(p textDocumentPositionParams) interface{} {
	text := s.doc(p.TextDocument.URI)
	word := wordAt(text, p.Position)
	if word == "" {
		return nil
	}
	line, col, ok := findDefinition(text, word)
	if !ok {
		return nil
	}
	return map[string]interface{}{
		"uri": p.TextDocument.URI,
		"range": Range{
			Start: Position{Line: line, Character: col},
			End:   Position{Line: line, Character: col + len(word)},
		},
	}
}

// hover returns a short description of the symbol under the cursor.
func (s *Server) hover(p textDocumentPositionParams) interface{} {
	text := s.doc(p.TextDocument.URI)
	word := wordAt(text, p.Position)
	if word == "" {
		return nil
	}
	desc := "identifier"
	for _, k := range keywords {
		if k == word {
			desc = "keyword"
			break
		}
	}
	if line, col, ok := findDefinition(text, word); ok {
		desc = fmt.Sprintf("defined at line %d, column %d", line+1, col+1)
	}
	return map[string]interface{}{
		"contents": map[string]string{"kind": "plaintext", "value": word + " — " + desc},
	}
}

// wordAt returns the identifier surrounding pos.
func wordAt(text string, pos Position) string {
	lines := strings.Split(text, "\n")
	if pos.Line < 0 || pos.Line >= len(lines) {
		return ""
	}
	line := lines[pos.Line]
	if pos.Character < 0 || pos.Character > len(line) {
		return ""
	}
	isIdent := func(b byte) bool {
		return b == '_' || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
	}
	start := pos.Character
	for start > 0 && isIdent(line[start-1]) {
		start--
	}
	end := pos.Character
	for end < len(line) && isIdent(line[end]) {
		end++
	}
	return line[start:end]
}

// findDefinition locates the first "name =" or "def name" occurrence.
func findDefinition(text, name string) (line, col int, ok bool) {
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		trimmed := strings.TrimLeft(l, " \t")
		indent := len(l) - len(trimmed)
		if strings.HasPrefix(trimmed, name+" =") || strings.HasPrefix(trimmed, name+"=") {
			return i, indent, true
		}
		if strings.HasPrefix(trimmed, "def "+name+"(") || strings.HasPrefix(trimmed, "class "+name) {
			return i, indent + len("def "), true
		}
	}
	return 0, 0, false
}
