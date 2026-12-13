package vm

import (
	"bufio"
	"fmt"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
)

func GetBuiltins(machine *VM) []*BuiltinFunction {
	superFn := func(args ...Value) (Value, error) {
		return machine.builtinSuper(args...)
	}
	printFn := func(args ...Value) (Value, error) {
		return machine.builtinPrint(args...)
	}
	exitFn := func(args ...Value) (Value, error) {
		return machine.builtinExit(args...)
	}
	helpFn := func(args ...Value) (Value, error) {
		return machine.builtinHelp(args...)
	}
	breakpointFn := func(args ...Value) (Value, error) {
		return machine.builtinBreakpoint(args...)
	}
	mapFn := func(args ...Value) (Value, error) {
		return machine.builtinMap(args...)
	}
	filterFn := func(args ...Value) (Value, error) {
		return machine.builtinFilter(args...)
	}
	openFn := func(args ...Value) (Value, error) {
		return machine.builtinOpen(args...)
	}
	hashFn := func(args ...Value) (Value, error) {
		return machine.builtinHash(args...)
	}

	return []*BuiltinFunction{
		{Name: "print", Fn: printFn},
		{Name: "len", Fn: builtinLen},
		{Name: "range", Fn: builtinRange},
		{Name: "type", Fn: builtinType},
		{Name: "str", Fn: builtinStr},
		{Name: "int", Fn: builtinInt},
		{Name: "float", Fn: builtinFloat},
		{Name: "bool", Fn: builtinBool},
		{Name: "list", Fn: builtinList},
		{Name: "dict", Fn: builtinDict},
		{Name: "set", Fn: builtinSet},
		{Name: "tuple", Fn: builtinTuple},
		{Name: "sum", Fn: builtinSum},
		{Name: "min", Fn: builtinMin},
		{Name: "max", Fn: builtinMax},
		{Name: "abs", Fn: builtinAbs},
		{Name: "round", Fn: builtinRound},
		{Name: "map", Fn: mapFn},
		{Name: "filter", Fn: filterFn},
		{Name: "zip", Fn: builtinZip},
		{Name: "enumerate", Fn: builtinEnumerate},
		{Name: "sorted", Fn: builtinSorted},
		{Name: "reversed", Fn: builtinReversed},
		{Name: "any", Fn: builtinAny},
		{Name: "all", Fn: builtinAll},
		{Name: "isinstance", Fn: builtinIsInstance},
		{Name: "issubclass", Fn: builtinIsSubclass},
		{Name: "repr", Fn: builtinRepr},
		{Name: "ord", Fn: builtinOrd},
		{Name: "chr", Fn: builtinChr},
		{Name: "hex", Fn: builtinHex},
		{Name: "bin", Fn: builtinBin},
		{Name: "oct", Fn: builtinOct},
		{Name: "pow", Fn: builtinPow},
		{Name: "id", Fn: builtinId},
		{Name: "hash", Fn: hashFn},
		{Name: "input", Fn: builtinInput},
		{Name: "exit", Fn: exitFn},
		{Name: "open", Fn: openFn},
		{Name: "chan", Fn: builtinChan},
		{Name: "spawn", Fn: builtinSpawn},
		{Name: "time", Fn: builtinTime},
		{Name: "sleep", Fn: builtinSleep},
		{Name: "super", Fn: superFn},
		{Name: "next", Fn: builtinNext},
		{Name: "complex", Fn: builtinComplex},
		{Name: "bytes", Fn: builtinBytes},
		{Name: "bytearray", Fn: builtinByteArray},
		{Name: "frozenset", Fn: builtinFrozenset},
		{Name: "memoryview", Fn: builtinMemoryView},
		{Name: "help", Fn: helpFn},
		{Name: "breakpoint", Fn: breakpointFn},
		{Name: "classmethod", Fn: builtinClassMethod},
		{Name: "staticmethod", Fn: builtinStaticMethod},
		{Name: "property", Fn: builtinProperty},
		{Name: "dataclass", Fn: builtinDataclass},
		{Name: "BaseException", Fn: builtinExceptionConstructor("BaseException")},
		{Name: "Exception", Fn: builtinExceptionConstructor("Exception")},
		{Name: "ValueError", Fn: builtinExceptionConstructor("ValueError")},
		{Name: "TypeError", Fn: builtinExceptionConstructor("TypeError")},
		{Name: "KeyError", Fn: builtinExceptionConstructor("KeyError")},
		{Name: "IndexError", Fn: builtinExceptionConstructor("IndexError")},
		{Name: "AttributeError", Fn: builtinExceptionConstructor("AttributeError")},
		{Name: "ZeroDivisionError", Fn: builtinExceptionConstructor("ZeroDivisionError")},
		{Name: "RuntimeError", Fn: builtinExceptionConstructor("RuntimeError")},
		{Name: "StopIteration", Fn: builtinExceptionConstructor("StopIteration")},
		{Name: "AssertionError", Fn: builtinExceptionConstructor("AssertionError")},
		{Name: "SyntaxError", Fn: builtinSyntaxErrorConstructor("SyntaxError")},
		{Name: "ParseError", Fn: builtinSyntaxErrorConstructor("ParseError")},
		{Name: "CompileError", Fn: builtinSyntaxErrorConstructor("CompileError")},
		{Name: "ExceptionGroup", Fn: builtinExceptionGroupConstructor()},
	}
}

func builtinSyntaxErrorConstructor(name string) func(args ...Value) (Value, error) {
	return func(args ...Value) (Value, error) {
		msg := ""
		filename := ""
		line := 0
		column := 0
		text := ""
		if len(args) > 0 {
			if sv, ok := args[0].(StringValue); ok {
				msg = string(sv)
			} else {
				msg = args[0].Inspect()
			}
		}
		if len(args) > 1 {
			if tup, ok := args[1].(*TupleObject); ok {
				if len(tup.Elements) > 0 {
					if s, okS := tup.Elements[0].(StringValue); okS {
						filename = string(s)
					}
				}
				if len(tup.Elements) > 1 {
					if n, okN := ToInt(tup.Elements[1]); okN {
						line = int(n)
					}
				}
				if len(tup.Elements) > 2 {
					if n, okN := ToInt(tup.Elements[2]); okN {
						column = int(n)
					}
				}
				if len(tup.Elements) > 3 {
					if s, okS := tup.Elements[3].(StringValue); okS {
						text = string(s)
					}
				}
			} else if s, okS := args[1].(StringValue); okS {
				filename = string(s)
			}
		}
		if len(args) > 2 && line == 0 {
			if n, ok := ToInt(args[2]); ok {
				line = int(n)
			}
		}
		if len(args) > 3 && column == 0 {
			if n, ok := ToInt(args[3]); ok {
				column = int(n)
			}
		}
		if len(args) > 4 && text == "" {
			if s, ok := args[4].(StringValue); ok {
				text = string(s)
			}
		}
		return &ExceptionObject{
			TypeStr:  name,
			Message:  msg,
			Filename: filename,
			Line:     line,
			Column:   column,
			Text:     text,
			Args:     args,
		}, nil
	}
}

func BuiltinDataclass(args ...Value) (Value, error) {
	return builtinDataclass(args...)
}

