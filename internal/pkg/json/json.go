// Copyright: This file is part of korrel8r, released under https://github.com/korrel8r/korrel8r/blob/main/LICENSE

// Package json is a thin wrapper for encoding/json, kept as a single place to change the JSON implementation.
//
// bytedance/sonic was removed: it was 2-3x faster at marshaling in micro-benchmarks,
// but made no measurable difference to CLI or REST server end-to-end times,
// and it brought 8 extra module dependencies and a larger binary.
package json

import (
	stdjson "encoding/json"
	"io"
)

// Type aliases from encoding/json for compatibility.
type (
	RawMessage            = stdjson.RawMessage
	Number                = stdjson.Number
	Marshaler             = stdjson.Marshaler
	Unmarshaler           = stdjson.Unmarshaler
	InvalidUnmarshalError = stdjson.InvalidUnmarshalError
	Encoder               = stdjson.Encoder
	Decoder               = stdjson.Decoder
)

func Marshal(v any) ([]byte, error) { return stdjson.Marshal(v) }
func MarshalIndent(v any, prefix, indent string) ([]byte, error) {
	return stdjson.MarshalIndent(v, prefix, indent)
}
func Unmarshal(data []byte, v any) error       { return stdjson.Unmarshal(data, v) }
func UnmarshalString(data string, v any) error { return stdjson.Unmarshal([]byte(data), v) }
func Valid(data []byte) bool                   { return stdjson.Valid(data) }
func NewEncoder(w io.Writer) *Encoder          { return stdjson.NewEncoder(w) }
func NewDecoder(r io.Reader) *Decoder          { return stdjson.NewDecoder(r) }
