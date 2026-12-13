package compiler_test

import (
	"testing"

	"aethium/pkg/engine"
	"aethium/pkg/vm"
)

func TestChainedAssignmentSemantics(t *testing.T) {
	tests := []struct {
		name   string
		script string
		verify func(t *testing.T, eng *engine.Engine, res vm.Value)
	}{
		{
			name: "chained identifiers reference identity",
			script: `
a = b = [1, 2, 3]
a.append(4)
same = (a is b)
res = (len(b) == 4 and same)
`,
			verify: func(t *testing.T, eng *engine.Engine, res vm.Value) {
				val, ok := eng.Globals()["res"]
				if !ok || val != vm.BoolValue(true) {
					t.Fatalf("expected res == True, got %v", val)
				}
			},
		},
		{
			name: "chained attribute assignment",
			script: `
class Box:
    def __init__(self):
        self.val = 0

b1 = Box()
b2 = Box()
b1.val = b2.val = 42
res = (b1.val == 42 and b2.val == 42)
`,
			verify: func(t *testing.T, eng *engine.Engine, res vm.Value) {
				val, ok := eng.Globals()["res"]
				if !ok || val != vm.BoolValue(true) {
					t.Fatalf("expected res == True, got %v", val)
				}
			},
		},
		{
			name: "chained index assignment",
			script: `
l1 = [0, 0]
l2 = [0, 0]
l1[0] = l2[1] = 99
res = (l1[0] == 99 and l2[1] == 99 and l1[1] == 0 and l2[0] == 0)
`,
			verify: func(t *testing.T, eng *engine.Engine, res vm.Value) {
				val, ok := eng.Globals()["res"]
				if !ok || val != vm.BoolValue(true) {
					t.Fatalf("expected res == True, got %v", val)
				}
			},
		},
		{
			name: "chained slice assignment",
			script: `
l1 = [1, 2, 3, 4]
l2 = [10, 20, 30, 40]
l1[1:3] = l2[0:2] = [88, 99]
res = (l1 == [1, 88, 99, 4] and l2 == [88, 99, 30, 40])
`,
			verify: func(t *testing.T, eng *engine.Engine, res vm.Value) {
				val, ok := eng.Globals()["res"]
				if !ok || val != vm.BoolValue(true) {
					t.Fatalf("expected res == True, got %v", val)
				}
			},
		},
		{
			name: "chained unpacking assignment",
			script: `
(a, b) = (c, d) = (10, 20)
res = (a == 10 and b == 20 and c == 10 and d == 20)
`,
			verify: func(t *testing.T, eng *engine.Engine, res vm.Value) {
				val, ok := eng.Globals()["res"]
				if !ok || val != vm.BoolValue(true) {
					t.Fatalf("expected res == True, got %v", val)
				}
			},
		},
		{
			name: "mixed chained assignment",
			script: `
class Node:
    def __init__(self):
        self.val = 0

arr = [0, 0]
node = Node()
x = arr[1] = node.val = 77
res = (x == 77 and arr[1] == 77 and node.val == 77)
`,
			verify: func(t *testing.T, eng *engine.Engine, res vm.Value) {
				val, ok := eng.Globals()["res"]
				if !ok || val != vm.BoolValue(true) {
					t.Fatalf("expected res == True, got %v", val)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			eng := engine.NewEngine()
			res, err := eng.Execute("test.aeth", tt.script)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			tt.verify(t, eng, res)
		})
	}
}
