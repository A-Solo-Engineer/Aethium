package tooling

import (
	"fmt"
	"strings"

	"aethium/pkg/ast"
	"aethium/pkg/lexer"
	"aethium/pkg/parser"
)

// GenerateDoc parses an Aethium source file and extracts documentation in Markdown format.
func GenerateDoc(filename, source string) (string, error) {
	l := lexer.New(filename, source)
	p := parser.New(l)
	prog := p.ParseProgram()
	if len(p.Errors()) > 0 {
		return "", fmt.Errorf("parsing error: %v", p.Errors())
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("# Module `%s`\n\n", filename))

	var statements = prog.Statements
	var moduleDoc string

	// Extract module docstring
	if len(statements) > 0 {
		if exprStmt, ok := statements[0].(*ast.ExpressionStatement); ok {
			if strLit, ok := exprStmt.Expression.(*ast.StringLiteral); ok {
				moduleDoc = strings.TrimSpace(strLit.Value)
				statements = statements[1:]
			}
		}
	}

	if moduleDoc != "" {
		sb.WriteString(moduleDoc)
		sb.WriteString("\n\n---\n\n")
	}

	var functions []*ast.FunctionDef
	var classes []*ast.ClassDef

	for _, stmt := range statements {
		switch s := stmt.(type) {
		case *ast.FunctionDef:
			functions = append(functions, s)
		case *ast.ClassDef:
			classes = append(classes, s)
		}
	}

	if len(classes) > 0 {
		sb.WriteString("## Classes\n\n")
		for _, cls := range classes {
			bases := ""
			if len(cls.Bases) > 0 {
				var bNames []string
				for _, b := range cls.Bases {
					bNames = append(bNames, b.String())
				}
				bases = fmt.Sprintf("(%s)", strings.Join(bNames, ", "))
			}
			sb.WriteString(fmt.Sprintf("### `class %s%s`\n\n", cls.Name, bases))

			if cls.Doc != "" {
				sb.WriteString(cls.Doc + "\n\n")
			}

			// Methods
			var methods []*ast.FunctionDef
			if cls.Body != nil {
				for _, bs := range cls.Body.Statements {
					if fn, ok := bs.(*ast.FunctionDef); ok {
						methods = append(methods, fn)
					}
				}
			}

			if len(methods) > 0 {
				sb.WriteString("#### Methods\n\n")
				for _, m := range methods {
					params := formatParams(m.Parameters)
					retType := ""
					if m.Returns != nil {
						retType = " -> " + m.Returns.String()
					}
					sb.WriteString(fmt.Sprintf("- **`%s(%s)%s`**\n", m.Name, params, retType))
					if m.Doc != "" {
						sb.WriteString(fmt.Sprintf("  %s\n\n", m.Doc))
					}
				}
			}
			sb.WriteString("\n")
		}
	}

	if len(functions) > 0 {
		sb.WriteString("## Functions\n\n")
		for _, fn := range functions {
			params := formatParams(fn.Parameters)
			retType := ""
			if fn.Returns != nil {
				retType = " -> " + fn.Returns.String()
			}
			sb.WriteString(fmt.Sprintf("### `def %s(%s)%s`\n\n", fn.Name, params, retType))

			if fn.Doc != "" {
				sb.WriteString(fn.Doc + "\n\n")
			}
		}
	}

	return sb.String(), nil
}

func formatParams(params []ast.Parameter) string {
	var parts []string
	for _, p := range params {
		pStr := p.Name
		if p.IsVarArg {
			pStr = "*" + pStr
		} else if p.IsKwArg {
			pStr = "**" + pStr
		}
		if p.TypeHint != nil {
			pStr += ": " + p.TypeHint.String()
		}
		if p.DefaultValue != nil {
			pStr += " = " + p.DefaultValue.String()
		}
		parts = append(parts, pStr)
	}
	return strings.Join(parts, ", ")
}
