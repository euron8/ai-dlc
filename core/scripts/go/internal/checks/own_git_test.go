package checks

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// A verb that judges the project by its git repository is refused, exit 2, when the GIT_DIR it inherits names
// another repository or none, and writes nothing. The project's own GIT_DIR, as a git hook exports it, changes no
// answer. The other repository here is a copy that holds every commit of the project, so a git that followed
// GIT_DIR would have found all it asked for.
func TestInheritedGitDir(t *testing.T) {
	basetest.Beside(t)
	w := layerWorld(t)
	schema, err := record.CloseAnchorsSchemaPath(w)
	if err != nil {
		t.Fatal(err)
	}
	const story = "docs/story.md"
	anchors, mark := record.OutputPath(w, "anchors.md"), record.CloseWatermarkPath(w)
	seed := closeHead(t, w.Root)
	classes := layerSkill + "/pr-classes.md"
	closeTestPut(t, schema, closeAnchorsTestSchema)
	closeTestPut(t, anchors, "- sprint: 1\n  sha: "+seed+"\n")
	closeTestPut(t, record.SnapshotPath(w), closeTrunkSnapshot(closeTrunkCarryOver))
	closeTestPut(t, record.CloseCycleLogPath(w), closeCycleSec("1", "Stories", 3, seed[:8]))
	artpathPut(t, w.Root, classes, closeTrunkFenced("class: all\npaths: .*\nvalidator: scripts/ai-dlc/go/ai-dlc check stub-audit --changed-from "+seed))
	artpathPut(t, w.Root, closeTrunkEntryFiles()[0], "x\n") // without it the class's line is not run
	artpathPut(t, w.Root, story, "# Story\n")
	artpathRunGit(t, w.Root, "add", "-A")
	artpathRunGit(t, w.Root, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-qm", "two")
	head := closeHead(t, w.Root)
	closeTestPut(t, record.GatelogMetricsPath(w), `{"v":1,"sprint":1,"gate":"planning","sha":"`+head+`","check":"1"}`+"\n")

	own := w.Root + "/.git"
	other := filepath.Join(t.TempDir(), "other.git")
	if err := os.CopyFS(other, os.DirFS(own)); err != nil {
		t.Fatal(err)
	}
	nowhere := other + "/nowhere"
	refs := basetest.Refs(t, w, own, seed)
	for dir, want := range map[string]string{own: own, other: other, nowhere: ""} {
		out := base.Git(basetest.Inherit(w, "GIT_DIR", dir), w.Root, "rev-parse", "--absolute-git-dir")
		if got := strings.TrimSpace(string(out.Stdout)); got != want || (out.Exit == 0) != (want != "") {
			t.Fatalf("the control: plain git under GIT_DIR=%s says %q, exit %d", dir, got, out.Exit)
		}
	}

	reset := func() {
		closeTestPut(t, anchors, "- sprint: 1\n  sha: "+seed+"\n")
		closeTestPut(t, mark, seed+"\n")
	}
	for _, v := range []struct {
		verb   string
		exit   int // with no GIT_DIR, and with the project's own
		writes string
		run    func(base.World, []string) base.Result
		args   []string
	}{
		{CloseAuditCloseVerb, 0, anchors, CloseAuditClose, []string{anchors, "2", "reset", head}},
		{CloseTrunkAuditVerb, 0, mark, CloseTrunkAudit, []string{"--sprint", "2"}},
		{ClosePriorAnchorVerb, 0, "", ClosePriorAnchor, []string{anchors, "2"}},
		{CloseTrunkCommitsVerb, 0, mark, CloseTrunkCommits, []string{seed}},
		{CloseRetroEvidenceVerb, 1, "", CloseRetroEvidence, []string{"HEAD", "1"}},
		{CloseCycleCommitsVerb, 1, "", CloseCycleCommits, nil},
		{StubAuditVerb, 0, "", StubAudit, []string{"--changed-from", seed}},
		{ArtpathVerb, 0, "", ArtifactPaths, nil},
		{LayerVerb, 0, "", LayerEntries, nil},
		{TablesVerb, 0, "", Tables, []string{"8", "--sha", head, "--base", seed, "--story-file", story}},
		{ConserveVerb, 0, "", Conserve, nil},
		{HandoffEvidenceVerb, 1, "", HandoffEvidence, []string{story, seed, head}},
		{HandoffStrategyVerb, 0, "", HandoffStrategy, []string{head, story}},
		{HandoffSmokeVerb, 0, "", HandoffSmoke, []string{story, seed, head}},
		{HandoffCapturesVerb, 0, "", HandoffCaptures, []string{story, head}},
		{HandoffDarVerb, 0, "", HandoffDar, []string{story, head}},
		{HandoffDarCheckVerb, 0, "", HandoffDarCheck, []string{story, head}},
	} {
		t.Run(v.verb, func(t *testing.T) {
			plain := ""
			for _, env := range []string{"", own, other, nowhere} {
				reset()
				x := w
				if env != "" {
					x = basetest.Inherit(w, "GIT_DIR", env)
				}
				if env == own { // with the project's own, no ref is read from elsewhere
					x = basetest.Inherit(x, "GIT_REFERENCE_BACKEND", refs)
				}
				run := x.Run
				x.Run = func(c base.Cmd) base.Out {
					// base.OwnGitDir asks what GIT_DIR names. record.GitCommonDir and the git calls of record's sprint
					// range keep lists of their own.
					other := slices.ContainsFunc(c.Argv, func(a string) bool {
						return a == "--absolute-git-dir" || a == "--git-common-dir" || a == "core.quotePath=off"
					})
					if c.Argv[0] == "git" && !other {
						for _, name := range base.GitVars() {
							if !slices.Contains(c.Unset, name) {
								t.Errorf("%s: %q keeps the caller's %s", v.verb, c.Argv, name)
							}
						}
					}
					return run(c)
				}
				var said strings.Builder
				x.Stdout, x.Stderr = &said, &said
				before := closeTestRead(t, anchors) + closeTestRead(t, mark)
				res := v.run(x, v.args)
				moved := closeTestRead(t, anchors)+closeTestRead(t, mark) != before
				switch {
				case env == "" || env == own:
					if res.Exit != v.exit || moved != (v.writes != "") || strings.Contains(said.String(), "GIT_DIR") {
						t.Errorf("%s with GIT_DIR=%q: exit %d, wrote %v: %s", v.verb, env, res.Exit, moved, said.String())
					}
					if env == "" {
						plain = said.String()
						if (v.verb == CloseTrunkCommitsVerb || v.verb == CloseTrunkAuditVerb) && !strings.Contains(plain, "audited=1 of=1 clean=1 ") {
							t.Errorf("%s did not run the class's line: %s", v.verb, plain)
						}
					} else if said.String() != plain {
						t.Errorf("%s says something else under the project's own GIT_DIR:\n%s\nand without it:\n%s", v.verb, said.String(), plain)
					}
				case res.Exit != 2 || moved || !strings.Contains(said.String(), "GIT_DIR") || !strings.Contains(said.String(), env):
					t.Errorf("%s with GIT_DIR=%s: exit %d, wrote %v, want a refusal that names it: %s", v.verb, env, res.Exit, moved, said.String())
				}
			}
		})
	}

	// A stub audit of a file it is given asks git nothing, whatever GIT_DIR names.
	if res := StubAudit(basetest.Inherit(w, "GIT_DIR", nowhere), []string{story}); res.Exit != 0 {
		t.Errorf("%s without --changed-from: exit %d", StubAuditVerb, res.Exit)
	}
}

// A line of a class that is a verb of this program judges the commit's tree, so none of the caller's git variables
// reaches it, by its commands or by its own look at the environment.
func TestTrunkLineInheritsNoGitVariable(t *testing.T) {
	const name = "check trunk line under test"
	// What a command got is told by names alone: the rest of an environment can hold a secret, and is never printed.
	got := func(w base.World) (names []string) {
		out := "\n" + string(w.Run(base.Cmd{Dir: w.Root, Argv: []string{"env"}}).Stdout)
		for _, v := range base.GitVars() {
			if strings.Contains(out, "\n"+v+"=handed-on\n") {
				names = append(names, v)
			}
		}
		return names
	}
	var ran bool
	var env, cmd []string
	basetest.Stub(t, name, func(w base.World, _ []string) base.Result {
		ran, cmd = true, got(w)
		for _, v := range base.GitVars() {
			if w.Env(v) != "" {
				env = append(env, v)
			}
		}
		return base.Result{}
	})
	w, _ := basetest.World(t)
	for _, v := range base.GitVars() {
		w = basetest.Inherit(w, v, "handed-on")
	}
	if names := got(w); !slices.Equal(names, base.GitVars()) {
		t.Fatalf("the control: a command gets only %v", names)
	}
	if why := closeTrunkInProcess(w, w.Root, "ai-dlc "+name); why != "" || !ran || len(env)+len(cmd) != 0 {
		t.Errorf("%q, ran %v: the verb saw %v, its command %v", why, ran, env, cmd)
	}
}
