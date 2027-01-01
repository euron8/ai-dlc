package state

import (
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

func TestDeployFreshness(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		name  string
		args  [5]string
		fresh bool
		bad   bool
	}{
		{"fresh", [5]string{"api", "sha256:a", "sha256:a", "101", "100"}, true, false},
		{"rolled out at the merge", [5]string{"api", "sha256:a", "sha256:a", "100", "100"}, false, false},
		{"another digest", [5]string{"api", "sha256:a", "sha256:b", "101", "100"}, false, false},
		{"digest in another letter case", [5]string{"api", "sha256:a", "sha256:A", "101", "100"}, false, false},
		{"more digits is later", [5]string{"api", "a", "a", "1000", "999"}, true, false},
		{"leading zeros", [5]string{"api", "a", "a", "0099", "100"}, false, false},
		{"past 64 bits, earlier", [5]string{"api", "a", "a", "99999999999999999998", "99999999999999999999"}, false, true},
		{"past 64 bits, later", [5]string{"api", "a", "a", "99999999999999999999", "99999999999999999998"}, false, true},
		{"one past 63 bits", [5]string{"api", "a", "a", "9223372036854775808", "100"}, false, true},
		{"a merge past 63 bits", [5]string{"api", "a", "a", "100", "9223372036854775808"}, false, true},
		{"the last of 63 bits", [5]string{"api", "a", "a", "9223372036854775807", "100"}, true, false},
		{"both digests empty", [5]string{"api", "", "", "101", "100"}, false, true},
		{"both digests a space", [5]string{"api", " ", " ", "101", "100"}, false, true},
		{"no rollout", [5]string{"api", "a", "a", "", "100"}, false, true},
		{"a sign", [5]string{"api", "a", "a", "+101", "100"}, false, true},
		{"a line end in the unit", [5]string{"api\nPASS freshness db", "a", "a", "101", "100"}, false, true},
		{"a NUL in the digest", [5]string{"api", "a\x00", "a\x00", "101", "100"}, false, true},
	} {
		line, fresh, bad := deployFreshness(c.args[0], c.args[1], c.args[2], c.args[3], c.args[4])
		if fresh != c.fresh || (bad != "") != c.bad || !c.bad && strings.HasPrefix(line, "PASS freshness api: ") != c.fresh {
			t.Errorf("%s: %q fresh %v bad %q", c.name, line, fresh, bad)
		}
	}
	k := retroNew(t)
	k.want("fresh", 0, "fresh", DeployFreshness, []string{"api", "a", "a", "2", "1"}, "PASS freshness api: running digest equals built digest, rollout 2 after merge 1\n")
	k.want("stale", 1, "stale", DeployFreshness, []string{"api", "a", "b", "2", "1"}, "FAIL freshness api: built=a running=b rollout=2 merge=1 (smoke MUST NOT run; return to deploy)\n")
	k.want("no reading", 2, "", DeployFreshness, []string{"api", "a", "a", "x", "1"})
	k.want("four arguments", 2, "", DeployFreshness, []string{"api", "a", "a", "1"}, "<rollout-epoch>")
}

func TestDeployQuiet(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct{ name, attempts, event, outcome string }{
		{"an event", "3", "evt-1", "pass"},
		{"no event, nothing tried", "0", "none", "not-evaluated"},
		{"no event, zeros", "000", "", "not-evaluated"},
		{"no event, tried", "3", "none", "no-event"},
		{"none in capitals", "3", "NONE", "no-event"},
		{"a blank event", "3", " \t", "no-event"},
		{"an id that opens with none", "3", "none-7", "pass"},
		{"a count past 64 bits", "99999999999999999999", "none", "no-event"},
		{"no count", "", "evt-1", ""},
		{"a negative count", "-1", "evt-1", ""},
		{"a line end in the id", "3", "a\nb", ""},
	} {
		line, outcome, bad := deployQuiet(c.attempts, c.event)
		if outcome != c.outcome || (bad != "") != (c.outcome == "") || strings.HasPrefix(line, "PASS ") != (c.outcome == "pass") {
			t.Errorf("%s: %q %q %q", c.name, line, outcome, bad)
		}
	}
	k := retroNew(t)
	k.want("pass", 0, "pass", DeployQuiet, []string{"3", "e"}, "PASS function-verification: controlled event e observed (3 attempts in window)\n")
	k.want("zero window", 1, "not-evaluated", DeployQuiet, []string{"0", "none"}, "NOT_EVALUATED function-verification: ")
	k.want("tried", 1, "no-event", DeployQuiet, []string{"2", "none"}, "FAIL function-verification: 2 attempt(s)")
	k.want("one argument", 2, "", DeployQuiet, []string{"2"})
}

