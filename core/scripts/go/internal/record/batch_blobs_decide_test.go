package record

import (
	"strings"
	"testing"
)

func TestGitBatchBlobs(t *testing.T) {
	a, b := strings.Repeat("a", 40), strings.Repeat("b", 40)
	one, two := a+" blob 3\nx\ny\n", b+" blob 0\n\n"
	for _, c := range []struct {
		name, out string
		read      int
		err       string
	}{
		{"both, one with a line end inside and one empty", one + two, 2, ""},
		{"missing", one + b + " missing\n", 1, "the object " + b},
		{"not a blob", a + " tree 0\n\n" + two, 0, "the object " + a},
		{"another id", two + one, 0, "the object " + a},
		{"a size that is no number", a + " blob x\n\n" + two, 0, "the object " + a},
		{"a negative size", a + " blob -1\n\n" + two, 0, "the object " + a},
		{"cut off", one + b + " blob 4\nab\n", 1, "the object " + b},
		{"no line end after the bytes", a + " blob 3\nx\nyz", 0, "the object " + a},
		{"nothing", "", 0, "the object " + a},
		{"more than asked", one + two + one, 2, "more objects"},
	} {
		got, err := GitBatchBlobs([]byte(c.out), []string{a, b})
		if len(got) != c.read || (err == nil) != (c.err == "") || err != nil && !strings.Contains(err.Error(), c.err) {
			t.Errorf("%s: %q %v", c.name, got, err)
			continue
		}
		if c.err == "" && (string(got[0]) != "x\ny" || len(got[1]) != 0) {
			t.Errorf("%s: %q", c.name, got)
		}
	}
}
