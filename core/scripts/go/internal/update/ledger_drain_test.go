package update

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

func TestLedgerDrain(t *testing.T) {
	basetest.Beside(t)
	const digest = "5f02ea4acd5a92ecc2f8c01bfd5de1b33a1476e2" // of "## One\nbody", as the shell gave it
	const one = "---\npush_candidate: true\n---\n## One\nbody\n"
	link := func(w base.World, to, name string) {
		at := filepath.Join(w.Root, name)
		must(t, os.MkdirAll(filepath.Dir(at), 0o755))
		must(t, os.Symlink(to, at))
	}
	outside := t.TempDir()
	ext := func(w base.World, name, text string) { put(t, w.Root, ledgerExtDir+"/"+name, text) }
	row := func(status, name string) string {
		return status + "\t" + ledgerExtDir + "/" + name + "\t1\t" + digest + "\t## One\n"
	}
	w, ctl, good := ledgerTestWorld(t)
	for _, c := range []struct {
		name, rec string
		do        func(w base.World)
		out, err  string
		exit      int
	}{
		{"a candidate, and files that offer nothing", "", func(w base.World) {
			ext(w, "b/x.md", one)
			ext(w, "README.md", one)
			ext(w, "a.txt", one)
			ext(w, "no.md", "text\n")
		}, row(LedgerPushCandidate, "b/x.md"), "", 0},
		{"refused", digest + "\tPC-S1-A\tnot general\n", func(w base.World) { ext(w, "x.md", one) }, row(LedgerPushRefused, "x.md"), "", 0},
		{"nothing offered", "", func(w base.World) { ext(w, "x.md", "text\n") }, "", "nothing to drain", 0},
		{"no extensions directory", "", func(base.World) {}, "", "is not there", 2},
		{"a bad row in the record", "x\ty\tz\n", func(w base.World) { ext(w, "x.md", one) }, "", "line 2", 2},
		{"one file cannot be read, another can", "", func(w base.World) { ext(w, "a.md", one); ext(w, "z.md", one+"\x00") }, "", "z.md", 2},
		{"a link to a file of the project", "", func(w base.World) {
			put(t, w.Root, "docs/real.md", one)
			link(w, filepath.Join(w.Root, "docs/real.md"), ledgerExtDir+"/x.md")
		}, row(LedgerPushCandidate, "x.md"), "", 0},
		{"a link to nothing", "", func(w base.World) { link(w, "none", ledgerExtDir+"/x.md") }, "", "x.md", 2},
		{"a link out of the project", "", func(w base.World) {
			put(t, outside, "out.md", one)
			link(w, filepath.Join(outside, "out.md"), ledgerExtDir+"/x.md")
		}, "", "out of the project", 2},
		{"a link to nothing that is no extension", "", func(w base.World) {
			ext(w, "x.md", one)
			link(w, "none", ledgerExtDir+"/x.lock")
		}, row(LedgerPushCandidate, "x.md"), "", 0},
		{"a linked directory below", "", func(w base.World) {
			put(t, w.Root, "docs/d/x.md", one)
			link(w, filepath.Join(w.Root, "docs/d"), ledgerExtDir+"/d")
		}, "", "/d is a symbolic link to a directory", 2},
		{"the directory is a link", "", func(w base.World) {
			put(t, w.Root, "docs/d/x.md", one)
			link(w, filepath.Join(w.Root, "docs/d"), ledgerExtDir)
		}, "", "is a symbolic link", 2},
	} {
		must(t, os.RemoveAll(filepath.Join(w.Root, ledgerExtDir)))
		out, said, refs := len(ctl.Stdout()), len(ctl.Stderr()), good
		if c.rec != "" {
			put(t, refs.Dist, ledgerRefusalRec, ledgerTestRec+c.rec)
			git(t, w, refs.Dist, "commit", "-qam", "refuse")
			refs.Theirs = "main"
		}
		c.do(w)
		got := ledgerDrainRun(w, []string{refs.Theirs, "--dist", refs.Dist})
		printed, stderr := ctl.Stdout()[out:], ctl.Stderr()[said:]
		if got.Exit != c.exit || (got.Status == "SKIP") != (c.exit == 0 && c.out == "") || printed != c.out || !strings.Contains(stderr, c.err) {
			t.Errorf("%s: %+v\n%q\n%s", c.name, got, printed, stderr)
		}
		if (c.exit == 2) != strings.HasPrefix(stderr, "ledger drain: REFUSED: ") {
			t.Errorf("%s: %s", c.name, stderr)
		}
	}
	must(t, os.RemoveAll(filepath.Join(w.Root, ledgerExtDir)))
	ext(w, "x.md", one)
	git(t, w, good.Dist, "rm", "-q", ledgerRefusalRec)
	git(t, w, good.Dist, "commit", "-qm", "no record")
	if rows, err := LedgerDrain(w, good.Dist, "main"); err == nil || rows != nil {
		t.Errorf("no record at theirs: %v %v", rows, err)
	}
}