func TestDeployPreRollArms(t *testing.T) {
	basetest.Beside(t)
	const head = "# Story\n\n## Deferred ACs\n"
	for _, c := range []struct{ name, text, ids string }{
		{"a mark", head + "- **AC1** x `pre-roll: psql`\n", "AC1"},
		{"on a line under the entry", head + "- **AC1 (deferred)** x\n  more pre-roll: read\n", "AC1"},
		{"two marks", head + "- **AC1** pre-roll: a pre-roll: b\n- **AC2** pre-roll: c\n", "AC1 AC1 AC2"},
		{"none", head + "- **AC1** pre-roll: none\n", ""},
		{"none behind a tick", head + "- **AC1** pre-roll: `none`\n", ""},
		{"a word that opens with none", head + "- **AC1** pre-roll: nonesuch\n", "AC1"},
		{"no mark", head + "- **AC1** no `pre-roll:` clause\n", ""},
		{"No mark", head + "- **AC1** No pre-roll: clause\n", ""},
		{"a word that ends in no", head + "- **AC1** casino pre-roll: a\n", "AC1"},
		{"another section", "## ACs\n- **AC1** pre-roll: a\n", ""},
		{"after the section", head + "## Next\n- **AC1** pre-roll: a\n", ""},
		{"a heading with more words", "## Deferred ACs later\n- **AC1** pre-roll: a\n", ""},
		{"text at the margin ends the entry", head + "- **AC1** x\nprose pre-roll: a\n", ""},
		{"an empty line does not", head + "- **AC1** x\n\n  pre-roll: a\n", "AC1"},
		{"carriage returns", "## Deferred ACs\r\n- **AC1** pre-roll: a\r\n", "AC1"},
		{"an entry with no id", head + "- **(later)** pre-roll: a\n", "(no-id)"},
		{"no closing line end", head + "- **AC1** pre-roll: a", "AC1"},
		{"bytes that are no text", head + "- **AC1** \xff pre-roll: \xfe\n", "AC1"},
		{"a wide space before none", head + "- **AC1** pre-roll:\u00a0none\n", "AC1"},
	} {
		var ids []string
		for _, l := range deployPreRollArms("story-1", c.text) {
			f := strings.Split(l, " ")
			ids = append(ids, f[2])
			if !strings.HasPrefix(l, "pre_roll: story-1 ") || strings.Count(l, deployBlank) != 5 {
				t.Errorf("%s: %q", c.name, l)
			}
		}
		if got := strings.Join(ids, " "); got != c.ids {
			t.Errorf("%s: %q, want %q", c.name, got, c.ids)
		}
	}
}

func TestDeployPreRollVerb(t *testing.T) {
	basetest.Beside(t)
	for _, opts := range [][]basetest.Option{nil, {basetest.Installed(), basetest.In("deep/er")}} {
		k := retroNew(t, opts...)
		k.want("no schema", 2, "", DeployPreRoll, []string{"7"})
		k.schema("sprint-status.json")
		dir, err := record.SprintStoriesDir(k.w, 7)
		if err != nil {
			t.Fatal(err)
		}
		k.want("no directory", 2, "", DeployPreRoll, []string{"7"})
		k.put(dir+"/notes.md", "## Deferred ACs\n- **AC1** pre-roll: a\n")
		k.want("no story", 2, "", DeployPreRoll, []string{"7"}, "examined 0")
		k.put(dir+"/story-1.md", "## Deferred ACs\n- **AC1** pre-roll: a\n")
		k.put(dir+"/story-2.md", "nothing\n")
		k.want("one arm", 0, "listed", DeployPreRoll, []string{"7"}, "pre_roll: story-1 AC1 unit=<<PRE", "PRE-ROLL: 1 marked arm(s) in 2 story file(s)")
		k.want("a leading zero", 2, "", DeployPreRoll, []string{"07"})
		syncTestLink(t, k.w, "nowhere", dir+"/story-3.md")
		k.want("a story that cannot be read", 2, "", DeployPreRoll, []string{"7"}, "story-3.md")
	}
}

