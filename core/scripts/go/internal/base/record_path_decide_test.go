package base

import "testing"

func TestRecordPath(t *testing.T) {
	for _, c := range []struct {
		record, pass string
		exists       bool
		want         string
	}{
		{"a/x.md", "s7/p1.md", true, "a/x.md"},
		{"a/x.md", "s7/p1.md", false, "s7/x.md"},
		{"x.md", "./s7/p1.md", false, "./s7/x.md"},
		{"x.md", "p1.md", false, "./x.md"},
		{"/gone/x.md", "s7/p1.md", false, "/gone/x.md"},
		{"", "s7/p1.md", false, ""},
	} {
		if got := recordPath(c.record, c.pass, c.exists); got != c.want {
			t.Errorf("%+v: got %q", c, got)
		}
	}
}
