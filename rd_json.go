package rd

import (
	"encoding/json"
	"io"
	"net/http"
)

/*
JSON-backed decoder. Implements `rd.Decoder` using `json.Unmarshal` and
supports decoding into arbitrary types (not only structs). It doesn't expose
`rd.Haser` directly; instead it implements `rd.Haserer` which builds a key
set on demand — see `rd.Json.Haser` for details.
*/
type Json []byte

/*
Downloads the request body in full and stores it verbatim, with no
validation or transformation. Used by `rd.Download`.
*/
func (self *Json) Download(req *http.Request) error {
	if req == nil {
		self.Zero()
		return nil
	}

	body := req.Body
	if body == nil {
		self.Zero()
		return nil
	}

	out, err := io.ReadAll(body)
	if err != nil {
		return errBadReq(err)
	}

	*self = out
	return nil
}

/*
Implement `json.Unmarshaler` by copying input as-is, similar to
`json.RawMessage`. This enables embedding `rd.Json` in other types for
deferred decoding.
*/
func (self *Json) UnmarshalJSON(src []byte) error {
	if src == nil {
		*self = nil
	} else {
		out := make([]byte, len(src))
		copy(out, src)
		*self = out
	}
	return nil
}

// Clears the slice while preserving capacity, if any.
func (self *Json) Zero() {
	if self != nil && len(*self) > 0 {
		*self = (*self)[:0]
	}
}

/*
Implement `rd.Decoder` by delegating to `json.Unmarshal`. `out` must be a
non-nil pointer to a value compatible with the JSON payload.
*/
func (self Json) Decode(out interface{}) error {
	return errBadReq(json.Unmarshal(self, out))
}

// Implement `rd.Haserer` by calling `rd.Json.Set`.
func (self Json) Haser() Haser { return self.Set() }

/*
Implement `rd.Setter`. Produces an `rd.Set` of top-level object keys found in
the JSON text. Expects valid JSON or empty/whitespace; panics on malformed input.

Unlike form decoders, `rd.Json.Haser` performs a lightweight re-scan using a
custom parser optimized for this exact task. Reflection is avoided entirely.

Note: performance relies on treating `rd.Json` as immutable; it uses an unsafe
`[]byte`→`string` cast during scanning. Do not mutate the slice after calling
this method. The returned set is safe to change.
*/
func (self Json) Set() Set { return parseSet(bytesString(self)) }

/*
Minimal string set backed by a Go map. Implements `rd.Haser`. Commonly produced
by `rd.Json.Haser` or `rd.Form.Set`.
*/
type Set map[string]struct{}

// Implements `rd.Haserer` by returning self.
func (self Set) Haser() Haser { return self }

// Implement `rd.Haser`. Returns true if the value is among the map's keys.
func (self Set) Has(val string) bool {
	_, ok := self[val]
	return ok
}

// Adds the value to the set.
func (self Set) Add(val string) { self[val] = struct{}{} }

// Deletes the value from the set.
func (self Set) Del(val string) { delete(self, val) }
