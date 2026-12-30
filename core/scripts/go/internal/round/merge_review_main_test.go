package round

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/seal"
	"ai-dlc/internal/shard"
)

// mergeReviewMainRole is a role file that prescribes every line of its gate.
func mergeReviewMainRole(gate string) string {
	g, _ := mergeReviewGateOf(gate)
	text := "- " + mergeReviewAdvisorSentinel + "\n- " + mergeReviewRshaSentinel + "\n"
	if gate == "qa" {
		text += mergeRecordHeldRole
	}
	return text + "## Verdict\n" + strings.Join(g.Ranked, " | ") + "\n## Findings\n### Critical (a)\nClass: CODE | TEST\n### Important (b)\nClass: CODE | TEST\n### Suggestions\n"
}

// mergeReviewMainFx is a lead checkout, a frozen worktree beside it, and one shard directory with its manifest.
type mergeReviewMainFx struct {
	t              *testing.T
	w              base.World
	c              *basetest.Control
	gate, tree     string
	base, sha      string
	dir, out       string
	files          map[string]string // the shard directory's files, written by put
	parts          []string
	cross          []string
	sealed, marked bool
	rows           map[string]string // the hash each path was last sealed at
}

// mergeReviewMainInstall is what a project holds of ours: the gate step, the two role files and a marker writer.
func mergeReviewMainInstall() map[string]string {
	at := func(p string) string { return mergeReviewPlaces(p)[0] }
	return map[string]string{
		at("core/skills/ai-dlc/artifact-path-grammar.md"): "```scan-roots\ndocs/\n```\n",
		at(mergeReviewGateFile):                           mergeReviewTestDirective + "\n",
		at(mergeReviewRoleDir + "qa.md"):                  mergeReviewMainRole("qa"),
		at(mergeReviewRoleDir + "code-reviewer.md"):       mergeReviewMainRole("code-review"),
		at(mergeReviewWaitFile):                           mergeReviewKeyWriter + "\n",
	}
}

// mergeReviewMainDir, as a changed file's text, puts a directory in the place of the file.
const mergeReviewMainDir = "a directory\n"

// mergeReviewMainReads answers git's reads of a repository nothing has changed from the first answer. Any other git
// command makes every read ask again; a read that failed is never kept. A time limit on a git becomes an hour, longer than Go lets the
// package run, so that a busy machine does not decide a test.
func mergeReviewMainReads(run func(base.Cmd) base.Out) func(base.Cmd) base.Out {
	kept := map[string]base.Out{}
	return func(c base.Cmd) base.Out {
		if len(c.Argv) == 0 || c.Argv[0] != "git" {
			return run(c)
		}
		if c.Timeout > 0 {
			c.Timeout = time.Hour
		}
		args := c.Argv[1:]
		for len(args) > 1 && strings.HasPrefix(args[0], "-") {
			if args[0] == "-c" || args[0] == "-C" {
				args = args[1:]
			}
			args = args[1:]
		}
		reads := []string{"rev-parse", "show", "ls-tree", "merge-base", "cat-file", "log", "rev-list"}
		if !slices.Contains(reads, args[0]) && !(args[0] == "diff" && strings.Contains(args[len(args)-1], "..")) {
			clear(kept)
			return run(c)
		}
		key := fmt.Sprintf("%q %q %q %q %q", c.Dir, c.Argv, c.Stdin, c.Env, c.Unset)
		out, ok := kept[key]
		if !ok {
			if out = run(c); c.Stdout == nil && c.Stderr == nil && out.Err == nil && out.Exit == 0 {
				kept[key] = out
			}
		}
		out.Stdout, out.Stderr = slices.Clone(out.Stdout), slices.Clone(out.Stderr)
		return out
	}
}

// newMergeReviewMainFx makes the fixture with as many parts as asked. change is what the story's commit writes beside
// the reviewed files.
func newMergeReviewMainFx(t *testing.T, gate string, parts int, install, change map[string]string) *mergeReviewMainFx {
	t.Helper()
	w, c := basetest.World(t, basetest.Installed())
	w.Run = mergeReviewMainReads(w.Run)
	r := mergeReviewTestTree{t, w}
	for p, text := range install {
		r.write(p, text)
	}
	r.write("a", "a\n")
	r.git("add", "-A")
	r.git("commit", "-q", "-m", "one")
	tmp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c.SetEnv("TMPDIR", tmp)
	f := &mergeReviewMainFx{t: t, w: w, c: c, gate: gate, tree: tmp + "/dev", base: r.git("rev-parse", "HEAD"), sealed: true, marked: true, rows: map[string]string{}}
	r.git("worktree", "add", "-q", "--detach", f.tree)
	for p, text := range change {
		if text == mergeReviewMainDir {
			if err := os.Remove(f.tree + "/" + p); err != nil {
				t.Fatal(err)
			}
			p += "/x"
		}
		mergeRecordPut(t, f.tree+"/"+p, text)
	}
	for i := range parts {
		for _, n := range []string{"1", "2"} {
			mergeRecordPut(t, f.tree+"/src/g"+strconv.Itoa(i)+"/f"+n+".txt", strings.Repeat("line\n", 20))
		}
	}
	mergeRecordGit(t, w, f.tree, "add", "-A")
	mergeRecordGit(t, w, f.tree, "commit", "-q", "-m", "two")
	f.sha = mergeRecordGit(t, w, f.tree, "rev-parse", "HEAD")
	if err := os.MkdirAll(filepath.Dir(record.ArtifactLedgerPath(w)), 0o755); err != nil {
		t.Fatal(err)
	}
	f.place("1-1", "")
	ans := shard.PartDiffMap(w, shard.PartDiffOptions{Worktree: f.tree, Base: f.base, Sha: f.sha, MinFiles: "1", MinFilesSet: true,
		MaxParts: strconv.Itoa(parts), ShardDir: f.dir})
	if ans.Refused != "" || len(ans.Rows) != parts {
		t.Fatalf("the part map: %+v", ans)
	}
	for _, row := range ans.Rows {
		f.parts = append(f.parts, row.Ordinal)
	}
	groups, err := shard.PartCrossGroups(parts)
	if err != nil {
		t.Fatal(err)
	}
	f.cross, _ = mergeReviewSetGroups(groups)
	f.reset()
	return f
}

