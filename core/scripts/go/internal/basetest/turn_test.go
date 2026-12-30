package basetest

import (
	"strings"
	"testing"
)

func TestARunOutOfTurnIsRefused(t *testing.T) {
	const byGo = "-test.paniconexit0"
	for _, c := range []struct {
		args    string
		cache   string
		refused bool
	}{
		{byGo + " -test.timeout=10m0s", "", true},
		{"-test.timeout=10m0s " + byGo + "=true", "", true},
		{byGo + " -test.timeout=10m0s", "/a/cache", false},
		{"-test.run=^TestX$", "", false}, // a copy that a test starts
		{"", "", false},
	} {
		why := outOfTurn(strings.Fields(c.args), c.cache)
		if (why != "") != c.refused || c.refused && (!strings.Contains(why, "core/scripts/go/ai-dlc-release release go-test ") || !strings.Contains(why, "not bounded to two packages")) {
			t.Errorf("%q with cache %q: %q", c.args, c.cache, why)
		}
	}
}
