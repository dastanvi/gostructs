package rd

import (
	"encoding"
	"fmt"
	r "reflect"
	"strconv"
)

/*
Tiny text-to-value parser: converts lists of strings into typed Go values.
Used by `rd.Form.Decode` and exposed for convenience. Adapted from
"github.com/mitranim/untext".

Rules:
  * `out` must be a settable non-pointer.
  * If `out` implements `rd.SliceParser`, that path is taken first.
  * Otherwise `out` must be a slice whose elements are parsed via `rd.Parse`.
  * Parsing into `interface{}` is intentionally unsupported.
*/
func ParseSlice(inputs []string, out r.Value) error {
	impl, _ := out.Addr().Interface().(SliceParser)
	if impl != nil {
		return impl.ParseSlice(inputs)
	}
	return parseSlice(inputs, out)
}

func parseSlice(inputs []string, out r.Value) error {
	if inputs == nil {
		out.Set(r.Zero(out.Type()))
		return nil
	}

	buf := r.MakeSlice(out.Type(), len(inputs), len(inputs))

	for i, input := range inputs {
		err := Parse(input, derefAlloc(buf.Index(i)))
		if err != nil {
			return err
		}
	}

	// TODO: does this make an additional copy?
	out.Set(buf)
	return nil
}

/*
Parse converts a single string into a concrete Go value.
Priority of mechanisms:
  1) rd.Parser
  2) encoding.TextUnmarshaler
  3) Built-in kinds: numbers, bool, string, []byte
Parsing into `interface{}` is not supported by design.
*/
func Parse(input string, out r.Value) error {
	ptr := out.Addr().Interface()

	parser, _ := ptr.(Parser)
	if parser != nil {
		return parser.Parse(input)
	}

	unmarshaler, _ := ptr.(encoding.TextUnmarshaler)
	if unmarshaler != nil {
		return unmarshaler.UnmarshalText(stringToBytesUnsafe(input))
	}

	typ := out.Type()
	kind := typ.Kind()

	switch kind {
	case r.Int8, r.Int16, r.Int32, r.Int64, r.Int:
		val, err := strconv.ParseInt(input, 10, bitSizeOf(typ))
		out.SetInt(val)
		return errParse(err, input, typ)

	case r.Uint8, r.Uint16, r.Uint32, r.Uint64, r.Uint:
		val, err := strconv.ParseUint(input, 10, bitSizeOf(typ))
		out.SetUint(val)
		return errParse(err, input, typ)

	case r.Float32, r.Float64:
		val, err := strconv.ParseFloat(input, bitSizeOf(typ))
		out.SetFloat(val)
		return errParse(err, input, typ)

	case r.Bool:
		return parseBool(input, out)

	case r.String:
		out.SetString(input)
		return nil

	default:
		if typ.ConvertibleTo(typeBytes) {
			// Unavoidable copy?
			out.SetBytes([]byte(input))
			return nil
		}

		return fmt.Errorf(`failed to parse %q into %v: unsupported kind %v`, input, typ, kind)
	}
}

// Note: `strconv.ParseBool` is too permissive for our taste.
func parseBool(input string, out r.Value) error {
	switch input {
	case `true`:
		out.SetBool(true)
		return nil

	case `false`:
		out.SetBool(false)
		return nil

	default:
		return fmt.Errorf(`failed to parse %q into bool`, input)
	}
}
