package ingest

import (
	"bytes"
	"errors"
	"runtime"
	"strings"
	"testing"
)

func nested(open, close string, levels int) string {
	return strings.Repeat(open, levels) + strings.Repeat(close, levels)
}

func TestThePrePassCountsValuesAndDepthAndNothingElse(t *testing.T) {
	cases := []struct {
		name  string
		body  string
		limit int64
		// want is errTooComplex, or nil for a document within its bounds; syntax says the pre-pass
		// found no JSON, which is any other error.
		want   error
		syntax bool
	}{
		{name: "an object", body: `{}`, limit: 64},
		{name: "values at the budget", body: `[1,2,3]`, limit: 128},
		{name: "a value over the budget", body: `[1,2,3,4]`, limit: 128, want: errTooComplex},
		{name: "keys are no values", body: `{"a":1,"b":2}`, limit: 96},
		{name: "a container is one value and each member another", body: `{"a":[1,2]}`, limit: 128},
		{name: "a container over the budget", body: `{"a":[1,2,3]}`, limit: 128, want: errTooComplex},
		{name: "strings that look like brackets", body: `["[[[[", "{", "}"]`, limit: 128},
		{name: "128 levels of lists", body: nested("[", "]", 128), limit: 1 << 20},
		{name: "129 levels of lists", body: nested("[", "]", 129), limit: 1 << 20, want: errTooComplex},
		{name: "128 levels of objects", body: strings.Repeat(`{"a":`, 128) + "1" + strings.Repeat("}", 128), limit: 1 << 20},
		{name: "129 levels of objects", body: strings.Repeat(`{"a":`, 129) + "1" + strings.Repeat("}", 129), limit: 1 << 20, want: errTooComplex},
		{name: "129 levels that never end", body: strings.Repeat("[", 129), limit: 1 << 20, want: errTooComplex},
		{name: "the budget before a syntax error that follows it", body: `[1,2,3,4,5,6,7,8,9,x`, limit: 128, want: errTooComplex},
		{name: "a scalar", body: `42`, limit: 64},
		{name: "a string", body: `"a result"`, limit: 64},
		{name: "text after the first value, which the decoder refuses and the pre-pass does not read", body: `{} {}`, limit: 64},
		{name: "a number no double holds, which the decoder refuses", body: `{"a":1e999}`, limit: 128},
		{name: "nothing", body: ``, limit: 64, syntax: true},
		{name: "a value missing", body: `{"a":}`, limit: 64, syntax: true},
		{name: "a list that ends too soon", body: `[1,`, limit: 64, syntax: true},
		{name: "an object that ends too soon", body: `{`, limit: 64, syntax: true},
		{name: "a bracket that closes nothing", body: `]`, limit: 64, syntax: true},
		{name: "no JSON", body: `not json`, limit: 64, syntax: true},
		{name: "a key with no colon", body: `{"a" 1}`, limit: 64, syntax: true},
		{name: "a key that is no string", body: `{1:2}`, limit: 64, syntax: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := precheck([]byte(tc.body), tc.limit)

			switch {
			case tc.syntax:
				if err == nil || errors.Is(err, errTooComplex) {
					t.Errorf("precheck = %v, want a refusal that is no complexity's: the document is no JSON", err)
				}
			case !errors.Is(err, tc.want) || (tc.want == nil && err != nil):
				t.Errorf("precheck = %v, want %v", err, tc.want)
			}
		})
	}
}

// sampling is a reader that, as the pre-pass reads from it, collects the garbage and notes how much of the heap
// is live: what the pre-pass holds while it runs, which is what a pre-pass that kept the document's values
// would hold, and which a measure taken once it has returned cannot see.
type sampling struct {
	reader  *bytes.Reader
	read    int
	marks   []int
	samples []int64
}

func (s *sampling) Read(p []byte) (int, error) {
	n, err := s.reader.Read(p)
	s.read += n
	for len(s.samples) < len(s.marks) && s.read >= s.marks[len(s.samples)] {
		runtime.GC()
		var stats runtime.MemStats
		runtime.ReadMemStats(&stats)
		s.samples = append(s.samples, int64(stats.HeapAlloc))
	}
	return n, err
}

func TestThePrePassHoldsNoValueWhileItRuns(t *testing.T) {
	// 800,000 objects of one key, 6.4 MB: the document decoded holds over 100 MiB, and a pre-pass that kept
	// its tokens, a slot of 16 bytes for each and a string for each key and number, would hold over 25 MiB
	// by half of it.
	body := []byte("[" + strings.Repeat(`{"a":1},`, 800_000) + `{"a":1}]`)
	reader := &sampling{reader: bytes.NewReader(body), marks: []int{len(body) / 2, len(body) * 9 / 10}}
	runtime.GC()
	var before runtime.MemStats
	runtime.ReadMemStats(&before)

	err := scan(reader, int64(len(body))*16)

	if err != nil {
		t.Fatalf("scan = %v, want the document within its budget", err)
	}
	if len(reader.samples) != len(reader.marks) {
		t.Fatalf("the heap was sampled %d times, want %d: the pre-pass did not read the document through the reader", len(reader.samples), len(reader.marks))
	}
	for i, live := range reader.samples {
		grown := live - int64(before.HeapAlloc)
		t.Logf("at %d%% of the document the pre-pass holds %d bytes of live heap", []int{50, 90}[i], grown)
		if grown > 4<<20 {
			t.Errorf("at %d%% of the document the pre-pass holds %d bytes of live heap, want almost none of its values", []int{50, 90}[i], grown)
		}
	}
}