func builtinDataclass(args ...Value) (Value, error) {
	if len(args) == 0 {
		return nil, fmt.Errorf("TypeError: dataclass() takes at least 1 argument")
	}
	cls, ok := args[0].(*ClassObject)
	if !ok {
		return &BuiltinFunction{
			Name: "dataclass_decorator",
			Fn: func(innerArgs ...Value) (Value, error) {
				if len(innerArgs) > 0 {
					return builtinDataclass(innerArgs[0])
				}
				return None, nil
			},
		}, nil
	}

	var fieldNames []string
	for k, v := range cls.Methods {
		if !strings.HasPrefix(k, "_") {
			switch v.(type) {
			case *ClosureObject, *BuiltinFunction, *ClassMethodObject, *StaticMethodObject, *PropertyObject:
				// method, skip
			default:
				fieldNames = append(fieldNames, k)
			}
		}
	}
	for k := range cls.Static {
		if !strings.HasPrefix(k, "_") {
			found := false
			for _, existing := range fieldNames {
				if existing == k {
					found = true
					break
				}
			}
			if !found {
				fieldNames = append(fieldNames, k)
			}
		}
	}
	for _, s := range cls.Slots {
		if !strings.HasPrefix(s, "_") {
			found := false
			for _, existing := range fieldNames {
				if existing == s {
					found = true
					break
				}
			}
			if !found {
				fieldNames = append(fieldNames, s)
			}
		}
	}
	sort.Strings(fieldNames)

	if _, ok := cls.Methods["__init__"]; !ok {
		cls.Methods["__init__"] = &BuiltinFunction{
			Name: "__init__",
			Fn: func(initArgs ...Value) (Value, error) {
				if len(initArgs) < 1 {
					return nil, fmt.Errorf("TypeError: __init__() requires self")
				}
				inst, ok := initArgs[0].(*InstanceObject)
				if !ok {
					return nil, fmt.Errorf("TypeError: expected instance")
				}
				for _, f := range fieldNames {
					if defVal, exists := cls.Methods[f]; exists {
						inst.Fields[f] = defVal
					} else if defVal, exists := cls.Static[f]; exists {
						inst.Fields[f] = defVal
					}
				}
				for i := 1; i < len(initArgs); i++ {
					if i-1 < len(fieldNames) {
						inst.Fields[fieldNames[i-1]] = initArgs[i]
					}
				}
				return None, nil
			},
		}
	}

	if _, ok := cls.Methods["__repr__"]; !ok {
		cls.Methods["__repr__"] = &BuiltinFunction{
			Name: "__repr__",
			Fn: func(reprArgs ...Value) (Value, error) {
				if len(reprArgs) < 1 {
					return StringValue(cls.Name + "()"), nil
				}
				inst, ok := reprArgs[0].(*InstanceObject)
				if !ok {
					return StringValue(cls.Name + "()"), nil
				}
				var parts []string
				for _, f := range fieldNames {
					val := inst.Fields[f]
					if val == nil {
						val = cls.Methods[f]
					}
					if val == nil {
						val = cls.Static[f]
					}
					if val == nil {
						val = None
					}
					parts = append(parts, fmt.Sprintf("%s=%s", f, val.Inspect()))
				}
				return StringValue(fmt.Sprintf("%s(%s)", cls.Name, strings.Join(parts, ", "))), nil
			},
		}
	}

	if _, ok := cls.Methods["__eq__"]; !ok {
		cls.Methods["__eq__"] = &BuiltinFunction{
			Name: "__eq__",
			Fn: func(eqArgs ...Value) (Value, error) {
				if len(eqArgs) < 2 {
					return BoolValue(false), nil
				}
				inst1, ok1 := eqArgs[0].(*InstanceObject)
				inst2, ok2 := eqArgs[1].(*InstanceObject)
				if !ok1 || !ok2 || inst1.Class != inst2.Class {
					return BoolValue(false), nil
				}
				for _, f := range fieldNames {
					v1 := inst1.Fields[f]
					v2 := inst2.Fields[f]
					if v1 == nil {
						v1 = cls.Methods[f]
					}
					if v1 == nil {
						v1 = cls.Static[f]
					}
					if v1 == nil {
						v1 = None
					}
					if v2 == nil {
						v2 = cls.Methods[f]
					}
					if v2 == nil {
						v2 = cls.Static[f]
					}
					if v2 == nil {
						v2 = None
					}
					if !v1.Equals(v2) {
						return BoolValue(false), nil
					}
				}
				return BoolValue(true), nil
			},
		}
	}

	return cls, nil
}

func builtinExceptionConstructor(name string) func(args ...Value) (Value, error) {
	return func(args ...Value) (Value, error) {
		msg := ""
		if len(args) > 0 {
			if sv, ok := args[0].(StringValue); ok {
				msg = string(sv)
			} else {
				msg = args[0].Inspect()
			}
		}
		return &ExceptionObject{TypeStr: name, Message: msg}, nil
	}
}

func builtinExceptionGroupConstructor() func(args ...Value) (Value, error) {
	return func(args ...Value) (Value, error) {
		if len(args) < 2 {
			return nil, fmt.Errorf("TypeError: ExceptionGroup() takes message and list of exceptions")
		}
		msg := ""
		if sv, ok := args[0].(StringValue); ok {
			msg = string(sv)
		} else {
			msg = args[0].Inspect()
		}
		var exList []Value
		if list, ok := args[1].(*ListObject); ok {
			exList = list.Elements
		} else {
			exList = ExtractIterable(args[1])
		}
		return NewExceptionGroup(msg, exList), nil
	}
}

func (vm *VM) builtinPrint(args ...Value) (Value, error) {
	var parts []string
	for _, a := range args {
		if inst, ok := a.(*InstanceObject); ok {
			parts = append(parts, inst.Str())
		} else {
			parts = append(parts, a.Inspect())
		}
	}
	fmt.Fprintln(vm.stdout, strings.Join(parts, " "))
	return None, nil
}

func (vm *VM) builtinExit(args ...Value) (Value, error) {
	code := 0
	if len(args) > 0 {
		if c, ok := ToInt(args[0]); ok {
			code = int(c)
		}
	}
	return None, &ExitError{Code: code}
}

func (vm *VM) builtinSuper(args ...Value) (Value, error) {
	if len(args) == 2 {
		cls, ok1 := args[0].(*ClassObject)
		inst, ok2 := args[1].(*InstanceObject)
		if !ok1 || !ok2 {
			return nil, vm.runtimeError("TypeError", "super() requires a class and an instance")
		}
		return &SuperObject{Instance: inst, StartFrom: cls}, nil
	}

	if vm.frameIndex >= 2 {
		frame := &vm.frames[vm.frameIndex-1]

		if frame.basePointer < vm.sp {
			self := vm.stack[frame.basePointer]
			if inst, ok := self.(*InstanceObject); ok {

				fnName := frame.cl.Fn.Name
				for _, cls := range inst.Class.MRO {
					if _, has := cls.Methods[fnName]; has {
						return &SuperObject{Instance: inst, StartFrom: cls}, nil
					}
				}
			}
		}
	}
	return nil, vm.runtimeError("RuntimeError", "super() called outside a method")
}

func builtinLen(args ...Value) (Value, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("TypeError: len() takes exactly one argument (%d given)", len(args))
	}
	switch obj := args[0].(type) {
	case StringValue:
		return IntValue(len([]rune(string(obj)))), nil
	case *ListObject:
		return IntValue(len(obj.Elements)), nil
	case *TupleObject:
		return IntValue(len(obj.Elements)), nil
	case *DictObject:
		return IntValue(len(obj.Pairs)), nil
	case *SetObject:
		return IntValue(len(obj.Elements)), nil
	case *FrozensetObject:
		return IntValue(len(obj.Elements)), nil
	case *MemoryViewObject:
		return IntValue(len(obj.ToBytes())), nil
	case *ByteArrayObject:
		return IntValue(len(obj.Bytes)), nil
	case BytesValue:
		return IntValue(len(obj)), nil
	case *RangeObject:
		if obj.Step == 0 {
			return IntValue(0), nil
		}
		n := (obj.Stop - obj.Start + obj.Step - 1) / obj.Step
		if n < 0 {
			n = 0
		}
		return IntValue(n), nil
	case *InstanceObject:
		if m, ok := obj.Class.LookupMethod("__len__"); ok {
			if b, okB := m.(*BuiltinFunction); okB {
				return b.Fn(obj)
			}
			if cl, okCl := m.(*ClosureObject); okCl {
				vmSub := obj.VM
				if vmSub == nil {
					vmSub = NewForFunction(cl)
				} else {
					vmSub = vmSub.subVM()
				}
				return vmSub.callClosureDirect(cl, []Value{obj})
			}
		}
	}
	return nil, fmt.Errorf("TypeError: object of type '%s' has no len()", args[0].Type())
}

func builtinRange(args ...Value) (Value, error) {
	var start, stop, step int64 = 0, 0, 1
	switch len(args) {
	case 1:
		s, ok := ToInt(args[0])
		if !ok {
			return nil, fmt.Errorf("TypeError: range() argument must be an integer")
		}
		stop = s
	case 2:
		s, _ := ToInt(args[0])
		e, _ := ToInt(args[1])
		start, stop = s, e
	case 3:
		s, _ := ToInt(args[0])
		e, _ := ToInt(args[1])
		st, _ := ToInt(args[2])
		if st == 0 {
			return nil, fmt.Errorf("ValueError: range() arg 3 must not be zero")
		}
		start, stop, step = s, e, st
	default:
		return nil, fmt.Errorf("TypeError: range expected at most 3 arguments, got %d", len(args))
	}
	return &RangeObject{Start: start, Stop: stop, Step: step}, nil
}

func builtinType(args ...Value) (Value, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("TypeError: type() takes 1 argument")
	}
	switch v := args[0].(type) {
	case *InstanceObject:
		return StringValue(fmt.Sprintf("<class '%s'>", v.Class.Name)), nil
	case *ClassObject:
		return StringValue(fmt.Sprintf("<class '%s'>", v.Name)), nil
	}
	return StringValue(fmt.Sprintf("<class '%s'>", args[0].Type())), nil
}

func builtinStr(args ...Value) (Value, error) {
	if len(args) == 0 {
		return StringValue(""), nil
	}
	if s, ok := args[0].(StringValue); ok {
		return s, nil
	}
	if inst, ok := args[0].(*InstanceObject); ok {
		return StringValue(inst.Str()), nil
	}
	return StringValue(args[0].Inspect()), nil
}

func builtinInt(args ...Value) (Value, error) {
	if len(args) == 0 {
		return IntValue(0), nil
	}
	switch v := args[0].(type) {
	case IntValue:
		return v, nil
	case FloatValue:
		return IntValue(int64(v)), nil
	case BoolValue:
		if v {
			return IntValue(1), nil
		}
		return IntValue(0), nil
	case StringValue:
		base := 10
		if len(args) > 1 {
			if b, ok := ToInt(args[1]); ok {
				base = int(b)
			}
		}
		s := strings.TrimSpace(string(v))
		i, err := strconv.ParseInt(s, base, 64)
		if err != nil {
			f, errF := strconv.ParseFloat(s, 64)
			if errF == nil {
				return IntValue(int64(f)), nil
			}
			return nil, fmt.Errorf("ValueError: invalid literal for int() with base %d: %q", base, s)
		}
		return IntValue(i), nil
	}
	return nil, fmt.Errorf("TypeError: int() argument must be a string or a number")
}

