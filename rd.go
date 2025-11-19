// Package rd provides utilities for decoding HTTP requests into Go structures.
// Forked and adapted for testing under github.com/dastanvi/gostructs.
package rd

import (
	"encoding/json"
	"net/http"
)

const (
	Type      = `Content-Type`
	TypeJson  = `application/json`
	TypeForm  = `application/x-www-form-urlencoded`
	TypeMulti = `multipart/form-data`

	// Buffer size used by `(*http.Request).ParseMultipartForm`.
	// Matches the default buffer size in the "net/http" package.
	BufSize = 32 << 20
)

// Aggregate interface returned by `rd.Download`. Implemented by all decoder
// types in this package.
type Dec interface {
	Decoder
	Haserer
	Setter
}

/*
Short for "decoder". Represents an immutable snapshot of request data and
decodes it into Go values. Backing storage depends on content type:

    * Query/form/multipart -> uses `url.Values` and decodes into structs.
    * JSON                 -> stores raw bytes and decodes into any type.

Decoders are safe for reuse and concurrent reads. See `rd.Json` and `rd.Form`
for details.
*/
type Decoder interface{ Decode(interface{}) error }

/*
Represents an immutable string set used for membership checks ("does this key
exist?"). All decoders implement either `rd.Haser` directly or via
`rd.Haserer`, exposing top-level key presence information.
*/
type Haser interface{ Has(string) bool }

/*
Converts to `rd.Haser`. For `rd.Form` this is a free cast; for `rd.Json` it
re-scans the JSON to construct the key set.
*/
type Haserer interface{ Haser() Haser }

// Converts to `rd.Set`. Implemented by all decoder types in this package.
type Setter interface{ Set() Set }

/*
Optional hook for types parsed from `[]string`. Handy for interpreting list
inputs from queries and form bodies. Non-slice types can implement this to
accept list inputs; slices are handled automatically.
*/
type SliceParser interface{ ParseSlice([]string) error }

/*
Lightweight string parser analogous to the `encoding` package contracts. If a
type implements this, it's honored by form/query decoding. JSON decoding does
not use this; instead rely on `json.Unmarshaler` or
`encoding.TextUnmarshaler`.
*/
type Parser interface{ Parse(string) error }

// Shortcut for `rd.Decode` that panics on errors.
func TryDecode(req *http.Request, out interface{}) {
	err := Decode(req, out)
	if err != nil {
		panic(err)
	}
}

/*
Decodes an arbitrary request into an arbitrary Go structure. Uses the request's
`Content-Type` header to choose the decoding method.

When `Content-Type` is present but unrecognized, returns an error.

When `Content-Type` is missing and the request does have a body, returns an
error.

When `Content-Type` is missing and the request doesn't have a body, treats the
request's URL query exactly like the body of a formdata request. See below.

When `Content-Type` is `rd.TypeForm` (often called "formdata"), decodes the
request's body via `rd.Form`. The output must be a pointer to a struct. See
`rd.Form` about how this decoding works.

When `Content-Type` is `rd.TypeMulti`, decodes the request's text data via
`rd.Form`, and populates `req.MultipartForm` as a side effect. Downloaded files
become available via `req.MultipartForm.File`.

When `Content-Type` is `rd.TypeJson`, decodes the body into the output in a
streaming fashion, using `json.Decoder`. The output must be a pointer to any
value compatible with the structure of the provided JSON.
*/
func Decode(req *http.Request, out interface{}) error {
	if req == nil || out == nil {
		return nil
	}

	typ := reqContentType(req)

	switch typ {
	case ``:
		if reqHasBody(req) {
			return errContentType(typ)
		}
		return Form(reqQuery(req)).Decode(out)

	case TypeForm:
		var dec Form
		err := dec.DownloadForm(req)
		if err != nil {
			return err
		}
		return dec.Decode(out)

	case TypeMulti:
		var dec Form
		err := dec.DownloadMultipart(req)
		if err != nil {
			return err
		}
		return dec.Decode(out)

	case TypeJson:
		body := req.Body
		if body == nil {
			return nil
		}
		return errBadReq(json.NewDecoder(body).Decode(out))

	default:
		return errContentType(typ)
	}
}

// Shortcut for `rd.Download` that panics on errors.
func TryDownload(req *http.Request) Dec {
	dec, err := Download(req)
	if err != nil {
		panic(err)
	}
	return dec
}

/*
Downloads the request's data, using the request's `Content-Type` header to
choose the appropriate decoder type. Unlike `Decode`, this always buffers
the request data in memory.

When `Content-Type` is present but unrecognized, returns an error.

When `Content-Type` is missing and the request does have a body, returns an
error.

When `Content-Type` is missing and the request doesn't have a body, returns
`rd.Form` with the request's URL query.

When `Content-Type` is `rd.TypeForm` (often called "formdata"), returns
`rd.Form` with the request's body.

When `Content-Type` is `rd.TypeMulti`, returns `rd.Form` with the text component
of the request body, and populates `req.MultipartForm` as a side effect.
Downloaded files become available via `req.MultipartForm.File`.

When `Content-Type` is `rd.TypeJson`, returns `rd.Json` containing the
downloaded response body, without any decoding or modification.
*/
func Download(req *http.Request) (Dec, error) {
	if req == nil {
		return decEmpty{}, nil
	}

	typ := reqContentType(req)

	switch typ {
	case ``:
		if reqHasBody(req) {
			return nil, errContentType(typ)
		}
		return Form(reqQuery(req)), nil

	case TypeForm:
		var dec Form
		err := dec.DownloadForm(req)
		return dec, err

	case TypeMulti:
		var dec Form
		err := dec.DownloadMultipart(req)
		return dec, err

	case TypeJson:
		var dec Json
		err := dec.Download(req)
		return dec, err

	default:
		return nil, errContentType(typ)
	}
}
