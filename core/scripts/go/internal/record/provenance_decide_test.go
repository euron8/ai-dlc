package record

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestProvenanceNewest(t *testing.T) {
	for _, c := range []struct{ store, want string }{
		{"", ""},
		{"2030-01-02T03:04:05Z aa11\n", "aa11"},
		{"t aa11\nt bb22\n", "bb22"},
		{"t aa11\nt bb22\n\n", "bb22"},
		{"t aa11\n2030-01-02T03:", "aa11"},
		{"t aa11\nt unresolved\n", "aa11"},
		{"t AA11\n", ""},
	} {
		if got := provenanceNewest([]byte(c.store)); got != c.want {
			t.Errorf("%q: %q", c.store, got)
		}
	}
}

func TestProvenanceFrom(t *testing.T) {
	now := time.Unix(5, 6)
	if got := provenanceFrom([]byte{0, 1, 2, 3, 0xfc, 0xfd, 0xfe, 0xff}, 9, now); got != "00010203fcfdfeff" {
		t.Error(got)
	}
	for _, short := range [][]byte{nil, {1}, make([]byte, 9)} {
		if got := provenanceFrom(short, 9, now); !strings.HasPrefix(got, "00000009") || len(got) != 16 || !provenanceHex.MatchString(got) {
			t.Errorf("%v: %q", short, got)
		}
	}
}

func TestProvenanceAdded(t *testing.T) {
	var store []byte
	for i := 0; i < 45; i++ {
		store = provenanceAdded(store, time.Unix(0, 0), fmt.Sprintf("%04x", i))
	}
	lines := strings.Split(strings.TrimSuffix(string(store), "\n"), "\n")
	if len(lines) != 40 || lines[0] != "1970-01-01T00:00:00Z 0005" || lines[39] != "1970-01-01T00:00:00Z 002c" {
		t.Errorf("%d lines, %q to %q", len(lines), lines[0], lines[len(lines)-1])
	}
}

func TestProvenanceMarker(t *testing.T) {
	want := "[AI-DLC-HOOK" + "-PROVENANCE hook=h event=Stop nonce=ab12 verify=_bmad-output/.ai-dlc-context-nonce]"
	if got := ProvenanceMarker("h", "Stop", "ab12"); got != want {
		t.Error(got)
	}
	if got := ProvenanceMarker("", "a\nb", "ab12"); strings.Contains(got, "\n") || !strings.Contains(got, " hook=unknown event=a_b ") {
		t.Error(got)
	}
}
