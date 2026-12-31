package update

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// What the head says of the stamp and the release, and what a file to be merged is read as, in one repository.
func TestReportReadsBothSides(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.WorldToChange(t, basetest.OnlyThisTest, basetest.Installed())
	repo := w.Root
	put(t, repo, "core/a b", "same\nold\n")
	put(t, repo, "core/gone", "x\n")
	put(t, repo, "VERSION", "1.2.3\n")
	git(t, w, repo, "add", "-A")
	git(t, w, repo, "commit", "-qm", "one")
	one := git(t, w, repo, "rev-parse", "HEAD")
	put(t, repo, "core/a b", "same\nnew\n")
	must(t, os.Remove(filepath.Join(repo, "core/gone")))
	put(t, repo, "VERSION", " 1.3.0 \n")
	git(t, w, repo, "add", "-A")
	git(t, w, repo, "commit", "-qm", "two")
	two := git(t, w, repo, "rev-parse", "HEAD")
	d := DistOpen(w, repo)
	p, err := ProjOpen(w, repo)
	must(t, err)
	c := ClassifyRefs{Dist: d, Proj: p, Base: one, Theirs: two}

	head := func(stamp, asked string) reportFacts {
		if stamp == "" {
			must(t, os.RemoveAll(filepath.Join(repo, StampRel)))
		} else {
			put(t, repo, StampRel, stamp)
		}
		f := reportFacts{Refs: ReportRefs{Dist: repo, Base: asked, Theirs: two}}
		reportHead(&f, c)
		return f
	}
	stamp := func(commit string) string { return "version: 1.2.3\ncommit: " + commit + "\n" }
	for _, s := range []struct{ name, stamp, asked, want string }{
		{"no stamp", "", one, ""},
		{"the base", stamp(one), one, ""},
		{"the base, spelled short", stamp(one[:10]), one, ""},
		{"the base asked for by another name", stamp(one), "HEAD~1", ""},
		{"another commit", stamp(two), one, two},
		{"a commit that is not there", stamp(strings.Repeat("e", 40)), one, strings.Repeat("e", 40)},
	} {
		if f := head(s.stamp, s.asked); f.Stamp != s.want || len(f.Unread) != 0 {
			t.Errorf("%s: stamp %q, unread %v", s.name, f.Stamp, f.Unread)
		}
	}
	f := head("", one)
	if want := git(t, w, repo, "rev-parse", two+":core"); f.Core != want || f.Version != "1.3.0" {
		t.Errorf("core %q, version %q", f.Core, f.Version)
	}
	must(t, os.MkdirAll(filepath.Join(repo, StampRel), 0o755))
	bad := reportFacts{Refs: f.Refs}
	if reportHead(&bad, c); len(bad.Unread) != 1 {
		t.Errorf("a stamp that is a directory: %+v", bad)
	}

	put(t, repo, "mine", "same\nmine\r\n")
	o := reportOrient(w, c, ClassifyFile{Core: "core/a b", Project: "mine"})
	if len(o.Blocks) != 1 || o.BlocksErr != "" || strings.Join(o.Blocks[0].A, "|") != "new" || strings.Join(o.Blocks[0].B, "|") != "mine\r" {
		t.Errorf("THEIRS is not a and OURS is not b: %+v", o)
	}
	if o := reportOrient(w, c, ClassifyFile{Core: "core/gone", Project: "mine"}); o.HasTheirs || !o.HasOurs || o.TheirsErr+o.OursErr != "" {
		t.Errorf("gone upstream: %+v", o)
	}
	if o := reportOrient(w, c, ClassifyFile{Core: "core/a b", Project: "nowhere"}); !o.HasTheirs || o.HasOurs || o.TheirsErr+o.OursErr != "" {
		t.Errorf("not in the project: %+v", o)
	}
	if o := reportOrient(w, c, ClassifyFile{Core: "core/a b"}); o.HasOurs || o.TheirsErr+o.OursErr != "" {
		t.Errorf("no place in the project: %+v", o)
	}
	must(t, os.Mkdir(filepath.Join(repo, "dir"), 0o755))
	if o := reportOrient(w, c, ClassifyFile{Core: "core/a b", Project: "dir"}); o.OursErr == "" {
		t.Errorf("a directory in its place reads as absent: %+v", o)
	}
}

