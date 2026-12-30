package update

import (
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// A verb that judges or moves the project's ledger stops where the caller's GIT_DIR means another repository, and
// writes nothing; the project's own, as a git hook exports it, passes.
func TestLedgerOwnGit(t *testing.T) {
	basetest.Beside(t)
	w, ctl, refs := ledgerTestWorld(t)
	const doc = "## PC-S1-A\nverify: manual\n**CLOSED AS REJECTED (x)**\n\n## PC-S1-B\nverify: manual\n"
	put(t, w.Root, LedgerFile, doc)
	put(t, w.Root, ledgerExtDir+"/x.md", "---\npush_candidate: true\n---\n## One\nbody\n")
	verbs := map[string]func(w base.World) base.Result{
		LedgerReverifyVerb: func(w base.World) base.Result {
			return ledgerReverifyRun(w, []string{refs.Theirs, "--base", refs.Base, "--dist", refs.Dist})
		},
		LedgerDrainVerb:       func(w base.World) base.Result { return ledgerDrainRun(w, []string{refs.Theirs, "--dist", refs.Dist}) },
		LedgerRotateVerb:      func(w base.World) base.Result { return ledgerRotatorOf(w).verb(w, nil, false) },
		LedgerRotateApplyVerb: func(w base.World) base.Result { return ledgerRotatorOf(w).verb(w, nil, true) },
	}
	for _, dir := range []string{w.Root + "/none", refs.Dist + "/.git"} {
		in := inheriting(w, "GIT_DIR="+dir)
		for name, run := range verbs {
			before := len(ctl.Stdout())
			if got := run(in); got.Exit != 2 || len(ctl.Stdout()) != before || !strings.Contains(ctl.Stderr(), "GIT_DIR") {
				t.Errorf("%s with GIT_DIR=%s: %+v %q", name, dir, got, ctl.Stdout()[before:])
			}
		}
	}
	if got := ledgerTestGet(t, w, LedgerFile); got != doc {
		t.Errorf("the ledger changed: %q", got)
	}
	own := inheriting(w, "GIT_DIR="+w.Root+"/.git")
	for _, name := range []string{LedgerReverifyVerb, LedgerDrainVerb, LedgerRotateVerb, LedgerRotateApplyVerb} {
		if got := verbs[name](own); got.Exit != 0 || got.Status != "" {
			t.Errorf("%s with the project's own GIT_DIR: %+v %s", name, got, ctl.Stderr())
		}
	}
}

func TestLedgerReverifyVerb(t *testing.T) {
	basetest.Beside(t)
	w, ctl, refs := ledgerTestWorld(t)
	run := func(args ...string) (exit int, out string) {
		before := len(ctl.Stdout())
		got := ledgerReverifyRun(w, args)
		out = ctl.Stdout()[before:]
		if (got.Status == "SKIP") != (got.Exit == 0 && out == "") {
			t.Errorf("%q: %+v", args, got)
		}
		return got.Exit, out
	}
	if exit, out := run(); exit != 0 || out != "" {
		t.Errorf("no ledger: %d %q", exit, out)
	}
	put(t, w.Root, LedgerFile, "## PC-S1-A\nverify: manual\n")
	if exit, _ := run("--dist", refs.Dist); exit != 2 {
		t.Errorf("--dist with no release: %d", exit)
	}
	if exit, _ := run(refs.Theirs, "--dist", refs.Dist); exit != 2 || !strings.Contains(ctl.Stderr(), "--base") {
		t.Errorf("no stamp and no base: %d %s", exit, ctl.Stderr())
	}
	if exit, _ := run(refs.Theirs, "--base", refs.Base); exit != 2 || !strings.Contains(ctl.Stderr(), "no clone") {
		t.Errorf("no clone: %d %s", exit, ctl.Stderr())
	}
	for _, args := range [][]string{{"--base"}, {"--x"}, {"a", "b"}, {""}} {
		if exit, _ := run(args...); exit != 2 {
			t.Errorf("%q: %d", args, exit)
		}
	}
	const want = LedgerHandReview + "\tPC-S1-A\t"
	if exit, out := run(refs.Theirs, "--base", refs.Base, "--dist", refs.Dist); exit != 0 || !strings.HasPrefix(out, want) || strings.Count(out, "\t") != 2 {
		t.Errorf("%d %q", exit, out)
	}
	// This receipt closes only against the right base.
	put(t, w.Root, LedgerFile, "## PC-S1-A\nverify: theirs_has core/scripts/a.sh \"old text\"\n")
	put(t, w.Root, StampRel, "version: 1.0.0\ncommit: "+refs.Base+"\n")
	const closes = LedgerCloseCandidate + "\tPC-S1-A\t"
	if exit, out := run(refs.Theirs, "--dist", refs.Dist); exit != 0 || !strings.HasPrefix(out, closes) {
		t.Errorf("base from the stamp: %d %q %s", exit, out, ctl.Stderr())
	}
	if _, err := CloneFetch(w, CloneSpec{Project: w.Root, Upstream: "file://" + refs.Dist}); err != nil {
		t.Fatal(err)
	}
	put(t, w.Root, LedgerFile, "## PC-S1-A\nverify: theirs_has core/scripts/a.sh \"old text\"\n\n## PC-S1-B\nverify: manual\n")
	if exit, out := run(); exit != 0 || !strings.HasPrefix(out, closes) || !strings.Contains(out, "(v1.1.0)") {
		t.Errorf("the project's own clone and its newest release: %d %q %s", exit, out, ctl.Stderr())
	}
	counted, count := startsOf(w)
	if got := ledgerReverifyRun(counted, nil); got.Exit != 0 {
		t.Errorf("counted: %+v %s", got, ctl.Stderr())
	}
	placedOnce(t, w.Root, count)
	if exit, out := run("none", "--base", refs.Base, "--dist", refs.Dist); exit != 2 || !strings.HasPrefix(out, LedgerInputUnresolved+"\t") {
		t.Errorf("theirs does not resolve: %d %q", exit, out)
	}
}