func builtinFloat(args ...Value) (Value, error) {
	if len(args) == 0 {
		return FloatValue(0.0), nil
	}
	switch v := args[0].(type) {
	case FloatValue:
		return v, nil
	case IntValue:
		return FloatValue(float64(v)), nil
	case BoolValue:
		if v {
			return FloatValue(1.0), nil
		}
		return FloatValue(0.0), nil
	case StringValue:
		f, err := strconv.ParseFloat(strings.TrimSpace(string(v)), 64)
		if err != nil {
			return nil, fmt.Errorf("ValueError: could not convert string to float: %q", string(v))
		}
		return FloatValue(f), nil
	}
	return nil, fmt.Errorf("TypeError: float() argument must be a string or a real number")
}

func builtinBool(args ...Value) (Value, error) {
	if len(args) == 0 {
		return BoolValue(false), nil
	}
	return BoolValue(args[0].Truthy()), nil
}

func builtinList(args ...Value) (Value, error) {
	if len(args) == 0 {
		return NewList(), nil
	}
	return NewList(ExtractIterable(args[0])...), nil
}

func builtinTuple(args ...Value) (Value, error) {
	if len(args) == 0 {
		return NewTuple(), nil
	}
	return NewTuple(ExtractIterable(args[0])...), nil
}

func builtinDict(args ...Value) (Value, error) {
	d := NewDict()
	if len(args) == 0 {
		return d, nil
	}
	if srcDict, ok := args[0].(*DictObject); ok {
		for _, p := range srcDict.Pairs {
			d.Set(p.Key, p.Value)
		}
		return d, nil
	}
	for _, it := range ExtractIterable(args[0]) {
		if t, ok := it.(*TupleObject); ok && len(t.Elements) == 2 {
			d.Set(t.Elements[0], t.Elements[1])
		}
		if l, ok := it.(*ListObject); ok && len(l.Elements) == 2 {
			d.Set(l.Elements[0], l.Elements[1])
		}
	}
	return d, nil
}

func builtinSet(args ...Value) (Value, error) {
	if len(args) == 0 {
		return NewSet(), nil
	}
	return NewSet(ExtractIterable(args[0])...), nil
}

func builtinSum(args ...Value) (Value, error) {
	if len(args) == 0 {
		return nil, fmt.Errorf("TypeError: sum() missing required argument")
	}
	items := ExtractIterable(args[0])
	var isFloat bool
	var intSum int64
	var floatSum float64
	if len(args) > 1 {
		if f, ok := args[1].(FloatValue); ok {
			isFloat = true
			floatSum = float64(f)
		} else if i, ok := args[1].(IntValue); ok {
			intSum = int64(i)
		}
	}
	for _, it := range items {
		switch v := it.(type) {
		case IntValue:
			if isFloat {
				floatSum += float64(v)
			} else {
				intSum += int64(v)
			}
		case FloatValue:
			if !isFloat {
				isFloat = true
				floatSum = float64(intSum) + float64(v)
			} else {
				floatSum += float64(v)
			}
		}
	}
	if isFloat {
		return FloatValue(floatSum), nil
	}
	return IntValue(intSum), nil
}

func builtinMin(args ...Value) (Value, error) {
	var items []Value
	if len(args) == 1 {
		items = ExtractIterable(args[0])
	} else {
		items = args
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("ValueError: min() arg is an empty sequence")
	}
	minVal := items[0]
	for _, it := range items[1:] {
		if LessThan(it, minVal) {
			minVal = it
		}
	}
	return minVal, nil
}

func builtinMax(args ...Value) (Value, error) {
	var items []Value
	if len(args) == 1 {
		items = ExtractIterable(args[0])
	} else {
		items = args
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("ValueError: max() arg is an empty sequence")
	}
	maxVal := items[0]
	for _, it := range items[1:] {
		if LessThan(maxVal, it) {
			maxVal = it
		}
	}
	return maxVal, nil
}

func builtinAbs(args ...Value) (Value, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("TypeError: abs() takes exactly one argument")
	}
	switch v := args[0].(type) {
	case IntValue:
		if v < 0 {
			return -v, nil
		}
		return v, nil
	case FloatValue:
		return FloatValue(math.Abs(float64(v))), nil
	}
	return nil, fmt.Errorf("TypeError: bad operand type for abs(): '%s'", args[0].Type())
}

func builtinRound(args ...Value) (Value, error) {
	if len(args) == 0 {
		return nil, fmt.Errorf("TypeError: round() missing required argument")
	}
	digits := 0
	if len(args) > 1 {
		if d, ok := ToInt(args[1]); ok {
			digits = int(d)
		}
	}
	f, _ := ToFloat(args[0])
	shift := math.Pow10(digits)
	rounded := math.Round(f*shift) / shift
	if digits == 0 {
		return IntValue(int64(rounded)), nil
	}
	return FloatValue(rounded), nil
}

func (vm *VM) builtinMap(args ...Value) (Value, error) {
	if len(args) < 2 {
		return nil, fmt.Errorf("TypeError: map() requires at least 2 arguments")
	}
	fn := args[0]
	items := ExtractIterable(args[1])
	results := make([]Value, 0, len(items))
	for _, item := range items {
		var result Value
		switch f := fn.(type) {
		case *BuiltinFunction:
			r, err := f.Fn(item)
			if err != nil {
				return nil, err
			}
			result = r
		case *ClosureObject:
			sub := vm.subVM()
			r, err := sub.callClosureDirect(f, []Value{item})
			if err != nil {
				return nil, err
			}
			result = r
		default:
			result = item
		}
		results = append(results, result)
	}
	return &IteratorObject{Items: results, Index: 0}, nil
}

func (vm *VM) builtinFilter(args ...Value) (Value, error) {
	if len(args) < 2 {
		return nil, fmt.Errorf("TypeError: filter() requires at least 2 arguments")
	}
	fn := args[0]
	items := ExtractIterable(args[1])
	var results []Value
	for _, item := range items {
		keep := item.Truthy()
		if fn != None {
			switch f := fn.(type) {
			case *BuiltinFunction:
				r, err := f.Fn(item)
				if err != nil {
					return nil, err
				}
				keep = r.Truthy()
			case *ClosureObject:
				sub := vm.subVM()
				r, err := sub.callClosureDirect(f, []Value{item})
				if err != nil {
					return nil, err
				}
				keep = r.Truthy()
			}
		}
		if keep {
			results = append(results, item)
		}
	}
	return &IteratorObject{Items: results, Index: 0}, nil
}

func builtinZip(args ...Value) (Value, error) {
	var iters [][]Value
	minLen := math.MaxInt32
	for _, a := range args {
		els := ExtractIterable(a)
		iters = append(iters, els)
		if len(els) < minLen {
			minLen = len(els)
		}
	}
	if len(args) == 0 {
		minLen = 0
	}
	var res []Value
	for i := 0; i < minLen; i++ {
		var tup []Value
		for _, it := range iters {
			tup = append(tup, it[i])
		}
		res = append(res, NewTuple(tup...))
	}
	return NewList(res...), nil
}

func builtinEnumerate(args ...Value) (Value, error) {
	if len(args) == 0 {
		return nil, fmt.Errorf("TypeError: enumerate() missing required argument")
	}
	var start int64
	if len(args) > 1 {
		start, _ = ToInt(args[1])
	}
	items := ExtractIterable(args[0])
	var res []Value
	for i, it := range items {
		res = append(res, NewTuple(IntValue(start+int64(i)), it))
	}
	return NewList(res...), nil
}

func builtinSorted(args ...Value) (Value, error) {
	if len(args) == 0 {
		return nil, fmt.Errorf("TypeError: sorted() missing required argument")
	}
	items := ExtractIterable(args[0])
	sortedList := make([]Value, len(items))
	copy(sortedList, items)

	reverse := false
	if len(args) > 1 {
		reverse = args[1].Truthy()
	}
	sort.SliceStable(sortedList, func(i, j int) bool {
		if reverse {
			return LessThan(sortedList[j], sortedList[i])
		}
		return LessThan(sortedList[i], sortedList[j])
	})
	return NewList(sortedList...), nil
}

func builtinReversed(args ...Value) (Value, error) {
	if len(args) == 0 {
		return nil, fmt.Errorf("TypeError: reversed() missing required argument")
	}
	items := ExtractIterable(args[0])
	rev := make([]Value, len(items))
	for i, v := range items {
		rev[len(items)-1-i] = v
	}
	return &IteratorObject{Items: rev, Index: 0}, nil
}

func builtinAny(args ...Value) (Value, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("TypeError: any() takes exactly one argument")
	}
	for _, it := range ExtractIterable(args[0]) {
		if it.Truthy() {
			return BoolValue(true), nil
		}
	}
	return BoolValue(false), nil
}

