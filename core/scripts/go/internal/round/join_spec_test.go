package round

import (
	"fmt"
	"io/fs"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const (
	joinSpecTestKernel = record.OutputName + "/specs/s7/k"
	joinSpecTestOwn    = joinSpecTestKernel + "/" + record.JoinMemlogName
	joinSpecTestFM     = "---\nupdated: 1\n---\n"
	joinSpecTestDay    = "2029-12-31T00:00:00+02:00"
	joinSpecTestSince  = "2030-01-01T00:00:00Z"
	joinSpecTestUntil  = "2030-01-03T00:00:00Z"
)

// joinSpecTestTree is a repository with one sprint's memlog, a ledger, and the three ways the check is asked.
type joinSpecTestTree struct{ mergeReviewTestTree }

func joinSpecTestNew(t *testing.T, opts ...basetest.Option) joinSpecTestTree {
	w, _ := basetest.World(t, opts...)
	return joinSpecTestTree{mergeReviewTestTree{t, w}}
}

// joinSpecTestNewToChange is joinSpecTestNew for a test that then commits to the project.
func joinSpecTestNewToChange(t *testing.T, why basetest.WhyChange) joinSpecTestTree {
	w, _ := basetest.WorldToChange(t, why)
	return joinSpecTestTree{mergeReviewTestTree{t, w}}
}

// joinSpecMade is a project whose memlog, holding joinSpecTestRender, was committed on joinSpecTestDay, with an empty ledger.
var joinSpecMade = basetest.Prepare(func(m *basetest.Making) error {
	w := m.World
	for path, text := range map[string]string{w.Root + "/" + joinSpecTestOwn: joinSpecTestRender, record.ArtifactLedgerPath(w): ""} {
		if err := w.FS.Mkdir(path[:strings.LastIndexByte(path, '/')], 0o755); err != nil {
			return err
		}
		if err := w.FS.WriteFile(path, []byte(text), 0o644); err != nil {
			return err
		}
	}
	for _, args := range [][]string{{"add", "-f", "--", joinSpecTestOwn}, {"commit", "-q", "-m", "m", "--date=" + joinSpecTestDay, "--", joinSpecTestOwn}} {
		args = append([]string{"-c", "user.name=t", "-c", "user.email=t@localhost", "-c", "commit.gpgsign=false"}, args...)
		if out := mergeGitPlain(w, w.Root, args...); out.Err != nil || out.Exit != 0 {
			return fmt.Errorf("git %v: %v %s", args, out.Err, out.Stderr)
		}
	}
	return nil
})

// joinSpecTestCommitted is a scene in a copy of joinSpecMade.
func joinSpecTestCommitted(t *testing.T) joinSpecTestTree {
	t.Helper()
	w, _, _ := joinSpecMade.Copy(t)
	return joinSpecTestTree{mergeReviewTestTree{t, w}}
}

// joinSpecTestCommittedToChange is joinSpecTestCommitted for a test that then changes the repository with git.
func joinSpecTestCommittedToChange(t *testing.T, why basetest.WhyChange) joinSpecTestTree {
	t.Helper()
	w, _, _ := joinSpecMade.CopyToChange(t, why)
	return joinSpecTestTree{mergeReviewTestTree{t, w}}
}

func (r joinSpecTestTree) memlog(text string) { r.t.Helper(); r.write(joinSpecTestOwn, text) }

func (r joinSpecTestTree) commitMemlog(date string) {
	r.t.Helper()
	r.git("add", "-f", "--", joinSpecTestOwn)
	r.git("commit", "-q", "-m", "m", "--date="+date, "--", joinSpecTestOwn)
}

func (r joinSpecTestTree) ledger(text string) {
	r.t.Helper()
	r.write(strings.TrimPrefix(record.ArtifactLedgerPath(r.w), r.w.Root+"/"), text)
}

func (r joinSpecTestTree) row(ts, path, tool string) string {
	return string(record.ArtifactWriteEncode(record.ArtifactWrite{TS: ts, Path: path, AgentID: "a1", Tool: tool}))
}

func (r joinSpecTestTree) subject() joinSpecOut {
	return joinSpecCheck(r.w, joinSpecIn{Sprint: 7, Join: true, Stale: true, Write: true, Since: joinSpecTestSince,
		Until: joinSpecTestUntil, Paths: []string{joinSpecTestKernel + "/SPEC.md", joinSpecTestOwn}})
}

func (r joinSpecTestTree) lane(paths ...string) joinSpecOut {
	return joinSpecCheck(r.w, joinSpecIn{Sprint: 7, Join: true, Write: true, Since: joinSpecTestSince,
		Until: joinSpecTestUntil, Paths: paths})
}

func (r joinSpecTestTree) records(data ...string) joinSpecOut {
	in := joinSpecIn{Sprint: 7, Stale: true, Write: true}
	for i, d := range data {
		in.Records = append(in.Records, joinFile{Path: "rec" + string(rune('1'+i)), Data: []byte(d)})
	}
	return joinSpecCheck(r.w, in)
}

// want compares the answer, with the World's root written as R.
func (r joinSpecTestTree) want(what string, o joinSpecOut, state string, refused int, holds ...string) {
	r.t.Helper()
	all := strings.ReplaceAll(strings.Join(append(append([]string{}, o.Refusals...), o.Lines...), "\n"), r.w.Root+"/", "R/")
	if o.State != state || len(o.Refusals) != refused || o.Fault != "" || (len(holds) == 0 && all != "") {
		r.t.Errorf("%s: state %q refusals %d fault %q\n%s", what, o.State, len(o.Refusals), o.Fault, all)
	}
	for _, h := range holds {
		if !strings.Contains(all, h) {
			r.t.Errorf("%s: no %q in\n%s", what, h, all)
		}
	}
}

const joinSpecTestCite = "- edit: specs/s7/k/SPEC.md\n"

// The memlog's last commit is the floor: what it holds is never judged, and its author time bounds the writes.
func TestJoinSpecCheckFloor(t *testing.T) {
	basetest.Beside(t)
	r := joinSpecTestNewToChange(t, basetest.BetweenRuns)
	const a = "- (decision) a\n"
	r.memlog(joinSpecTestFM + a + joinSpecTestRender)
	r.ledger(r.row("2030-01-02T00:00:00Z", joinSpecTestOwn, "Edit"))

	r.want("never committed, no write", r.records("x"), "", 1, "R/"+joinSpecTestOwn+": 1 uncorrected Render line(s) since its last commit and only 0 Write row(s) of "+joinSpecTestKernel+"/SPEC.md since then")
	r.want("the same in the subject join", r.subject(), "deferred", 0, "rendered through its last decision (line 5)", "SPEC-RENDER: DEFERRED -- R/"+joinSpecTestOwn+": 1 uncorrected")
	r.want("the same in a lane join", r.lane(joinSpecTestOwn), "deferred", 0, "SPEC-RENDER: DEFERRED -- ")

	r.commitMemlog(joinSpecTestDay)
	r.want("committed", r.records("x", joinSpecTestCite), "ok", 0, "rendered through its last decision (line 5)", "0 uncorrected Render line(s) since its last commit (2029-12-30T22:00:00Z), 0 Write row(s) of SPEC.md since then; 1 write(s) of the memlog")

	r.memlog("---\nupdated: 2\nby: x\n---\n" + a + joinSpecTestRender + joinSpecTestRender)
	r.ledger(r.row("2029-12-30T21:59:59Z", joinSpecTestKernel+"/SPEC.md", "Write"))
	r.want("a new line, its write older than the commit", r.records("x"), "", 1, "1 uncorrected Render line(s) since its last commit (2029-12-30T22:00:00Z) and only 0")
	r.ledger(r.row("2029-12-30T22:00:00Z", joinSpecTestKernel+"/SPEC.md", "Write"))
	r.want("a new line and its write", r.records("x"), "skip", 0, "rec1 cites no specs/s7/ file, so it repaired no SPEC", "1 uncorrected", "1 Write row(s)")
	r.want("a lane join whose window wrote no memlog", r.lane(joinSpecTestOwn), "ok", 0, "0 write(s) of the memlog in this window")

	r.memlog(joinSpecTestFM + "- (decision) A\n" + joinSpecTestRender)
	r.want("the committed text was rewritten", r.records("x"), "skip", 0, "SKIP write -- R/"+joinSpecTestOwn+" does not extend its committed text (rewritten above its last commit)")
}

// A stale SPEC refuses only a record that repaired the SPEC; an unwritten render refuses any of the sprint's.
func TestJoinSpecCheckRecords(t *testing.T) {
	basetest.Beside(t)
	r := joinSpecTestNew(t)
	stale := joinSpecTestRender + "- (decision) b\n"
	r.memlog(stale)
	r.ledger(r.row("2030-01-02T00:00:00Z", joinSpecTestKernel+"/SPEC.md", "Write"))
	r.want("no citation", r.records("specs/s70/k", "specs/s7"), "skip", 0, "SPEC-RENDER: SKIP -- rec1 cites no specs/s7/ file", "1 uncorrected")
	r.want("a citation in the second", r.records("x", joinSpecTestCite), "", 1, "R/"+joinSpecTestOwn+":2: 1 (decision) entry(ies) after the last render (line 1), so SPEC.md does not carry them")
	r.want("the subject join", r.subject(), "deferred", 0, "SPEC-RENDER: DEFERRED -- R/"+joinSpecTestOwn+":2: 1 (decision)")
	r.ledger("")
	r.want("stale and unwritten", r.records(joinSpecTestCite), "", 2, "so SPEC.md does not carry them", "only 0 Write row(s)")
	r.want("unwritten, no citation", r.records("n/a"), "", 1, "only 0 Write row(s)")
}

func TestJoinSpecCheckSkips(t *testing.T) {
	basetest.Beside(t)
	r := joinSpecTestNew(t)
	r.want("no memlog", r.records(joinSpecTestCite), "skip", 0, "SPEC-RENDER: SKIP -- no R/"+record.OutputName+"/specs/s7/*/"+record.JoinMemlogName)
	r.want("no memlog, a join", r.subject(), "skip", 0, "SPEC-RENDER: SKIP -- R/"+joinSpecTestOwn+" does not exist")
	r.want("no memlog, a lane join", r.lane(joinSpecTestOwn), "", 0)
	none := joinSpecCheck(r.w, joinSpecIn{Stale: true, Write: true, Records: []joinFile{{Path: "rec1", Data: []byte("specs/s0/")}}})
	r.want("no sprint", none, "skip", 0, "SPEC-RENDER: SKIP -- no --sprint, so no spec memlog is named")

	r.memlog(joinSpecTestRender)
	ledger := strings.Replace(record.ArtifactLedgerPath(r.w), r.w.Root+"/", "R/", 1)
	r.want("no ledger", r.records("x"), "skip", 0, "SPEC-RENDER: SKIP write -- no write ledger at "+ledger+", so no Render line is joined to a SPEC.md Write")
	r.ledger("{\"kind\":\"artifact-write\"}\nhello\n")
	r.want("a ledger that is not JSON", r.records("x"), "skip", 0, "SPEC-RENDER: SKIP write -- the write ledger "+ledger+" does not parse as JSON lines")
	r.want("the same in a join", r.subject(), "skip", 0, "does not parse as JSON lines")
	r.ledger("5\n")
	r.want("a ledger with a value that is no object", r.records("x"), "", 1, "only 0 Write row(s)")

	r.want("the split gave the SPEC no part", joinSpecCheck(r.w, joinSpecIn{Sprint: 7, Join: true, Stale: true, Write: true, Paths: []string{"a.md"}}), "skip", 0, "SPEC-RENDER: SKIP -- the split gave the SPEC no part, so no SPEC was repaired in this join")
	r.want("a lane that wrote another sprint's", r.lane(strings.Replace(joinSpecTestOwn, "/s7/", "/s70/", 1)), "", 0)

	r.write(record.OutputName+"/specs/s7/z/"+record.JoinMemlogName, "x\n")
	r.want("two memlogs", r.records(joinSpecTestCite), "skip", 0, "SPEC-RENDER: SKIP -- 2 memlogs under R/"+record.OutputName+"/specs/s7/; the kernel is exactly one")
}

// The floor is read only from a repository whose top is the project root.
func TestJoinSpecCheckRepository(t *testing.T) {
	basetest.Beside(t)
	r := joinSpecTestNew(t, basetest.Installed(), basetest.In("sub"))
	r.memlog(joinSpecTestRender)
	r.ledger("")
	r.want("from a subdirectory", r.records("x"), "", 1, "1 uncorrected")
	basetest.EmptyAt(t, r.w, r.w.Root+"/"+record.OutputName)
	r.want("a repository of its own", r.records("x"), "skip", 0, "SPEC-RENDER: SKIP write -- R/"+joinSpecTestOwn+" is not in a repository whose top is the project root, so its last commit (the floor) cannot be read")
}

// joinSpecTestFS refuses to read one file.
type joinSpecTestFS struct {
	base.FS
	path string
}

func (f joinSpecTestFS) ReadFile(p string) ([]byte, error) {
	if p == f.path {
		return nil, fs.ErrPermission
	}
	return f.FS.ReadFile(p)
}

func TestJoinSpecCheckUnreadable(t *testing.T) {
	r := joinSpecTestNew(t)
	r.memlog(joinSpecTestRender)
	r.ledger("")
	at := r.w.Root + "/" + joinSpecTestOwn
	r.w.FS = joinSpecTestFS{r.w.FS, at}
	for _, c := range []struct {
		o    joinSpecOut
		want string
	}{
		{r.subject(), at + ": the memlog could not be read; no render verdict"},
		{r.lane(joinSpecTestOwn), at + ": the memlog could not be read; no render-write verdict"},
	} {
		if c.o.Fault != c.want || c.o.State != "" || len(c.o.Lines) != 0 {
			t.Errorf("%+v", c.o)
		}
	}
}

// Every git the check starts reads the repository its directory is in, whatever repository was inherited.
func TestJoinSpecCheckInheritedRepository(t *testing.T) {
	basetest.Beside(t)
	r := joinSpecTestCommitted(t)
	run, n := r.w.Run, 0
	r.w.Run = func(c base.Cmd) base.Out {
		n++
		if !strings.Contains(" "+strings.Join(c.Unset, " ")+" ", " GIT_DIR ") {
			t.Errorf("%q keeps an inherited GIT_DIR", c.Argv)
		}
		return run(c)
	}
	r.want("committed", r.records("x"), "skip", 0, "0 uncorrected")
	if n != 3 {
		t.Errorf("%d gits started, want 3", n)
	}
}
