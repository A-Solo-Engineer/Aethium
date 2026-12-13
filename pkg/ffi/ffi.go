package ffi

import (
	"fmt"
	"reflect"
	"sync"

	"aethium/pkg/vm"
)

type GoFunction func(args ...vm.Value) (vm.Value, error)

type Registry struct {
	mu        sync.RWMutex
	functions map[string]GoFunction
	modules   map[string]map[string]GoFunction
}

var DefaultRegistry = NewRegistry()

func NewRegistry() *Registry {
	return &Registry{
		functions: make(map[string]GoFunction),
		modules:   make(map[string]map[string]GoFunction),
	}
}

func (r *Registry) RegisterFunction(name string, fn GoFunction) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.functions[name] = fn
}

func (r *Registry) RegisterModule(modName string, funcs map[string]GoFunction) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.modules[modName] = funcs
}

func (r *Registry) LookupFunction(name string) (GoFunction, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	fn, ok := r.functions[name]
	return fn, ok
}

func (r *Registry) AllFunctions() map[string]GoFunction {
	r.mu.RLock()
	defer r.mu.RUnlock()
	res := make(map[string]GoFunction, len(r.functions))
	for k, v := range r.functions {
		res[k] = v
	}
	return res
}

func (r *Registry) AllModules() map[string]map[string]GoFunction {
	r.mu.RLock()
	defer r.mu.RUnlock()
	res := make(map[string]map[string]GoFunction, len(r.modules))
	for modName, funcs := range r.modules {
		modCopy := make(map[string]GoFunction, len(funcs))
		for k, v := range funcs {
			modCopy[k] = v
		}
		res[modName] = modCopy
	}
	return res
}

func (r *Registry) ExportModule(modName string) (*vm.ModuleObject, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	funcs, ok := r.modules[modName]
	if !ok {
		return nil, false
	}
	mod := vm.NewModule(modName)
	for fnName, goFn := range funcs {
		captured := goFn
		mod.Exports[fnName] = &vm.BuiltinFunction{
			Name: fnName,
			Fn: func(args ...vm.Value) (vm.Value, error) {
				return captured(args...)
			},
		}
	}
	return mod, true
}

// ToGoValue converts an Aethium vm.Value to a standard Go value.
func ToGoValue(v vm.Value) (interface{}, error) {
	if v == nil {
		return nil, nil
	}
	switch val := v.(type) {
	case vm.NoneVal:
		return nil, nil
	case vm.IntValue:
		return int64(val), nil
	case vm.FloatValue:
		return float64(val), nil
	case vm.BoolValue:
		return bool(val), nil
	case vm.StringValue:
		return string(val), nil
	case vm.BytesValue:
		return []byte(val), nil
	case *vm.ListObject:
		res := make([]interface{}, len(val.Elements))
		for i, el := range val.Elements {
			converted, err := ToGoValue(el)
			if err != nil {
				return nil, err
			}
			res[i] = converted
		}
		return res, nil
	case *vm.TupleObject:
		res := make([]interface{}, len(val.Elements))
		for i, el := range val.Elements {
			converted, err := ToGoValue(el)
			if err != nil {
				return nil, err
			}
			res[i] = converted
		}
		return res, nil
	case *vm.DictObject:
		res := make(map[string]interface{})
		for _, pair := range val.Pairs {
			kStr := pair.Key.Inspect()
			converted, err := ToGoValue(pair.Value)
			if err != nil {
				return nil, err
			}
			res[kStr] = converted
		}
		return res, nil
	case *vm.SetObject:
		res := make([]interface{}, 0, len(val.Elements))
		for _, el := range val.Elements {
			converted, err := ToGoValue(el)
			if err != nil {
				return nil, err
			}
			res = append(res, converted)
		}
		return res, nil
	case *vm.ExceptionObject:
		return val, nil
	default:
		return val, nil
	}
}