// place names the shard directory and the review file of an index and a pass.
func (f *mergeReviewMainFx) place(index, pass string) {
	g, _ := mergeReviewGateOf(f.gate)
	old := f.dir
	f.dir = f.w.Root + "/" + mergePathReviews + "s1/shards/" + index + "-" + g.Suffix + "-" + f.sha[:12] + pass
	f.out = f.w.Root + "/" + mergePathReviews + "s1/" + index + "-" + g.Suffix + pass + ".md"
	if err := os.MkdirAll(filepath.Dir(f.dir), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if old != "" && old != f.dir {
		if err := os.Rename(old, f.dir); err != nil {
			f.t.Fatal(err)
		}
	}
}

func (f *mergeReviewMainFx) best() string {
	g, _ := mergeReviewGateOf(f.gate)
	return g.Ranked[0]
}

// text is a sound shard of a key with the given verdict and findings.
func (f *mergeReviewMainFx) text(key, verdict, findings string) string {
	head := "# Shard " + key + "\n\nreviewed-sha: " + f.sha + "\nshard-verdict: " + verdict + "\nadvisor: called\n"
	if !mergeReviewIsCross(key) {
		head += "handovers: " + strconv.Itoa(strings.Count(findings, "\nhandover: ")) + "\n"
	} else if f.gate == "qa" && key == f.cross[0] {
		head += "\n" + mergeReviewMainRun + "\n## Acceptance Criteria\n\n| AC | Result | Evidence |\n|---|---|---|\n| AC1 | PASS | e |\n"
	}
	return head + "\n## Findings\n\n" + findings
}

const mergeReviewMainRun = "Canonical run: `python3 -m pytest`\nCanonical result: 812 passed, 3 skipped\n"

// mergeReviewMainFinding is one finding of a severity that cites parts.
func mergeReviewMainFinding(severity, parts, more string) string {
	return "### " + severity + "\n\n#### F-" + parts[:1] + " a thing\nparts: " + parts + "\nClass: CODE\n" + more + "\nBody.\n\n"
}

// reset gives every key a sound shard.
func (f *mergeReviewMainFx) reset() {
	f.files = map[string]string{}
	for _, k := range append(append([]string{}, f.parts...), f.cross...) {
		f.files[k+".md"] = f.text(k, f.best(), "")
	}
	f.sealed, f.marked = true, true
}

// put writes the shards into the directory, each with its completion marker and its sealed row.
func (f *mergeReviewMainFx) put() {
	f.t.Helper()
	have, _ := os.ReadDir(f.dir)
	for _, e := range have {
		if f.dir+"/"+e.Name() != record.PartDiffManifestPath(f.dir) {
			if err := os.RemoveAll(filepath.Join(f.dir, e.Name())); err != nil {
				f.t.Fatal(err)
			}
		}
	}
	for name, text := range f.files {
		path := f.dir + "/" + name
		key := strings.TrimSuffix(name, ".md")
		n := len(mergeReviewParse([]byte(text), "Critical", "Important").Findings)
		if f.marked && !strings.Contains(text, mergeReviewMarkLabel) {
			text += mergeReviewMarkLabel + "review seat " + key + " key=" + key + " sha=" + seal.Sha([]byte(text)) + " findings=" + strconv.Itoa(n) + "\n"
		}
		mergeRecordPut(f.t, path, text)
		if f.sealed && !strings.HasPrefix(name, ".") {
			f.seal(path)
		}
	}
	_ = os.Remove(f.out)
}

func (f *mergeReviewMainFx) seal(path string) {
	f.t.Helper()
	if have, err := os.ReadFile(path); err == nil && f.rows[path] == seal.Sha(have) {
		return
	}
	loc, err := seal.ReviewLocate(f.w, path)
	if err != nil {
		f.t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	f.rows[path] = seal.Sha(data)
	if rec, err := seal.RecordReview(f.w, filepath.Join(f.w.Root, record.OutputName), seal.ProgramWait, seal.Sha(data), loc); err != nil || rec.Status != seal.RecordAppended {
		f.t.Fatalf("the sealed row of %s: %+v %v", path, rec, err)
	}
}

func (f *mergeReviewMainFx) run(verb func(base.World, []string) base.Result, args ...string) (base.Result, string) {
	before := len(f.c.Stdout())
	res := verb(f.w, args)
	return res, f.c.Stdout()[before:]
}

func (f *mergeReviewMainFx) merge(more ...string) (base.Result, string) {
	return f.run(MergeReview, append([]string{f.dir, "--gate", f.gate, "--out", f.out}, more...)...)
}

// mergeReviewMainEdit replaces a text in one shard; a text that is not there stops the test.
func mergeReviewMainEdit(key, old, with string) func(*mergeReviewMainFx) {
	return func(f *mergeReviewMainFx) {
		t := f.files[key+".md"]
		if !strings.Contains(t, old) {
			f.t.Fatalf("no %q in shard %s", old, key)
		}
		f.files[key+".md"] = strings.Replace(t, old, with, 1)
	}
}

// mergeReviewMainPut gives a key a shard with a verdict ("" for the gate's best) and findings.
func mergeReviewMainPut(key, verdict, findings string) func(*mergeReviewMainFx) {
	return func(f *mergeReviewMainFx) { f.files[key+".md"] = f.text(key, mergePathOr(verdict, f.best()), findings) }
}

func mergeReviewMainAll(fs ...func(*mergeReviewMainFx)) func(*mergeReviewMainFx) {
	return func(f *mergeReviewMainFx) {
		for _, x := range fs {
			x(f)
		}
	}
}

// mergeReviewMainMark ends a shard in a marker of the given words; "@" is the body's own hash.
func mergeReviewMainMark(key, words string) func(*mergeReviewMainFx) {
	return func(f *mergeReviewMainFx) {
		t := f.files[key+".md"]
		f.files[key+".md"] = t + mergeReviewMarkLabel + strings.Replace(words, "@", seal.Sha([]byte(t)), 1) + "\n"
	}
}

func mergeReviewMainRecord(f *mergeReviewMainFx) string {
	k := "run." + filepath.Base(f.dir) + "."
	return k + "sha: " + f.sha + "\n" + k + "invocation: python3 -m pytest\n" + k + "result: 812 passed, 3 skipped\n"
}

type mergeReviewMainCase struct {
	name  string
	edit  func(*mergeReviewMainFx)
	want  string // what the answer says; it opens with "ok " when the merge writes the file
	owner string
}

func (f *mergeReviewMainFx) cases(cases []mergeReviewMainCase) {
	f.t.Helper()
	for _, c := range cases {
		f.reset()
		if c.edit != nil {
			c.edit(f)
		}
		f.put()
		res, out := f.merge()
		want, ok := strings.CutPrefix(c.want, "ok ")
		if (res.Exit == 0) != ok || !strings.Contains(out, want) || !ok && !strings.HasSuffix(out, " [owner: "+c.owner+"]\n") {
			f.t.Errorf("%s: exit %d %q\nwant %q [owner: %s]", c.name, res.Exit, out, c.want, c.owner)
		}
		if !ok && res.Values["owners"] != c.owner {
			f.t.Errorf("%s: owners %q", c.name, res.Values["owners"])
		}
		if _, err := os.Lstat(f.out); (err == nil) != ok {
			f.t.Errorf("%s: the review file: %v", c.name, err)
		}
	}
}

// Must-not 17, 19, 21, 22, 23, 28: every rule of one shard, once broken and once met beside it.
func TestMergeReviewShardRules(t *testing.T) {
	basetest.Beside(t)
	fd, nr := mergeReviewMainFinding, "NEEDS_REWORK"
	put, edit, all, mark := mergeReviewMainPut, mergeReviewMainEdit, mergeReviewMainAll, mergeReviewMainMark
	hand := func(line string) func(*mergeReviewMainFx) { return put("1", nr, fd("Critical", "1", line+"\n")) }
	run := func(line string) func(*mergeReviewMainFx) {
		return put("cross-1", nr, fd("Critical", "1", "handover-run: "+line+"\n"))
	}
	both := []mergeReviewMainCase{
		{"sound", nil, "ok parts=3 findings=0", ""},
		{"the sha twice", edit("1", "advisor", "reviewed-sha: x\nadvisor"), "carries 2 'reviewed-sha:' line(s)", "1"},
		{"another sha", edit("2", "reviewed-sha: ", "reviewed-sha: 0"), "the shard reviewed another tree", "2"},
		{"words after the sha", func(f *mergeReviewMainFx) { edit("2", f.sha, f.sha+" (frozen)")(f) }, "ok ", ""},
		{"no shard verdict", edit("1", "shard-verdict", "verdict"), "carries 0 'shard-verdict:' line(s)", "1"},
		{"a verdict the gate has not", put("3", "OK", ""), "shard-verdict 'OK' is not one of", "3"},
		{"no advisor line", edit("2", "advisor: called\n", ""), "carries no column-0 'advisor:' line", "2"},
		{"a class there is none of", put("1", nr, "### Critical\n\n#### F\nparts: 1\nClass: OTHER\n\n"), "OTHER", "1"},
		{"a finding", put("1", nr, fd("Critical", "1", "")), "ok verdict=NEEDS_REWORK parts=3 findings=1", ""},
		{"no findings section", edit("2", "## Findings", "## Finding"), "carries no '## Findings' section", "2"},
		{"parts outside a finding", edit("2", "## Findings\n", "## Findings\nparts: 2\n"), "outside a '#### ' finding", "2"},
		{"parts twice", put("2", nr, fd("Critical", "2", "parts: 2\n")), "finding carries 2 'parts:' lines", "2"},
		{"parts in words", put("2", nr, fd("Critical", "2 and 3", "")), "is not <ordinal>[, <ordinal>...]", "2"},
		{"a part there is none of", put("2", nr, fd("Critical", "9", "")), "cites part 9, outside 1..3", "2"},
		{"a part padded", put("2", nr, fd("Critical", "02", "")), "ok ", ""},
		{"another part", put("2", nr, fd("Critical", "1", "")), "a part shard reports only findings citing its own part alone", "2"},
		{"one part in a cross shard", put("cross-1", nr, fd("Critical", "1,1", "")), "cites only 1; a cross finding cites two or more", "cross-1"},
		{"its own pair", put("cross-1", nr, fd("Critical", "1, 2", "")), "ok ", ""},
		{"another's pair", put("cross-1", nr, fd("Critical", "2,3", "")), "ok ", ""},
		{"another's pair, there as well", all(put("cross-1", nr, fd("Critical", "2,3", "")), put("cross-3", nr, fd("Critical", "3,2", ""))), "cites 2 3, a finding owned by cross-3", "cross-1"},

		{"no finding behind a rework", put("2", nr, ""), "but no '#### ' finding under '### Critical' or '### Important'", "2"},
		{"a suggestion behind a rework", put("2", nr, "### Suggestions\n\n#### S\nparts: 2\n\n"), "but no '#### ' finding under", "2"},
		{"a suggestion under the best verdict", put("2", "", "### Suggestions\n\n#### S\nparts: 2\n\n"), "ok findings=1", ""},
		{"a critical finding under the best verdict", put("2", "", fd("Critical", "2", "")), "a Critical finding is not approvable", "2"},
		{"no container", put("2", nr, "#### F\nparts: 2\nClass: CODE\n\n"), "with no '### ' container above it", "2"},

		{"handed over and run", all(hand("handover: AC-1"), run("1 AC-1 RED")), "ok ", ""},
		{"handed over, not run", hand("handover: AC-1"), "has no 'handover-run:' line in cross-1.md", "1 cross-1"},
		{"run, not handed over", run("1 AC-1 RED"), "but part shard 1 handed over no such AC", "1 cross-1"},
		{"run twice", all(hand("handover: AC-1"), run("1 AC-1 RED\nhandover-run: 1 AC-1 RED")), "has more than one 'handover-run:' line", "cross-1"},
		{"handed over twice", all(put("1", nr, fd("Critical", "1", "handover: AC-1\n")+fd("Critical", "1", "handover: AC-1\n")), run("1 AC-1 RED")), "is handed over more than once", "1"},
		{"a result there is none of", all(hand("handover: AC-1"), run("1 AC-1 MAYBE")), "handover-run result 'MAYBE'", "cross-1"},
		{"five words of a run", all(hand("handover: AC-1"), run("1 AC-1 RED again")), "is not <ordinal 1..3> <AC-id> <result>", "cross-1"},
		{"two ACs in one line", hand("handover: AC-1 AC-2"), "names more than one AC", "1"},
		{"no AC", hand("handover: -x"), "is not an <AC-id>", "1"},
		{"a hand-over in a cross shard", put("cross-1", nr, fd("Critical", "1,2", "handover: AC-1\n")), "only a part shard hands an AC over", "cross-1"},
		{"a run in a part shard", hand("handover-run: 1 AC-1 RED"), "only the cross shard runs a handed-over replay", "1"},
		{"a run in a later cross shard", put("cross-2", nr, fd("Critical", "1", "handover-run: 1 AC-1 RED\n")), "only cross-1, the execution owner", "cross-2"},
		{"a run finding that cites another part", all(hand("handover: AC-1"), put("cross-1", nr, fd("Critical", "2", "handover-run: 1 AC-1 RED\n"))), "cites exactly the parts it ran replays for", "cross-1"},
		{"no declared count", edit("1", "handovers: 0\n", ""), "carries 0 'handovers:' line(s)", "1"},
		{"another declared count", edit("1", "handovers: 0", "handovers: 2"), "declares 'handovers: 2' but the merge parsed 0", "1"},
		{"a word for the count", edit("1", "handovers: 0", "handovers: none yet"), "'handovers: none yet' is not a non-negative integer", "1"},
		{"a count in a cross shard", edit("cross-1", "advisor: called\n", "advisor: called\nhandovers: 0\n"), "carries a 'handovers:' line", "cross-1"},
		{"a bulleted hand-over", edit("1", "## Findings\n", "## Findings\n- handover: AC-1\n"), "hand", "1"},

		{"another's key", mark("1", "s a 1 key=2 sha=@ findings=0"), "carries key=2, not this shard's key 1", "1"},
		{"another's name", mark("1", "s a 2 key=1 sha=@ findings=0"), "names shard '2'", "1"},
		{"two keys", mark("1", "s a 1 key=1 key=1 sha=@ findings=0"), "carries 2 'key=' tokens", "1"},
		{"no key", mark("1", "s a 1 sha=@ findings=0"), "is the key= engine", "1"},
		{"another count", mark("1", "s a 1 key=1 sha=@ findings=2"), "heads 0 finding(s)", "1"},
		{"one unfinished", edit("2", "# Shard", "x "+mergeReviewMarkLabel+"\n# Shard"), "does not end in 'seat-complete: ' while another shard", "2"},
		{"no marker at all", func(f *mergeReviewMainFx) { f.marked = false }, "ok ", ""},
		{"a verdict heading in a body", edit("1", "## Findings\n", "## Verdict\n\n## Findings\n"), "matches Check 1's verdict pattern 2 time(s)", "1"},
	}
	for _, gate := range []string{"code-review", "qa"} {
		f := newMergeReviewMainFx(t, gate, 3, mergeReviewMainInstall(), nil)
		cases := both
		if gate == "qa" {
			mergeRecordPut(t, filepath.Join(f.w.Root, ".git", "ai-dlc", "stories", "s1-1-1"), mergeReviewMainRecord(f))
			cases = append(append([]mergeReviewMainCase{}, both[0], both[5], both[8]), []mergeReviewMainCase{
				{"no AC table", edit("cross-1", "## Acceptance Criteria", "## Other"), "the cross shard carries exactly one", "cross-1"},
				{"an AC table in a part shard", edit("1", "## Findings\n", "## Acceptance Criteria\n\n## Findings\n"), "only the cross shard writes the per-AC table", "1"},
				{"an AC table in a later cross shard", edit("cross-2", "## Findings\n", "## Acceptance Criteria\n\n## Findings\n"), "only cross-1, the execution owner, writes the per-AC table", "cross-2"},
				{"deferred ACs in a part shard", edit("1", "## Findings\n", "## Deferred ACs\n\n## Findings\n"), "only the cross shard writes the deferred-AC", "1"},
				{"deferred ACs twice", edit("cross-1", "## Findings\n", "## Deferred ACs\n\n## Deferred ACs\n\n## Findings\n"), "carries at most one", "cross-1"},
				{"a FAIL row under a PASS", edit("cross-1", "| AC1 | PASS |", "| AC1 | FAIL |"), "AC1", "cross-1"},
				{"no canonical run", edit("cross-1", mergeReviewMainRun, ""), "carries no 'Canonical run:' line", "cross-1"},
				{"a narrowed run", edit("cross-1", "pytest`", "pytest -k one`"), "the canonical run is the full collection", "cross-1"},
				{"no result", edit("cross-1", "Canonical result", "Result"), "no 'Canonical result:' line", "cross-1"},
				{"a run still going", edit("cross-1", "812 passed", "812 passed, still running"), "says the run has not finished", "cross-1"},
				{"a result with no count", edit("cross-1", "812 passed, 3 skipped", "all good"), "carries no count", "cross-1"},
				{"another result", edit("cross-1", "812 passed", "811 passed"), "is not the recorded run's result '812 passed, 3 skipped'", "cross-1"},
			}...)
		} else {
			cases = append(append([]mergeReviewMainCase{}, both...),
				mergeReviewMainCase{"blocked over a rework", all(put("1", nr, fd("Critical", "1", "")), put("3", "BLOCKED", fd("Critical", "3", ""))), "ok verdict=BLOCKED", ""})
		}
		f.cases(cases)
	}
}

// Must-not 17, 23: a replay that did not go red raises the verdict and never lowers one.
func TestMergeReviewForcedVerdict(t *testing.T) {
	g, _ := mergeReviewGateOf("code-review")
	for _, c := range []struct{ worst, force, want string }{
		{"APPROVED", "", "APPROVED"}, {"APPROVED", "1 AC GREEN-SURVIVED", "NEEDS_REWORK"},
		{"BLOCKED", "1 AC GREEN-SURVIVED", "BLOCKED"}, {"NEEDS_REWORK", "", "NEEDS_REWORK"},
	} {
		if got := mergeReviewSetVerdict(mergeReviewShardTally{Worst: c.worst, Force: c.force}, g); got != c.want {
			t.Errorf("%s forced by %q: %s, want %s", c.worst, c.force, got, c.want)
		}
	}
}

// Must-not 19, 20, 26: the merged file, its bytes, and what is at its path already.
func TestMergeReviewWritten(t *testing.T) {
	basetest.Beside(t)
	f := newMergeReviewMainFx(t, "code-review", 2, mergeReviewMainInstall(), nil)
	hand, run := mergeReviewMainFinding("Critical", "1", "handover: AC-1\n"), mergeReviewMainFinding("Critical", "1", "handover-run: 1 AC-1 NO-BASELINE\n")
	f.files["1.md"], f.files["cross.md"] = f.text("1", "NEEDS_REWORK", hand), f.text("cross", "NEEDS_REWORK", run)
	f.put()
	res, out := f.merge()
	if res.Exit != 0 || out != "MERGED: "+f.out+" verdict=NEEDS_REWORK parts=2 findings=2 sha="+f.sha+"\n" {
		t.Fatalf("%+v %q", res, out)
	}
	for k, want := range map[string]string{"result": "merged", "record": f.out, "verdict": "NEEDS_REWORK", "parts": "2", "findings": "2", "sha": f.sha, "persist": "none", "gate3": "none"} {
		if res.Values[k] != want {
			t.Errorf("%s: %q, want %q", k, res.Values[k], want)
		}
	}
	want := "# Code Review: 1-1 (merged from 3 shards)\n\n## Summary\n\nMerged by `round merge review` from 2 part shards and one cross shard, all reviewing\n" +
		"`" + f.base + ".." + f.sha + "`. The verdict below is RECOMPUTED as the worst shard verdict; the\nshard verdicts in the table are advisory inputs to it.\n\n" +
		"A handed-over replay is an unmet HARD GATE (1 AC-1 NO-BASELINE), so the verdict is at least NEEDS_REWORK\nwhatever the shard verdicts say.\n\n" +
		"## Verdict\nNEEDS_REWORK\n\n## Shard verdicts\n\n| shard | shard-verdict |\n|---|---|\n| 1 | NEEDS_REWORK |\n| 2 | APPROVED |\n| cross | NEEDS_REWORK |\n" +
		"\n## Hand-over replays\n\n| part | AC | handover-run |\n|---|---|---|\n| 1 | AC-1 | NO-BASELINE |\n" +
		"\n## Part map\n\n```text\n1\tsrc/g0/\tsrc/g0/f1.txt\tsrc/g0/f2.txt\n2\tsrc/g1/\tsrc/g1/f1.txt\tsrc/g1/f2.txt\n```\n" +
		"\n## Shard: part 1\n\n" + f.files["1.md"] + "\n## Shard: part 2\n\n" + f.files["2.md"] + "\n## Shard: cross\n\n" + f.files["cross.md"]
	have, _ := os.ReadFile(f.out)
	if string(have) != want {
		t.Errorf("the merged file:\n%s\nwant\n%s", have, want)
	}
	if res, out = f.merge(); res.Exit != 0 || out != "UNCHANGED: "+f.out+" verdict=NEEDS_REWORK\n" || res.Values["result"] != "unchanged" {
		t.Errorf("again: %+v %q", res, out)
	}
	mergeRecordPut(t, f.out, string(have)+"x")
	if res, out = f.merge(); res.Exit != 1 || out != "REFUSED: "+f.out+" already exists and differs from this merge; a review file is never overwritten [owner: lead]\n" {
		t.Errorf("another file there: %+v %q", res, out)
	}
	if now, _ := os.ReadFile(f.out); string(now) != string(have)+"x" {
		t.Error("the file that was there changed")
	}
	_ = os.Remove(f.out)
	if err := os.Symlink("nowhere", f.out); err != nil {
		t.Fatal(err)
	}
	if res, out = f.merge(); res.Exit != 1 || !strings.Contains(out, "already exists") {
		t.Errorf("a link there: %+v %q", res, out)
	}
}

// Must-not 17, 19, 20: which files make a set.
func TestMergeReviewSetShape(t *testing.T) {
	basetest.Beside(t)
	f := newMergeReviewMainFx(t, "code-review", 3, mergeReviewMainInstall(), nil)
	gone := func(keys ...string) func(*mergeReviewMainFx) {
		return func(f *mergeReviewMainFx) {
			for _, k := range keys {
				delete(f.files, k+".md")
			}
		}
	}
	one := func(f *mergeReviewMainFx) { f.files["cross.md"] = f.text("cross", f.best(), "") }
	f.cases([]mergeReviewMainCase{
		{"one cross shard for the groups", mergeReviewMainAll(gone("cross-1", "cross-2", "cross-3"), one), "ok ", ""},
		{"both shapes", one, "mixes cross.md with cross-<g>.md", "lead"},
		{"no part shard", gone("2"), "shard 2 is missing", "2"},
		{"no cross shard", gone("cross-1", "cross-2", "cross-3"), "or one cross.md in place of the groups", "cross-1"},
		{"a group there is none of", func(f *mergeReviewMainFx) { f.files["cross-9.md"] = "x" }, "is cross-9, which", "lead"},
		{"a part there is none of", func(f *mergeReviewMainFx) { f.files["4.md"] = "x" }, "4.md", "lead"},
		{"one part twice", func(f *mergeReviewMainFx) { f.files["01.md"] = f.files["1.md"] }, "shard 1 was delivered more than once", "01.md 1.md"},
		{"another file", func(f *mergeReviewMainFx) { f.files["notes.md"] = "x" }, "notes.md", "lead"},
		{"a hidden file", func(f *mergeReviewMainFx) { f.files[".notes"] = "x" }, "ok ", ""},
	})
	f.reset()
	f.put()
	if err := os.Mkdir(f.dir+"/x.md", 0o755); err != nil {
		t.Fatal(err)
	}
	if res, out := f.merge(); res.Exit != 1 || !strings.Contains(out, "x.md is not a regular file") {
		t.Errorf("a directory: %+v %q", res, out)
	}
	// Two findings two shards carry: each is named, and nothing after them is judged.
	fd := mergeReviewMainFinding
	f.reset()
	f.files["cross-1.md"] = f.text("cross-1", "NEEDS_REWORK", fd("Critical", "2,3", "")+fd("Critical", "1,3", ""))
	f.files["cross-2.md"], f.files["cross-3.md"] = f.text("cross-2", "NEEDS_REWORK", fd("Critical", "1,3", "")), f.text("cross-3", "NEEDS_REWORK", fd("Critical", "2,3", ""))
	f.put()
	if res, out := f.merge(); res.Exit != 1 || strings.Count(out, "REFUSED: ") != 2 || strings.Count(out, "\n") != 2 || res.Values["owners"] != "cross-1" {
		t.Errorf("two findings carried twice: %+v %q", res, out)
	}
}

// Must-not 19, 32: the manifest is held to its own inputs, and names nothing twice.
func TestMergeReviewManifest(t *testing.T) {
	basetest.Beside(t)
	f := newMergeReviewMainFx(t, "code-review", 2, mergeReviewMainInstall(), nil)
	f.put()
	path := record.PartDiffManifestPath(f.dir)
	data, _ := os.ReadFile(path)
	text := string(data)
	mergeRecordPut(t, f.w.Root+"/prior.md", "x\n")
	for _, c := range []struct{ name, text, want string }{
		{"as it was written", text, ""},
		{"two bases", text + "base\t" + f.base + "\n", "carries 2 'base' line(s)"},
		{"a sha cut short", strings.Replace(text, f.sha, f.sha[:12], 1), "is not a FULL object name"},
		{"a sha that is none", strings.Replace(text, f.sha, "HEAD", 1), "is not a full hex object name"},
		{"the base's sha", strings.Replace(text, f.sha, f.base, 1), "for the manifest's sha " + f.base},
		{"another base", strings.Replace(text, "base\t"+f.base, "base\t"+f.sha, 1), "re-run exited"},
		{"a part line more", text + "part\t3\tx\ty\n", "differs from the map it records"},
		{"a part line with no value", text + "part\n", "differs from the map it records"},
		{"no part line", strings.ReplaceAll(text, "part\t", "parts\t"), "lists no part"},
		{"narrowed by no file", text + "narrow-from\tnone.md\n", "which is not a file under"},
		{"narrowed by nothing", text + "narrow-from\t\n", "which is not a file under"},
		{"narrowed twice", text + "narrow-from\ta\nnarrow-from\tb\n", "carries 2 'narrow-from' line(s)"},
		{"a zero byte", text + "x\x00\n", "holds a zero byte"},
	} {
		mergeRecordPut(t, path, c.text)
		_ = os.Remove(f.out)
		res, out := f.merge()
		if (res.Exit == 0) != (c.want == "") || !strings.Contains(out, c.want) || c.want != "" && !strings.HasSuffix(out, " [owner: lead]\n") {
			t.Errorf("%s: exit %d %q, want %q", c.name, res.Exit, out, c.want)
		}
	}
	_ = os.Remove(path)
	if res, out := f.merge(); res.Exit != 1 || !strings.Contains(out, "no manifest at") {
		t.Errorf("none: %+v %q", res, out)
	}
}

// Must-not 20, 26: the directory's name, the review file's name and their passes agree.
func TestMergeReviewPlaced(t *testing.T) {
	basetest.Beside(t)
	f := newMergeReviewMainFx(t, "code-review", 2, mergeReviewMainInstall(), nil)
	at, dir := filepath.Dir(f.out)+"/", f.dir
	for _, c := range []struct{ name, out, want string }{
		{"a directory", at, "names a directory"},
		{"in no directory", at + "none/1-1-code-review.md", "does not exist"},
		{"inside the shard directory", f.dir + "/1-1-code-review.md", "is inside the shard directory"},
		{"another story", at + "1-2-code-review.md", "is not 1-1-code-review.md or"},
		{"another pass", at + "1-1-code-review-p2.md", "pass marker mismatch"},
		{"the first pass by number", at + "1-1-code-review-p1.md", "carries pass marker -p1"},
		{"its own", at + "1-1-code-review.md", ""},
	} {
		f.out = c.out
		if !strings.HasSuffix(c.out, "/") {
			f.put()
		}
		res, out := f.merge()
		if (res.Exit == 0) != (c.want == "") || !strings.Contains(out, c.want) {
			t.Errorf("%s: exit %d %q, want %q", c.name, res.Exit, out, c.want)
		}
	}
	for _, c := range []struct{ index, pass, want string }{
		{"1-1", "-p2", ""}, {"1-1", "-p02", "carries pass marker -p02"}, {"1-1", "-p", "carries pass marker -p;"}, {"", "", "names no story index"}, {"1-1", "x", "is not <idx>-code-review-<sha12>"},
	} {
		f.place(c.index, c.pass)
		f.put()
		if res, out := f.merge(); (res.Exit == 0) != (c.want == "") || !strings.Contains(out, c.want) {
			t.Errorf("%q%q: exit %d %q, want %q", c.index, c.pass, res.Exit, out, c.want)
		}
	}
	f.place("1-1", "")
	if f.dir != dir {
		t.Fatal(f.dir)
	}
	f.dir = dir + "/"
	_ = os.Remove(f.out)
	mustOK := func(name string) {
		t.Helper()
		if res, out := f.merge(); res.Exit != 0 {
			t.Errorf("%s: %+v %q", name, res, out)
		}
	}
	mustOK("a slash after the directory")
	f.dir = dir + "x"
	if res, out := f.merge(); res.Exit != 1 || !strings.Contains(out, "does not exist") {
		t.Errorf("no directory: %+v %q", res, out)
	}
}

// Must-not 19, 32, 41: both gates over a second worktree, whatever repository a hook names and whatever a replaced
// object holds; a QA partition is the one the lead recorded, in its own place.
func TestMergeReviewTree(t *testing.T) {
	basetest.Beside(t)
	for _, gate := range []string{"code-review", "qa"} {
		f := newMergeReviewMainFx(t, gate, 2, mergeReviewMainInstall(), nil)
		path := filepath.Join(f.w.Root, ".git", "ai-dlc", "stories", "s1-1-1")
		mergeRecordPut(t, path, mergeReviewMainRecord(f))
		f.put()
		run := f.w.Run
		f.w.Run = func(c base.Cmd) base.Out {
			for _, v := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE"} {
				if !slices.Contains(c.Unset, v) {
					c.Env = append(slices.Clone(c.Env), v+"=/nowhere")
				}
			}
			return run(c)
		}
		if res, out := f.merge(); res.Exit != 0 {
			t.Errorf("%s with a repository named: %+v %q", gate, res, out)
		}
		f.w.Run = run
		// A role file that asks for no advisor line, put in the place of the frozen one.
		asks := mergeReviewPlaces(mergeReviewRoleDir + f.role())[0]
		mergeRecordPut(t, f.w.Root+"/x", "no such sentence\n")
		mergeRecordGit(t, f.w, "", "replace", mergeRecordGit(t, f.w, "", "rev-parse", f.sha+":"+asks), mergeRecordGit(t, f.w, "", "hash-object", "-w", "x"))
		f.files["1.md"] = strings.Replace(f.files["1.md"], "advisor: called\n", "", 1)
		f.put()
		if res, out := f.merge(); res.Exit != 1 || !strings.Contains(out, "carries no column-0 'advisor:' line") {
			t.Errorf("%s with the role file replaced: %+v %q", gate, res, out)
		}
		f.reset()
		f.put()
		if gate != "qa" {
			continue
		}
		if res, out := f.merge(); !strings.HasPrefix(out, "LEGACY-UNRECORDED: story 1-1 (s1-1-1) has no partition record") {
			t.Errorf("no partition record: %+v %q", res, out)
		}
		if res, out := f.run(MergeRecordPartition, f.dir); res.Exit != 0 {
			t.Fatal(out)
		}
		if res, out := f.merge(); res.Exit != 0 || strings.Contains(out, "LEGACY") {
			t.Errorf("recorded: %+v %q", res, out)
		}
		held, _ := os.ReadFile(path)
		for _, word := range []string{"base", "sha"} {
			sha := map[string]string{"base": f.base, "sha": f.sha}[word]
			line := "partition-" + word + "." + filepath.Base(f.dir) + ": "
			mergeRecordPut(t, path, strings.Replace(string(held), line+sha, line+strings.Repeat("1", 40), 1))
			if res, out := f.merge(); res.Exit != 1 || !strings.Contains(out, "names "+word+" "+strings.Repeat("1", 40)) || !strings.HasSuffix(out, " [owner: lead]\n") {
				t.Errorf("another %s recorded: %+v %q", word, res, out)
			}
		}
		mergeRecordPut(t, path, string(held)+"note: \x00\n")
		if res, out := f.merge(); res.Exit != 2 || !strings.Contains(out, "holds a zero byte") {
			t.Errorf("a zero byte in another line of the record: %+v %q", res, out)
		}
		mergeRecordPut(t, path, string(held))
		link := filepath.Dir(filepath.Dir(filepath.Dir(f.dir))) + "/s2"
		if err := os.Symlink("s1", link); err != nil {
			t.Fatal(err)
		}
		dir := f.dir
		f.dir = link + "/shards/" + filepath.Base(dir)
		if res, out := f.merge(); res.Exit != 1 || !strings.Contains(out, "names two sprints") {
			t.Errorf("through another sprint's name: %+v %q", res, out)
		}
		f.dir = f.w.Root + "/" + filepath.Base(dir)
		if err := os.Symlink(dir, f.dir); err != nil {
			t.Fatal(err)
		}
		if res, out := f.merge(); res.Exit == 0 {
			t.Errorf("through a link: %+v %q", res, out)
		}
		if err := os.Rename(filepath.Join(f.w.Root, ".git", "ai-dlc"), filepath.Join(f.w.Root, ".git", "x")); err != nil {
			t.Fatal(err)
		}
		f.dir = dir
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatal(err)
		}
		if res, out := f.merge(); res.Exit != 2 || !strings.Contains(out, "cannot be read") {
			t.Errorf("a record that cannot be read: %+v %q", res, out)
		}
	}
}

