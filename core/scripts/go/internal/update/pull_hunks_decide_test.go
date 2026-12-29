package update

import "testing"

func TestPullHunkSide(t *testing.T) {
	merged := func(ours, base, theirs string) string {
		return "a\n<<<<<<< ours\n" + ours + base + "=======\n" + theirs + ">>>>>>> theirs\nz\n"
	}
	two := merged("delta mine\n", "", "delta 2\n") + merged("eta mine\n", "", "eta 2\n")
	for _, c := range []struct{ name, both, now, want string }{
		{"ours", merged("delta mine\n", "", "delta 2\n"), "a\ndelta mine\nz\n", "ours"},
		{"theirs, the last line with no end", merged("delta mine\n", "", "delta 2\n"), "a\ndelta 2", "theirs"},
		{"joined", merged("delta mine\n", "", "delta 2\n"), "a\ndelta mine, 2\nz\n", "blend"},
		{"one after the other", merged("delta mine\n", "", "delta 2\n"), "a\ndelta mine\ndelta 2\nz\n", "blend"},
		{"ours, with the text both came from", merged("delta mine\n", "||||||| base\ndelta\n", "delta 2\n"), "a\ndelta mine\nz\n", "ours"},
		{"ours is a part of theirs' line", merged("delta one\n", "", "MUST delta one\n"), "a\nMUST delta one\nz\n", "theirs"},
		{"ours is a line of theirs", merged("delta\n", "", "delta\nmore\n"), "a\ndelta\nmore\nz\n", "theirs"},
		{"ours, a line of theirs", merged("delta\n", "", "delta\nmore\n"), "a\ndelta\nz\n", "ours"},
		{"an empty side, taken", merged("", "", "delta 2\n"), "a\nz\n", ""},
		{"an empty side, not taken", merged("", "", "delta 2\n"), "a\ndelta 2\nz\n", "theirs"},
		{"the one here and the other there", two, "a\ndelta mine\nz\na\neta 2\nz\n", "blend"},
		{"nothing to compare", "", "a\n", ""},
	} {
		if got := pullHunkSide([]byte(c.both), []byte(c.now)); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}
