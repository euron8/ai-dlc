package checks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

func TestDrivability(t *testing.T) {
	w, _ := basetest.World(t, basetest.Installed(), basetest.In("sub"))
	want := func(r base.Result, exit int, status, findings string) {
		t.Helper()
		artpathWant(t, r, exit, status, findings)
		if (status == "SKIP") != strings.Contains(string(r.Printed), "EXAMINED NOTHING") {
			t.Errorf("status %q, printed %s", r.Status, r.Printed)
		}
	}
	const tree = "tests/fixtures/"
	for _, p := range []string{"tests", "tests/fixtures"} {
		want(base.Call(w, DrivableVerb), 0, "SKIP", "")
		artpathPlain(t, w.Root, p)
		want(base.Call(w, DrivableVerb), 0, "SKIP", "")
		if err := os.RemoveAll(filepath.Join(w.Root, "tests")); err != nil {
			t.Fatal(err)
		}
	}
	artpathPut(t, w.Root, tree+"notes.md", "a file is no test directory\n")
	want(base.Call(w, DrivableVerb), 0, "SKIP", "")

	artpathPut(t, w.Root, tree+"driven/"+drivableDriver, "exit 0\n")
	want(base.Call(w, DrivableVerb), 0, "", "")
	artpathPut(t, w.Root, tree+"declared/README.md", "# x\n\n**No `run"+".sh`, deliberately.** A person reads it.\n")
	want(base.Call(w, DrivableVerb), 0, "", "")

	artpathPut(t, w.Root, tree+"bare/notes.md", "x\n")
	artpathPut(t, w.Root, tree+"silent/README.md", "No run"+".sh, deliberately\n")
	r := base.Call(w, DrivableVerb)
	want(r, 1, "", "tests/fixtures/bare tests/fixtures/silent")
	if r.Values["examined"] != "4" || r.Values["undeclared"] != "2" || !strings.Contains(string(r.Printed), DrivableMarker) {
		t.Errorf("values %v, printed %s", r.Values, r.Printed)
	}
	if strings.Contains(r.Findings[0].Text+r.Findings[1].Text, DrivableMarker) {
		t.Error("the remedy is in a finding")
	}

	artpathPut(t, w.Root, "own/.hidden/notes.md", "x\n")
	artpathPut(t, w.Root, "own/a/README.md", DrivableMarker+"\n")
	own := func(exit int) {
		t.Helper()
		want(base.Call(w, DrivableVerb, "--dir", w.Root+"/own"), exit, "", "")
	}
	own(0)
	for _, p := range []string{"own", "own/a", "own/a/README.md"} {
		artpathShut(t, w.Root, p, func() { own(2) })
	}

	// The text counts on a line that is UTF-8, whatever the other lines are.
	artpathPut(t, w.Root, "marked/a/README.md", "\xff\n"+DrivableMarker+"\n")
	want(base.Call(w, DrivableVerb, "--dir", w.Root+"/marked"), 0, "", "")
	artpathPut(t, w.Root, "marked/a/README.md", "\xff"+DrivableMarker+"\n")
	want(base.Call(w, DrivableVerb, "--dir", w.Root+"/marked"), 1, "", w.Root+"/marked/a")

	// A directory the caller names is read from where the caller stands.
	artpathPut(t, w.Root, "sub/mine/bare/notes.md", "x\n")
	want(base.Call(w, DrivableVerb, "--dir", "mine"), 1, "", "mine/bare")
	want(base.Call(w, DrivableVerb, "--dir", "tests/fixtures"), 0, "SKIP", "")
	for _, args := range [][]string{{"--dir"}, {"mine"}, {"--quiet"}} {
		want(base.Call(w, DrivableVerb, args...), 2, "", "")
	}
}