// Must-not 27: what the frozen sha's own files ask for decides; a line they do not ask for may be missing, and a word says so.
func TestMergeReviewEras(t *testing.T) {
	basetest.Beside(t)
	place := func(p string) string { return mergeReviewPlaces(p)[0] }
	role, wait := place(mergeReviewRoleDir+"code-reviewer.md"), place(mergeReviewWaitFile)
	without := func(path, text string) map[string]string {
		in := mergeReviewMainInstall()
		in[path] = strings.Replace(in[path], text, "", 1)
		return in
	}
	advisor := "- " + mergeReviewAdvisorSentinel + "\n"
	none := mergeReviewMainInstall()
	delete(none, wait)
	noKey := mergeReviewMainMark("1", "s a 1 sha=@ findings=0")
	noRow := func(f *mergeReviewMainFx) { f.marked, f.sealed = false, false }
	shared := map[string]*mergeReviewMainFx{} // rows of one history take turns in it
	for _, c := range []struct {
		name    string
		install map[string]string
		change  map[string]string
		edit    func(*mergeReviewMainFx)
		want    string
	}{
		{"no advisor line where none is asked", without(role, advisor), nil, mergeReviewMainEdit("1", "advisor: called\n", ""), "ok LEGACY: advisor: line not checked"},
		{"the range dropped the sentence", mergeReviewMainInstall(), map[string]string{role: without(role, advisor)[role]}, mergeReviewMainEdit("1", "advisor: called\n", ""), "ok LEGACY: advisor: line"},
		{"no marker and no row, a writer with no key", without(wait, mergeReviewKeyWriter), nil, noRow, "ok "},
		{"no key where none is written", without(wait, mergeReviewKeyWriter), nil, noKey, "ok LEGACY: "},
		{"no key and no writer to read", none, nil, noKey, "so the marker cannot be shown to predate"},
		{"no marker and no row, a keyed writer", mergeReviewMainInstall(), nil, noRow, "carries no content-seal row"},
	} {
		key := fmt.Sprint(c.install, c.change)
		if shared[key] == nil {
			shared[key] = newMergeReviewMainFx(t, "code-review", 2, c.install, c.change)
		}
		f := shared[key]
		f.reset()
		c.edit(f)
		f.put()
		res, out := f.merge()
		want, ok := strings.CutPrefix(c.want, "ok ")
		if (res.Exit == 0) != ok || !strings.Contains(out, want) {
			t.Errorf("%s: exit %d %q, want %q", c.name, res.Exit, out, c.want)
		}
	}
}

