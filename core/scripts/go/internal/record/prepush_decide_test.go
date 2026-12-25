package record

import (
	"fmt"
	"strings"
	"testing"
)

func TestPrepushJudgeEveryPair(t *testing.T) {
	kinds := []PrepushKind{"", PrepushKindGreen, PrepushKindBlocked, PrepushKindRefused}
	for _, before := range kinds {
		for _, last := range kinds[1:] {
			var b strings.Builder
			if before != "" {
				fmt.Fprintf(&b, "1 %s h\n", before)
			}
			fmt.Fprintf(&b, "2 BLOCKED other\n3 %s h\n4 REFUSED other\n5 WHAT h\n6 GREEN\n", last)
			want := PrepushState(last)
			if last == PrepushKindRefused {
				want = PrepushRefusedOnce
				if before == PrepushKindRefused {
					want = PrepushRefusedTwice
				}
			}
			state, line := prepushJudge([]byte(b.String()), "h")
			if state != want || line != fmt.Sprintf("3 %s h", last) {
				t.Errorf("%q then %q: %s %q, want %s", before, last, state, line, want)
			}
			refused := PrepushAnswer{State: state}.Refused()
			if refused != (want == PrepushBlocked || want == PrepushRefusedTwice) {
				t.Errorf("%q then %q: refused %v", before, last, refused)
			}
		}
	}
	for _, none := range []string{"", "\n", "1 GREEN other\n", "1 GREEN\n"} {
		if state, line := prepushJudge([]byte(none), "h"); state != PrepushNone || line != "" {
			t.Errorf("%q: %s %q", none, state, line)
		}
	}
	if (PrepushAnswer{State: PrepushUnreadable}).Refused() || !(PrepushAnswer{State: PrepushUnreadable}).Unreadable() {
		t.Error("unreadable is its own answer")
	}
}

func TestPrepushCheck(t *testing.T) {
	sha := strings.Repeat("a", 40)
	if err := prepushCheck(PrepushKindGreen, sha); err != nil {
		t.Error(err)
	}
	for _, c := range []struct{ kind, head string }{{"green", sha}, {"", sha}, {"GREEN", ""}, {"GREEN", "abc"}, {"GREEN", sha + "\n"}, {"GREEN", sha + "a"}} {
		if prepushCheck(PrepushKind(c.kind), c.head) == nil {
			t.Errorf("%q was accepted", c)
		}
	}
}

func TestPrepushTail(t *testing.T) {
	for _, c := range []struct{ old, want string }{
		{"", "n\n"},
		{"a\n", "a\nn\n"},
		{"a", "a\nn\n"}, // a last line with no newline is not joined to the new one
		{"a\nb\n", "a\nb\nn\n"},
		{"a\nb\nc\n", "b\nc\nn\n"},
		{"a\nb\nc\nd\n", "c\nd\nn\n"},
	} {
		if got := string(prepushTail([]byte(c.old), "n", 3)); got != c.want {
			t.Errorf("%q: %q", c.old, got)
		}
	}
}