func builtinAll(args ...Value) (Value, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("TypeError: all() takes exactly one argument")
	}
	for _, it := range ExtractIterable(args[0]) {
		if !it.Truthy() {
			return BoolValue(false), nil
		}
	}
	return BoolValue(true), nil
}

func builtinIsInstance(args ...Value) (Value, error) {
	if len(args) != 2 {
		return nil, fmt.Errorf("TypeError: isinstance() expected 2 arguments")
	}
	obj := args[0]
	target := args[1]

	if typesTuple, ok := target.(*TupleObject); ok {
		for _, t := range typesTuple.Elements {
			okRes, _ := builtinIsInstance(obj, t)
			if okRes.(BoolValue) {
				return BoolValue(true), nil
			}
		}
		return BoolValue(false), nil
	}

	typeName := ""
	if tn, ok := target.(StringValue); ok {
		typeName = string(tn)
	} else if bf, ok := target.(*BuiltinFunction); ok {
		typeName = bf.Name
	}

	if exc, ok := obj.(*ExceptionObject); ok {
		if bf, okB := target.(*BuiltinFunction); okB {
			if bf.Name == "Exception" || bf.Name == "BaseException" || bf.Name == exc.TypeStr {
				return BoolValue(true), nil
			}
		}
		if typeName == "Exception" || typeName == "BaseException" || typeName == exc.TypeStr {
			return BoolValue(true), nil
		}
	}

	if cls, ok := target.(*ClassObject); ok {
		if inst, ok := obj.(*InstanceObject); ok {
			return BoolValue(inst.Class.IsSubclassOf(cls)), nil
		}
		if c, ok := obj.(*ClassObject); ok {
			return BoolValue(c.IsSubclassOf(cls)), nil
		}
		return BoolValue(false), nil
	}
	if tn, ok := target.(StringValue); ok {
		typeName = string(tn)
	} else if bf, ok := target.(*BuiltinFunction); ok {
		typeName = bf.Name
	}

	if typeName != "" {
		switch typeName {
		case "int":
			return BoolValue(obj.Type() == TypeInt || obj.Type() == TypeBool), nil
		case "float":
			return BoolValue(obj.Type() == TypeFloat), nil
		case "complex":
			return BoolValue(obj.Type() == TypeComplex), nil
		case "bool":
			return BoolValue(obj.Type() == TypeBool), nil
		case "str":
			return BoolValue(obj.Type() == TypeString), nil
		case "bytes":
			return BoolValue(obj.Type() == TypeBytes), nil
		case "bytearray":
			return BoolValue(obj.Type() == TypeByteArray), nil
		case "list":
			return BoolValue(obj.Type() == TypeList), nil
		case "tuple":
			return BoolValue(obj.Type() == TypeTuple), nil
		case "dict":
			return BoolValue(obj.Type() == TypeDict), nil
		case "set":
			return BoolValue(obj.Type() == TypeSet), nil
		case "frozenset":
			return BoolValue(obj.Type() == TypeFrozenset), nil
		case "range":
			return BoolValue(obj.Type() == TypeRange), nil
		case "function":
			return BoolValue(obj.Type() == TypeFunction || obj.Type() == TypeClosure || obj.Type() == TypeBuiltin), nil
		case "generator":
			return BoolValue(obj.Type() == TypeGenerator), nil
		case "type":
			return BoolValue(obj.Type() == TypeClass), nil
		case "object":
			return BoolValue(true), nil
		case "Exception", "BaseException":
			return BoolValue(obj.Type() == TypeException || obj.Type() == TypeExceptionGroup), nil
		case "NoneType":
			_, isNone := obj.(NoneVal)
			return BoolValue(isNone), nil
		}
	}
	return BoolValue(false), nil
}

func builtinIsSubclass(args ...Value) (Value, error) {
	if len(args) != 2 {
		return nil, fmt.Errorf("TypeError: issubclass() expected 2 arguments")
	}

	subName := ""
	if subCls, ok := args[0].(*ClassObject); ok {
		subName = subCls.Name
	} else if subBf, ok := args[0].(*BuiltinFunction); ok {
		subName = subBf.Name
	} else if subStr, ok := args[0].(StringValue); ok {
		subName = string(subStr)
	}

	supName := ""
	if supCls, ok := args[1].(*ClassObject); ok {
		supName = supCls.Name
	} else if supBf, ok := args[1].(*BuiltinFunction); ok {
		supName = supBf.Name
	} else if supStr, ok := args[1].(StringValue); ok {
		supName = string(supStr)
	}

	if subCls, ok1 := args[0].(*ClassObject); ok1 {
		if supCls, ok2 := args[1].(*ClassObject); ok2 {
			return BoolValue(subCls.IsSubclassOf(supCls)), nil
		}
		if supName == "Exception" || supName == "BaseException" || supName == "object" {
			for _, b := range subCls.MRO {
				if b.Name == "Exception" || b.Name == "BaseException" || b.Name == "object" {
					return BoolValue(true), nil
				}
			}
			if supName == "object" {
				return BoolValue(true), nil
			}
		}
	}

	if subName != "" && supName != "" {
		if subName == supName || supName == "object" {
			return BoolValue(true), nil
		}
		exceptionTypes := map[string]bool{
			"Exception": true, "BaseException": true, "ValueError": true, "TypeError": true,
			"KeyError": true, "IndexError": true, "AttributeError": true, "ZeroDivisionError": true,
			"RuntimeError": true, "StopIteration": true, "AssertionError": true, "SyntaxError": true,
			"ParseError": true, "CompileError": true, "ExceptionGroup": true,
		}
		if exceptionTypes[subName] && (supName == "Exception" || supName == "BaseException") {
			return BoolValue(true), nil
		}
	}

	return BoolValue(false), nil
}

func builtinRepr(args ...Value) (Value, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("TypeError: repr() takes exactly one argument")
	}
	if s, ok := args[0].(StringValue); ok {
		return StringValue(fmt.Sprintf("%q", string(s))), nil
	}
	return StringValue(args[0].Inspect()), nil
}

func builtinOrd(args ...Value) (Value, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("TypeError: ord() expected string of length 1")
	}
	s, ok := args[0].(StringValue)
	if !ok {
		return nil, fmt.Errorf("TypeError: ord() expected string of length 1, not '%s'", args[0].Type())
	}
	r := []rune(string(s))
	if len(r) != 1 {
		return nil, fmt.Errorf("TypeError: ord() expected a character, but string of length %d found", len(r))
	}
	return IntValue(int64(r[0])), nil
}

func builtinChr(args ...Value) (Value, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("TypeError: chr() takes exactly one argument")
	}
	i, ok := ToInt(args[0])
	if !ok {
		return nil, fmt.Errorf("TypeError: an integer is required")
	}
	if i < 0 || i > 0x10FFFF {
		return nil, fmt.Errorf("ValueError: chr() arg not in range(0x110000)")
	}
	return StringValue(string(rune(i))), nil
}

func builtinHex(args ...Value) (Value, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("TypeError: hex() takes exactly one argument")
	}
	i, ok := ToInt(args[0])
	if !ok {
		return nil, fmt.Errorf("TypeError: '%s' object cannot be interpreted as an integer", args[0].Type())
	}
	if i < 0 {
		return StringValue(fmt.Sprintf("-0x%x", -i)), nil
	}
	return StringValue(fmt.Sprintf("0x%x", i)), nil
}

func builtinBin(args ...Value) (Value, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("TypeError: bin() takes exactly one argument")
	}
	i, _ := ToInt(args[0])
	if i < 0 {
		return StringValue(fmt.Sprintf("-0b%b", -i)), nil
	}
	return StringValue(fmt.Sprintf("0b%b", i)), nil
}

func builtinOct(args ...Value) (Value, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("TypeError: oct() takes exactly one argument")
	}
	i, _ := ToInt(args[0])
	if i < 0 {
		return StringValue(fmt.Sprintf("-0o%o", -i)), nil
	}
	return StringValue(fmt.Sprintf("0o%o", i)), nil
}

func builtinPow(args ...Value) (Value, error) {
	if len(args) < 2 {
		return nil, fmt.Errorf("TypeError: pow() expected at least 2 arguments")
	}
	base, _ := ToFloat(args[0])
	exp, _ := ToFloat(args[1])
	res := math.Pow(base, exp)
	if len(args) == 3 {
		mod, _ := ToFloat(args[2])
		if mod == 0 {
			return nil, fmt.Errorf("ValueError: pow() 3rd argument cannot be 0")
		}
		return IntValue(int64(math.Mod(res, mod))), nil
	}
	if args[0].Type() == TypeInt && args[1].Type() == TypeInt && exp >= 0 {
		return IntValue(int64(res)), nil
	}
	return FloatValue(res), nil
}

func builtinId(args ...Value) (Value, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("TypeError: id() takes exactly one argument")
	}
	return StringValue(fmt.Sprintf("%p", &args[0])), nil
}

func (vm *VM) builtinHash(args ...Value) (Value, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("TypeError: hash() takes exactly one argument")
	}

	return vm.hashValue(args[0])
}

