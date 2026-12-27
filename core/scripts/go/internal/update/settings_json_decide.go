package update

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// settingsValue is one value of a settings file. An object's keys stay in the file's order, and a number, a
// string and a key keep the text the file has them in. A method that changes an object returns a new value;
// the old one stays as it was.
type settingsValue struct {
	kind  byte            // '{', '[', '"', 'n' null, 't' true, 'f' false, '0' a number
	raw   string          // a string, number or word as the file spells it
	text  string          // what a string says
	keys  []settingsKey   // an object's, each beside its value in items
	items []settingsValue // an object's or an array's
}

type settingsKey struct{ raw, text string }

// settingsParse reads a settings file: one JSON object and nothing after it. Bytes that are not UTF-8, a NUL
// and a key given twice in one object are errors.
func settingsParse(data []byte) (settingsValue, error) {
	if !utf8.Valid(data) {
		return settingsValue{}, errors.New("it is not UTF-8")
	}
	// The whole text is judged here, so the reader below meets only what the grammar allows.
	if err := json.Unmarshal(data, new(json.RawMessage)); err != nil {
		var at *json.SyntaxError
		if errors.As(err, &at) {
			return settingsValue{}, fmt.Errorf("it is not one JSON value: %v, at byte %d", err, at.Offset)
		}
		return settingsValue{}, fmt.Errorf("it is not one JSON value: %v", err)
	}
	r := settingsReader{data: string(data)}
	v, err := r.value()
	if err != nil {
		return settingsValue{}, err
	}
	if v.kind != '{' {
		return settingsValue{}, fmt.Errorf("it is %s, not a JSON object", v.name())
	}
	return v, nil
}

// settingsReader reads text that is known to be one JSON value.
type settingsReader struct {
	data string
	at   int
}

func (r *settingsReader) space() {
	for r.at < len(r.data) && strings.IndexByte(" \t\r\n", r.data[r.at]) >= 0 {
		r.at++
	}
}

func (r *settingsReader) value() (settingsValue, error) {
	r.space()
	switch c := r.data[r.at]; c {
	case '{', '[':
		v := settingsValue{kind: c}
		seen := map[string]bool{}
		r.at++
		r.space()
		if r.data[r.at] == c+2 { // '}' and ']' each stand two after their opening
			r.at++
			return v, nil
		}
		for {
			if c == '{' {
				r.space()
				raw, text, err := r.str()
				if err != nil {
					return v, err
				}
				if seen[text] {
					return v, fmt.Errorf("it gives the key %q twice in one object", text)
				}
				seen[text] = true
				v.keys = append(v.keys, settingsKey{raw, text})
				r.space()
				r.at++ // the colon
			}
			item, err := r.value()
			if err != nil {
				return v, err
			}
			v.items = append(v.items, item)
			r.space()
			r.at++
			if r.data[r.at-1] == c+2 {
				return v, nil
			}
		}
	case '"':
		raw, text, err := r.str()
		return settingsValue{kind: '"', raw: raw, text: text}, err
	}
	from := r.at
	for r.at < len(r.data) && strings.IndexByte(" \t\r\n,]}", r.data[r.at]) < 0 {
		r.at++
	}
	v := settingsValue{kind: '0', raw: r.data[from:r.at]}
	if c := v.raw[0]; c == 'n' || c == 't' || c == 'f' {
		v.kind = c
	}
	return v, nil
}

// str reads one string. A \u escape for one half of a character pair, its other half not beside it, names no
// character and is an error.
func (r *settingsReader) str() (raw, text string, err error) {
	from := r.at
	for r.at++; r.data[r.at] != '"'; r.at++ {
		if r.data[r.at] == '\\' {
			r.at++
			if half, whole := settingsHalf(r.data[r.at:]); half && !whole {
				return "", "", fmt.Errorf("it holds half a character at byte %d", r.at)
			} else if whole {
				r.at += 6
			}
		}
	}
	r.at++
	raw = r.data[from:r.at]
	err = json.Unmarshal([]byte(raw), &text)
	return raw, text, err
}

// settingsHalf looks at an escape, past its backslash: half says it names one half of a character pair, whole that
// the second half follows the first.
func settingsHalf(at string) (half, whole bool) {
	if at[0] != 'u' {
		return false, false
	}
	first, _ := strconv.ParseUint(at[1:5], 16, 16) // the grammar has seen four hex digits here
	if !utf16.IsSurrogate(rune(first)) {
		return false, false
	}
	if at[5] != '\\' || at[6] != 'u' {
		return true, false
	}
	second, _ := strconv.ParseUint(at[7:11], 16, 16)
	return true, utf16.DecodeRune(rune(first), rune(second)) != utf8.RuneError
}

// settingsWord is a string of ours as a file spells it.
func settingsWord(s string) settingsKey {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	_ = e.Encode(s) // a string always encodes
	return settingsKey{strings.TrimSuffix(b.String(), "\n"), s}
}

// name is the kind of a value, for a message.
func (v settingsValue) name() string {
	switch v.kind {
	case '{':
		return "an object"
	case '[':
		return "an array"
	case '"':
		return "a string"
	case '0':
		return "a number"
	case 'n':
		return "null"
	}
	return v.raw
}

func (v settingsValue) index(key string) int {
	return slices.IndexFunc(v.keys, func(k settingsKey) bool { return k.text == key })
}

// get is an object's value for a key; ok is false when v is no object or lacks the key.
func (v settingsValue) get(key string) (settingsValue, bool) {
	if i := v.index(key); i >= 0 {
		return v.items[i], true
	}
	return settingsValue{}, false
}

// with is the object with the key at that value: in its place when it is there, else last.
func (v settingsValue) with(key settingsKey, value settingsValue) settingsValue {
	v.items = slices.Clone(v.items)
	if i := v.index(key.text); i >= 0 {
		v.items[i] = value
		return v
	}
	v.keys = append(slices.Clone(v.keys), key)
	v.items = append(v.items, value)
	return v
}

// without is the object less a key.
func (v settingsValue) without(key string) settingsValue {
	if i := v.index(key); i >= 0 {
		v.keys = slices.Delete(slices.Clone(v.keys), i, i+1)
		v.items = slices.Delete(slices.Clone(v.items), i, i+1)
	}
	return v
}

// equal says whether two values say the same: strings by what they say, objects whatever their order, numbers
// by their text, so a number spelled in another way counts as another value.
func (v settingsValue) equal(o settingsValue) bool {
	if v.kind != o.kind || len(v.items) != len(o.items) {
		return false
	}
	switch v.kind {
	case '"':
		return v.text == o.text
	case '{':
		for i, k := range v.keys {
			if other, ok := o.get(k.text); !ok || !v.items[i].equal(other) {
				return false
			}
		}
		return true
	case '[':
		return slices.EqualFunc(v.items, o.items, settingsValue.equal)
	}
	return v.raw == o.raw
}

// bytes is the value as a file: two spaces a level, one item a line, a line end at the end.
func (v settingsValue) bytes() []byte {
	var b bytes.Buffer
	v.write(&b, "\n")
	b.WriteByte('\n')
	return b.Bytes()
}

func (v settingsValue) write(b *bytes.Buffer, line string) {
	if v.kind != '{' && v.kind != '[' {
		b.WriteString(v.raw)
		return
	}
	b.WriteByte(v.kind)
	for i, item := range v.items {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(line + "  ")
		if v.kind == '{' {
			b.WriteString(v.keys[i].raw + ": ")
		}
		item.write(b, line+"  ")
	}
	if len(v.items) > 0 {
		b.WriteString(line)
	}
	b.WriteByte(v.kind + 2)
}