// Must-not 28, 29: one shard, beside the others and before it is written.
func TestMergeCheckShard(t *testing.T) {
	basetest.Beside(t)
	f := newMergeReviewMainFx(t, "code-review", 3, mergeReviewMainInstall(), nil)
	fd := mergeReviewMainFinding
	pair := fd("Critical", "2,3", "")
	f.files["cross-1.md"] = f.text("cross-1", "NEEDS_REWORK", pair)
	f.put()
	check := func(name, file, want string, more ...string) {
		t.Helper()
		res, out := f.run(MergeCheckShard, append([]string{f.dir, "--gate", f.gate, file}, more...)...)
		if (res.Exit == 0) != strings.HasPrefix(want, "SHARD-OK: ") || !strings.Contains(out, want) || strings.Count(out, "\n") != 1 {
			t.Errorf("%s: exit %d %q, want %q", name, res.Exit, out, want)
		}
	}
	one, ok := f.dir+"/1.md", "SHARD-OK: "+f.dir+"/1.md findings=0\n"
	check("sound", one, ok)
	check("its own count", one, ok, "--findings", "0")
	check("another count", one, "ends in 'seat-complete: ... findings=3'", "--findings", "3")
	check("a count in words", one, "--findings 'x' is not a non-negative integer", "--findings", "x")
	check("an absent file", f.dir+"/cross.md", "is not a regular file; write the shard, then check it")
	check("a name that is no key", f.dir+"/x.md", "x.md")
	check("a directory that is none", f.dir+"/none/1.md", "is not enterable")
	check("another's pair it does not carry", f.dir+"/cross-1.md", "SHARD-OK: ")
	f.files["cross-3.md"] = f.text("cross-3", "NEEDS_REWORK", pair)
	f.put()
	check("another's pair it carries as well", f.dir+"/cross-1.md", "a finding owned by cross-3")
	mergeRecordPut(t, f.dir+"/cross-3.md", f.files["cross-3.md"])
	check("the other still being written", f.dir+"/cross-1.md", "SHARD-OK: ")

	// Bytes no file holds yet, for a path outside the directory.
	bytes := []byte(f.text("1", "NEEDS_REWORK", fd("Critical", "1", "")))
	ask := func(name string, data []byte, n int, want string) {
		t.Helper()
		before := len(f.c.Stdout())
		res := MergeReviewCheckShard(f.w, f.dir, f.gate, f.w.Root+"/1.md", data, n)
		out := f.c.Stdout()[before:]
		if (res.Exit == 0) != strings.HasPrefix(want, "SHARD-OK: ") || !strings.Contains(out, want) {
			t.Errorf("%s: exit %d %q, want %q", name, res.Exit, out, want)
		}
	}
	ask("before it is written", bytes, 1, "SHARD-OK: "+f.w.Root+"/1.md findings=1\n")
	ask("another count", bytes, 0, "heads 1 finding(s)")
	ask("no count given", bytes, -1, "SHARD-OK: ")
	ask("nothing in it", nil, 0, "carries 0 'reviewed-sha:' line(s)")
	mergeRecordPut(t, one, string(bytes))
	check("no row for the bytes", one, "changed after its last sealed write")
	check("the row is the caller's to ask", one, "SHARD-OK: ", "--findings", "1")
}

