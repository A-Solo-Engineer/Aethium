package stdlib

import (
	"fmt"

	"aethium/pkg/vm"
)

func initCopyModule() *vm.ModuleObject {
	m := vm.NewModule("copy")

	m.Exports["copy"] = &vm.BuiltinFunction{
		Name: "copy",
		Fn: func(args ...vm.Value) (vm.Value, error) {
			if len(args) < 1 {
				return nil, fmt.Errorf("TypeError: copy() missing required argument")
			}
			return shallowCopy(args[0]), nil
		},
	}

	m.Exports["deepcopy"] = &vm.BuiltinFunction{
		Name: "deepcopy",
		Fn: func(args ...vm.Value) (vm.Value, error) {
			if len(args) < 1 {
				return nil, fmt.Errorf("TypeError: deepcopy() missing required argument")
			}
			memo := make(map[string]vm.Value)
			return deepCopy(args[0], memo), nil
		},
	}

	return m
}

func shallowCopy(val vm.Value) vm.Value {
	switch v := val.(type) {
	case *vm.ListObject:
		els := make([]vm.Value, len(v.Elements))
		copy(els, v.Elements)
		return vm.NewList(els...)
	case *vm.DictObject:
		d := vm.NewDict()
		for _, p := range v.Pairs {
			d.Set(p.Key, p.Value)
		}
		return d
	case *vm.SetObject:
		els := make(map[string]vm.Value, len(v.Elements))
		for k, el := range v.Elements {
			els[k] = el
		}
		return &vm.SetObject{Elements: els}
	case *vm.ByteArrayObject:
		b := make([]byte, len(v.Bytes))
		copy(b, v.Bytes)
		return &vm.ByteArrayObject{Bytes: b}
	case *vm.InstanceObject:
		inst := vm.NewInstance(v.Class)
		for k, f := range v.Fields {
			inst.Fields[k] = f
		}
		return inst
	default:
		return val
	}
}

func deepCopy(val vm.Value, memo map[string]vm.Value) vm.Value {
	if val == nil {
		return vm.None
	}
	key := val.HashKey()
	if cached, ok := memo[key]; ok {
		return cached
	}

	switch v := val.(type) {
	case *vm.ListObject:
		newList := vm.NewList()
		memo[key] = newList
		for _, el := range v.Elements {
			newList.Elements = append(newList.Elements, deepCopy(el, memo))
		}
		return newList

	case *vm.TupleObject:
		newEls := make([]vm.Value, len(v.Elements))
		for i, el := range v.Elements {
			newEls[i] = deepCopy(el, memo)
		}
		newTup := vm.NewTuple(newEls...)
		memo[key] = newTup
		return newTup

	case *vm.DictObject:
		newDict := vm.NewDict()
		memo[key] = newDict
		for _, p := range v.Pairs {
			k := deepCopy(p.Key, memo)
			valCopy := deepCopy(p.Value, memo)
			newDict.Set(k, valCopy)
		}
		return newDict

	case *vm.SetObject:
		newSet := &vm.SetObject{Elements: make(map[string]vm.Value)}
		memo[key] = newSet
		for _, el := range v.Elements {
			elCopy := deepCopy(el, memo)
			newSet.Elements[elCopy.HashKey()] = elCopy
		}
		return newSet

	case *vm.ByteArrayObject:
		b := make([]byte, len(v.Bytes))
		copy(b, v.Bytes)
		newBa := &vm.ByteArrayObject{Bytes: b}
		memo[key] = newBa
		return newBa

	case *vm.InstanceObject:
		inst := vm.NewInstance(v.Class)
		memo[key] = inst
		for k, f := range v.Fields {
			inst.Fields[k] = deepCopy(f, memo)
		}
		return inst

	default:
		return val
	}
}