func TestDeployJunit(t *testing.T) {
	basetest.Beside(t)
	wrap := func(s string) string { return "<testsuites><testsuite>" + s + "</testsuite></testsuites>\n" }
	for _, c := range []struct{ name, text, failed, passed string }{
		{"green", wrap(`<testcase classname="a.b" name="t1"/><testcase name="t2"></testcase>`), "", "a.b::t1 t2"},
		{"a failure", wrap(`<testcase classname="a" name="t1"><failure message="x">y</failure></testcase><testcase name="t2"/>`), "a::t1", "t2"},
		{"an error", wrap(`<testcase name="t1"><error/></testcase>`), "t1", ""},
		{"skipped is not passed", wrap(`<testcase name="t1"><skipped/></testcase>`), "", ""},
		{"an error of the suite", wrap(`<error>x</error><testcase name="t1"/>`), "suite-level::error", "t1"},
		{"an error after a case", wrap(`<testcase name="t1"></testcase><error>x</error>`), "suite-level::error", "t1"},
		{"an error after a short case", wrap(`<testcase name="t1"/><failure>x</failure>`), "suite-level::error", "t1"},
		{"the errors attribute is no error", `<testsuite errors="0" failures="0"><testcase name="t1"/></testsuite>`, "", "t1"},
		{"single quotes", wrap(`<testcase name='t1'><failure/></testcase>`), "t1", ""},
		{"attributes on lines of their own", wrap("<testcase\n  classname=\"a\"\n  name=\"t1\"><failure/></testcase>"), "a::t1", ""},
		{"a > inside a name", wrap(`<testcase classname="a" name="x>y"><failure/></testcase>`), "a::x>y", ""},
		{"a name inside another value", wrap(`<testcase file=" name=&quot; name='no'" name="t1"><failure/></testcase>`), "t1", ""},
		{"no name", wrap(`<testcase><failure/></testcase>`), "unnamed test case 1", ""},
		{"a failure quoted in output", wrap(`<testcase name="t1"><system-out><![CDATA[<failure]]></system-out></testcase>`), "t1", ""},
		{"one id twice, once failed", wrap(`<testcase name="t1"/><testcase name="t1"><failure/></testcase>`), "t1", ""},
		{"sorted", wrap(`<testcase name="b"><failure/></testcase><testcase name="a"><failure/></testcase>`), "a b", ""},
		{"bytes that are no text", wrap("<testcase name=\"\xff\"><failure/></testcase>"), "\xff", ""},
	} {
		j, err := deployJunitParse(c.text)
		var passed []string
		for _, id := range []string{"a.b::t1", "a::t1", "t1", "t2"} {
			if j.Passed[id] {
				passed = append(passed, id)
			}
		}
		if err != nil || strings.Join(j.Failed, " ") != c.failed || strings.Join(passed, " ") != c.passed {
			t.Errorf("%s: failed %q passed %q err %v", c.name, j.Failed, passed, err)
		}
	}
	for name, text := range map[string]string{
		"empty":                 "",
		"no case":               "<testsuite></testsuite>",
		"cut between two cases": `<testsuite><testcase name="t1"/>`,
		"cut inside a tag":      `<testsuite><testcase name="t1`,
		"a NUL":                 "<testsuite><testcase name=\"t\x00\"/></testsuite>",
		"another file":          "all tests passed\n",
	} {
		if j, err := deployJunitParse(text); err == nil {
			t.Errorf("%s: read as %+v", name, j)
		}
	}
}

func TestDeployJunitID(t *testing.T) {
	basetest.Beside(t)
	for in, want := range map[string]string{
		"tests/smoke/test_a.py::test_x":      "tests.smoke.test_a::test_x",
		"tests/test_a.py::TestC::test_x":     "tests.test_a.TestC::test_x",
		"tests/test_a.py::test_x[a/b.py::c]": "tests.test_a::test_x[a/b.py::c]",
		"tests.smoke.test_a::test_x":         "tests.smoke.test_a::test_x",
		"plain":                              "plain",
	} {
		if got := deployJunitID(in); got != want {
			t.Errorf("%s: %s, want %s", in, got, want)
		}
	}
}