// Must-not 20: the words of the three verbs.
func TestMergeReviewArgs(t *testing.T) {
	basetest.Beside(t)
	f := newMergeReviewMainFx(t, "code-review", 2, mergeReviewMainInstall(), nil)
	f.put()
	for _, args := range [][]string{
		nil, {f.dir}, {f.dir, "--gate", "qa"}, {f.dir, "--out", f.out}, {f.dir, f.dir, "--gate", "qa", "--out", f.out}, {f.dir, "--gate", "qa", "--out"},
		{f.dir, "--gate", "qa", "--out", f.out, "--findings", "1"}, {f.dir, "--gate", "qa", "--out", f.out, "--story", ""}, {"--help"}, {f.dir, "--gate", "", "--out", f.out},
	} {
		if res, out := f.run(MergeReview, args...); res.Exit != 2 || out != "" {
			t.Errorf("%q: %+v %q", args, res, out)
		}
	}
	for _, args := range [][]string{nil, {f.dir, "--gate", "qa"}, {f.dir, "1.md"}, {f.dir, "1.md", "--gate", "qa", "--out", "x"}, {f.dir, "1.md", "--gate", "qa", "--findings"}} {
		if res, out := f.run(MergeCheckShard, args...); res.Exit != 2 || out != "" {
			t.Errorf("%q: %+v %q", args, res, out)
		}
	}
	for _, args := range [][]string{nil, {f.out}, {f.out, "--gate", "qa", "--range", "a"}, {f.out, "--gate", "qa", "--range", "a", "b", "--lead-range", "a", "b"}, {f.out, "--gate", "qa", "--lead-range", "a", ""}, {f.out, "--gate", "qa", "--range", "", "b"}} {
		if res, out := f.run(MergeCheckSerial, args...); res.Exit != 2 || out != "" {
			t.Errorf("%q: %+v %q", args, res, out)
		}
	}
	a, _, ok := mergeReviewArgsOneFile([]string{"f", "--gate", "qa", "--story", "./s", "--lead-range", "", "z"})
	if !ok || a.Story != "s" || !a.Lead || a.Base != "" || a.Frozen != "z" {
		t.Errorf("%+v %v", a, ok)
	}
	if res, out := f.merge("--story", "x"); res.Exit != 1 || !strings.Contains(out, "are read only under --gate qa") {
		t.Errorf("a story under the other gate: %+v %q", res, out)
	}
	f.gate = "other"
	if res, out := f.merge(); res.Exit == 0 || !strings.Contains(out, "'other' is not code-review or qa") {
		t.Errorf("no such gate: %+v %q", res, out)
	}
}

