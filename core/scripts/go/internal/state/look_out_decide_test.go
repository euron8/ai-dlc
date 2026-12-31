package state

import (
	"slices"
	"strings"
	"testing"
)

func lookTestRows(n, size int) (rows lookRows) {
	for i := 0; i < n; i++ {
		rows.add("%s", strings.Repeat("r", size))
	}
	return rows
}

// Must-not 5: a cut never goes through a character.
func TestLookCut(t *testing.T) {
	for _, c := range []struct {
		in   string
		n    int
		want string
	}{
		{"abcd", 4, "abcd"}, {"abcde", 4, "abcd"}, {"", 4, ""},
		{"abé", 4, "abé"}, {"abcé", 4, "abc"}, {"abéd", 4, "abé"},
		{"a€", 4, "a€"}, {"ab€", 4, "ab"}, {"abc€", 4, "abc"}, {"a€d", 4, "a€"},
		{"😀", 4, "😀"}, {"a😀", 4, "a"}, {"ab😀", 4, "ab"}, {"abc😀", 4, "abc"}, {"😀d", 4, "😀"},
		{"ab\xff\xff\xff", 4, "ab\xff\xff"}, {"\x80\x80\x80\x80\x80\x80", 4, "\x80\x80\x80\x80"},
	} {
		if got := lookCut(c.in, c.n); got != c.want {
			t.Errorf("%q at %d: %q, want %q", c.in, c.n, got, c.want)
		}
	}
}

// Must-not 3: neither bound is passed, no row is lost or shown twice, and every call gets on.
func TestLookCap(t *testing.T) {
	for name, c := range map[string]struct {
		rows              lookRows
		from, shown, left int
	}{
		"none":                {nil, 1, 0, 0},
		"all 59":              {lookTestRows(59, 1), 1, 59, 0},
		"one over":            {lookTestRows(60, 1), 1, 59, 1},
		"the bytes, exactly":  {lookTestRows(4, 1023), 1, 4, 0},
		"one byte over":       {append(lookTestRows(3, 1023), lookRow{Text: strings.Repeat("r", 1024)}), 1, 3, 1},
		"a long first row":    {lookTestRows(2, 5000), 1, 1, 1},
		"from the second":     {lookTestRows(60, 1), 2, 59, 0},
		"from past the end":   {lookTestRows(3, 1), 4, 0, 0},
		"far past the end":    {lookTestRows(3, 1), 400, 0, 0},
		"a long row standing": {lookTestRows(2, 5000), 2, 1, 0},
	} {
		if s := lookCap(c.rows, c.from); len(s.Rows) != c.shown || s.Left != c.left {
			t.Errorf("%s: %d shown, %d left; want %d, %d", name, len(s.Rows), s.Left, c.shown, c.left)
		}
	}
	var rows lookRows
	for i := 0; i < 150; i++ {
		rows.add("row %d %s", i, strings.Repeat("x", i))
	}
	var got []string
	for from, calls := 1, 0; from > 0; calls++ {
		s := lookCap(rows, from)
		got, from = append(got, s.Rows...), s.Next
		if calls > 150 {
			t.Fatal("the calls do not end")
		}
	}
	var want []string
	for _, r := range rows {
		want = append(want, r.Text)
	}
	if !slices.Equal(got, want) {
		t.Errorf("%d rows over the calls, want %d in order", len(got), len(want))
	}
}

// Must-not 4: the last line counts every row, and as open only a row made as one.
func TestLookLast(t *testing.T) {
	rows := lookTestRows(70, 1)
	rows.absent("a file")
	rows.unresolved("a cite")
	rows.add("ABSENT is only a word of a quoted line")
	if line, open := lookLast(rows); line != "look: 73 rows, 2 unresolved" || open != 2 {
		t.Errorf("%q %d", line, open)
	}
	if line, _ := lookLast(nil); line != "look: 0 rows, 0 unresolved" {
		t.Errorf("%q", line)
	}
}

func TestLookRowIsOneLine(t *testing.T) {
	var rows lookRows
	rows.add("a\nb")
	rows.absent("a\n%s", "b\n")
	if rows[0].Text != "a b" || rows[1].Text != "ABSENT a b " {
		t.Errorf("%v", rows)
	}
}

// Must-not 26: a printed command reads back as the words it was made of.
func TestLookCommand(t *testing.T) {
	for word, want := range map[string]string{
		"a/b-c_1.md:3,4@x%y+z=": "a/b-c_1.md:3,4@x%y+z=", "": "''", "a b": "'a b'", "it's": `'it'\''s'`, "$x": "'$x'", "a;b": "'a;b'",
		"é": "'é'", "a\tb": `$'a\011b'`, "it's\n\\ \xff": `$'it\047s\012\\ \377'`, "\u0085": `$'\302\205'`, "*": "'*'", "~": "'~'",
	} {
		if got := lookQuoted(word); got != want {
			t.Errorf("%q: %s, want %s", word, got, want)
		}
	}
	const program = "scripts/ai-dlc/go/ai-dlc"
	if got := lookCommand("/r t", "/r t", LookRoundVerb, "--dir", "a b"); got != program+" look round --dir 'a b'" {
		t.Error(got)
	}
	if got := lookCommand("/r t", "/r t/sub", LookRoundVerb, "x"); got != "'/r t/"+program+"' look round x" {
		t.Error(got)
	}
}

func TestLookTruncated(t *testing.T) {
	s := lookShown{Next: 60, Left: 3}
	if got := lookTruncated(s, ""); got != "TRUNCATED 3 more rows (narrow the query)" {
		t.Error(got)
	}
	if got := lookTruncated(s, "p look round x"); got != "TRUNCATED 3 more rows (the rest: p look round x --from 60)" {
		t.Error(got)
	}
}

func TestLookRel(t *testing.T) {
	for path, want := range map[string]string{"/r/a": "a", "/rx/a": "/rx/a", "/r": "/r", "a": "a"} {
		if got := lookRel("/r", path); got != want {
			t.Errorf("%s: %s, want %s", path, got, want)
		}
	}
}

func TestLookLines(t *testing.T) {
	for text, want := range map[string][]string{"": nil, "\n": {""}, "a": {"a"}, "a\n": {"a"}, "a\n\n": {"a", ""}, "a\r\nb\x00c": {"a\r", "b\x00c"}} {
		if got := lookLines([]byte(text)); !slices.Equal(got, want) {
			t.Errorf("%q: %q", text, got)
		}
	}
}

func TestLookNumber(t *testing.T) {
	for s, want := range map[string]int{"1": 1, "120": 120, "999999999": 999999999} {
		if n, ok := lookNumber(s); n != want || !ok {
			t.Errorf("%s: %d %v", s, n, ok)
		}
	}
	for _, s := range []string{"", "0", "01", "-1", "+1", "1 ", "1.0", "1234567890", "\u0661"} {
		if n, ok := lookNumber(s); ok {
			t.Errorf("%q is %d", s, n)
		}
	}
}
