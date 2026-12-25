package base

import (
	"reflect"
	"testing"
)

func TestEraPass(t *testing.T) {
	for in, want := range map[string]int{"1": 1, "08": 8, "0": 0, "120": 120} {
		if got, ok := eraPass(in); !ok || got != want {
			t.Errorf("%q: got %d %v", in, got, ok)
		}
	}
	for _, in := range []string{"", "x", "2x", "-1", "+1", " 1", "1.5", "99999999999999999999"} {
		if got, ok := eraPass(in); ok {
			t.Errorf("%q was read as %d", in, got)
		}
	}
}

func TestEraPasses(t *testing.T) {
	names := []string{"prd-p1", "prd-p10", "prd-p3", "prd-p4", "prd-p03", "prd-p0", "prd-px", "prd-p2-old", "xprd-p2", "prd"}
	if got, want := eraPasses(names, "prd", 3), []int{3, 1}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if got, want := eraPasses(names, "prd", 10), []int{10, 4, 3, 1}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestEraOpening(t *testing.T) {
	for _, c := range []struct {
		marked  int
		dir     bool
		opening int
		file    string
	}{
		{3, true, 3, "d/shards/prd-p3/.era"},
		{0, true, 1, "d/shards/prd-p1/.era"},
		{0, false, 1, "d/prd-adversarial-p1.md"},
	} {
		if n, f := eraOpening("d", "prd", c.marked, c.dir); n != c.opening || f != c.file {
			t.Errorf("%+v: got %d %q", c, n, f)
		}
	}
}

func TestEraMarked(t *testing.T) {
	for _, yes := range []string{EraToken, "a\n" + EraToken + "\n", EraToken + "\n" + EraRestart + " 3\n"} {
		if !eraMarked(yes) {
			t.Errorf("%q is not marked", yes)
		}
	}
	for _, no := range []string{"", EraToken + "0", " " + EraToken, "see " + EraToken, EraRestart + " 3\n"} {
		if eraMarked(no) {
			t.Errorf("%q is marked", no)
		}
	}
}
