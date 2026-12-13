package bytecode

const Version uint16 = 2

var Magic = [4]byte{'A', 'E', 'T', 'H'}

type CompiledFunction struct {
	Instructions  Instructions
	NumLocals     int
	NumParameters int
	ParamNames    []string
	Defaults      []interface{}
	DefaultCount  int
	VarArg        string
	KwArg         string
	IsGenerator   bool
	IsAsync       bool
	Name          string
	Doc           string
	Filename      string
	FirstLine     int
	Constants     []interface{}
	Names         []string
	Annotations   map[string]string
	// LineTable maps an instruction offset to the 1-based source line that
	// produced it. It is populated by the compiler and used by the debugger.
	LineTable map[int]int
}

func (cf *CompiledFunction) String() string {
	return cf.Instructions.String()
}
