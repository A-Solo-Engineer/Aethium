package tooling

import (
	"fmt"
	"strings"

	"aethium/pkg/bytecode"
	"aethium/pkg/compiler"
	"aethium/pkg/lexer"
	"aethium/pkg/parser"
)

// DiffResult holds the comparison between two compiler outputs.
type DiffResult struct {
	SourceCode      string
	GoBytecode      *compiler.Bytecode
	SerializedMatch bool
	Differences     []string
}

// CompareCompilers takes source code, compiles it via Go compiler, serializes to .aethc,
// deserializes, and verifies exact equivalence of instructions, constants, and names.
func CompareCompilers(filename, source string) (*DiffResult, error) {
	l := lexer.New(filename, source)
	p := parser.New(l)
	prog := p.ParseProgram()
	if len(p.Errors()) > 0 {
		return nil, fmt.Errorf("parse error: %v", p.Errors())
	}

	c := compiler.NewCompilerWithFilename(filename)
	if err := c.Compile(prog); err != nil {
		return nil, fmt.Errorf("compile error: %w", err)
	}

	bc := c.Bytecode()

	// Serialize
	data, err := bytecode.SerializeBytecode(bc.Instructions, bc.Constants, bc.Names)
	if err != nil {
		return nil, fmt.Errorf("serialization error: %w", err)
	}

	// Deserialize
	deserialized, err := bytecode.DeserializeBytecode(data)
	if err != nil {
		return nil, fmt.Errorf("deserialization error: %w", err)
	}

	var diffs []string

	// Compare instructions
	if len(bc.Instructions) != len(deserialized.Instructions) {
		diffs = append(diffs, fmt.Sprintf("instruction-length mismatch: %d bytes (compiled) vs %d bytes (deserialized)", len(bc.Instructions), len(deserialized.Instructions)))
		minLen := len(bc.Instructions)
		if len(deserialized.Instructions) < minLen {
			minLen = len(deserialized.Instructions)
		}
		mismatchCount := 0
		for i := 0; i < minLen; i++ {
			if bc.Instructions[i] != deserialized.Instructions[i] {
				if mismatchCount < 5 {
					diffs = append(diffs, fmt.Sprintf("prefix instruction mismatch at byte %d: 0x%02X vs 0x%02X", i, bc.Instructions[i], deserialized.Instructions[i]))
				}
				mismatchCount++
			}
		}
		if mismatchCount > 5 {
			diffs = append(diffs, fmt.Sprintf("...and %d more prefix byte differences", mismatchCount-5))
		}
	} else {
		mismatchCount := 0
		for i := 0; i < len(bc.Instructions); i++ {
			if bc.Instructions[i] != deserialized.Instructions[i] {
				if mismatchCount < 5 {
					diffs = append(diffs, fmt.Sprintf("same-length instruction byte mismatch at index %d: 0x%02X (compiled) vs 0x%02X (deserialized)", i, bc.Instructions[i], deserialized.Instructions[i]))
				}
				mismatchCount++
			}
		}
		if mismatchCount > 5 {
			diffs = append(diffs, fmt.Sprintf("...and %d more byte differences in equal-length stream", mismatchCount-5))
		}
	}

	// Compare names
	if len(bc.Names) != len(deserialized.Names) {
		diffs = append(diffs, fmt.Sprintf("names count mismatch: %d vs %d", len(bc.Names), len(deserialized.Names)))
	} else {
		for i, n := range bc.Names {
			if n != deserialized.Names[i] {
				diffs = append(diffs, fmt.Sprintf("name[%d] mismatch: %s vs %s", i, n, deserialized.Names[i]))
			}
		}
	}

	// Compare constants count and values
	if len(bc.Constants) != len(deserialized.Constants) {
		diffs = append(diffs, fmt.Sprintf("constants count mismatch: %d vs %d", len(bc.Constants), len(deserialized.Constants)))
	} else {
		for i, c := range bc.Constants {
			cStr := fmt.Sprintf("%v", c)
			deserStr := fmt.Sprintf("%v", deserialized.Constants[i])
			if cStr != deserStr {
				diffs = append(diffs, fmt.Sprintf("constant[%d] mismatch: %s vs %s", i, cStr, deserStr))
			}
		}
	}

	return &DiffResult{
		SourceCode:      source,
		GoBytecode:      bc,
		SerializedMatch: len(diffs) == 0,
		Differences:     diffs,
	}, nil
}

// FormatDiff prints a user-friendly diff summary.
func FormatDiff(res *DiffResult) string {
	var sb strings.Builder
	sb.WriteString("=== Compiler & Bytecode Comparison ===\n")
	if res.SerializedMatch {
		sb.WriteString("Status: EXACT MATCH (Bytecode & Serialized format 100% identical)\n")
		sb.WriteString(fmt.Sprintf("Instructions: %d bytes\n", len(res.GoBytecode.Instructions)))
		sb.WriteString(fmt.Sprintf("Constants: %d\n", len(res.GoBytecode.Constants)))
		sb.WriteString(fmt.Sprintf("Names: %d\n", len(res.GoBytecode.Names)))
	} else {
		sb.WriteString(fmt.Sprintf("Status: %d MISMATCHES FOUND\n", len(res.Differences)))
		for _, d := range res.Differences {
			sb.WriteString(" - " + d + "\n")
		}
	}
	return sb.String()
}
