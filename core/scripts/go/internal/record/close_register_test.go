package record

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"ai-dlc/internal/basetest"
)

func TestCloseRegisterParse(t *testing.T) {
	for _, c := range []struct {
		name, text string
		lines      []int  // the line of each row
		object     []bool // whether each row is an object
	}{
		{"empty", "", nil, nil},
		{"blank lines are no rows", "\n \t \n\u00a0\u3000\n", nil, nil},
		{"rows and a bad line", "{\"a\":1}\n{not json\n\n{\"b\":2}", []int{1, 2, 4}, []bool{true, false, true}},
		{"separators around a row", "\u00a0{\"a\":1}\u3000\r\n{\"b\":1}\n", []int{1, 2}, []bool{true, true}},
		{"a carriage return ends a row", "{\"a\":1}\r{\"b\":1}", []int{1, 2}, []bool{true, true}},
		{"a carriage return inside a row", "{\"a\":1,\r\"b\":1}", []int{1, 2}, []bool{false, false}},
		{"line separators inside prose", "{\"a\":\"x\u2028y\u2029z\u0085\"}\n{}", []int{1, 2}, []bool{true, true}},
		{"not an object", "[1]\nnull\n5\n\"x\"\n{}", []int{1, 2, 3, 4, 5}, []bool{false, false, false, false, true}},
		{"two values on a line", "{} {}\n{\"a\":1} x", []int{1, 2}, []bool{false, false}},
		{"a raw tab in a string", "{\"a\":\"x\ty\"}", []int{1}, []bool{false}},
		{"half a pair", `{"a":"\ud800"}` + "\n" + `{"a":"\udc00"}` + "\n" + `{"a":"\ud800\u0041"}`, []int{1, 2, 3}, []bool{false, false, false}},
		{"a whole pair, and a plain backslash", `{"a":"\ud83d\ude00"}` + "\n" + `{"a":"\\ud800"}` + "\n" + `{"a":"\u00e9\n"}`, []int{1, 2, 3}, []bool{true, true, true}},
	} {
		rows, err := CloseRegisterParse([]byte(c.text))
		if err != nil || len(rows) != len(c.lines) {
			t.Errorf("%s: %d rows, %v", c.name, len(rows), err)
			continue
		}
		for i, r := range rows {
			if r.Line != c.lines[i] || (r.Fields != nil) != c.object[i] {
				t.Errorf("%s: row %d is line %d, fields %v", c.name, i, r.Line, r.Fields)
			}
		}
	}
	if _, err := CloseRegisterParse([]byte("{}\n{\"entry\":\"\xff\"}\n")); err == nil {
		t.Error("text that is not UTF-8 was read")
	}
}

func TestCloseRegisterRead(t *testing.T) {
	w, _ := basetest.World(t)
	p := CloseRegisterPath(w)
	if want := w.Root + "/" + OutputName + "/" + CloseRegisterName; p != want {
		t.Fatalf("path %q, want %q", p, want)
	}
	if _, err := CloseRegisterRead(w, p); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("no register: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := CloseRegisterRead(w, filepath.Dir(p)); !errors.Is(err, errCloseRegisterKind) {
		t.Errorf("a directory: %v", err)
	}
	if err := os.WriteFile(p, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if rows, err := CloseRegisterRead(w, p); err != nil || len(rows) != 0 {
		t.Errorf("an empty register: %v %v", rows, err)
	}
	if err := os.WriteFile(p, []byte("{\"n\":12345678901234567890}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if rows, err := CloseRegisterRead(w, p); err != nil || len(rows) != 1 || rows[0].Fields == nil {
		t.Errorf("one row: %v %v", rows, err)
	}
}