// A call that is not understood is exit 2 and prints nothing a caller could take for a region.
func TestReportVerbsRefuse(t *testing.T) {
	basetest.Alone(t)
	w, _ := basetest.World(t, basetest.Installed())
	for _, args := range [][]string{
		{}, {"a"}, {"a", "b", "c"}, {"a", ""}, {"a", "b", "--dist"}, {"a", "b", "--dist", ""}, {"--verify", "a", "b"},
		{"a b", "c"}, {"a", "b`"}, {"a", "b", "--dist", "no/such/place"},
	} {
		for name, run := range map[string]func(base.World, []string) base.Result{ReportRenderVerb: reportRenderVerb, ReportVerifyVerb: reportVerifyVerb} {
			call := args
			if name == ReportVerifyVerb && len(args) > 1 {
				call = append([]string{"report.md"}, args...)
			}
			var out, said strings.Builder
			w.Stdout, w.Stderr = &out, &said
			if got := run(w, call); got.Exit != 2 || out.Len() != 0 || !strings.HasPrefix(said.String(), name+": ") {
				t.Errorf("%s %q: exit %d, out %q, said %q", name, call, got.Exit, out.String(), said.String())
			}
		}
	}
	for _, c := range []struct{ args, want string }{
		{"a", "wrong number"}, {"a|b|c", "wrong number"}, {"a|", "is empty"}, {"a b|c", "a ref holds"}, {"a|b`", "a ref holds"}, {"a|-b", "unknown option"},
	} {
		if _, _, refused := reportArgs(w, append([]string{"--dist", w.Root}, strings.Split(c.args, "|")...), 0); !strings.Contains(refused, c.want) {
			t.Errorf("%s: %q", c.args, refused)
		}
	}
	at, err := base.PhysicalPath(w.FS, w.Cwd, w.Root)
	must(t, err)
	lead, r, refused := reportArgs(w, []string{"r.md", "--dist", w.Root, "a", "b"}, 1)
	if refused != "" || len(lead) != 1 || lead[0] != "r.md" || r.Dist != at || r.Base != "a" || r.Theirs != "b" {
		t.Errorf("%v %+v %q", lead, r, refused)
	}
}