func (vm *VM) hashValue(val Value) (Value, error) {
	switch obj := val.(type) {
	case *ListObject, *DictObject, *SetObject, *ByteArrayObject:
		return nil, fmt.Errorf("TypeError: unhashable type: '%s'", val.Type())
	case *TupleObject:
		var combined int64 = 0x345678
		for i, el := range obj.Elements {
			h, err := vm.hashValue(el)
			if err != nil {
				return nil, err
			}
			if hv, ok := h.(IntValue); ok {
				combined = (combined ^ int64(hv)) * 1000003
			} else {
				combined = (combined ^ int64(i+1)) * 1000003
			}
		}
		return IntValue(combined), nil
	case *InstanceObject:
		if m, ok := obj.Class.LookupMethod("__hash__"); ok {
			if b, okB := m.(*BuiltinFunction); okB {
				return b.Fn(obj)
			}
			if cl, okCl := m.(*ClosureObject); okCl {
				sub := vm.subVM()
				return sub.callClosureDirect(cl, []Value{obj})
			}
		}
	}
	key := val.HashKey()
	var h int64
	for i, c := range key {
		h = h*31 + int64(c)*(int64(i)+1)
	}
	return IntValue(h), nil
}

func builtinInput(args ...Value) (Value, error) {
	if len(args) > 0 {
		fmt.Print(args[0].Inspect())
	}
	reader := bufio.NewReader(os.Stdin)
	text, _ := reader.ReadString('\n')
	return StringValue(strings.TrimRight(text, "\r\n")), nil
}

func (vm *VM) builtinOpen(args ...Value) (Value, error) {
	if len(args) == 0 {
		return nil, fmt.Errorf("TypeError: open() missing file path")
	}
	path := args[0].Inspect()
	if strings.ContainsRune(path, 0) {
		return nil, fmt.Errorf("PermissionError: path contains null byte")
	}
	mode := "r"
	if len(args) > 1 {
		mode = args[1].Inspect()
	}
	isWrite := strings.ContainsAny(mode, "wa+")
	if vm.sandbox != nil {
		if err := vm.sandbox.CheckPathAccess(path, isWrite); err != nil {
			return nil, err
		}
	} else {
		return nil, fmt.Errorf("PermissionError: filesystem access prohibited: missing sandbox security context")
	}
	if vm.fileAccessHook != nil {
		if err := vm.fileAccessHook(path, isWrite); err != nil {
			return nil, err
		}
	}
	// The mode was previously ignored: open() always read the file and returned a
	// string, so open(path, "w") could never write and failed on a new file.
	// Return a file handle object that honours the requested mode.
	d := NewDict()
	closed := false

	if isWrite {
		flags := os.O_WRONLY | os.O_CREATE
		if strings.Contains(mode, "a") {
			flags |= os.O_APPEND
		} else {
			flags |= os.O_TRUNC
		}
		if strings.Contains(mode, "+") {
			flags = os.O_RDWR | os.O_CREATE
			if strings.Contains(mode, "a") {
				flags |= os.O_APPEND
			} else {
				flags |= os.O_TRUNC
			}
		}
		f, err := os.OpenFile(path, flags, 0o644)
		if err != nil {
			return nil, fmt.Errorf("IOError: %v", err)
		}
		d.Set(StringValue("write"), &BuiltinFunction{Name: "write", Fn: func(a ...Value) (Value, error) {
			if closed {
				return nil, fmt.Errorf("ValueError: I/O operation on closed file")
			}
			if len(a) == 0 {
				return IntValue(0), nil
			}
			n, werr := f.WriteString(a[0].Inspect())
			if werr != nil {
				return nil, fmt.Errorf("IOError: %v", werr)
			}
			return IntValue(int64(n)), nil
		}})
		d.Set(StringValue("close"), &BuiltinFunction{Name: "close", Fn: func(a ...Value) (Value, error) {
			if closed {
				return None, nil
			}
			closed = true
			if cerr := f.Close(); cerr != nil {
				return nil, fmt.Errorf("IOError: %v", cerr)
			}
			return None, nil
		}})
		d.Set(StringValue("read"), &BuiltinFunction{Name: "read", Fn: func(a ...Value) (Value, error) {
			if closed {
				return nil, fmt.Errorf("ValueError: I/O operation on closed file")
			}
			b, rerr := os.ReadFile(path)
			if rerr != nil {
				return nil, fmt.Errorf("IOError: %v", rerr)
			}
			return StringValue(string(b)), nil
		}})
		return d, nil
	}

	content, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("IOError: %v", err)
	}
	text := string(content)
	d.Set(StringValue("read"), &BuiltinFunction{Name: "read", Fn: func(a ...Value) (Value, error) {
		if closed {
			return nil, fmt.Errorf("ValueError: I/O operation on closed file")
		}
		return StringValue(text), nil
	}})
	d.Set(StringValue("readlines"), &BuiltinFunction{Name: "readlines", Fn: func(a ...Value) (Value, error) {
		if closed {
			return nil, fmt.Errorf("ValueError: I/O operation on closed file")
		}
		lines := strings.Split(text, "\n")
		vals := make([]Value, 0, len(lines))
		for _, l := range lines {
			vals = append(vals, StringValue(l+"\n"))
		}
		return NewList(vals...), nil
	}})
	d.Set(StringValue("close"), &BuiltinFunction{Name: "close", Fn: func(a ...Value) (Value, error) {
		closed = true
		return None, nil
	}})
	return d, nil
}

func builtinChan(args ...Value) (Value, error) {
	bufSize := 0
	if len(args) > 0 {
		if b, ok := ToInt(args[0]); ok {
			bufSize = int(b)
		}
	}
	return NewChannel(bufSize), nil
}

func builtinSpawn(_ ...Value) (Value, error) { return None, nil }

func builtinTime(_ ...Value) (Value, error) {
	return FloatValue(float64(time.Now().UnixNano()) / 1e9), nil
}

func builtinSleep(args ...Value) (Value, error) {
	if len(args) == 0 {
		return None, nil
	}
	f, _ := ToFloat(args[0])
	time.Sleep(time.Duration(f * float64(time.Second)))
	return None, nil
}

func (vm *VM) builtinHelp(args ...Value) (Value, error) {
	if len(args) == 0 {
		fmt.Fprintln(vm.stdout, "Aethium Interactive Help Utility. Pass any object, function, or class to inspect its documentation.")
		return None, nil
	}
	target := args[0]
	switch obj := target.(type) {
	case *ClosureObject:
		doc := obj.Fn.Doc
		if doc == "" {
			doc = "No docstring provided."
		}
		fmt.Fprintf(vm.stdout, "Help on function %s:\n\n%s(%s)\n    %s\n", obj.Fn.Name, obj.Fn.Name, strings.Join(obj.Fn.ParamNames, ", "), doc)
	case *ClassObject:
		doc := obj.Doc
		if doc == "" {
			doc = "No docstring provided."
		}
		fmt.Fprintf(vm.stdout, "Help on class %s:\n\nclass %s\n    %s\n", obj.Name, obj.Name, doc)
	case *BuiltinFunction:
		fmt.Fprintf(vm.stdout, "Help on built-in function %s:\n\n%s(...)\n    Built-in system function.\n", obj.Name, obj.Name)
	default:
		fmt.Fprintf(vm.stdout, "Help on %s object:\n\nType: %s\nRepresentation: %s\n", target.Type(), target.Type(), target.Inspect())
	}
	return None, nil
}

func (vm *VM) builtinBreakpoint(args ...Value) (Value, error) {
	fmt.Fprintln(vm.stdout, ">>> [Aethium Breakpoint] Execution paused at breakpoint()")
	return None, nil
}

func builtinNext(args ...Value) (Value, error) {
	if len(args) == 0 {
		return nil, fmt.Errorf("TypeError: next() missing required argument")
	}
	switch it := args[0].(type) {
	case *IteratorObject:
		if it.Index >= len(it.Items) {
			if len(args) > 1 {
				return args[1], nil
			}
			return nil, fmt.Errorf("StopIteration")
		}
		val := it.Items[it.Index]
		it.Index++
		return val, nil
	case *RangeIterator:
		v, ok := it.Next()
		if !ok {
			if len(args) > 1 {
				return args[1], nil
			}
			return nil, fmt.Errorf("StopIteration")
		}
		return v, nil
	case *GeneratorObject:
		v, ok := it.Next()
		if !ok {
			if len(args) > 1 {
				return args[1], nil
			}
			return nil, fmt.Errorf("StopIteration")
		}
		return v, nil
	}
	return nil, fmt.Errorf("TypeError: '%s' object is not an iterator", args[0].Type())
}

func builtinComplex(args ...Value) (Value, error) {
	if len(args) == 0 {
		return ComplexValue{Real: 0, Imag: 0}, nil
	}
	r, _ := ToFloat(args[0])
	var i float64 = 0
	if len(args) > 1 {
		i, _ = ToFloat(args[1])
	}
	return ComplexValue{Real: r, Imag: i}, nil
}

