package base_test

import (
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

func TestPathsMtime(t *testing.T) {
	w, _ := basetest.World(t, basetest.In("sub"))
	for _, name := range []string{"1792126782", "plain"} {
		artifactPut(t, w.Root, "sub/"+name, "x")
		out := w.Run(base.Cmd{Argv: []string{"touch", "-t", "202003040506.07", name}, Env: []string{"TZ=UTC"}})
		if out.Err != nil || out.Exit != 0 {
			t.Fatalf("touch: %+v", out)
		}
	}
	const stamp = "\t1583298367\t2020-03-04T05:06:07Z\n"
	for _, c := range []struct {
		args []string
		exit int
		want string
	}{
		{[]string{"1792126782"}, 0, "1792126782" + stamp},
		{[]string{w.Root + "/sub/plain"}, 0, w.Root + "/sub/plain" + stamp},
		{[]string{"plain", "gone", "1792126782"}, 1, "plain" + stamp + "gone\tMISSING\n1792126782" + stamp},
		{[]string{"1792126783"}, 1, "1792126783\tMISSING\n"},
		{[]string{""}, 1, "\tMISSING\n"},
		{nil, 2, ""},
	} {
		r := base.Call(w, base.PathsMtimeVerb, c.args...)
		if r.Exit != c.exit || string(r.Printed) != c.want {
			t.Errorf("%q: exit %d, printed %q; want exit %d, %q", c.args, r.Exit, r.Printed, c.exit, c.want)
		}
	}
}
