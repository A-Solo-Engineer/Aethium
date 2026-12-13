package stdlib

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"

	"aethium/pkg/vm"
)

func initStructModule() *vm.ModuleObject {
	m := vm.NewModule("struct")

	m.Exports["error"] = &vm.ExceptionObject{TypeStr: "struct.error", Message: "struct error"}

	m.Exports["calcsize"] = &vm.BuiltinFunction{
		Name: "calcsize",
		Fn: func(args ...vm.Value) (vm.Value, error) {
			if len(args) < 1 {
				return nil, fmt.Errorf("TypeError: calcsize() requires format string")
			}
			fmtStr := ""
			if sv, ok := args[0].(vm.StringValue); ok {
				fmtStr = string(sv)
			} else {
				fmtStr = args[0].Inspect()
			}
			sz, err := calcStructSize(fmtStr)
			if err != nil {
				return nil, err
			}
			return vm.IntValue(int64(sz)), nil
		},
	}

	m.Exports["pack"] = &vm.BuiltinFunction{
		Name: "pack",
		Fn: func(args ...vm.Value) (vm.Value, error) {
			if len(args) < 1 {
				return nil, fmt.Errorf("TypeError: pack() requires format string")
			}
			fmtStr := ""
			if sv, ok := args[0].(vm.StringValue); ok {
				fmtStr = string(sv)
			} else {
				fmtStr = args[0].Inspect()
			}
			packed, err := packStruct(fmtStr, args[1:])
			if err != nil {
				return nil, err
			}
			return vm.BytesValue(packed), nil
		},
	}

	m.Exports["unpack"] = &vm.BuiltinFunction{
		Name: "unpack",
		Fn: func(args ...vm.Value) (vm.Value, error) {
			if len(args) < 2 {
				return nil, fmt.Errorf("TypeError: unpack() requires format string and buffer")
			}
			fmtStr := ""
			if sv, ok := args[0].(vm.StringValue); ok {
				fmtStr = string(sv)
			} else {
				fmtStr = args[0].Inspect()
			}

			var buf []byte
			switch b := args[1].(type) {
			case vm.BytesValue:
				buf = b
			case *vm.ByteArrayObject:
				buf = b.Bytes
			case vm.StringValue:
				buf = []byte(string(b))
			default:
				return nil, fmt.Errorf("TypeError: a bytes-like object is required, not '%s'", args[1].Type())
			}

			unpacked, err := unpackStruct(fmtStr, buf)
			if err != nil {
				return nil, err
			}
			return vm.NewTuple(unpacked...), nil
		},
	}

	return m
}

func parseStructFormat(fmtStr string) (binary.ByteOrder, string, error) {
	order := binary.ByteOrder(binary.LittleEndian)
	body := fmtStr
	if len(body) > 0 {
		switch body[0] {
		case '<':
			order = binary.LittleEndian
			body = body[1:]
		case '>', '!':
			order = binary.BigEndian
			body = body[1:]
		case '=', '@':
			order = binary.LittleEndian
			body = body[1:]
		}
	}
	return order, body, nil
}

func calcStructSize(fmtStr string) (int, error) {
	_, body, err := parseStructFormat(fmtStr)
	if err != nil {
		return 0, err
	}
	size := 0
	num := 0
	for i := 0; i < len(body); i++ {
		ch := body[i]
		if ch >= '0' && ch <= '9' {
			num = num*10 + int(ch-'0')
			continue
		}
		count := 1
		if num > 0 {
			count = num
			num = 0
		}
		switch ch {
		case 'x', 'c', 'b', 'B', '?':
			size += count * 1
		case 'h', 'H':
			size += count * 2
		case 'i', 'I', 'l', 'L', 'f':
			size += count * 4
		case 'q', 'Q', 'd':
			size += count * 8
		case 's', 'p':
			size += count
		default:
			return 0, fmt.Errorf("struct.error: bad char in struct format '%c'", ch)
		}
	}
	return size, nil
}