func builtinBytes(args ...Value) (Value, error) {
	if len(args) == 0 {
		return BytesValue([]byte{}), nil
	}
	switch v := args[0].(type) {
	case StringValue:
		return BytesValue([]byte(string(v))), nil
	case BytesValue:
		return v, nil
	case *ByteArrayObject:
		copied := make([]byte, len(v.Bytes))
		copy(copied, v.Bytes)
		return BytesValue(copied), nil
	case IntValue:
		return BytesValue(make([]byte, int(v))), nil
	case *ListObject:
		b := make([]byte, len(v.Elements))
		for i, el := range v.Elements {
			n, _ := ToInt(el)
			b[i] = byte(n)
		}
		return BytesValue(b), nil
	}
	return BytesValue([]byte{}), nil
}

func builtinByteArray(args ...Value) (Value, error) {
	b, err := builtinBytes(args...)
	if err != nil {
		return nil, err
	}
	bv := b.(BytesValue)
	data := make([]byte, len(bv))
	copy(data, bv)
	return &ByteArrayObject{Bytes: data}, nil
}

func builtinFrozenset(args ...Value) (Value, error) {
	if len(args) == 0 {
		return &FrozensetObject{Elements: make(map[string]Value)}, nil
	}
	els := ExtractIterable(args[0])
	m := make(map[string]Value, len(els))
	for _, el := range els {
		m[el.HashKey()] = el
	}
	return &FrozensetObject{Elements: m}, nil
}

func builtinMemoryView(args ...Value) (Value, error) {
	if len(args) == 0 {
		return nil, fmt.Errorf("TypeError: memoryview() requires an argument")
	}
	switch v := args[0].(type) {
	case BytesValue:
		return &MemoryViewObject{Obj: v}, nil
	case *ByteArrayObject:
		return &MemoryViewObject{Obj: v}, nil
	}
	return nil, fmt.Errorf("TypeError: a bytes-like object is required, not '%s'", args[0].Type())
}

func builtinClassMethod(args ...Value) (Value, error) {
	if len(args) == 0 {
		return nil, fmt.Errorf("TypeError: classmethod() takes 1 argument")
	}
	return &ClassMethodObject{Func: args[0]}, nil
}

func builtinStaticMethod(args ...Value) (Value, error) {
	if len(args) == 0 {
		return nil, fmt.Errorf("TypeError: staticmethod() takes 1 argument")
	}
	return &StaticMethodObject{Func: args[0]}, nil
}

func builtinProperty(args ...Value) (Value, error) {
	p := &PropertyObject{}
	if len(args) > 0 {
		p.FGet = args[0]
	}
	if len(args) > 1 {
		p.FSet = args[1]
	}
	if len(args) > 2 {
		p.FDel = args[2]
	}
	return p, nil
}

func ExtractIterable(v Value) []Value {
	switch obj := v.(type) {
	case *ListObject:
		return obj.Elements
	case *TupleObject:
		return obj.Elements
	case *SetObject:
		els := make([]Value, 0, len(obj.Elements))
		for _, e := range obj.Elements {
			els = append(els, e)
		}
		return els
	case *DictObject:
		keys := make([]Value, 0, len(obj.Pairs))
		for _, p := range obj.Pairs {
			keys = append(keys, p.Key)
		}
		return keys
	case StringValue:
		var chars []Value
		for _, ch := range []rune(string(obj)) {
			chars = append(chars, StringValue(string(ch)))
		}
		return chars
	case *RangeObject:
		var nums []Value
		if obj.Step > 0 {
			for i := obj.Start; i < obj.Stop; i += obj.Step {
				nums = append(nums, IntValue(i))
			}
		} else if obj.Step < 0 {
			for i := obj.Start; i > obj.Stop; i += obj.Step {
				nums = append(nums, IntValue(i))
			}
		}
		return nums
	case *IteratorObject:
		return obj.Items[obj.Index:]
	case *RangeIterator:

		var items []Value
		for {
			v, ok := obj.Next()
			if !ok {
				break
			}
			items = append(items, v)
		}
		return items
	case *GeneratorObject:
		var items []Value
		for {
			v, ok := obj.Next()
			if !ok {
				break
			}
			items = append(items, v)
		}
		return items
	}
	return []Value{}
}

func LessThan(a, b Value) bool {
	if a.Type() == TypeInt && b.Type() == TypeInt {
		return a.(IntValue) < b.(IntValue)
	}
	if a.Type() == TypeFloat && b.Type() == TypeFloat {
		return a.(FloatValue) < b.(FloatValue)
	}
	if IsNumber(a) && IsNumber(b) {
		fa, _ := ToFloat(a)
		fb, _ := ToFloat(b)
		return fa < fb
	}
	if a.Type() == TypeString && b.Type() == TypeString {
		return a.(StringValue) < b.(StringValue)
	}
	return false
}

func callListMethod(obj *ListObject, name string, args []Value) (Value, error) {
	switch name {
	case "append":
		if len(args) != 1 {
			return nil, fmt.Errorf("TypeError: append() takes exactly one argument")
		}
		obj.Elements = append(obj.Elements, args[0])
		return None, nil
	case "pop":
		if len(obj.Elements) == 0 {
			return nil, fmt.Errorf("IndexError: pop from empty list")
		}
		idx := len(obj.Elements) - 1
		if len(args) == 1 {
			i, _ := ToInt(args[0])
			idx = int(i)
			if idx < 0 {
				idx += len(obj.Elements)
			}
		}
		if idx < 0 || idx >= len(obj.Elements) {
			return nil, fmt.Errorf("IndexError: pop index out of range")
		}
		val := obj.Elements[idx]
		obj.Elements = append(obj.Elements[:idx], obj.Elements[idx+1:]...)
		return val, nil
	case "extend":
		if len(args) != 1 {
			return nil, fmt.Errorf("TypeError: extend() takes exactly one argument")
		}
		obj.Elements = append(obj.Elements, ExtractIterable(args[0])...)
		return None, nil
	case "insert":
		if len(args) != 2 {
			return nil, fmt.Errorf("TypeError: insert() takes exactly 2 arguments")
		}
		idx, _ := ToInt(args[0])
		i := int(idx)
		if i < 0 {
			i += len(obj.Elements)
		}
		if i < 0 {
			i = 0
		}
		if i > len(obj.Elements) {
			i = len(obj.Elements)
		}
		obj.Elements = append(obj.Elements[:i], append([]Value{args[1]}, obj.Elements[i:]...)...)
		return None, nil
	case "remove":
		if len(args) != 1 {
			return nil, fmt.Errorf("TypeError: remove() takes exactly one argument")
		}
		for i, e := range obj.Elements {
			if e.Equals(args[0]) {
				obj.Elements = append(obj.Elements[:i], obj.Elements[i+1:]...)
				return None, nil
			}
		}
		return nil, fmt.Errorf("ValueError: list.remove(x): x not in list")
	case "index":
		if len(args) == 0 {
			return nil, fmt.Errorf("TypeError: index() requires item argument")
		}
		for i, el := range obj.Elements {
			if el.Equals(args[0]) {
				return IntValue(i), nil
			}
		}
		return nil, fmt.Errorf("ValueError: '%s' is not in list", args[0].Inspect())
	case "count":
		count := 0
		if len(args) > 0 {
			for _, el := range obj.Elements {
				if el.Equals(args[0]) {
					count++
				}
			}
		}
		return IntValue(count), nil
	case "reverse":
		for i, j := 0, len(obj.Elements)-1; i < j; i, j = i+1, j-1 {
			obj.Elements[i], obj.Elements[j] = obj.Elements[j], obj.Elements[i]
		}
		return None, nil
	case "sort":
		sort.SliceStable(obj.Elements, func(i, j int) bool { return LessThan(obj.Elements[i], obj.Elements[j]) })
		return None, nil
	case "clear":
		obj.Elements = []Value{}
		return None, nil
	case "copy":
		cp := make([]Value, len(obj.Elements))
		copy(cp, obj.Elements)
		return NewList(cp...), nil
	}
	return nil, fmt.Errorf("AttributeError: 'list' object has no attribute '%s'", name)
}

func callDictMethod(obj *DictObject, name string, args []Value) (Value, error) {
	switch name {
	case "keys":
		var keys []Value
		for _, p := range obj.Pairs {
			keys = append(keys, p.Key)
		}
		return NewList(keys...), nil
	case "values":
		var vals []Value
		for _, p := range obj.Pairs {
			vals = append(vals, p.Value)
		}
		return NewList(vals...), nil
	case "items":
		var items []Value
		for _, p := range obj.Pairs {
			items = append(items, NewTuple(p.Key, p.Value))
		}
		return NewList(items...), nil
	case "get":
		if len(args) == 0 {
			return nil, fmt.Errorf("TypeError: get() requires key")
		}
		if val, ok := obj.Get(args[0]); ok {
			return val, nil
		}
		if len(args) > 1 {
			return args[1], nil
		}
		return None, nil
	case "pop":
		if len(args) == 0 {
			return nil, fmt.Errorf("TypeError: pop() requires key")
		}
		if val, ok := obj.Get(args[0]); ok {
			obj.Delete(args[0])
			return val, nil
		}
		if len(args) > 1 {
			return args[1], nil
		}
		return nil, fmt.Errorf("KeyError: %s", args[0].Inspect())
	case "update":
		if len(args) == 1 {
			if d, ok := args[0].(*DictObject); ok {
				for _, p := range d.Pairs {
					obj.Set(p.Key, p.Value)
				}
			}
		}
		return None, nil
	case "setdefault":
		if len(args) < 1 {
			return nil, fmt.Errorf("TypeError: setdefault() requires at least 1 argument")
		}
		if val, ok := obj.Get(args[0]); ok {
			return val, nil
		}
		var def Value = None
		if len(args) > 1 {
			def = args[1]
		}
		obj.Set(args[0], def)
		return def, nil
	case "clear":
		obj.Pairs = make(map[string]DictPair)
		return None, nil
	case "copy":
		nd := NewDict()
		for _, p := range obj.Pairs {
			nd.Set(p.Key, p.Value)
		}
		return nd, nil
	}
	return nil, fmt.Errorf("AttributeError: 'dict' object has no attribute '%s'", name)
}

