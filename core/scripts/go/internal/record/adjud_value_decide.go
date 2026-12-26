package record

import (
	"bytes"
	"encoding/json"
	"errors"
	"strconv"
	"unicode/utf8"
)

// AdjudKind says what a JSON value is.
type AdjudKind int

const (
	AdjudAbsent AdjudKind = iota // the object does not have the key
	AdjudNull
	AdjudText
	AdjudList
	AdjudObject
	AdjudOther // a number, true or false
)

func (k AdjudKind) String() string {
	return [...]string{"absent", "null", "text", "a list", "an object", "a number or a truth value"}[k]
}

// AdjudValue is one JSON value as a rule needs it: Text is set for text alone, so a value of another kind
// never reads as text a rule could accept.
type AdjudValue struct {
	Kind AdjudKind
	Text string
	Raw  json.RawMessage // as written; nil when absent
}

// Is says whether the value is exactly this text.
func (v AdjudValue) Is(text string) bool { return v.Kind == AdjudText && v.Text == text }

// Has says whether the key was there, whatever its value: null too.
func (v AdjudValue) Has() bool { return v.Kind != AdjudAbsent }

// AdjudTextValue is a text value.
func AdjudTextValue(text string) AdjudValue {
	return AdjudValue{Kind: AdjudText, Text: text, Raw: json.RawMessage(statefileQuote(text, true))}
}

// ErrAdjudNotJSON: the bytes are not one JSON document. Two documents in one file are not one.
var ErrAdjudNotJSON = errors.New("not one JSON document")

// ErrAdjudNotObject: the bytes are one JSON document and it is not an object.
var ErrAdjudNotObject = errors.New("JSON, and not an object")

func adjudValue(raw json.RawMessage, there bool) AdjudValue {
	if !there {
		return AdjudValue{}
	}
	v := AdjudValue{Kind: AdjudOther, Raw: raw}
	switch t := bytes.TrimLeft(raw, " \t\r\n"); {
	case len(t) == 0 || t[0] == 'n':
		v.Kind = AdjudNull
	case t[0] == '"':
		v.Kind = AdjudText
		if json.Unmarshal(t, &v.Text) != nil {
			v.Kind, v.Text = AdjudOther, ""
		}
	case t[0] == '[':
		v.Kind = AdjudList
	case t[0] == '{':
		v.Kind = AdjudObject
	}
	return v
}

// adjudFields is one JSON object's keys, spelled exactly as they are written.
type adjudFields map[string]json.RawMessage

func (f adjudFields) get(key string) AdjudValue {
	raw, ok := f[key]
	return adjudValue(raw, ok)
}

// adjudObject reads one JSON object. Bytes that are not UTF-8, and an escape that is half of a character, are
// refused: they would be read as another text than the one written.
func adjudObject(data []byte) (adjudFields, error) {
	if !json.Valid(data) || !utf8.Valid(data) || adjudHalfEscape(data) {
		return nil, ErrAdjudNotJSON
	}
	if data = bytes.TrimLeft(data, " \t\r\n"); data[0] != '{' {
		return nil, ErrAdjudNotObject
	}
	var f adjudFields
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, ErrAdjudNotJSON
	}
	return f, nil
}

// adjudHalfEscape says whether valid JSON holds a \u escape of one half of a surrogate pair without the other.
func adjudHalfEscape(data []byte) bool {
	unit := func(i int) (uint64, bool) {
		if i+6 > len(data) || data[i] != '\\' || data[i+1] != 'u' {
			return 0, false
		}
		n, err := strconv.ParseUint(string(data[i+2:i+6]), 16, 32)
		return n, err == nil
	}
	for i := 0; i < len(data); i++ {
		if data[i] != '\\' {
			continue
		}
		n, ok := unit(i)
		switch {
		case !ok:
			i++ // a two-character escape
		case n >= 0xd800 && n < 0xdc00:
			if low, ok := unit(i + 6); !ok || low < 0xdc00 || low > 0xdfff {
				return true
			}
			i += 11
		case n >= 0xdc00 && n < 0xe000:
			return true
		default:
			i += 5
		}
	}
	return false
}

// adjudTexts is a list of text; ok is false for any other value.
func adjudTexts(v AdjudValue) (out []string, ok bool) {
	if v.Kind != AdjudList {
		return nil, false
	}
	var raw []json.RawMessage
	if json.Unmarshal(v.Raw, &raw) != nil {
		return nil, false
	}
	for _, r := range raw {
		e := adjudValue(r, true)
		if e.Kind != AdjudText {
			return nil, false
		}
		out = append(out, e.Text)
	}
	return out, true
}
