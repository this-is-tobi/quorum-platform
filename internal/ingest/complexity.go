package ingest

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
)

// A JSON document decoded into values costs far more than its bytes: a body of 16 MiB of empty objects
// leaves some 550 MiB of heap, 35 times the body, and four uploads are read at once. What the cap bounds
// is bytes, so the document's values and its depth are bounded too, before the decoder is asked for any:
// the platform reads one value for each 32 bytes of the cap, and 128 levels, which no result of quorum comes near.
const (
	// bytesPerValue is how many bytes of the cap each value of a document is allowed.
	bytesPerValue = 32
	// maxDepth is how many levels of objects and lists a document may nest.
	maxDepth = 128
)

// errTooComplex says a document holds more values, or nests deeper, than the cap allows.
var errTooComplex = errors.New("the document holds more values, or nests deeper, than the cap allows")

// frame is an object or a list the pre-pass is inside of. An object alternates its keys and its values, and
// only the values are counted.
type frame struct {
	object  bool
	wantKey bool
}

// precheck reads the tokens of a document, which are never kept, and counts its values, each scalar and each
// object and list one, and its depth, against the budget the cap gives. It stops at the first value that ends
// the document, so a document that is too complex is refused as soon as it is, and one that is no JSON is the
// decoder's to refuse in full, text after the document included.
//
// It returns errTooComplex for a document over a bound, and any other error for bytes that are no JSON.
func precheck(body []byte, limit int64) error {
	return scan(bytes.NewReader(body), limit)
}

// scan is precheck over a reader, which a test feeds to watch the heap while the pre-pass runs.
func scan(r io.Reader, limit int64) error {
	budget := limit / bytesPerValue
	decoder := json.NewDecoder(r)
	// A number is kept as the text it is written in: the decoder that follows says whether a double holds it.
	decoder.UseNumber()
	var values int64
	var stack []frame
	// completed says a value ended, so that the object it belongs to wants its next key.
	completed := func() {
		if n := len(stack); n > 0 && stack[n-1].object {
			stack[n-1].wantKey = true
		}
	}
	for {
		token, err := decoder.Token()
		if err != nil {
			return err
		}
		delim, isDelim := token.(json.Delim)
		switch {
		case isDelim && (delim == '{' || delim == '['):
			if values++; values > budget || len(stack) >= maxDepth {
				return errTooComplex
			}
			stack = append(stack, frame{object: delim == '{', wantKey: delim == '{'})
			continue
		case isDelim:
			stack = stack[:len(stack)-1]
		default:
			if n := len(stack); n > 0 && stack[n-1].object && stack[n-1].wantKey {
				stack[n-1].wantKey = false
				continue
			}
			if values++; values > budget {
				return errTooComplex
			}
		}
		if len(stack) == 0 {
			return nil
		}
		completed()
	}
}