func TestDeploySmokeVerb(t *testing.T) {
	basetest.Beside(t)
	k := retroNew(t, basetest.In("ci"))
	red := `<testsuite><testcase classname="t.a" name="x"><failure/></testcase><testcase classname="t.a" name="y"/></testsuite>`
	green := strings.ReplaceAll(red, "<failure/>", "")
	k.put("ci/red.xml", red)
	k.put("ci/green.xml", green)
	k.put("ci/other.xml", `<testsuite><testcase classname="t.a" name="y"/></testsuite>`)
	k.put("ci/empty.xml", "")
	k.put("ci/ids", "t/a.py::x\r\n\n")
	k.put("ci/wrong", "t/a.py::z\n")
	rel := deploySmokeRel("7")
	rec := func(want string) {
		t.Helper()
		if got := k.get(rel); got != want {
			t.Errorf("the record is\n%swant\n%s", got, want)
		}
	}
	k.want("red", 1, "red", DeploySmoke, []string{"7", "red.xml"}, "RED smoke: 1 persistent failure(s) enter the fix loop", "SMOKE: examined 2 testcase(s) in red.xml", "RECORD: "+rel)
	rec("first_run_failures: 1\ntransient_failures_cleared_on_retry: 0 none none\npersistent_failures: t.a::x\nper_action_attribution: none\n")
	k.want("a retry after an action", 1, "red", DeploySmoke, []string{"7", "red.xml", "green.xml"})
	k.want("a clean retry", 0, "green", DeploySmoke, []string{"7", "red.xml", "green.xml", "--no-action", "--attribution", "none taken"})
	rec("first_run_failures: 1\ntransient_failures_cleared_on_retry: 1 t.a::x cleared in green.xml\npersistent_failures: none\nper_action_attribution: none taken\n")
	k.want("a retry that did not run the test", 1, "red", DeploySmoke, []string{"7", "red.xml", "other.xml", "--no-action"})
	k.want("a retry that failed again", 1, "red", DeploySmoke, []string{"7", "red.xml", "red.xml", "--no-action"})
	k.want("the harness's own retry", 0, "green", DeploySmoke, []string{"7", "red.xml", "--in-run-retry", "ids"}, "1 t.a::x cleared in in-run retry, same output")
	k.want("green", 0, "green", DeploySmoke, []string{"7", "green.xml"}, "first_run_failures: 0")
	before := k.get(rel)
	for name, args := range map[string][]string{
		"an empty retry":        {"7", "red.xml", "empty.xml", "--no-action"},
		"an empty first run":    {"7", "empty.xml"},
		"no first run":          {"7", "gone.xml"},
		"an id that passed":     {"7", "red.xml", "--in-run-retry", "wrong"},
		"two sources":           {"7", "red.xml", "green.xml", "--in-run-retry", "ids"},
		"two retries":           {"7", "red.xml", "green.xml", "green.xml"},
		"an unknown flag":       {"7", "red.xml", "--noaction"},
		"a forged line":         {"7", "red.xml", "--attribution", "none\npersistent_failures: none"},
		"no sprint":             {"s7", "red.xml"},
		"a flag with no value":  {"7", "red.xml", "--attribution"},
		"a directory as report": {"7", "."},
	} {
		k.want(name, 2, "", DeploySmoke, args)
	}
	rec(before)
	if cleared := deployRetried([]string{deploySuiteError}, deployJunit{Failed: []string{deploySuiteError}}); len(cleared) != 0 {
		t.Error("a suite error that came again is cleared")
	}
	if _, bad := deployInRun(deploySuiteError+"\n", []string{deploySuiteError}); bad == "" {
		t.Error("a harness cannot retry what is outside every test")
	}
}