func packStruct(fmtStr string, values []vm.Value) ([]byte, error) {
	order, body, err := parseStructFormat(fmtStr)
	if err != nil {
		return nil, err
	}
	buf := new(bytes.Buffer)
	valIdx := 0
	num := 0

	for i := 0; i < len(body); i++ {
		ch := body[i]
		if ch >= '0' && ch <= '9' {
			num = num*10 + int(ch-'0')
			continue
		}
		count := 1
		if num > 0 {
			count = num
			num = 0
		}

		if ch == 's' || ch == 'p' {
			var b []byte
			if valIdx < len(values) {
				switch v := values[valIdx].(type) {
				case vm.BytesValue:
					b = v
				case vm.StringValue:
					b = []byte(string(v))
				case *vm.ByteArrayObject:
					b = v.Bytes
				}
				valIdx++
			}
			padded := make([]byte, count)
			copy(padded, b)
			buf.Write(padded)
			continue
		}

		for c := 0; c < count; c++ {
			if ch == 'x' {
				buf.WriteByte(0)
				continue
			}
			if valIdx >= len(values) {
				return nil, fmt.Errorf("struct.error: pack expected more arguments")
			}
			val := values[valIdx]
			valIdx++

			switch ch {
			case 'c', 'b':
				n, _ := vm.ToInt(val)
				buf.WriteByte(byte(int8(n)))
			case 'B':
				n, _ := vm.ToInt(val)
				buf.WriteByte(byte(uint8(n)))
			case '?':
				if val.Truthy() {
					buf.WriteByte(1)
				} else {
					buf.WriteByte(0)
				}
			case 'h':
				n, _ := vm.ToInt(val)
				var tmp [2]byte
				order.PutUint16(tmp[:], uint16(int16(n)))
				buf.Write(tmp[:])
			case 'H':
				n, _ := vm.ToInt(val)
				var tmp [2]byte
				order.PutUint16(tmp[:], uint16(n))
				buf.Write(tmp[:])
			case 'i', 'l':
				n, _ := vm.ToInt(val)
				var tmp [4]byte
				order.PutUint32(tmp[:], uint32(int32(n)))
				buf.Write(tmp[:])
			case 'I', 'L':
				n, _ := vm.ToInt(val)
				var tmp [4]byte
				order.PutUint32(tmp[:], uint32(n))
				buf.Write(tmp[:])
			case 'q':
				n, _ := vm.ToInt(val)
				var tmp [8]byte
				order.PutUint64(tmp[:], uint64(n))
				buf.Write(tmp[:])
			case 'Q':
				n, _ := vm.ToInt(val)
				var tmp [8]byte
				order.PutUint64(tmp[:], uint64(n))
				buf.Write(tmp[:])
			case 'f':
				f, _ := vm.ToFloat(val)
				bits := math.Float32bits(float32(f))
				var tmp [4]byte
				order.PutUint32(tmp[:], bits)
				buf.Write(tmp[:])
			case 'd':
				f, _ := vm.ToFloat(val)
				bits := math.Float64bits(f)
				var tmp [8]byte
				order.PutUint64(tmp[:], bits)
				buf.Write(tmp[:])
			default:
				return nil, fmt.Errorf("struct.error: unknown format code '%c'", ch)
			}
		}
	}
	return buf.Bytes(), nil
}

func unpackStruct(fmtStr string, data []byte) ([]vm.Value, error) {
	order, body, err := parseStructFormat(fmtStr)
	if err != nil {
		return nil, err
	}
	r := bytes.NewReader(data)
	var results []vm.Value
	num := 0

	for i := 0; i < len(body); i++ {
		ch := body[i]
		if ch >= '0' && ch <= '9' {
			num = num*10 + int(ch-'0')
			continue
		}
		count := 1
		if num > 0 {
			count = num
			num = 0
		}

		if ch == 's' || ch == 'p' {
			buf := make([]byte, count)
			if _, err := r.Read(buf); err != nil {
				return nil, fmt.Errorf("struct.error: unpack requires %d bytes, buffer too small", count)
			}
			results = append(results, vm.BytesValue(buf))
			continue
		}

		for c := 0; c < count; c++ {
			switch ch {
			case 'x':
				var b [1]byte
				r.Read(b[:])
			case 'c':
				var b [1]byte
				if _, err := r.Read(b[:]); err != nil {
					return nil, err
				}
				results = append(results, vm.StringValue(string(b[0])))
			case 'b':
				var b [1]byte
				if _, err := r.Read(b[:]); err != nil {
					return nil, err
				}
				results = append(results, vm.IntValue(int64(int8(b[0]))))
			case 'B':
				var b [1]byte
				if _, err := r.Read(b[:]); err != nil {
					return nil, err
				}
				results = append(results, vm.IntValue(int64(uint8(b[0]))))
			case '?':
				var b [1]byte
				if _, err := r.Read(b[:]); err != nil {
					return nil, err
				}
				results = append(results, vm.BoolValue(b[0] != 0))
			case 'h':
				var b [2]byte
				if _, err := r.Read(b[:]); err != nil {
					return nil, err
				}
				results = append(results, vm.IntValue(int64(int16(order.Uint16(b[:])))))
			case 'H':
				var b [2]byte
				if _, err := r.Read(b[:]); err != nil {
					return nil, err
				}
				results = append(results, vm.IntValue(int64(order.Uint16(b[:]))))
			case 'i', 'l':
				var b [4]byte
				if _, err := r.Read(b[:]); err != nil {
					return nil, err
				}
				results = append(results, vm.IntValue(int64(int32(order.Uint32(b[:])))))
			case 'I', 'L':
				var b [4]byte
				if _, err := r.Read(b[:]); err != nil {
					return nil, err
				}
				results = append(results, vm.IntValue(int64(order.Uint32(b[:]))))
			case 'q':
				var b [8]byte
				if _, err := r.Read(b[:]); err != nil {
					return nil, err
				}
				results = append(results, vm.IntValue(int64(order.Uint64(b[:]))))
			case 'Q':
				var b [8]byte
				if _, err := r.Read(b[:]); err != nil {
					return nil, err
				}
				results = append(results, vm.IntValue(int64(order.Uint64(b[:]))))
			case 'f':
				var b [4]byte
				if _, err := r.Read(b[:]); err != nil {
					return nil, err
				}
				bits := order.Uint32(b[:])
				results = append(results, vm.FloatValue(float64(math.Float32frombits(bits))))
			case 'd':
				var b [8]byte
				if _, err := r.Read(b[:]); err != nil {
					return nil, err
				}
				bits := order.Uint64(b[:])
				results = append(results, vm.FloatValue(math.Float64frombits(bits)))
			default:
				return nil, fmt.Errorf("struct.error: unknown format code '%c'", ch)
			}
		}
	}
	return results, nil
}
