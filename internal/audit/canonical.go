package audit

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"unicode/utf16"
	"unicode/utf8"
)

// largest is the greatest whole number that every reader of JSON holds exactly: beyond it a double rounds.
const largest = int64(1) << 53

var errNoUTF8 = errors.New("a string that is no UTF-8")

// Canonical writes v as RFC 8785 does, the one spelling of a JSON value that its hash is taken over: no space, the keys of an
// object by their UTF-16 code units, a string escaping only what JSON must. It writes null, booleans, strings, whole numbers
// within 2^53, lists and objects, and refuses the rest, a fraction among them: with none, the format is a sort and a writer of
// strings, which are here rather than in a dependency of the one thing that must never change.
func Canonical(v any) ([]byte, error) { return appendValue(nil, v) }

func appendValue(to []byte, v any) ([]byte, error) {
	switch v := v.(type) {
	case nil:
		return append(to, "null"...), nil
	case bool:
		return strconv.AppendBool(to, v), nil
	case string:
		return appendString(to, v)
	case int:
		return appendWhole(to, int64(v))
	case int64:
		return appendWhole(to, v)
	case json.Number:
		whole, err := strconv.ParseInt(v.String(), 10, 64)
		if err != nil {
			return nil, fmt.Errorf("%s is no whole number", v)
		}
		return appendWhole(to, whole)
	case []any:
		return appendList(to, v)
	case map[string]any:
		return appendObject(to, v)
	default:
		return nil, fmt.Errorf("a value of the type %T, which the canonical form does not write", v)
	}
}

func appendWhole(to []byte, n int64) ([]byte, error) {
	if n > largest || n < -largest {
		return nil, fmt.Errorf("%d is past 2^53, where a reader of JSON may round it", n)
	}
	return strconv.AppendInt(to, n, 10), nil
}

func appendList(to []byte, list []any) ([]byte, error) {
	to = append(to, '[')
	for i, item := range list {
		if i > 0 {
			to = append(to, ',')
		}
		var err error
		if to, err = appendValue(to, item); err != nil {
			return nil, err
		}
	}
	return append(to, ']'), nil
}

func appendObject(to []byte, object map[string]any) ([]byte, error) {
	type member struct {
		units []uint16
		key   string
	}
	members := make([]member, 0, len(object))
	for key := range object {
		members = append(members, member{units: utf16.Encode([]rune(key)), key: key})
	}
	slices.SortFunc(members, func(a, b member) int { return slices.Compare(a.units, b.units) })

	to = append(to, '{')
	for i, m := range members {
		if i > 0 {
			to = append(to, ',')
		}
		var err error
		if to, err = appendString(to, m.key); err != nil {
			return nil, err
		}
		to = append(to, ':')
		if to, err = appendValue(to, object[m.key]); err != nil {
			return nil, err
		}
	}
	return append(to, '}'), nil
}

const hexadecimal = "0123456789abcdef"

func appendString(to []byte, s string) ([]byte, error) {
	if !utf8.ValidString(s) {
		return nil, errNoUTF8
	}
	to = append(to, '"')
	for i := range len(s) {
		switch c := s[i]; {
		case c == '"' || c == '\\':
			to = append(to, '\\', c)
		case c >= 0x20:
			to = append(to, c)
		case c == '\b':
			to = append(to, '\\', 'b')
		case c == '\t':
			to = append(to, '\\', 't')
		case c == '\n':
			to = append(to, '\\', 'n')
		case c == '\f':
			to = append(to, '\\', 'f')
		case c == '\r':
			to = append(to, '\\', 'r')
		default:
			to = append(to, '\\', 'u', '0', '0', hexadecimal[c>>4], hexadecimal[c&0xF])
		}
	}
	return append(to, '"'), nil
}
