package bytecode

import (
	"testing"
)

func FuzzSerializer(f *testing.F) {
	f.Add([]byte("AETH\x00\x02\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00"))
	f.Add([]byte{})
	f.Add([]byte("AETH"))

	// Create a valid serialized bytecode for seed
	validIns := append(Make(OpConstant, 0), append(Make(OpConstant, 1), append(Make(OpAdd), Make(OpHalt)...)...)...)
	validSer, err := SerializeBytecode(validIns, []interface{}{int64(1), int64(2)}, []string{"a"})
	if err == nil {
		f.Add(validSer)
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("panic in serializer for input: %v", r)
			}
		}()
		_, _ = Deserialize(data)
		_, _ = DeserializeBytecode(data)
	})
}
