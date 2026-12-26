package checks

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// attestWrite puts one file into a test World's tree.
func attestWrite(t *testing.T, w base.World, p, text string) {
	t.Helper()
	if !strings.HasPrefix(p, "/") {
		p = w.Root + "/" + p
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// attestSchema is the provenance schema this tree ships, found by walking up from the test's directory.
func attestSchema(t *testing.T) string {
	t.Helper()
	d, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for ; ; d = filepath.Dir(d) {
		for _, rel := range []string{"core/schemas/", ".claude/schemas/"} {
			if b, err := os.ReadFile(filepath.Join(d, rel, "provenance-block.json")); err == nil {
				return string(b)
			}
		}
		if filepath.Dir(d) == d {
			t.Fatal("no provenance schema above the test's directory")
		}
	}
}

// attestWorld is a World with a version, the schema, and a directory of its own for temporary files.
func attestWorld(t *testing.T, opts ...basetest.Option) (w base.World, c *basetest.Control, tmp string) {
	t.Helper()
	w, c = basetest.World(t, opts...)
	version, schemas := "VERSION", "core/schemas/"
	text := "1.2.3\n"
	if w.Layout == base.Installed {
		version, schemas, text = ".claude/.ai-dlc-version", ".claude/schemas/", "version: 1.2.3\n"
	}
	attestWrite(t, w, version, text)
	attestWrite(t, w, schemas+"provenance-block.json", attestSchema(t))
	tmp = t.TempDir()
	c.SetEnv("TMPDIR", tmp)
	return w, c, tmp
}

// attestTree is every file and directory under a root, with each file's bytes: what a verb changed shows.
func attestTree(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	if err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		out[p] = "dir"
		if d.Type().IsRegular() {
			b, err := os.ReadFile(p)
			out[p] = "file " + string(b)
			return err
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return out
}

func attestDigestOf(t *testing.T, w base.World) string {
	t.Helper()
	_, d, err := attestPin(w)
	if err != nil || len(d) != 16 {
		t.Fatalf("digest %q, %v", d, err)
	}
	return d
}

// attestRetro sets the retro-evidence check to a stand-in until the test ends.
func attestRetro(t *testing.T, f func(w base.World, branch, sprint string) base.Result) {
	t.Helper()
	was := AttestRetroEvidence
	AttestRetroEvidence = f
	t.Cleanup(func() { AttestRetroEvidence = was })
}

// attestRetroHolds is a stand-in that answers as the case needs: it reads the citation and asks git for it.
func attestRetroHolds(w base.World, branch, sprint string) base.Result {
	doc, err := w.FS.ReadFile(attestRetroDoc(sprint))
	if err != nil {
		return base.Refuse(w, "%v", err)
	}
	_, after, _ := strings.Cut(string(doc), attestTranscript(sprint)+"@")
	sha, _, _ := strings.Cut(after, "\n")
	if base.Git(w, "", "rev-parse", "-q", "--verify", "refs/heads/"+branch).Exit != 0 {
		return base.Refuse(w, "no branch %s", branch)
	}
	if out := base.Git(w, "", "ls-tree", "--name-only", sha, "--", attestTranscript(sprint)); out.Exit != 0 || len(out.Stdout) == 0 {
		return base.Result{Exit: 1, Findings: []base.Finding{{Rule: "retro", Text: "the commit " + sha + " does not hold the transcript"}}}
	}
	return base.Result{}
}

func attestHasLine(s string) bool { return strings.Contains(s, "H2_ATTESTED") }

func TestAttestDigestCoversEveryByte(t *testing.T) {
	seeds, err := attestSeeds()
	if err != nil {
		t.Fatal(err)
	}
	base0, err := attestDigest(seeds, "1.2.3")
	if err != nil {
		t.Fatal(err)
	}
	seen, bytes := map[string]string{base0: "the seeds as they are"}, 0
	add := func(label, d string, err error) {
		if err != nil {
			t.Fatalf("%s: %v", label, err)
		}
		if other, dup := seen[d]; dup {
			t.Errorf("%s has the digest of %s", label, other)
		}
		seen[d] = label
	}
	for name, data := range seeds {
		for i := range data {
			data[i] ^= 1
			d, err := attestDigest(seeds, "1.2.3")
			add(fmt.Sprintf("%s byte %d changed", name, i), d, err)
			data[i] ^= 1
			bytes++
		}
	}
	if bytes < 5000 {
		t.Errorf("only %d bytes were changed in turn", bytes)
	}
	d, err := attestDigest(seeds, "1.2.4")
	add("another version", d, err)
	if again, err := attestDigest(seeds, "1.2.3"); err != nil || again != base0 {
		t.Errorf("the same seeds give %s, then %s, %v", base0, again, err)
	}
}

// The list of seeds is the directory's files, no more and no less, and nothing in them is written whole that
// a scan of the tree would take for the real thing.
func TestAttestSeedFiles(t *testing.T) {
	var disk, listed []string
	for p, v := range attestTree(t, "attest_seeds") {
		text, isFile := strings.CutPrefix(v, "file ")
		if !isFile {
			continue
		}
		disk = append(disk, strings.TrimPrefix(p, "attest_seeds/"))
		for _, word := range []string{"SKILL_INVOCATION" + "_PROVENANCE", record.OutputName, "CHECK" + "_LOADED", "scripts/" + "ai-dlc/", "docs" + "/"} {
			if strings.Contains(text, word) {
				t.Errorf("%s holds %q", p, word)
			}
		}
		if strings.HasSuffix(p, "."+"sh") {
			t.Errorf("%s is named as a shell file", p)
		}
	}
	for _, s := range attestSeedList {
		listed = append(listed, s.File)
	}
	sort.Strings(disk)
	sort.Strings(listed)
	if len(disk) == 0 || !reflect.DeepEqual(disk, listed) {
		t.Errorf("on disk %v\nlisted  %v", disk, listed)
	}
}

// Without any one seed, or without the version, no verb gives a digest, a line, a pass or a seed.
func TestAttestMissingSeed(t *testing.T) {
	attestRetro(t, attestRetroHolds)
	real := attestSeeds
	t.Cleanup(func() { attestSeeds = real })
	w, c, _ := attestWorld(t)
	good := attestDigestOf(t, w)
	log := w.Root + "/log.md"
	attestWrite(t, w, log, "H2_ATTESTED v1 sprint=7 digest="+good+"\n")
	dir := t.TempDir()
	calls := func(label string) {
		for _, r := range []base.Result{AttestDigest(w, nil), Attest(w, []string{"--sprint", "7"}),
			AttestVerify(w, []string{"--sprint", "7", "--gate-log", log}), AttestSeed(w, []string{"h1", dir})} {
			if r.Exit != 2 || r.Values != nil {
				t.Errorf("%s: %+v", label, r)
			}
		}
	}
	for _, gone := range attestSeedList {
		for _, how := range []string{"missing", "empty"} {
			attestSeeds = func() (map[string][]byte, error) {
				m, err := real()
				if delete(m, gone.File); how == "empty" {
					m[gone.File] = nil
				}
				return m, err
			}
			calls(gone.File + " " + how)
		}
	}
	attestSeeds = func() (map[string][]byte, error) {
		m, err := real()
		m["h1/new.txt"] = []byte("x")
		return m, err
	}
	calls("a seed the digest leaves out")
	attestSeeds = real
	if err := os.Remove(w.Root + "/VERSION"); err != nil {
		t.Fatal(err)
	}
	calls("no version")
	if out := c.Stdout(); out != "" {
		t.Errorf("printed %q", out)
	}
	if n := len(attestTree(t, dir)); n != 1 {
		t.Errorf("the seed directory holds %d entries", n-1)
	}
	attestWrite(t, w, "VERSION", "1.2.3\n")
	if r := AttestDigest(w, nil); r.Exit != 0 || c.Stdout() != good+"\n" || r.Values["digest"] != good {
		t.Errorf("put back: %+v, %q", r, c.Stdout())
	}
}

func TestAttestUsage(t *testing.T) {
	attestRetro(t, attestRetroHolds)
	w, c, _ := attestWorld(t)
	for _, b := range [][]string{{}, {"--sprint"}, {"--sprint", ""}, {"--sprint", "x"}, {"--sprint", "7x"}, {"--sprint", ".*"},
		{"--sprint", "5|"}, {"--sprint", "-7"}, {"--sprint", "+7"}, {"--sprint", " 7"}, {"--sprint", "07"}, {"--sprint", "٧"},
		{"--sprint", "99999999999999999999"}, {"--sprint", "7", "--sprint", "7"}, {"--sprint", "7", "--fixtures", "d"},
		{"--sprint", "7", "--scripts", "d"}, {"--sprint", "7", "more"}, {"--Sprint", "7"}} {
		if r := Attest(w, b); r.Exit != 2 {
			t.Errorf("attest %q: %+v", b, r)
		}
		if r := AttestVerify(w, b); r.Exit != 2 {
			t.Errorf("verify %q: %+v", b, r)
		}
	}
	if r := Attest(w, []string{"--sprint", "7", "--gate-log", "f"}); r.Exit != 2 {
		t.Errorf("attest takes no log: %+v", r)
	}
	if r := AttestVerify(w, []string{"--sprint", "7", "--gate-log", ""}); r.Exit != 2 {
		t.Errorf("an empty log name: %+v", r)
	}
	if r := AttestDigest(w, []string{"x"}); r.Exit != 2 {
		t.Errorf("digest takes no argument: %+v", r)
	}
	if out := c.Stdout(); out != "" {
		t.Errorf("printed %q", out)
	}
}

// What attest prints is what verify accepts, in both layouts; a change of version then voids it.
func TestAttestThenVerify(t *testing.T) {
	for _, opts := range [][]basetest.Option{{basetest.In("a/b")}, {basetest.Installed()}} {
		w, c, tmp := attestWorld(t, opts...)
		c.SetNow(time.Date(2031, 5, 6, 7, 8, 9, 0, time.FixedZone("x", 3600)))
		asked := []string{}
		// The case obeys none of the variables a git hook exports, in its own commands and in the check's.
		run, commands := w.Run, 0
		w.Run = func(c base.Cmd) base.Out {
			commands++
			for _, name := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR"} {
				if !strings.Contains(" "+strings.Join(c.Unset, " ")+" ", " "+name+" ") {
					t.Errorf("%q keeps %s", c.Argv, name)
				}
			}
			if !strings.Contains(c.Dir, "/ai-dlc-attest.") {
				t.Errorf("%q runs in %q", c.Argv, c.Dir)
			}
			return run(c)
		}
		attestRetro(t, func(x base.World, branch, sprint string) base.Result {
			asked = append(asked, branch+" "+sprint)
			if x.Root == w.Root || x.Cwd != x.Root {
				t.Errorf("the check stands in %s, root %s", x.Cwd, x.Root)
			}
			return attestRetroHolds(x, branch, sprint)
		})
		before := attestTree(t, w.Root)
		r := Attest(w, []string{"--sprint", "7"})
		want := "H2_ATTESTED v1 sprint=7 digest=" + attestDigestOf(t, w) + " at=2031-05-06T06:08:09Z items=1,2,3 mechanical=check-17-bypass:PASS"
		out := c.Stdout()
		if r.Exit != 0 || r.Values["line"] != want || !strings.HasSuffix(out, "\n\n"+want+"\n") || strings.Count(out, "H2_ATTESTED") != 1 {
			t.Fatalf("attest: %+v\n%s\n%s", r, out, c.Stderr())
		}
		for _, text := range []string{"export H1_DEPTH=1", "GATE_MANIFEST", AttestSeedVerb + " h1 ", AttestSeedVerb + " manifest "} {
			if !strings.Contains(out, text) {
				t.Errorf("attest does not say %q", text)
			}
		}
		if got := strings.Count(out, "  ok  "); got != len(attestCells)+1 {
			t.Errorf("%d cells named, want %d", got, len(attestCells)+1)
		}
		if commands < 20 {
			t.Errorf("only %d commands", commands)
		}
		if fmt.Sprint(asked) != "[ai-dlc/retro/sprint-999 999 ai-dlc/retro/sprint-998 998]" {
			t.Errorf("asked %v", asked)
		}
		if after := attestTree(t, w.Root); !reflect.DeepEqual(before, after) {
			t.Error("attest changed the project")
		}
		if left := attestTree(t, tmp); len(left) != 1 {
			t.Errorf("attest left %v", left)
		}
		attestWrite(t, w, record.GatelogPath(w), "# Gate Log\n"+want+"\n")
		if r := AttestVerify(w, []string{"--sprint", "7"}); r.Exit != 0 || r.Values["span"] != want || r.Values["line"] != "2" {
			t.Errorf("verify: %+v", r)
		}
		if w.Layout == base.Installed {
			attestWrite(t, w, ".claude/.ai-dlc-version", "version: 1.2.4\n")
		} else {
			attestWrite(t, w, "VERSION", "1.2.4\n")
		}
		if r := AttestVerify(w, []string{"--sprint", "7"}); r.Exit != 1 || r.Values["state"] != string(record.GatelogAttestChanged) {
			t.Errorf("verify at another version: %+v", r)
		}
	}
}

// attestFresh gives a World its own output, so that rows of one test can share a tree.
func attestFresh(w base.World) (base.World, *bytes.Buffer, *bytes.Buffer) {
	var out, errs bytes.Buffer
	w.Stdout, w.Stderr = &out, &errs
	return w, &out, &errs
}

// attestNoGit stands in for the case's git where a test's subject is not what git does.
func attestNoGit(base.Cmd) base.Out { return base.Out{Stdout: []byte("0123456789ab\n")} }

// With the retro-evidence check not there, and with any answer from it that is not the floor holding, there
// is no line.
func TestAttestNoLineUnlessTheRetroFloorHolds(t *testing.T) {
	refuse := func(texts ...string) base.Result {
		r := base.Result{Exit: 1}
		for _, text := range texts {
			r.Findings = append(r.Findings, base.Finding{Rule: "retro", Text: text})
		}
		return r
	}
	answer := func(forged, honest base.Result) func(base.World, string, string) base.Result {
		return func(_ base.World, _, sprint string) base.Result {
			if sprint == attestForgedSprint {
				return forged
			}
			return honest
		}
	}
	skip := base.Result{Status: "SKIP", Reason: "x"}
	w0, _, tmp := attestWorld(t)
	w0.Run = attestNoGit
	for _, k := range []struct {
		label string
		f     func(base.World, string, string) base.Result
		exit  int
		says  string
	}{
		{"holds", answer(refuse("commit "+attestFakeSha+" is not there"), base.Result{}), 0, ""},
		{"not landed", AttestRetroEvidence, 2, "unit C4 has not landed"},
		{"the forgery passes", answer(base.Result{}, base.Result{}), 1, "did not hold"},
		{"the forgery passes with a finding", answer(base.Result{Findings: refuse(attestFakeSha).Findings}, base.Result{}), 1, "did not hold"},
		{"refused for something else", answer(refuse("too short"), base.Result{}), 1, "did not hold"},
		{"refused for two things", answer(refuse(attestFakeSha, "too short"), base.Result{}), 1, "did not hold"},
		{"refused with no finding", answer(refuse(), base.Result{}), 1, "did not hold"},
		{"the honest retro is refused", answer(refuse(attestFakeSha), refuse("no")), 1, "did not hold"},
		{"no verdict on the forgery", answer(base.Result{Exit: 2}, base.Result{}), 2, "no verdict"},
		{"no verdict on the honest retro", answer(refuse(attestFakeSha), base.Result{Exit: 2}), 2, "no verdict"},
		{"the forgery is skipped", answer(skip, base.Result{}), 2, "no verdict"},
		{"the honest retro is skipped", answer(refuse(attestFakeSha), skip), 2, "no verdict"},
	} {
		w, out, errs := attestFresh(w0)
		attestRetro(t, k.f)
		r := Attest(w, []string{"--sprint", "7"})
		if r.Exit != k.exit || attestHasLine(out.String()+errs.String()) != (k.exit == 0) || !strings.Contains(errs.String(), k.says) {
			t.Errorf("%s: %+v\n%s\n%s", k.label, r, out, errs)
		}
		if k.exit == 1 && (len(r.Findings) != 1 || r.Findings[0].Rule != AttestRule) {
			t.Errorf("%s: findings %+v", k.label, r.Findings)
		}
		if left := attestTree(t, tmp); len(left) != 1 {
			t.Errorf("%s: left %v", k.label, left)
		}
	}
}

// The seam's own way to the verb: it is called with the branch and the sprint once it is registered.
func TestAttestRetroEvidenceCallsTheVerb(t *testing.T) {
	w, _, _ := attestWorld(t)
	basetest.Stub(t, attestRetroVerb, func(_ base.World, args []string) base.Result {
		if fmt.Sprint(args) != "[b 9]" {
			t.Errorf("called with %q", args)
		}
		return base.Result{Exit: 1}
	})
	if r := AttestRetroEvidence(w, "b", "9"); r.Exit != 1 {
		t.Errorf("%+v", r)
	}
}

// A provenance check that has lost one of its rules prints no line and names the document that rule refuses;
// one with no schema gives no verdict. The rules are taken away in the schema, which is where they are kept.
func TestAttestNoLineWhenAProvenanceRuleIsGone(t *testing.T) {
	attestRetro(t, attestRetroHolds)
	w0, _, tmp := attestWorld(t)
	w0.Run = attestNoGit
	for _, k := range []struct {
		label, old, new string
		exit            int
		bad             string
	}{
		{"tool_use_id not required", "\"name\": \"tool_use_id\",\n      \"required\": true", "\"name\": \"tool_use_id\",\n      \"required\": false", 1, "a block with no tool_use_id"},
		{"any transcript citation", `"transcript_citation": "`, `"transcript_citation": ".*|`, 1, "a transcript cited by path alone"},
		{"the native review unknown", `"ai-dlc-adversary-review"`, `"some-other-review"`, 1, "an honest review"},
		{"the envelope renamed", " v1\"", " v9\"", 1, "a block with no tool_use_id"},
		{"no schema that parses", "{", "", 2, ""},
	} {
		w, out, errs := attestFresh(w0)
		p := w.Root + "/core/schemas/provenance-block.json"
		was := attestSchema(t)
		now := strings.ReplaceAll(was, k.old, k.new)
		if now == was {
			t.Errorf("%s: the schema does not hold %q", k.label, k.old)
			continue
		}
		attestWrite(t, w, p, now)
		r := Attest(w, []string{"--sprint", "7"})
		named := k.bad == ""
		for _, f := range r.Findings {
			named = named || f.Path == k.bad
		}
		if r.Exit != k.exit || attestHasLine(out.String()+errs.String()) || !named {
			t.Errorf("%s: %+v\n%s", k.label, r, errs)
		}
		if left := attestTree(t, tmp); len(left) != 1 {
			t.Errorf("%s: left %v", k.label, left)
		}
	}
}

// Every cell's judgement, both ways: the answer it must get, and each other answer.
func TestAttestJudge(t *testing.T) {
	yes := attestCell{Name: "x", Rule: "r", Text: "why"}
	among, no := yes, attestCell{Name: "x"}
	among.Among = true
	f := func(fs ...base.Finding) base.Result { return base.Result{Exit: 1, Findings: fs} }
	hit, other := base.Finding{Rule: "r", Text: "says why"}, base.Finding{Rule: "q", Text: "says why"}
	for _, k := range []struct {
		label    string
		c        attestCell
		r        base.Result
		held, ok bool
	}{
		{"refused by its rule", yes, f(hit), true, true},
		{"refused by its rule and another", yes, f(hit, other), false, true},
		{"the same where others may speak", among, f(other, hit), true, true},
		{"refused by another rule", among, f(other), false, true},
		{"its rule, other words", among, f(base.Finding{Rule: "r", Text: "x"}), false, true},
		{"refused with no finding", among, f(), false, true},
		{"accepted", yes, base.Result{}, false, true},
		{"accepted, with a finding that says why", yes, base.Result{Findings: []base.Finding{hit}}, false, true},
		{"no verdict", yes, base.Result{Exit: 2, Findings: []base.Finding{hit}}, false, false},
		{"skipped", no, base.Result{Status: "SKIP", Reason: "x"}, false, false},
		{"accepted as it must be", no, base.Result{}, true, true},
		{"refused where it must not", no, f(hit), false, true},
	} {
		why, ran := attestJudge(k.c, k.r)
		if (why == "") != k.held || ran != k.ok {
			t.Errorf("%s: %q, %v", k.label, why, ran)
		}
	}
}

func TestAttestLineIsReadBack(t *testing.T) {
	if l, err := attestLine(7, "0123456789abcdef", basetest.Start); err != nil || !strings.HasPrefix(l, "H2_ATTESTED v1 sprint=7 ") {
		t.Errorf("%q, %v", l, err)
	}
	if l, err := attestLine(7, "", basetest.Start); err == nil {
		t.Errorf("an empty digest gave %q", l)
	}
}

func TestAttestExpand(t *testing.T) {
	if s, err := attestExpand("a @X@ b", map[string]string{"X": "1"}); s != "a 1 b" || err != nil {
		t.Errorf("%q, %v", s, err)
	}
	if s, err := attestExpand("a @Y@ b", map[string]string{"X": "1"}); err == nil {
		t.Errorf("nothing fills Y: %q", s)
	}
}

// An edit that changes nothing, a git that fails and a directory that is not there stop the case.
func TestAttestCaseThatCannotBeSetUp(t *testing.T) {
	attestRetro(t, attestRetroHolds)
	seeds, _ := attestSeeds()
	if s, err := attestDocument(attestCell{File: "v7", Edit: [2]string{"no such line", "x"}}, seeds); err == nil {
		t.Errorf("an edit of nothing gave %q", s)
	}
	for label, set := range map[string]func(w *base.World, c *basetest.Control){
		"no directory for temporary files": func(w *base.World, c *basetest.Control) { c.SetEnv("TMPDIR", w.Root+"/none") },
		"a file in its place":              func(w *base.World, c *basetest.Control) { c.SetEnv("TMPDIR", w.Root+"/VERSION") },
		"git fails": func(w *base.World, c *basetest.Control) {
			run := w.Run
			w.Run = func(c base.Cmd) base.Out {
				if c.Argv[len(c.Argv)-1] == "transcript" {
					return base.Out{Exit: 1}
				}
				return run(c)
			}
		},
	} {
		w, c, tmp := attestWorld(t)
		set(&w, c)
		if r := Attest(w, []string{"--sprint", "7"}); r.Exit != 2 || attestHasLine(c.Stdout()+c.Stderr()) {
			t.Errorf("%s: %+v\n%s", label, r, c.Stdout())
		}
		if left := attestTree(t, tmp); len(left) != 1 {
			t.Errorf("%s: left %v", label, left)
		}
	}
}

// The directory goes when the process is ended in the middle, and nothing is written into it afterwards.
func TestAttestTempEnds(t *testing.T) {
	w, _, tmp := attestWorld(t)
	var last func(w base.World)
	w.AtExit = func(f func(w base.World)) { last = f }
	d, err := attestTempNew(w)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.put(w.FS, "a/b/c", "x"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(w.Root, d.dir+"/a/link"); err != nil {
		t.Fatal(err)
	}
	if n := len(attestTree(t, tmp)); n < 5 {
		t.Fatalf("%d entries before the end", n)
	}
	side := w
	side.Run = nil
	last(side)
	if d.put(w.FS, "a/b/d", "x") == nil || d.mkdir(w.FS, "z") == nil {
		t.Error("written after the end")
	}
	if left := attestTree(t, tmp); len(left) != 1 {
		t.Errorf("left %v", left)
	}
	if _, err := os.Stat(w.Root + "/VERSION"); err != nil {
		t.Errorf("a link was followed: %v", err)
	}
}

const attestTable = "| Check | Result | Evidence |\n|---|---|---|\n"

// Each log beside what verify must say. "@S" is the span at this digest, "@O" at another.
func TestAttestVerifyLogs(t *testing.T) {
	w0, _, _ := attestWorld(t)
	for _, k := range []struct {
		label, log string
		exit       int
		state      string
		line       string // the accepted line's number
	}{
		{"alone on its line", "# Log\n@S\n", 0, "PASS", "2"},
		{"in a passing row", attestTable + "| H2 | PASS | `@S` |\n", 0, "PASS", "3"},
		{"voided and given again", "@S\nVOID: @S\n@S\n", 0, "PASS", "3"},
		{"an empty log", "", 1, "NONE", ""},
		{"a log of other things", "# Log\nPASS\n", 1, "NONE", ""},
		{"another sprint's", "H2_ATTESTED v1 sprint=70 digest=@D\nH2_ATTESTED v1 sprint=8 digest=@D\n", 1, "NONE", ""},
		{"a changed digest", "@O\n", 1, "CHANGED", ""},
		{"quoted", "> @S\n", 1, "LOCATE", ""},
		{"in a sentence", "the line @S was pasted\n", 1, "LOCATE", ""},
		{"fenced", "```\n@S\n```\n", 1, "LOCATE", ""},
		{"commented", "<!--\n@S\n-->\n", 1, "LOCATE", ""},
		{"commented on its line", "<!-- @S -->\n", 1, "LOCATE", ""},
		{"indented", "    @S\n", 1, "LOCATE", ""},
		{"failed", "H2_ATTESTED v1 sprint=7 digest=@D mechanical=check-17-bypass:FAIL\n", 1, "LOCATE", ""},
		{"revoked", "@S\nREVOKED: @S\n", 1, "REVOKED", ""},
		{"revoked in words", "@S\nThe attestation above is void.\n", 1, "REVOKED", ""},
		{"a failing row", attestTable + "| H2 | FAIL | @S |\n", 1, "LOCATE", ""},
		{"a row with an empty result", attestTable + "| H2 | | @S |\n", 1, "LOCATE", ""},
		{"a row that passed in part", attestTable + "| H2 | PASS/FAIL | @S |\n", 1, "LOCATE", ""},
		{"a NUL before a refusal", "@S\x00 FAILED\n", 1, "LOCATE", ""},
	} {
		w, c, _ := attestFresh(w0)
		d := attestDigestOf(t, w)
		span := "H2_ATTESTED v1 sprint=7 digest=@D at=2030-01-02T03:04:05Z items=1,2,3 mechanical=check-17-bypass:PASS"
		log := strings.NewReplacer("@S", strings.ReplaceAll(span, "@D", d), "@O", strings.ReplaceAll(span, "@D", "0000000000000000"), "@D", d).Replace(k.log)
		attestWrite(t, w, "log.md", log)
		before := attestTree(t, w.Root)
		r := AttestVerify(w, []string{"--gate-log", "log.md", "--sprint", "7"})
		if r.Exit != k.exit || r.Values["state"] != k.state || r.Values["line"] != k.line {
			t.Errorf("%s: %+v", k.label, r)
		}
		out := c.String()
		if (k.exit == 0) != strings.HasPrefix(out, "PASS: ") || (k.exit == 1) != strings.HasPrefix(out, "RE-DRIVE: ") {
			t.Errorf("%s: printed %q", k.label, out)
		}
		if attestHasLine(out) != (k.exit == 0) {
			t.Errorf("%s: cites %q", k.label, out)
		}
		if !reflect.DeepEqual(before, attestTree(t, w.Root)) {
			t.Errorf("%s: verify wrote something", k.label)
		}
	}
}

// A header word counts in ASCII letters only: with the long s, which a caseless match takes for an s, the
// column is no result column, and the row does not count. Nor does it lend its citation.
func TestAttestVerifyHeaderLetters(t *testing.T) {
	w0, _, _ := attestWorld(t)
	head := "H2_ATTESTED v1 sprint=7 digest=" + attestDigestOf(t, w0)
	row := func(header, result, at string) string {
		return "| Check | " + header + " | E |\n|---|---|---|\n| H2 | " + result + " | " + head + at + " |\n"
	}
	for _, k := range []struct {
		label, log string
		exit       int
		span       string
	}{
		{"ASCII", row("ReSuLt", "PASS", ""), 0, head},
		{"Result with a long s", row("Re\u017fult", "PASS", ""), 1, ""},
		{"Status with a long s", row("\u017ftatu\u017f", "PASS", ""), 1, ""},
		{"beside a real result column", row("Result | \u017ftatus", "PASS | FAIL", ""), 1, ""},
		{"after an accepted line", head + " at=2030-01-01T00:00:00Z\n\n" + row("\u017ftatus", "PASS", " at=2031-01-01T00:00:00Z"), 0, head + " at=2030-01-01T00:00:00Z"},
	} {
		attestWrite(t, w0, "log.md", k.log)
		w, out, _ := attestFresh(w0)
		if r := AttestVerify(w, []string{"--sprint", "7", "--gate-log", "log.md"}); r.Exit != k.exit || r.Values["span"] != k.span {
			t.Errorf("%s: %+v\n%s", k.label, r, out)
		}
	}
}

// The citation is the accepted line's own span, not a later one the rules refuse and not the last in the file.
func TestAttestVerifyCitesTheAcceptedLine(t *testing.T) {
	w, c, _ := attestWorld(t)
	head := "H2_ATTESTED v1 sprint=7 digest=" + attestDigestOf(t, w)
	accepted := head + " at=2030-01-01T00:00:00Z items=1,2,3 mechanical=check-17-bypass:PASS"
	attestWrite(t, w, "log.md", "see "+head+" at=2029-01-01T00:00:00Z here\n"+accepted+"\nsee "+head+" at=2031-01-01T00:00:00Z here\n")
	r := AttestVerify(w, []string{"--sprint", "7", "--gate-log", "log.md"})
	if r.Exit != 0 || r.Values["span"] != accepted || r.Values["line"] != "2" || !strings.Contains(c.Stdout(), "\n"+accepted+"\n") || strings.Count(c.Stdout(), head) != 1 {
		t.Errorf("%+v\n%s", r, c.Stdout())
	}
}

// Where the log is looked for, in both layouts: the first place that has one is the one read.
func TestAttestVerifyPlaces(t *testing.T) {
	for _, opts := range [][]basetest.Option{nil, {basetest.Installed()}} {
		for i := range 3 {
			w, c, _ := attestWorld(t, opts...)
			places := attestLogPlaces(w)
			for j, name := range []string{"/implementation-artifacts/gate-log.md", "/planning-artifacts/gate-log.md", "/gate-log.md"} {
				if want := w.Root + "/" + record.OutputName + name; places[j] != want {
					t.Errorf("place %d is %s, want %s", j, places[j], want)
				}
			}
			line := "H2_ATTESTED v1 sprint=7 digest=" + attestDigestOf(t, w) + "\n"
			if r := AttestVerify(w, []string{"--sprint", "7"}); r.Exit != 1 || r.Values["gate_log"] != "" || !strings.Contains(c.Stdout(), "no gate log found") {
				t.Errorf("no log anywhere: %+v", r)
			}
			attestWrite(t, w, places[i], line)
			if r := AttestVerify(w, []string{"--sprint", "7"}); r.Exit != 0 || r.Values["gate_log"] != places[i] {
				t.Errorf("only at place %d: %+v", i, r)
			}
			if i > 0 {
				attestWrite(t, w, places[i-1], "nothing\n")
				if r := AttestVerify(w, []string{"--sprint", "7"}); r.Exit != 1 || r.Values["gate_log"] != places[i-1] {
					t.Errorf("an earlier place holds another log: %+v", r)
				}
			}
		}
	}
}

// A log that is there and cannot be read is exit 2: never a pass, and no later place is read in its stead.
func TestAttestVerifyUnreadable(t *testing.T) {
	for label, set := range map[string]func(t *testing.T, w *base.World, p string){
		"a directory": func(t *testing.T, w *base.World, p string) {
			if err := os.MkdirAll(p, 0o755); err != nil {
				t.Fatal(err)
			}
		},
		"a read that fails": func(t *testing.T, w *base.World, p string) {
			attestWrite(t, *w, p, "x\n")
			w.FS = attestBadRead{w.FS, p}
		},
		"a parent that is a file": func(t *testing.T, w *base.World, p string) { attestWrite(t, *w, filepath.Dir(p), "x\n") },
	} {
		for _, named := range []bool{false, true} {
			w, c, _ := attestWorld(t)
			places := attestLogPlaces(w)
			attestWrite(t, w, places[1], "H2_ATTESTED v1 sprint=7 digest="+attestDigestOf(t, w)+"\n")
			args := []string{"--sprint", "7"}
			if named {
				args = append(args, "--gate-log", places[0])
			}
			set(t, &w, places[0])
			if r := AttestVerify(w, args); r.Exit != 2 || c.Stdout() != "" || !strings.Contains(c.Stderr(), "cannot be read") {
				t.Errorf("%s, named %v: %+v %q", label, named, r, c.Stdout())
			}
		}
	}
	w, c, _ := attestWorld(t)
	if r := AttestVerify(w, []string{"--sprint", "7", "--gate-log", "none.md"}); r.Exit != 1 || !strings.Contains(c.Stdout(), "none.md") {
		t.Errorf("a named log that is not there: %+v", r)
	}
}

// What is no plain file is never opened: reading a pipe can wait for ever.
func TestAttestVerifyOpensOnlyAPlainFile(t *testing.T) {
	w, _, _ := attestWorld(t)
	attestWrite(t, w, "log.md", "H2_ATTESTED v1 sprint=7 digest="+attestDigestOf(t, w)+"\n")
	args := []string{"--sprint", "7", "--gate-log", "log.md"}
	if r := AttestVerify(w, args); r.Exit != 0 {
		t.Errorf("a plain file: %+v", r)
	}
	w.FS = attestPipe{w.FS}
	if r := AttestVerify(w, args); r.Exit != 2 {
		t.Errorf("a pipe: %+v", r)
	}
}

// attestPipe says that log.md is a pipe.
type attestPipe struct{ base.FS }

func (f attestPipe) Stat(p string) (base.Info, error) {
	st, err := f.FS.Stat(p)
	st.IsRegular = st.IsRegular && p != "log.md"
	return st, err
}

type attestBadRead struct {
	base.FS
	path string
}

func (f attestBadRead) ReadFile(p string) ([]byte, error) {
	if p == f.path {
		return nil, fs.ErrPermission
	}
	return f.FS.ReadFile(p)
}

func TestAttestSeedWrites(t *testing.T) {
	for kind, want := range map[string][2]string{
		"h1":       {"h1-depth-state.env", "H1_DEPTH=1\n"},
		"manifest": {"gate-context-implementation-sliced.md", "<!-- CHECK" + "_LOADED: 37 -->\n"},
	} {
		w, c, _ := attestWorld(t)
		w.Run = func(base.Cmd) base.Out { t.Error("a command was started"); return base.Out{Exit: 1} }
		if err := os.Mkdir(w.Root+"/empty", 0o755); err != nil {
			t.Fatal(err)
		}
		r := AttestSeed(w, []string{kind, "empty"})
		p := w.Root + "/empty/" + want[0]
		got, _ := os.ReadFile(p)
		if r.Exit != 0 || r.Values["files"] != p || !strings.Contains(string(got), want[1]) || attestPlaceholder.Match(got) || !strings.HasPrefix(c.Stdout(), p+"\n\nItem (") {
			t.Errorf("%s: %+v\n%s", kind, r, c.Stdout())
		}
		if n := len(attestTree(t, w.Root+"/empty")); n != 2 {
			t.Errorf("%s: %d entries written", kind, n-1)
		}
		before := attestTree(t, w.Root)
		if r := AttestSeed(w, []string{kind, "empty"}); r.Exit != 2 || !strings.Contains(c.Stderr(), "not empty") {
			t.Errorf("%s again: %+v", kind, r)
		}
		if !reflect.DeepEqual(before, attestTree(t, w.Root)) {
			t.Errorf("%s: a refusal wrote something", kind)
		}
	}
}

func TestAttestSeedRefuses(t *testing.T) {
	w, c, _ := attestWorld(t)
	attestWrite(t, w, "hidden/.x", "")
	if err := os.Mkdir(w.Root+"/empty", 0o755); err != nil {
		t.Fatal(err)
	}
	before := attestTree(t, w.Root)
	for _, args := range [][]string{{}, {"h1"}, {"h1", ""}, {"h1", "none"}, {"h1", "none/deeper"}, {"h1", "VERSION"}, {"h1", "hidden"},
		{"forgery", "empty"}, {"H1", "empty"}, {"", "empty"}, {"h1", "empty", "more"}, {"h1", "--force"}} {
		if r := AttestSeed(w, args); r.Exit != 2 {
			t.Errorf("%q: %+v", args, r)
		}
	}
	if !reflect.DeepEqual(before, attestTree(t, w.Root)) || c.Stdout() != "" {
		t.Errorf("a refusal wrote something: %q", c.Stdout())
	}
}

func TestAttestVerbsAreRegistered(t *testing.T) {
	names := " " + strings.Join(base.Names(), "\n ") + "\n"
	for _, v := range []string{AttestDigestVerb, AttestVerb, AttestVerifyVerb, AttestSeedVerb} {
		if !strings.Contains(names, " "+v+"\n") {
			t.Errorf("%s is not registered", v)
		}
	}
}
