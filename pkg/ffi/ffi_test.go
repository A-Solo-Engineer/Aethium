package ffi

import (
	"aethium/pkg/vm"
	"testing"
)

type sampleStruct struct {
	Name  string
	Score int
}

func TestToGoAndToAethiumConversions(t *testing.T) {
	// Primitives
	aVal, err := ToAethiumValue(int64(100))
	if err != nil || aVal != vm.IntValue(100) {
		t.Fatalf("int conversion failed: %v, %v", aVal, err)
	}
	goVal, err := ToGoValue(aVal)
	if err != nil || goVal != int64(100) {
		t.Fatalf("go conversion failed: %v, %v", goVal, err)
	}

	// String
	aValStr, _ := ToAethiumValue("hello world")
	goValStr, _ := ToGoValue(aValStr)
	if goValStr != "hello world" {
		t.Fatalf("string conversion failed: %v", goValStr)
	}

	// Slice
	slice := []int{1, 2, 3}
	aList, err := ToAethiumValue(slice)
	if err != nil {
		t.Fatalf("slice conversion failed: %v", err)
	}
	listObj, ok := aList.(*vm.ListObject)
	if !ok || len(listObj.Elements) != 3 {
		t.Fatalf("expected list of length 3")
	}

	// Struct
	st := sampleStruct{Name: "Alice", Score: 95}
	aDict, err := ToAethiumValue(st)
	if err != nil {
		t.Fatalf("struct conversion failed: %v", err)
	}
	dictObj, ok := aDict.(*vm.DictObject)
	if !ok {
		t.Fatalf("expected dict object for struct")
	}
	val, found := dictObj.Get(vm.StringValue("Name"))
	if !found || val != vm.StringValue("Alice") {
		t.Fatalf("struct field Name mismatch: %v", val)
	}

	// Registry concurrent safety
	reg := NewRegistry()
	done := make(chan bool)
	for i := 0; i < 10; i++ {
		go func(n int) {
			reg.RegisterFunction("fn", func(args ...vm.Value) (vm.Value, error) {
				return vm.IntValue(n), nil
			})
			reg.LookupFunction("fn")
			done <- true
		}(i)
	}
	for i := 0; i < 10; i++ {
		<-done
	}
}
