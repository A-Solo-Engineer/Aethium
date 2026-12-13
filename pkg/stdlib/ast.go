package stdlib

import (
	"aethium/pkg/vm"
	"fmt"
)

// initASTModule provides AST node classes mirroring Go structs in Aethium.
func initASTModule() *vm.ModuleObject {
	m := vm.NewModule("ast")

	// Helper to make AST node classes
	makeNodeClass := func(name string, fieldNames ...string) *vm.ClassObject {
		cls := vm.NewClass(name, nil)
		cls.Methods["__init__"] = &vm.BuiltinFunction{
			Name: "__init__",
			Fn: func(args ...vm.Value) (vm.Value, error) {
				if len(args) < 1 {
					return nil, nil
				}
				inst, ok := args[0].(*vm.InstanceObject)
				if !ok {
					return nil, nil
				}
				for i, f := range fieldNames {
					if i+1 < len(args) {
						inst.Fields[f] = args[i+1]
					} else {
						inst.Fields[f] = vm.None
					}
				}
				return vm.None, nil
			},
		}
		cls.Methods["__repr__"] = &vm.BuiltinFunction{
			Name: "__repr__",
			Fn: func(args ...vm.Value) (vm.Value, error) {
				if len(args) < 1 {
					return vm.StringValue(name + "()"), nil
				}
				inst, ok := args[0].(*vm.InstanceObject)
				if !ok {
					return vm.StringValue(name + "()"), nil
				}
				var parts []string
				for _, f := range fieldNames {
					v := inst.Fields[f]
					if v == nil {
						v = vm.None
					}
					if sv, ok := v.(vm.StringValue); ok {
						parts = append(parts, fmt.Sprintf("%s='%s'", f, string(sv)))
					} else {
						parts = append(parts, f+"="+v.Inspect())
					}
				}
				res := name + "("
				for i, p := range parts {
					if i > 0 {
						res += ", "
					}
					res += p
				}
				res += ")"
				return vm.StringValue(res), nil
			},
		}
		return cls
	}

	// AST Statements
	m.Exports["Program"] = makeNodeClass("Program", "statements")
	m.Exports["ExpressionStatement"] = makeNodeClass("ExpressionStatement", "expression")
	m.Exports["LetStatement"] = makeNodeClass("LetStatement", "name", "value", "type_annotation")
	m.Exports["AssignStatement"] = makeNodeClass("AssignStatement", "name", "value")
	m.Exports["ReturnStatement"] = makeNodeClass("ReturnStatement", "return_value")
	m.Exports["YieldExpression"] = makeNodeClass("YieldExpression", "value", "is_yield_from")
	m.Exports["BlockStatement"] = makeNodeClass("BlockStatement", "statements")
	m.Exports["IfStatement"] = makeNodeClass("IfStatement", "condition", "consequence", "elif_blocks", "alternative")
	m.Exports["ElifBlock"] = makeNodeClass("ElifBlock", "condition", "consequence")
	m.Exports["WhileStatement"] = makeNodeClass("WhileStatement", "condition", "body")
	m.Exports["ForInStatement"] = makeNodeClass("ForInStatement", "target", "iterable", "body")
	m.Exports["FunctionLiteral"] = makeNodeClass("FunctionLiteral", "name", "parameters", "defaults", "body", "doc_string", "var_arg", "kw_arg", "decorators", "is_async")
	m.Exports["ClassStatement"] = makeNodeClass("ClassStatement", "name", "superclasses", "body", "doc_string", "decorators")
	m.Exports["ImportStatement"] = makeNodeClass("ImportStatement", "module", "alias")
	m.Exports["FromImportStatement"] = makeNodeClass("FromImportStatement", "module", "symbols", "is_relative", "relative_level")
	m.Exports["TryExceptStatement"] = makeNodeClass("TryExceptStatement", "body", "handlers", "else_body", "finally_body")
	m.Exports["ExceptHandler"] = makeNodeClass("ExceptHandler", "exception_type", "target", "body")
	m.Exports["RaiseStatement"] = makeNodeClass("RaiseStatement", "exception", "from_expr")
	m.Exports["WithStatement"] = makeNodeClass("WithStatement", "items", "body")
	m.Exports["WithItem"] = makeNodeClass("WithItem", "context_expr", "optional_vars")
	m.Exports["PassStatement"] = makeNodeClass("PassStatement")
	m.Exports["BreakStatement"] = makeNodeClass("BreakStatement")
	m.Exports["ContinueStatement"] = makeNodeClass("ContinueStatement")
	m.Exports["SpawnStatement"] = makeNodeClass("SpawnStatement", "call")

	// AST Expressions
	m.Exports["CallExpression"] = makeNodeClass("CallExpression", "function", "arguments", "keywords", "var_arg", "kw_arg")
	m.Exports["Identifier"] = makeNodeClass("Identifier", "value")
	m.Exports["IntegerLiteral"] = makeNodeClass("IntegerLiteral", "value")
	m.Exports["FloatLiteral"] = makeNodeClass("FloatLiteral", "value")
	m.Exports["StringLiteral"] = makeNodeClass("StringLiteral", "value")
	m.Exports["BooleanLiteral"] = makeNodeClass("BooleanLiteral", "value")
	m.Exports["ListLiteral"] = makeNodeClass("ListLiteral", "elements")
	m.Exports["DictLiteral"] = makeNodeClass("DictLiteral", "pairs")
	m.Exports["TupleLiteral"] = makeNodeClass("TupleLiteral", "elements")
	m.Exports["SetLiteral"] = makeNodeClass("SetLiteral", "elements")
	m.Exports["PrefixExpression"] = makeNodeClass("PrefixExpression", "operator", "right")
	m.Exports["InfixExpression"] = makeNodeClass("InfixExpression", "left", "operator", "right")
	m.Exports["IndexExpression"] = makeNodeClass("IndexExpression", "left", "index")
	m.Exports["DotExpression"] = makeNodeClass("DotExpression", "left", "right")
	m.Exports["SliceExpression"] = makeNodeClass("SliceExpression", "left", "start", "stop", "step")
	m.Exports["ChannelExpression"] = makeNodeClass("ChannelExpression", "capacity")

	return m
}