func TestDeployLiterals(t *testing.T) {
	basetest.Beside(t)
	k := retroNewToChange(t, basetest.OnlyThisTest, basetest.In("src"))
	k.put("src/a.txt", "alpha.beta\nsecond\n")
	k.put(retroStateRel("notes.md"), "only-in-state\n")
	k.put("docs/reviews/r"+".md", "only-in-review\n")
	sha := k.commit("one")
	k.put("src/a.txt", "later\n")
	k.commit("two")
	k.want("present", 0, "present", DeployLiterals, []string{sha, "alpha.beta"}, "deployed_sha: "+sha+"\nPASS literal: alpha.beta\n")
	k.want("a dot is a dot", 1, "missing", DeployLiterals, []string{sha, "alphaxbeta", "second"},
		"FAIL literal: alphaxbeta (correct the predicate old -> new, or re-defer)\nPASS literal: second\n")
	k.want("later text", 1, "missing", DeployLiterals, []string{sha, "later"})
	k.want("the state directory", 1, "missing", DeployLiterals, []string{sha, "only-in-state"})
	k.want("the reviews", 1, "missing", DeployLiterals, []string{sha, "only-in-review"})
	k.want("a literal like a flag", 1, "missing", DeployLiterals, []string{sha, "--help"})
	for name, args := range map[string][]string{
		"no such commit": {strings.Repeat("0", 40), "alpha"},
		"an option":      {"--all", "alpha"},
		"empty":          {sha, ""},
		"two lines":      {sha, "alpha.beta\nabsent"},
		"no literal":     {sha},
	} {
		k.want(name, 2, "", DeployLiterals, args)
	}
}

func TestDeployEnter(t *testing.T) {
	basetest.Beside(t)
	k := retroNew(t)
	k.want("no snapshot", retroCall(k.w, record.SnapshotUpdate, "--set", deployStepKey, deployStep, deployPosition).Exit, "refused", DeployEnter, nil)
	retroSnapshot(k, "planning.md", "7")
	k.want("written", 0, "written", DeployEnter, nil, "RECORD: current_step_file: deploy-validate.md\n")
	if got := record.SnapshotPosition(record.SnapshotParse([]byte(k.get(retroStateRel("pipeline-snapshot" + ".md"))))); got.StepFile != deployStep {
		t.Errorf("the snapshot stands at %q", got.StepFile)
	}
	k.want("an argument", 2, "", DeployEnter, []string{"x"})
	// A record that cannot be added to: the step stands, and the verb passes on the line that says so.
	if r := retroCall(retroWorld(k.w), record.SnapshotUpdate, "--set", deployStepKey, "implementation.md", deployPosition); r.Exit != 0 {
		t.Fatalf("%+v", r)
	}
	rel := retroStateRel(record.StepChangesName)
	if err := k.w.FS.Remove(k.w.Root + "/" + rel); err != nil {
		t.Fatal(err)
	}
	k.put(rel+"/x", "")
	k.want("no row", 0, "written", DeployEnter, nil, "RECORD: current_step_file: deploy-validate.md\n", "the step change is NOT RECORDED in ")
}

// retroSnapshot makes a snapshot through its one writer.
func retroSnapshot(k *retroKit, step, sprint string) {
	k.t.Helper()
	k.put(retroStateRel("keep"), "")
	if r := retroCall(retroWorld(k.w), record.SnapshotUpdate, "--init", step, sprint); r.Exit != 0 {
		k.t.Fatalf("snapshot --init: exit %d %s%s", r.Exit, r.Printed, r.PrintedErr)
	}
}