func (f *mergeReviewMainFx) role() string {
	g, _ := mergeReviewGateOf(f.gate)
	return g.RoleName
}

// Must-not 27: a file of ours the frozen sha holds as a directory tells nothing, and refuses the merge.
func TestMergeReviewIrregular(t *testing.T) {
	basetest.Beside(t)
	const says = "is a directory, not a regular file"
	for _, gate := range []string{"code-review", "qa"} {
		g, _ := mergeReviewGateOf(gate)
		role, wait := mergeReviewPlaces(mergeReviewRoleDir + g.RoleName)[0], mergeReviewPlaces(mergeReviewWaitFile)[0]
		f := newMergeReviewMainFx(t, gate, 2, mergeReviewMainInstall(), map[string]string{role: mergeReviewMainDir})
		f.files["1.md"] = f.text("1", "NEEDS_REWORK", mergeReviewMainFinding("Critical", "1", ""))
		f.put()
		if res, out := f.merge(); res.Exit != 1 || !strings.Contains(out, "REFUSED: "+role+" at "+f.sha+" "+says) || !strings.HasSuffix(out, " [owner: 1]\n") {
			t.Errorf("%s, the role file: %+v %q", gate, res, out)
		}
		// The severity containers are read from the QA role file, under the QA gate alone.
		s := &mergeReviewMainSet{w: f.w, say: &mergeReviewShardSay{w: f.w}}
		for _, bad := range []*mergeReviewRefusal{s.place(f.dir, gate), s.load(gate), s.remap()} {
			mergeReviewTestRefused(t, gate+", the set", bad, "")
		}
		run := s.run(mergeReviewCrossShape(false, s.table))
		run.owned = s.sibling
		run.advisor = &mergeReviewAdvisorEra{State: mergeReviewEraPresent}
		data, _ := os.ReadFile(f.dir + "/1.md")
		want := ""
		if gate == "qa" {
			want = role + " at " + f.sha + " " + says
		}
		mergeReviewTestRefused(t, gate+", the severity containers", run.Check(mergeReviewShardFile{Key: "1", Path: f.dir + "/1.md", Data: data}, mergeReviewSetCount(data)), want)

		f = newMergeReviewMainFx(t, gate, 2, mergeReviewMainInstall(), map[string]string{wait: mergeReviewMainDir})
		mergeReviewMainMark("1", "s a 1 sha=@ findings=0")(f)
		f.put()
		if res, out := f.merge(); res.Exit != 1 || !strings.Contains(out, "REFUSED: "+wait+" at "+f.sha+" "+says) || !strings.HasSuffix(out, " [owner: 1]\n") {
			t.Errorf("%s, the marker writer: %+v %q", gate, res, out)
		}
	}
}

// A seal that cannot be asked about a shard is the shard's refusal, and it names no command.
func TestMergeReviewShardSealUnreadable(t *testing.T) {
	const want = "p/a.md: the shard's content seal cannot be read (why more); a shard whose seal cannot be read is not merged: re-dispatch the reviewer for that shard"
	for _, legacy := range []bool{false, true} {
		got := mergeReviewShardSealed(mergeReviewShardFile{Path: "p/a.md", Key: "a"}, seal.ReviewAnswer{}, &seal.Fault{Cause: seal.CauseUsage, Text: "why\nmore\n"}, legacy)
		if got == nil || got.Reason != want || got.Owner != "a" || got.Exit != 1 {
			t.Errorf("legacy %v: %+v", legacy, got)
		}
	}
}
