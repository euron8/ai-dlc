package release

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"ai-dlc/internal/base"
)

// renderEnum is one closed set a schema file declares, in the file's own order.
type renderEnum struct {
	File, Field string
	Members     []string
}

// renderNode is a JSON value with its object's keys in the order they are written.
type renderNode struct {
	Kind byte // '{', '[', 's' a string, 'v' any other single value
	Text string
	Keys []string
	Vals []renderNode
}

func (n renderNode) get(key string) (renderNode, bool) {
	for i, k := range n.Keys {
		if k == key {
			return n.Vals[i], true
		}
	}
	return renderNode{}, false
}

// renderJSON reads a whole JSON document. A key that stands twice in one object is an error: a reader would
// keep one of the two and say nothing.
func renderJSON(text string) (renderNode, error) {
	d := json.NewDecoder(strings.NewReader(text))
	d.UseNumber()
	n, err := renderValue(d)
	if errors.Is(err, io.EOF) {
		err = io.ErrUnexpectedEOF
	}
	if err != nil {
		return n, err
	}
	if _, err := d.Token(); !errors.Is(err, io.EOF) {
		return n, errors.New("something stands after the document")
	}
	return n, nil
}

func renderValue(d *json.Decoder) (renderNode, error) {
	tok, err := d.Token()
	if err != nil {
		return renderNode{}, err
	}
	switch v := tok.(type) {
	case json.Delim:
		n := renderNode{Kind: byte(v)}
		seen := map[string]bool{}
		for d.More() {
			if n.Kind == '{' {
				k, err := d.Token()
				if err != nil {
					return n, err
				}
				key, _ := k.(string)
				if seen[key] {
					return n, fmt.Errorf("the key %q stands twice in one object", key)
				}
				seen[key] = true
				n.Keys = append(n.Keys, key)
			}
			val, err := renderValue(d)
			if err != nil {
				return n, err
			}
			n.Vals = append(n.Vals, val)
		}
		_, err := d.Token()
		return n, err
	case string:
		return renderNode{Kind: 's', Text: v}, nil
	default:
		return renderNode{Kind: 'v', Text: fmt.Sprint(v)}, nil
	}
}

// renderEnums is every `enum` list of a document, wherever it stands, outermost first. The set is named by
// the `name` beside it, else by the nearest key above it that is no number.
func renderEnums(file string, n renderNode) (out []renderEnum, err error) {
	var walk func(n renderNode, field string) error
	walk = func(n renderNode, field string) error {
		if e, ok := n.get("enum"); ok && e.Kind == '[' {
			row := renderEnum{File: file, Field: field}
			if name, ok := n.get("name"); ok {
				if name.Kind != 's' {
					return fmt.Errorf("an enum's name is no string")
				}
				if name.Text != "" {
					row.Field = name.Text
				}
			}
			for _, m := range e.Vals {
				if m.Kind != 's' && m.Kind != 'v' {
					return fmt.Errorf("the enum %s has a member that is no single value", row.Field)
				}
				row.Members = append(row.Members, m.Text)
			}
			out = append(out, row)
		}
		for i, v := range n.Vals {
			f := field
			if n.Kind == '{' && !renderDigits(n.Keys[i]) {
				f = n.Keys[i]
			}
			if err := walk(v, f); err != nil {
				return err
			}
		}
		return nil
	}
	err = walk(n, "?")
	return out, err
}

func renderDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if !base.IsDigitC(s[i]) {
			return false
		}
	}
	return true
}