// One pull rendered whole, the release and the project in repositories of their own.
func TestReportRenderWhole(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.WorldToChange(t, basetest.OnlyThisTest, basetest.Installed())
	dist, project := filepath.Join(w.Root, "a dist"), filepath.Join(w.Root, "a project")
	commit := func(dir, msg string) string {
		git(t, w, dir, "add", "-A")
		git(t, w, dir, "commit", "-qm", msg)
		return git(t, w, dir, "rev-parse", "HEAD")
	}
	for _, d := range []string{dist, project} {
		must(t, os.CopyFS(filepath.Join(d, ".git"), os.DirFS(filepath.Join(w.Root, ".git"))))
	}
	put(t, dist, "VERSION", "1.0.0\n")
	put(t, dist, "core/rules/ai-dlc-a b.md", "one\ntwo\n")
	put(t, dist, "core/rules/ai-dlc-c.md", "c\n")
	put(t, dist, "core/team-roles/e.md", "# E\n{project_name} is it\nend\n")
	put(t, dist, "core/team-roles/d.md", "d\n")
	one := commit(dist, "one")
	put(t, dist, "core/rules/ai-dlc-a b.md", "one\nTWO\n")
	put(t, dist, "core/rules/ai-dlc-c.md", "C\n")
	put(t, dist, "VERSION", "1.1.0\n")
	two := commit(dist, "two")
	put(t, project, ".claude/rules/ai-dlc-a b.md", "one\nmine\n")
	put(t, project, ".claude/rules/ai-dlc-c.md", "c\xe9\n")
	put(t, project, ".claude/team-roles/e.md", "# E\nAcme is it\nour own line\nend\n")
	put(t, project, ".claude/team-roles/d.md", "d\xe9\n")
	put(t, project, StampRel, "version: 1.0.0\ncommit: "+two+"\n")
	put(t, project, LedgerFile, "## PC-S1-HAND — a\n\nverify: manual\n\n## PC-S1-ODD — b\n\nverify: test -f VERSION\n")
	commit(project, "project")

	at, err := base.PhysicalPath(w.FS, w.Cwd, project)
	must(t, err)
	in := w
	in.Root, in.Cwd = at, at
	args := []string{one, two, "--dist", dist}
	run := func(w base.World, f func(base.World, []string) base.Result, args ...string) base.Result {
		var out, said strings.Builder
		w.Stdout, w.Stderr = &out, &said
		r := f(w, args)
		if r.Values == nil {
			r.Values = map[string]string{}
		}
		r.Values["out"], r.Values["said"] = out.String(), said.String()
		return r
	}
	before := reportTree(t, project)
	first := run(in, reportRenderVerb, args...)
	text := first.Values["out"]
	for _, want := range []string{"_stamp_ records `commit: " + two + "`", "_theirs_ `VERSION` `1.1.0`.",
		"\n" + ClassifyBothChanged + "  core/rules/ai-dlc-a b.md\n", "\n    ONLY IN THEIRS (1, complete):\n      TWO\n    ONLY IN OURS (1, complete):\n      mine\n",
		"DETECTOR-REFUSED  hook-registration: the incoming release has no Go programs to ask"} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in\n%s", want, text)
		}
	}
	// A byte that is not UTF-8 in a changed core file blanks this section in the shell; here it is a HARD row.
	hard := "\n" + fmt.Sprintf("%-32s ", ClassifyCoreDrifted) + "team-roles/d.md\n"
	if s := "\n" + reportTestSection(t, text, "Blocking-layer") + "\n"; !strings.Contains(s, hard) || strings.Contains(s, "0 HARD") || !strings.Contains(text, `      c\xe9`) {
		t.Errorf("the blocking list of a project with a stray byte:\n%s", s)
	}
	// What an update writes over without blocking is said word for word.
	if s := "\n" + reportTestSection(t, text, "Unregistered core drift") + "\n"; !strings.Contains(s, "\n"+ClassifyCoreDrifted+"  team-roles/d.md\n") ||
		!strings.Contains(s, "\n"+ClassifyCoreSubstituted+"  team-roles/e.md  differs only where setup fills in a value ({token} lines, or a sited heading block). "+
			"Your copy holds more than setup's values at line 2-3, and an update that writes this file overwrites it. If any of that is yours, refile it as an overrides/ entry first\n") {
		t.Errorf("core drift:\n%s", s)
	}
	if s := reportTestSection(t, text, "Push-candidate ledger"); !strings.HasPrefix(s, LedgerHandReview+"  PC-S1-HAND\n"+LedgerNeedsReview+"  PC-S1-ODD  ") {
		t.Errorf("the ledger's rows:\n%s", s)
	}
	if first.Exit != 2 {
		t.Errorf("a region with a refusal is exit %d", first.Exit)
	}
	// Started elsewhere with the project's own GIT_DIR, as a git hook is, it is the same region. With another repository's,
	// or one that names nothing, neither verb answers.
	from := func(gitDir string) base.World {
		elsewhere := inheriting(in, "GIT_DIR="+gitDir)
		elsewhere.Cwd = "/"
		elsewhere.Run = base.OSRunEnv("/", func() []string {
			return append(basetest.CleanEnv(), "GIT_DIR="+gitDir, "GIT_INDEX_FILE="+dist+"/x")
		})
		return elsewhere
	}
	if again := run(from(project+"/.git"), reportRenderVerb, args...); again.Values["out"] != text {
		t.Errorf("another region from elsewhere:\n%s", again.Values["out"])
	}
	// A clone named by a caller as it is seen from the project is the same region too.
	if again, err := ReportRender(in, ReportRefs{Dist: "../a dist", Base: one, Theirs: two}); err != nil || again.Text != text {
		t.Errorf("another region for a relative clone: %v\n%s", err, again.Text)
	}
	own := filepath.Join(w.Root, "own.md")
	must(t, os.WriteFile(own, []byte(text), 0o644))
	for _, gitDir := range []string{dist + "/.git", project + "/none"} {
		for name, got := range map[string]base.Result{
			ReportRenderVerb: run(from(gitDir), reportRenderVerb, args...),
			ReportVerifyVerb: run(from(gitDir), reportVerifyVerb, append([]string{own}, args...)...),
		} {
			if got.Exit != 2 || strings.Contains(got.Values["out"], reportBegin) || !strings.Contains(got.Values["said"], "GIT_DIR") {
				t.Errorf("%s with GIT_DIR=%s: %+v", name, gitDir, got)
			}
		}
		if _, _, err := ReportRecordRead(from(gitDir)); err == nil {
			t.Errorf("a record was read with GIT_DIR=%s", gitDir)
		}
	}
	if after := reportTree(t, project); after != before {
		t.Errorf("a render changed the project:\n%s\nwas\n%s", after, before)
	}
	// With the project's own clone, the project is opened once. The git directory is asked a second time after the hook check, which
	// ends what was found, for on a release with Go programs it starts one in the project.
	_, err = CloneFetch(in, CloneSpec{Project: at, Upstream: "file://" + dist})
	must(t, err)
	counted, count := startsOf(in)
	if own := run(counted, reportRenderVerb, one, two); !strings.Contains(own.Values["out"], "_theirs_ `VERSION` `1.1.0`.") {
		t.Errorf("the project's own clone: %+v", own)
	}
	if dirs, shared := count(at+" git rev-parse --absolute-git-dir"), count(at+" git rev-parse --git-common-dir"); dirs != 2 || shared != 1 {
		t.Errorf("asked in the project: the git directory %d times, want 2, the shared one %d, want 1", dirs, shared)
	}
	report := filepath.Join(w.Root, "report.md")
	must(t, os.WriteFile(report, []byte("# mine\n"+text+"more\n"), 0o644))
	// What another run records during the render is asked again before the write.
	record := filepath.Join(project, ".git", reportRecordName)
	for late, want := range map[string]string{"damaged\n": ReportRecordUnreadable, reportRecordText(ReportRecord{BaseCommit: one, TheirsCommit: two, Region: text}): ReportCurrent} {
		during := in
		during.Run = func(c base.Cmd) base.Out {
			if slices.Contains(c.Argv, two+":core") {
				must(t, os.WriteFile(record, []byte(late), 0o600))
			}
			return in.Run(c)
		}
		if v := run(during, reportVerifyVerb, append([]string{report}, args...)...); v.Values["outcome"] != want || (v.Exit == 0) != (want == ReportCurrent) || want == ReportCurrent && v.Values["record"] != ReportRecordKept {
			t.Errorf("recorded during the render, %q: %+v", want, v)
		}
		if b, _ := os.ReadFile(record); string(b) != late {
			t.Errorf("the other run's record was written over: %q", b)
		}
		must(t, os.Remove(record))
	}
	if v := run(in, reportVerifyVerb, append([]string{report}, args...)...); v.Exit != 0 || v.Values["outcome"] != ReportCurrent || v.Values["record"] != ReportRecordWritten {
		t.Errorf("its own report: %+v", v)
	}
	if after := reportTree(t, project); after != before {
		t.Errorf("a verification changed the project:\n%s", after)
	}
	// A ledger that cannot be read is a refusal, never an empty section.
	put(t, project, LedgerFile, "## PC-S1-A\x00\n")
	if got, err := ReportRender(in, ReportRefs{Dist: dist, Base: one, Theirs: two}); err != nil || !slices.Contains(got.Refused, reportLedger) ||
		!strings.HasPrefix(reportTestSection(t, got.Text, "Push-candidate ledger"), "DETECTOR-REFUSED  "+reportLedger+": ") {
		t.Errorf("a damaged ledger: %v\n%s", err, got.Text)
	}
}

// reportTree is every file of a project but git's own, with its text.
func reportTree(t *testing.T, root string) string {
	t.Helper()
	var b strings.Builder
	must(t, filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.Name() == ".git" {
			if err == nil {
				err = filepath.SkipDir
			}
			return err
		}
		if !d.IsDir() {
			text, err := os.ReadFile(p)
			b.WriteString(p + ": " + string(text) + "\n")
			return err
		}
		return nil
	}))
	return b.String()
}
