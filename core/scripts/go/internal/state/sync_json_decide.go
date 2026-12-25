package state

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"
)

// syncJSONKind says what one JSON value is.
type syncJSONKind int

const (
	syncJSONNull syncJSONKind = iota
	syncJSONFalse
	syncJSONTrue
	syncJSONNumber
	syncJSONString
	syncJSONArray
	syncJSONObject
)

// syncJSON is one JSON value with an object's keys kept in the order the file gives them. Text is a string's
// value, or a number exactly as the file spells it. Items are an array's values, or an object's values beside
// Keys.
type syncJSON struct {
	Kind  syncJSONKind
	Text  string
	Keys  []string
	Items []syncJSON
}

// syncJSONParse reads one JSON value. Bytes that are not UTF-8, a second value after the first, and anything
// the JSON grammar does not allow are errors.
func syncJSONParse(data []byte) (syncJSON, error) {
	if !utf8.Valid(data) {
		return syncJSON{}, errors.New("not UTF-8")
	}
	if syncJSONLoneHigh(data) {
		return syncJSON{}, errors.New(`a \u escape that is the first half of a pair, with no second half after it`)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	v, err := syncJSONRead(dec)
	if err != nil {
		return syncJSON{}, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return syncJSON{}, errors.New("more than one JSON value")
	}
	return v, nil
}

// syncJSONLoneHigh reports whether a string of the text holds a \uD800-\uDBFF escape that no \uDC00-\uDFFF
// escape follows at once: the first half of a pair standing alone, which names no character.
func syncJSONLoneHigh(data []byte) bool {
	hex := func(at int) (int, bool) {
		if at+4 > len(data) {
			return 0, false
		}
		n := 0
		for _, c := range data[at : at+4] {
			switch {
			case c >= '0' && c <= '9':
				n = n<<4 | int(c-'0')
			case c >= 'a' && c <= 'f':
				n = n<<4 | int(c-'a'+10)
			case c >= 'A' && c <= 'F':
				n = n<<4 | int(c-'A'+10)
			default:
				return 0, false
			}
		}
		return n, true
	}
	in := false
	for i := 0; i < len(data); i++ {
		switch c := data[i]; {
		case c == '"':
			in = !in
		case c == '\\' && in:
			i++
			if i >= len(data) || data[i] != 'u' {
				continue
			}
			n, ok := hex(i + 1)
			if !ok || n < 0xD800 || n > 0xDBFF {
				continue
			}
			low, ok := hex(i + 7)
			if i+6 >= len(data) || data[i+5] != '\\' || data[i+6] != 'u' || !ok || low < 0xDC00 || low > 0xDFFF {
				return true
			}
			i += 10
		}
	}
	return false
}

func syncJSONRead(dec *json.Decoder) (syncJSON, error) {
	tok, err := dec.Token()
	if err != nil {
		if err == io.EOF {
			return syncJSON{}, errors.New("no JSON value")
		}
		return syncJSON{}, err
	}
	switch t := tok.(type) {
	case json.Delim:
		switch t {
		case '{':
			v := syncJSON{Kind: syncJSONObject}
			for dec.More() {
				kt, err := dec.Token()
				if err != nil {
					return syncJSON{}, err
				}
				key, ok := kt.(string)
				if !ok {
					return syncJSON{}, errors.New("an object key that is not a string")
				}
				item, err := syncJSONRead(dec)
				if err != nil {
					return syncJSON{}, err
				}
				v.Keys = append(v.Keys, key)
				v.Items = append(v.Items, item)
			}
			if _, err := dec.Token(); err != nil {
				return syncJSON{}, err
			}
			return v, nil
		case '[':
			v := syncJSON{Kind: syncJSONArray}
			for dec.More() {
				item, err := syncJSONRead(dec)
				if err != nil {
					return syncJSON{}, err
				}
				v.Items = append(v.Items, item)
			}
			if _, err := dec.Token(); err != nil {
				return syncJSON{}, err
			}
			return v, nil
		}
		return syncJSON{}, fmt.Errorf("unexpected %q", rune(t))
	case string:
		return syncJSON{Kind: syncJSONString, Text: t}, nil
	case json.Number:
		return syncJSON{Kind: syncJSONNumber, Text: string(t)}, nil
	case bool:
		if t {
			return syncJSON{Kind: syncJSONTrue}, nil
		}
		return syncJSON{Kind: syncJSONFalse}, nil
	case nil:
		return syncJSON{Kind: syncJSONNull}, nil
	}
	return syncJSON{}, errors.New("unexpected token")
}

// get returns an object's value for a key: the last one when the file gives the key more than once. ok is
// false for a value that is not an object and for a key that is not there.
func (v syncJSON) get(key string) (syncJSON, bool) {
	if v.Kind != syncJSONObject {
		return syncJSON{}, false
	}
	for i := len(v.Keys) - 1; i >= 0; i-- {
		if v.Keys[i] == key {
			return v.Items[i], true
		}
	}
	return syncJSON{}, false
}

// repeated returns a key an object gives twice, or "".
func (v syncJSON) repeated() (string, bool) {
	seen := map[string]bool{}
	for _, k := range v.Keys {
		if seen[k] {
			return k, true
		}
		seen[k] = true
	}
	return "", false
}

// kindName is the JSON type's name.
func (v syncJSON) kindName() string {
	switch v.Kind {
	case syncJSONNull:
		return "null"
	case syncJSONFalse, syncJSONTrue:
		return "boolean"
	case syncJSONNumber:
		return "number"
	case syncJSONString:
		return "string"
	case syncJSONArray:
		return "array"
	}
	return "object"
}

// syncJSONPlainInt reports whether a number is spelled as a whole number with no fraction, no exponent and
// no sign on a zero: the one spelling every JSON writer gives back unchanged.
func syncJSONPlainInt(s string) bool {
	digits := s
	if strings.HasPrefix(s, "-") {
		digits = s[1:]
		if digits == "0" {
			return false
		}
	}
	if digits == "" || (len(digits) > 1 && digits[0] == '0') {
		return false
	}
	for i := 0; i < len(digits); i++ {
		if digits[i] < '0' || digits[i] > '9' {
			return false
		}
	}
	return true
}

// syncJSONPretty writes a value over several lines, two spaces a level: an object's keys in the order
// given, ": " after a key, an empty object as {} and an empty list as []. Inside a string the quote, the
// backslash and the five short escapes are written short; every other character outside the printable ASCII
// range is written as \uXXXX in lower-case hex, one above U+FFFF as its two halves; < > & and / are written
// as they are. What cannot be written the same by every writer is an error that names where it is: a
// number that is not a plain whole number, a key given twice, and a string holding the replacement
// character.
func syncJSONPretty(v syncJSON) (string, error) {
	var b strings.Builder
	if err := syncJSONWrite(&b, v, "", "taught_example"); err != nil {
		return "", err
	}
	return b.String(), nil
}

func syncJSONWrite(b *strings.Builder, v syncJSON, indent, at string) error {
	switch v.Kind {
	case syncJSONNull:
		b.WriteString("null")
	case syncJSONFalse:
		b.WriteString("false")
	case syncJSONTrue:
		b.WriteString("true")
	case syncJSONNumber:
		if !syncJSONPlainInt(v.Text) {
			return fmt.Errorf("%s: the number %s is not a plain whole number, and a writer may spell it another way", at, v.Text)
		}
		b.WriteString(v.Text)
	case syncJSONString:
		return syncJSONQuote(b, v.Text, at)
	case syncJSONArray:
		if len(v.Items) == 0 {
			b.WriteString("[]")
			return nil
		}
		b.WriteString("[\n")
		for i, item := range v.Items {
			if i > 0 {
				b.WriteString(",\n")
			}
			b.WriteString(indent + "  ")
			if err := syncJSONWrite(b, item, indent+"  ", fmt.Sprintf("%s[%d]", at, i)); err != nil {
				return err
			}
		}
		b.WriteString("\n" + indent + "]")
	case syncJSONObject:
		if k, twice := v.repeated(); twice {
			return fmt.Errorf("%s: the key %q is given twice", at, k)
		}
		if len(v.Keys) == 0 {
			b.WriteString("{}")
			return nil
		}
		b.WriteString("{\n")
		for i, k := range v.Keys {
			if i > 0 {
				b.WriteString(",\n")
			}
			b.WriteString(indent + "  ")
			if err := syncJSONQuote(b, k, at+" key"); err != nil {
				return err
			}
			b.WriteString(": ")
			if err := syncJSONWrite(b, v.Items[i], indent+"  ", at+"."+k); err != nil {
				return err
			}
		}
		b.WriteString("\n" + indent + "}")
	}
	return nil
}

func syncJSONQuote(b *strings.Builder, s, at string) error {
	const hex = "0123456789abcdef"
	u4 := func(r rune) {
		b.WriteString(`\u`)
		b.WriteByte(hex[(r>>12)&0xf])
		b.WriteByte(hex[(r>>8)&0xf])
		b.WriteByte(hex[(r>>4)&0xf])
		b.WriteByte(hex[r&0xf])
	}
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == utf8.RuneError:
			return fmt.Errorf("%s: a string holds the replacement character U+FFFD", at)
		case r == '"':
			b.WriteString(`\"`)
		case r == '\\':
			b.WriteString(`\\`)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case r == '\b':
			b.WriteString(`\b`)
		case r == '\f':
			b.WriteString(`\f`)
		case r >= 0x20 && r <= 0x7e:
			b.WriteByte(byte(r))
		case r > 0xffff:
			r -= 0x10000
			u4(0xd800 + (r>>10)&0x3ff)
			u4(0xdc00 + r&0x3ff)
		default:
			u4(r)
		}
	}
	b.WriteByte('"')
	return nil
}