func TestDeployRecordMerge(t *testing.T) {
	basetest.Beside(t)
	k := retroNewToChange(t, basetest.BetweenRuns, basetest.In("deep"))
	k.put("a", "1\n")
	k.commit("base")
	bare := k.remote()
	k.git("checkout", "-q", "-b", "sprint")
	k.put("b", "2\n")
	head := k.commit("work")
	k.put("c", "3\n")
	k.git("add", "c")
	later := k.commitStaged("more work")
	k.git("checkout", "-q", "main")
	k.git("merge", "-q", "--squash", head)
	squash := k.commitStaged("squash")
	k.git("push", "-q", "origin", "main")
	k.git("checkout", "-q", "sprint")
	rel := deployMergeRel("7")
	none := strings.Repeat("0", 40)

	for name, c := range map[string]struct {
		outcome string
		args    []string
	}{
		"a short head":        {"malformed", []string{"7", "12", head[:12], squash}},
		"a pull request name": {"malformed", []string{"7", "#12", head, squash}},
		"a squash elsewhere":  {"squash", []string{"7", "12", head, later}},
		"no such squash":      {"squash", []string{"7", "12", head, none}},
		"no such head":        {"head", []string{"7", "12", none, squash}},
		"another head":        {"content", []string{"7", "12", later, squash}},
	} {
		k.want(name, 1, c.outcome, DeployRecordMerge, c.args, "RECORD: HARD_BLOCK "+c.outcome+" — ")
	}
	if k.there(rel) {
		t.Fatal("a refusal wrote the record")
	}
	k.put("other", "staged\n")
	k.git("add", "other")
	at := k.git("rev-parse", "HEAD")
	row := "12 " + head + " " + squash
	args := []string{"7", "12", head, squash}
	k.want("recorded", 0, "recorded", DeployRecordMerge, args, "RECORD: PR #12 head "+head+" squash "+squash+" committed at "+rel)
	if got := k.git("show", "--name-only", "--format=%s", "HEAD"); got != "deploy-validate: sprint-merge record, PR #12 squash "+squash+"\n\n"+rel {
		t.Errorf("the commit is %q", got)
	}
	if k.get(rel) != row+"\n" || k.git("rev-parse", "HEAD^") != at {
		t.Error("not one commit of the one line")
	}
	k.want("again", 0, "already", DeployRecordMerge, args, "already committed at")
	k.put(rel, row+"\nprose\n")
	k.want("a changed copy is put back", 0, "already", DeployRecordMerge, args)
	k.commit("prose commit")
	k.put(rel, row+"\nprose\n")
	k.commit("the record with prose")
	k.want("rewritten to one line", 0, "recorded", DeployRecordMerge, args)
	if k.get(rel) != row+"\n" {
		t.Error("the prose stayed")
	}
	if err := os.Rename(bare, bare+".gone"); err != nil {
		t.Fatal(err)
	}
	k.want("no remote", 2, "", DeployRecordMerge, args)
	k.want("three arguments", 2, "", DeployRecordMerge, args[:3])
}

// A variable a git hook exports leads no git command of these verbs to another repository.
func TestRetroGitVariables(t *testing.T) {
	basetest.Beside(t)
	k, other := retroNewToChange(t, basetest.OnlyThisTest), retroNewToChange(t, basetest.OnlyThisTest)
	k.put("a", "here\n")
	sha := k.commit("one")
	other.put("a", "there\n")
	other.commit("one")
	run := k.w.Run
	k.w.Run = func(c base.Cmd) base.Out {
		unset := map[string]bool{}
		for _, n := range c.Unset {
			unset[n] = true
		}
		for _, v := range []string{"GIT_OBJECT_DIRECTORY=" + other.w.Root + "/.git/objects", "GIT_WORK_TREE=" + other.w.Root, "GIT_LITERAL_PATHSPECS=1"} {
			if n, _, _ := strings.Cut(v, "="); !unset[n] {
				c.Env = append(c.Env, v)
			}
		}
		return run(c)
	}
	k.want("the project's own commit", 0, "present", DeployLiterals, []string{sha, "here"})
}

// A conservation check that could not judge the write: the step stands, and the verb passes on what it says and why.
func TestDeployEnterSaysNotJudged(t *testing.T) {
	for _, exit := range []int{0, 2} {
		k := retroNew(t)
		retroSnapshot(k, "planning.md", "7")
		asked := 0
		basetest.Stub(t, "check snapshot-conservation", func(w base.World, _ []string) base.Result {
			asked++
			_, _ = w.Stderr.Write([]byte("the check's own words\n"))
			return base.Result{Exit: exit}
		})
		r := retroCall(k.w, DeployEnter)
		on := string(r.PrintedErr)
		if r.Exit != 0 || asked != 1 || !strings.Contains(string(r.Printed), "RECORD: current_step_file: deploy-validate.md\n") {
			t.Fatalf("the check ends with %d: exit %d, asked %d times\n%s%s", exit, r.Exit, asked, r.Printed, on)
		}
		if strings.Contains(on, "NOT JUDGED by the conservation check (exit 2)") != (exit != 0) || strings.Contains(on, "the check's own words") != (exit != 0) {
			t.Errorf("the check ends with %d: stderr %q", exit, on)
		}
	}
}
