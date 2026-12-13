package vm_test

import (
	"testing"

	"aethium/pkg/engine"
	"aethium/pkg/vm"
)

func runAethiumCode(t *testing.T, src string) *engine.Engine {
	t.Helper()
	eng := engine.NewEngine()
	_, err := eng.Execute("<test>", src)
	if err != nil {
		t.Fatalf("execution failed for code:\n%s\nError: %v", src, err)
	}
	return eng
}

func TestUnicodeStringSearching(t *testing.T) {
	src := `
s = "hello, 世界! hello, 🌍!"
f1 = s.find("世界")
f2 = s.find("hello", 5)
rf1 = s.rfind("hello")
idx1 = s.index("世界")
ridx1 = s.rindex("hello")
not_found = s.find("missing")
`
	eng := runAethiumCode(t, src)
	defer eng.Close()

	// "hello, " is 7 runes: h(0) e(1) l(2) l(3) o(4) ,(5) ' '(6)
	// "世界" starts at rune index 7
	// "hello, 世界! " is 11 runes -> second "hello" starts at rune index 11
	f1, _ := eng.Globals()["f1"], true
	if v, ok := f1.(vm.IntValue); !ok || int64(v) != 7 {
		t.Errorf("expected find('世界') == 7, got %v", f1)
	}

	f2, _ := eng.Globals()["f2"], true
	if v, ok := f2.(vm.IntValue); !ok || int64(v) != 11 {
		t.Errorf("expected find('hello', 5) == 11, got %v", f2)
	}

	rf1, _ := eng.Globals()["rf1"], true
	if v, ok := rf1.(vm.IntValue); !ok || int64(v) != 11 {
		t.Errorf("expected rfind('hello') == 11, got %v", rf1)
	}

	idx1, _ := eng.Globals()["idx1"], true
	if v, ok := idx1.(vm.IntValue); !ok || int64(v) != 7 {
		t.Errorf("expected index('世界') == 7, got %v", idx1)
	}

	ridx1, _ := eng.Globals()["ridx1"], true
	if v, ok := ridx1.(vm.IntValue); !ok || int64(v) != 11 {
		t.Errorf("expected rindex('hello') == 11, got %v", ridx1)
	}

	nf, _ := eng.Globals()["not_found"], true
	if v, ok := nf.(vm.IntValue); !ok || int64(v) != -1 {
		t.Errorf("expected find('missing') == -1, got %v", nf)
	}
}

func TestUnicodeStringCapitalize(t *testing.T) {
	src := `
c1 = "über".capitalize()
c2 = "élégant".capitalize()
c3 = "hello world".capitalize()
c4 = "世界".capitalize()
c5 = "".capitalize()
`
	eng := runAethiumCode(t, src)
	defer eng.Close()

	expect := map[string]string{
		"c1": "Über",
		"c2": "Élégant",
		"c3": "Hello world",
		"c4": "世界",
		"c5": "",
	}
	for varName, exp := range expect {
		val, _ := eng.Globals()[varName], true
		if sv, ok := val.(vm.StringValue); !ok || string(sv) != exp {
			t.Errorf("capitalize %s: expected %q, got %v", varName, exp, val)
		}
	}
}

func TestUnicodeStringPadding(t *testing.T) {
	src := `
ctr1 = "世界".center(6, "-")
ctr2 = "hello".center(9, "*")
zf1 = "世界".zfill(4)
zf2 = "+世界".zfill(5)
zf3 = "-42".zfill(5)
lj1 = "世界".ljust(5, ".")
rj1 = "世界".rjust(5, ".")
`
	eng := runAethiumCode(t, src)
	defer eng.Close()

	expect := map[string]string{
		"ctr1": "--世界--",
		"ctr2": "**hello**",
		"zf1":  "00世界",
		"zf2":  "+00世界",
		"zf3":  "-0042",
		"lj1":  "世界...",
		"rj1":  "...世界",
	}
	for varName, exp := range expect {
		val, _ := eng.Globals()[varName], true
		if sv, ok := val.(vm.StringValue); !ok || string(sv) != exp {
			t.Errorf("padding %s: expected %q, got %v", varName, exp, val)
		}
	}
}

func TestUnicodeClassification(t *testing.T) {
	src := `
a1 = "hello".isalpha()
a2 = "Привет".isalpha()
a3 = "世界".isalpha()
a4 = "hello123".isalpha()

d1 = "12345".isdigit()
d2 = "123٤٥".isdigit()
d3 = "123a".isdigit()

an1 = "hello世界123".isalnum()
an2 = "hello 世界".isalnum()

s1 = "   \t\n".isspace()
s2 = "   a  ".isspace()

u1 = "HELLO 世界".isupper()
u2 = "Hello".isupper()

l1 = "hello 世界".islower()
l2 = "Hello".islower()
`
	eng := runAethiumCode(t, src)
	defer eng.Close()

	expect := map[string]bool{
		"a1":  true,
		"a2":  true,
		"a3":  true,
		"a4":  false,
		"d1":  true,
		"d2":  true,
		"d3":  false,
		"an1": true,
		"an2": false,
		"s1":  true,
		"s2":  false,
		"u1":  true,
		"u2":  false,
		"l1":  true,
		"l2":  false,
	}
	for varName, exp := range expect {
		val, _ := eng.Globals()[varName], true
		if bv, ok := val.(vm.BoolValue); !ok || bool(bv) != exp {
			t.Errorf("classification %s: expected %v, got %v", varName, exp, val)
		}
	}
}

func TestRegexSubReplacementCount(t *testing.T) {
	src := `
import re
sub1 = re.sub("\\d+", "NUM", "a1 b2 c3 d4", 2)
sub2 = re.sub("[a-z]", "X", "hello", 3)
sub3 = re.sub("\\w+", "W", "foo bar baz")
sub4 = re.sub("(\\w+)", "[$1]", "cat dog bird", 2)
`
	eng := runAethiumCode(t, src)
	defer eng.Close()

	expect := map[string]string{
		"sub1": "aNUM bNUM c3 d4",
		"sub2": "XXXlo",
		"sub3": "W W W",
		"sub4": "[cat] [dog] bird",
	}
	for varName, exp := range expect {
		val, _ := eng.Globals()[varName]
		if sv, ok := val.(vm.StringValue); !ok || string(sv) != exp {
			t.Errorf("regex sub %s: expected %q, got %v", varName, exp, val)
		}
	}
}

func TestUnicodeStringIndexErrors(t *testing.T) {
	eng := engine.NewEngine()
	defer eng.Close()

	_, err := eng.Execute("<test>", `'世界'.index('missing')`)
	if err == nil {
		t.Errorf("expected ValueError on missing index, got nil")
	}

	_, err = eng.Execute("<test>", `'世界'.rindex('missing')`)
	if err == nil {
		t.Errorf("expected ValueError on missing rindex, got nil")
	}
}