func callStringMethod(obj StringValue, name string, args []Value) (Value, error) {
	s := string(obj)
	switch name {
	case "upper":
		return StringValue(strings.ToUpper(s)), nil
	case "lower":
		return StringValue(strings.ToLower(s)), nil
	case "strip":
		if len(args) > 0 {
			cut := args[0].Inspect()
			if sv, ok := args[0].(StringValue); ok {
				cut = string(sv)
			}
			return StringValue(strings.Trim(s, cut)), nil
		}
		return StringValue(strings.TrimSpace(s)), nil
	case "lstrip":
		if len(args) > 0 {
			cut := args[0].Inspect()
			if sv, ok := args[0].(StringValue); ok {
				cut = string(sv)
			}
			return StringValue(strings.TrimLeft(s, cut)), nil
		}
		return StringValue(strings.TrimLeft(s, " \t\n\r")), nil
	case "rstrip":
		if len(args) > 0 {
			cut := args[0].Inspect()
			if sv, ok := args[0].(StringValue); ok {
				cut = string(sv)
			}
			return StringValue(strings.TrimRight(s, cut)), nil
		}
		return StringValue(strings.TrimRight(s, " \t\n\r")), nil
	case "split":
		sep := " "
		maxn := -1
		if len(args) > 0 && args[0] != None {
			if sv, ok := args[0].(StringValue); ok {
				sep = string(sv)
			} else {
				sep = args[0].Inspect()
			}
		}
		if len(args) > 1 {
			if n, ok := ToInt(args[1]); ok {
				maxn = int(n)
			}
		}
		var parts []string
		if sep == " " && len(args) == 0 {
			parts = strings.Fields(s)
		} else {
			n := -1
			if maxn >= 0 {
				n = maxn + 1
			}
			parts = strings.SplitN(s, sep, n)
		}
		var res []Value
		for _, p := range parts {
			res = append(res, StringValue(p))
		}
		return NewList(res...), nil
	case "join":
		if len(args) != 1 {
			return nil, fmt.Errorf("TypeError: join() takes exactly one argument")
		}
		parts := ExtractIterable(args[0])
		strs := make([]string, len(parts))
		for i, p := range parts {
			if sv, ok := p.(StringValue); ok {
				strs[i] = string(sv)
			} else {
				strs[i] = p.Inspect()
			}
		}
		return StringValue(strings.Join(strs, s)), nil
	case "replace":
		if len(args) < 2 {
			return nil, fmt.Errorf("TypeError: replace() takes at least 2 arguments")
		}
		oldStr := args[0].Inspect()
		if sv, ok := args[0].(StringValue); ok {
			oldStr = string(sv)
		}
		newStr := args[1].Inspect()
		if sv, ok := args[1].(StringValue); ok {
			newStr = string(sv)
		}
		n := -1
		if len(args) > 2 {
			if v, ok := ToInt(args[2]); ok {
				n = int(v)
			}
		}
		return StringValue(strings.Replace(s, oldStr, newStr, n)), nil
	case "startswith":
		if len(args) != 1 {
			return nil, fmt.Errorf("TypeError: startswith() takes one argument")
		}
		prefix := args[0].Inspect()
		if sv, ok := args[0].(StringValue); ok {
			prefix = string(sv)
		}
		return BoolValue(strings.HasPrefix(s, prefix)), nil
	case "endswith":
		if len(args) != 1 {
			return nil, fmt.Errorf("TypeError: endswith() takes one argument")
		}
		suffix := args[0].Inspect()
		if sv, ok := args[0].(StringValue); ok {
			suffix = string(sv)
		}
		return BoolValue(strings.HasSuffix(s, suffix)), nil
	case "find":
		if len(args) == 0 {
			return nil, fmt.Errorf("TypeError: find() takes at least 1 argument")
		}
		target := args[0].Inspect()
		if sv, ok := args[0].(StringValue); ok {
			target = string(sv)
		}
		runes := []rune(s)
		start := 0
		end := len(runes)
		if len(args) > 1 {
			if v, ok := ToInt(args[1]); ok {
				start = int(v)
				if start < 0 {
					start += len(runes)
					if start < 0 {
						start = 0
					}
				} else if start > len(runes) {
					start = len(runes)
				}
			}
		}
		if len(args) > 2 {
			if v, ok := ToInt(args[2]); ok {
				end = int(v)
				if end < 0 {
					end += len(runes)
					if end < 0 {
						end = 0
					}
				} else if end > len(runes) {
					end = len(runes)
				}
			}
		}
		if start > end {
			return IntValue(-1), nil
		}
		subStr := string(runes[start:end])
		byteIdx := strings.Index(subStr, target)
		if byteIdx == -1 {
			return IntValue(-1), nil
		}
		relRuneIdx := len([]rune(subStr[:byteIdx]))
		return IntValue(int64(start + relRuneIdx)), nil
	case "rfind":
		if len(args) == 0 {
			return nil, fmt.Errorf("TypeError: rfind() takes at least 1 argument")
		}
		target := args[0].Inspect()
		if sv, ok := args[0].(StringValue); ok {
			target = string(sv)
		}
		runes := []rune(s)
		start := 0
		end := len(runes)
		if len(args) > 1 {
			if v, ok := ToInt(args[1]); ok {
				start = int(v)
				if start < 0 {
					start += len(runes)
					if start < 0 {
						start = 0
					}
				} else if start > len(runes) {
					start = len(runes)
				}
			}
		}
		if len(args) > 2 {
			if v, ok := ToInt(args[2]); ok {
				end = int(v)
				if end < 0 {
					end += len(runes)
					if end < 0 {
						end = 0
					}
				} else if end > len(runes) {
					end = len(runes)
				}
			}
		}
		if start > end {
			return IntValue(-1), nil
		}
		subStr := string(runes[start:end])
		byteIdx := strings.LastIndex(subStr, target)
		if byteIdx == -1 {
			return IntValue(-1), nil
		}
		relRuneIdx := len([]rune(subStr[:byteIdx]))
		return IntValue(int64(start + relRuneIdx)), nil
	case "index":
		if len(args) == 0 {
			return nil, fmt.Errorf("TypeError: index() takes at least 1 argument")
		}
		target := args[0].Inspect()
		if sv, ok := args[0].(StringValue); ok {
			target = string(sv)
		}
		runes := []rune(s)
		start := 0
		end := len(runes)
		if len(args) > 1 {
			if v, ok := ToInt(args[1]); ok {
				start = int(v)
				if start < 0 {
					start += len(runes)
					if start < 0 {
						start = 0
					}
				} else if start > len(runes) {
					start = len(runes)
				}
			}
		}
		if len(args) > 2 {
			if v, ok := ToInt(args[2]); ok {
				end = int(v)
				if end < 0 {
					end += len(runes)
					if end < 0 {
						end = 0
					}
				} else if end > len(runes) {
					end = len(runes)
				}
			}
		}
		if start > end {
			return nil, fmt.Errorf("ValueError: substring not found")
		}
		subStr := string(runes[start:end])
		byteIdx := strings.Index(subStr, target)
		if byteIdx == -1 {
			return nil, fmt.Errorf("ValueError: substring not found")
		}
		relRuneIdx := len([]rune(subStr[:byteIdx]))
		return IntValue(int64(start + relRuneIdx)), nil
	case "rindex":
		if len(args) == 0 {
			return nil, fmt.Errorf("TypeError: rindex() takes at least 1 argument")
		}
		target := args[0].Inspect()
		if sv, ok := args[0].(StringValue); ok {
			target = string(sv)
		}
		runes := []rune(s)
		start := 0
		end := len(runes)
		if len(args) > 1 {
			if v, ok := ToInt(args[1]); ok {
				start = int(v)
				if start < 0 {
					start += len(runes)
					if start < 0 {
						start = 0
					}
				} else if start > len(runes) {
					start = len(runes)
				}
			}
		}
		if len(args) > 2 {
			if v, ok := ToInt(args[2]); ok {
				end = int(v)
				if end < 0 {
					end += len(runes)
					if end < 0 {
						end = 0
					}
				} else if end > len(runes) {
					end = len(runes)
				}
			}
		}
		if start > end {
			return nil, fmt.Errorf("ValueError: substring not found")
		}
		subStr := string(runes[start:end])
		byteIdx := strings.LastIndex(subStr, target)
		if byteIdx == -1 {
			return nil, fmt.Errorf("ValueError: substring not found")
		}
		relRuneIdx := len([]rune(subStr[:byteIdx]))
		return IntValue(int64(start + relRuneIdx)), nil
	case "count":
		if len(args) == 0 {
			return nil, fmt.Errorf("TypeError: count() takes at least 1 argument")
		}
		return IntValue(int64(strings.Count(s, args[0].Inspect()))), nil
	case "format":
		result := s
		for i, a := range args {
			result = strings.Replace(result, fmt.Sprintf("{%d}", i), a.Inspect(), 1)
		}
		return StringValue(result), nil
	case "isdigit":
		runes := []rune(s)
		if len(runes) == 0 {
			return BoolValue(false), nil
		}
		for _, r := range runes {
			if !unicode.IsDigit(r) {
				return BoolValue(false), nil
			}
		}
		return BoolValue(true), nil
	case "isnumeric":
		runes := []rune(s)
		if len(runes) == 0 {
			return BoolValue(false), nil
		}
		for _, r := range runes {
			if !unicode.IsNumber(r) && !unicode.IsDigit(r) {
				return BoolValue(false), nil
			}
		}
		return BoolValue(true), nil
	case "isalpha":
		runes := []rune(s)
		if len(runes) == 0 {
			return BoolValue(false), nil
		}
		for _, r := range runes {
			if !unicode.IsLetter(r) {
				return BoolValue(false), nil
			}
		}
		return BoolValue(true), nil
	case "isalnum":
		runes := []rune(s)
		if len(runes) == 0 {
			return BoolValue(false), nil
		}
		for _, r := range runes {
			if !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsNumber(r) {
				return BoolValue(false), nil
			}
		}
		return BoolValue(true), nil
	case "isspace":
		runes := []rune(s)
		if len(runes) == 0 {
			return BoolValue(false), nil
		}
		for _, r := range runes {
			if !unicode.IsSpace(r) {
				return BoolValue(false), nil
			}
		}
		return BoolValue(true), nil
	case "isupper":
		runes := []rune(s)
		hasCased := false
		for _, r := range runes {
			if unicode.IsUpper(r) {
				hasCased = true
			} else if unicode.IsLower(r) || unicode.IsTitle(r) {
				return BoolValue(false), nil
			}
		}
		return BoolValue(hasCased), nil
	case "islower":
		runes := []rune(s)
		hasCased := false
		for _, r := range runes {
			if unicode.IsLower(r) {
				hasCased = true
			} else if unicode.IsUpper(r) || unicode.IsTitle(r) {
				return BoolValue(false), nil
			}
		}
		return BoolValue(hasCased), nil
	case "title":
		return StringValue(strings.Title(s)), nil
	case "capitalize":
		runes := []rune(s)
		if len(runes) == 0 {
			return StringValue(""), nil
		}
		first := unicode.ToUpper(runes[0])
		rest := strings.ToLower(string(runes[1:]))
		return StringValue(string(first) + rest), nil
	case "zfill":
		if len(args) != 1 {
			return nil, fmt.Errorf("TypeError: zfill() takes one argument")
		}
		w, _ := ToInt(args[0])
		runes := []rune(s)
		runeLen := int64(len(runes))
		if runeLen >= w {
			return obj, nil
		}
		pad := int(w - runeLen)
		if len(runes) > 0 && (runes[0] == '+' || runes[0] == '-') {
			return StringValue(string(runes[:1]) + strings.Repeat("0", pad) + string(runes[1:])), nil
		}
		return StringValue(strings.Repeat("0", pad) + s), nil
	case "center":
		if len(args) == 0 {
			return nil, fmt.Errorf("TypeError: center() requires width argument")
		}
		w, _ := ToInt(args[0])
		fill := " "
		if len(args) > 1 {
			fill = args[1].Inspect()
			if sv, ok := args[1].(StringValue); ok {
				fill = string(sv)
			}
		}
		if fill == "" {
			fill = " "
		}
		runes := []rune(s)
		extra := int(w) - len(runes)
		if extra <= 0 {
			return obj, nil
		}
		left := extra / 2
		right := extra - left
		return StringValue(strings.Repeat(fill, left) + s + strings.Repeat(fill, right)), nil
	case "ljust":
		if len(args) == 0 {
			return nil, fmt.Errorf("TypeError: ljust() requires width argument")
		}
		w, _ := ToInt(args[0])
		fill := " "
		if len(args) > 1 {
			fill = args[1].Inspect()
			if sv, ok := args[1].(StringValue); ok {
				fill = string(sv)
			}
		}
		if fill == "" {
			fill = " "
		}
		runes := []rune(s)
		extra := int(w) - len(runes)
		if extra <= 0 {
			return obj, nil
		}
		return StringValue(s + strings.Repeat(fill, extra)), nil
	case "rjust":
		if len(args) == 0 {
			return nil, fmt.Errorf("TypeError: rjust() requires width argument")
		}
		w, _ := ToInt(args[0])
		fill := " "
		if len(args) > 1 {
			fill = args[1].Inspect()
			if sv, ok := args[1].(StringValue); ok {
				fill = string(sv)
			}
		}
		if fill == "" {
			fill = " "
		}
		runes := []rune(s)
		extra := int(w) - len(runes)
		if extra <= 0 {
			return obj, nil
		}
		return StringValue(strings.Repeat(fill, extra) + s), nil
	case "encode":
		return StringValue(s), nil
	}
	return nil, fmt.Errorf("AttributeError: 'str' object has no attribute '%s'", name)
}

