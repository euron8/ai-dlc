package round

import "testing"

func TestWaitEpochReadsDigitsOrTheOneStampForm(t *testing.T) {
	for _, c := range []struct {
		in   string
		want int64
		ok   bool
	}{
		{"0", 0, true},
		{"1798196400", 1798196400, true},
		{"2026-12-25T10:00:00Z", 1798192800, true},
		{"1970-01-01T00:00:00Z", 0, true},
		{"", 0, false},
		{" 5", 0, false},
		{"5 ", 0, false},
		{"-5", 0, false},
		{"+5", 0, false},
		{"5.0", 0, false},
		{"٥", 0, false},
		{"2026-12-25T10:00:00.5Z", 0, false},
		{"2026-12-25T10:00:00,5Z", 0, false},
		{"2026-12-25T9:00:00Z", 0, false},
		{"2026-12-25T09:00:0Z", 0, false},
		{"2026-12-25t10:00:00Z", 0, false},
		{"2026-12-25T10:00:00z", 0, false},
		{"2026-12-25 10:00:00Z", 0, false},
		{"2026-12-25T10:00:00+00:00", 0, false},
		{"2026-12-25T10:00:00", 0, false},
		{"2026-13-25T10:00:00Z", 0, false},
		{"2026-12-25T24:00:00Z", 0, false},
		{"2026-12-25T10:00:00Z\n", 0, false},
	} {
		got, ok := waitEpoch(c.in)
		if ok != c.ok || (ok && got != c.want) {
			t.Errorf("waitEpoch(%q) = %d, %v; want %d, %v", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestWaitWordsSplitsAtBlankRuns(t *testing.T) {
	for _, c := range []struct {
		in   string
		want []string
	}{
		{"a b", []string{"a", "b"}},
		{"a \t b", []string{"a", "b"}},
		{" a", []string{"", "a"}},
		{"a\u00a0b", []string{"a\u00a0b"}},
		{"a\rb", []string{"a\rb"}},
	} {
		got := waitWords(c.in)
		if len(got) != len(c.want) {
			t.Errorf("waitWords(%q) = %q, want %q", c.in, got, c.want)
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("waitWords(%q) = %q, want %q", c.in, got, c.want)
			}
		}
	}
}