// ToAethiumValue converts a Go value into an Aethium vm.Value.
func ToAethiumValue(val interface{}) (vm.Value, error) {
	if val == nil {
		return vm.None, nil
	}
	switch v := val.(type) {
	case vm.Value:
		return v, nil
	case bool:
		return vm.BoolValue(v), nil
	case int:
		return vm.IntValue(v), nil
	case int8:
		return vm.IntValue(v), nil
	case int16:
		return vm.IntValue(v), nil
	case int32:
		return vm.IntValue(v), nil
	case int64:
		return vm.IntValue(v), nil
	case uint:
		return vm.IntValue(v), nil
	case uint8:
		return vm.IntValue(v), nil
	case uint16:
		return vm.IntValue(v), nil
	case uint32:
		return vm.IntValue(v), nil
	case uint64:
		return vm.IntValue(v), nil
	case float32:
		return vm.FloatValue(v), nil
	case float64:
		return vm.FloatValue(v), nil
	case string:
		return vm.StringValue(v), nil
	case []byte:
		return vm.BytesValue(v), nil
	case error:
		return vm.WrapError(v), nil
	case []interface{}:
		elements := make([]vm.Value, len(v))
		for i, el := range v {
			converted, err := ToAethiumValue(el)
			if err != nil {
				return nil, err
			}
			elements[i] = converted
		}
		return vm.NewList(elements...), nil
	case []string:
		elements := make([]vm.Value, len(v))
		for i, el := range v {
			elements[i] = vm.StringValue(el)
		}
		return vm.NewList(elements...), nil
	case []int:
		elements := make([]vm.Value, len(v))
		for i, el := range v {
			elements[i] = vm.IntValue(el)
		}
		return vm.NewList(elements...), nil
	case []float64:
		elements := make([]vm.Value, len(v))
		for i, el := range v {
			elements[i] = vm.FloatValue(el)
		}
		return vm.NewList(elements...), nil
	case map[string]interface{}:
		dict := vm.NewDict()
		for k, item := range v {
			converted, err := ToAethiumValue(item)
			if err != nil {
				return nil, err
			}
			dict.Set(vm.StringValue(k), converted)
		}
		return dict, nil
	case map[string]string:
		dict := vm.NewDict()
		for k, item := range v {
			dict.Set(vm.StringValue(k), vm.StringValue(item))
		}
		return dict, nil
	case map[string]int:
		dict := vm.NewDict()
		for k, item := range v {
			dict.Set(vm.StringValue(k), vm.IntValue(item))
		}
		return dict, nil
	default:
		// Use reflection for structs or arbitrary slices/maps
		rv := reflect.ValueOf(val)
		switch rv.Kind() {
		case reflect.Slice, reflect.Array:
			elements := make([]vm.Value, rv.Len())
			for i := 0; i < rv.Len(); i++ {
				converted, err := ToAethiumValue(rv.Index(i).Interface())
				if err != nil {
					return nil, err
				}
				elements[i] = converted
			}
			return vm.NewList(elements...), nil
		case reflect.Map:
			dict := vm.NewDict()
			for _, key := range rv.MapKeys() {
				kVal, err := ToAethiumValue(key.Interface())
				if err != nil {
					return nil, err
				}
				vVal, err := ToAethiumValue(rv.MapIndex(key).Interface())
				if err != nil {
					return nil, err
				}
				dict.Set(kVal, vVal)
			}
			return dict, nil
		case reflect.Struct:
			dict := vm.NewDict()
			rt := rv.Type()
			for i := 0; i < rt.NumField(); i++ {
				field := rt.Field(i)
				if !field.IsExported() {
					continue
				}
				fVal, err := ToAethiumValue(rv.Field(i).Interface())
				if err != nil {
					return nil, err
				}
				dict.Set(vm.StringValue(field.Name), fVal)
			}
			return dict, nil
		case reflect.Ptr:
			if rv.IsNil() {
				return vm.None, nil
			}
			return ToAethiumValue(rv.Elem().Interface())
		default:
			return vm.StringValue(fmt.Sprintf("%v", val)), nil
		}
	}
}