func callSetMethod(obj *SetObject, name string, args []Value) (Value, error) {
	switch name {
	case "add":
		if len(args) != 1 {
			return nil, fmt.Errorf("TypeError: add() takes exactly one argument")
		}
		obj.Elements[args[0].HashKey()] = args[0]
		return None, nil
	case "remove":
		if len(args) != 1 {
			return nil, fmt.Errorf("TypeError: remove() takes exactly one argument")
		}
		k := args[0].HashKey()
		if _, ok := obj.Elements[k]; !ok {
			return nil, fmt.Errorf("KeyError: %s", args[0].Inspect())
		}
		delete(obj.Elements, k)
		return None, nil
	case "discard":
		if len(args) != 1 {
			return nil, fmt.Errorf("TypeError: discard() takes exactly one argument")
		}
		delete(obj.Elements, args[0].HashKey())
		return None, nil
	case "pop":
		for k, v := range obj.Elements {
			delete(obj.Elements, k)
			return v, nil
		}
		return nil, fmt.Errorf("KeyError: 'pop from an empty set'")
	case "clear":
		obj.Elements = make(map[string]Value)
		return None, nil
	case "union":
		ns := NewSet()
		for k, v := range obj.Elements {
			ns.Elements[k] = v
		}
		if len(args) > 0 {
			for _, it := range ExtractIterable(args[0]) {
				ns.Elements[it.HashKey()] = it
			}
		}
		return ns, nil
	case "intersection":
		ns := NewSet()
		if len(args) > 0 {
			other := ExtractIterable(args[0])
			om := make(map[string]bool, len(other))
			for _, it := range other {
				om[it.HashKey()] = true
			}
			for k, v := range obj.Elements {
				if om[k] {
					ns.Elements[k] = v
				}
			}
		}
		return ns, nil
	case "difference":
		ns := NewSet()
		if len(args) > 0 {
			other := ExtractIterable(args[0])
			om := make(map[string]bool, len(other))
			for _, it := range other {
				om[it.HashKey()] = true
			}
			for k, v := range obj.Elements {
				if !om[k] {
					ns.Elements[k] = v
				}
			}
		} else {
			for k, v := range obj.Elements {
				ns.Elements[k] = v
			}
		}
		return ns, nil
	case "issubset":
		if len(args) != 1 {
			return nil, fmt.Errorf("TypeError: issubset() takes one argument")
		}
		other := ExtractIterable(args[0])
		om := make(map[string]bool, len(other))
		for _, it := range other {
			om[it.HashKey()] = true
		}
		for k := range obj.Elements {
			if !om[k] {
				return BoolValue(false), nil
			}
		}
		return BoolValue(true), nil
	case "issuperset":
		if len(args) != 1 {
			return nil, fmt.Errorf("TypeError: issuperset() takes one argument")
		}
		for _, it := range ExtractIterable(args[0]) {
			if _, ok := obj.Elements[it.HashKey()]; !ok {
				return BoolValue(false), nil
			}
		}
		return BoolValue(true), nil
	}
	return nil, fmt.Errorf("AttributeError: 'set' object has no attribute '%s'", name)
}

func listAttrFunc(obj *ListObject, name string) Value {
	return &BuiltinFunction{Name: name, Fn: func(args ...Value) (Value, error) { return callListMethod(obj, name, args) }}
}
func dictAttrFunc(obj *DictObject, name string) Value {
	return &BuiltinFunction{Name: name, Fn: func(args ...Value) (Value, error) { return callDictMethod(obj, name, args) }}
}
func strAttrFunc(obj StringValue, name string) Value {
	return &BuiltinFunction{Name: name, Fn: func(args ...Value) (Value, error) { return callStringMethod(obj, name, args) }}
}
func setAttrFunc(obj *SetObject, name string) Value {
	return &BuiltinFunction{Name: name, Fn: func(args ...Value) (Value, error) { return callSetMethod(obj, name, args) }}
}
