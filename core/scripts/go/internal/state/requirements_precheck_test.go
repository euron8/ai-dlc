package state

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const (
	requirementsPrecheckTestPRD  = "planning-" + "artifacts/prd.md"
	requirementsPrecheckTestSlot = "planning-" + "artifacts/s9/locked-requirements.md"
	requirementsPrecheckTestLR   = "- LR-S9-1 the first\n"
)

// requirementsPrecheckFx is a project with a PRD and a slot that are clean.
type requirementsPrecheckFx struct {
	t *testing.T
	w base.World
	c *basetest.Control
}

func newRequirementsPrecheckFx(t *testing.T, opts ...basetest.Option) *requirementsPrecheckFx {
	t.Helper()
	w, c := basetest.World(t, opts...)
	x := &requirementsPrecheckFx{t, w, c}
	x.put(requirementsPrecheckTestPRD, requirementsPrecheckTestLR)
	x.put(requirementsPrecheckTestSlot, requirementsPrecheckTestLR)
	return x
}

func (x *requirementsPrecheckFx) put(rel, text string) string {
	x.t.Helper()
	p := record.OutputPath(x.w, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		x.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		x.t.Fatal(err)
	}
	return p
}

func (x *requirementsPrecheckFx) read(rel string) string {
	x.t.Helper()
	b, err := os.ReadFile(record.OutputPath(x.w, rel))
	if err != nil {
		x.t.Fatal(err)
	}
	return string(b)
}

// want runs a verb and holds it to its exit and its whole standard output. An exit 2 prints why, and no answer.
func (x *requirementsPrecheckFx) want(verb string, exit int, out string, args ...string) string {
	x.t.Helper()
	r := base.Call(x.w, verb, args...)
	if r.Exit != exit || string(r.Printed) != out || len(r.Findings) != 0 {
		x.t.Errorf("%s %q: exit %d, want %d\n got %q\nwant %q\nstderr %s", verb, args, r.Exit, exit, r.Printed, out, r.PrintedErr)
	}
	if (exit == 2) != (len(r.PrintedErr) > 0) && verb == RequirementsPrecheckVerb {
		x.t.Errorf("%s %q: exit %d with standard error %q", verb, args, r.Exit, r.PrintedErr)
	}
	return string(r.PrintedErr)
}

func (x *requirementsPrecheckFx) precheck(exit int, out string) string {
	x.t.Helper()
	return x.want(RequirementsPrecheckVerb, exit, out, "9")
}

const requirementsPrecheckOutput = record.OutputName + "/"

func requirementsPrecheckBlock(command, recorded string) string {
	return "```" + "derived\n$ " + command + "\n" + recorded + "\n```\n"
}

// Every class once through the verb, in both layouts, from a directory below the root (must-not 28, 33).
func TestRequirementsPrecheckEveryClass(t *testing.T) {
	for name, opts := range map[string][]basetest.Option{
		"distribution": {basetest.In("sub")}, "installed": {basetest.Installed(), basetest.In("sub")},
	} {
		t.Run(name, func(t *testing.T) {
			x := newRequirementsPrecheckFx(t, opts...)
			x.precheck(0, "PRECHECK clean\n")
			if err := os.WriteFile(filepath.Join(x.w.Root, "data.txt"), []byte("alpha\nbeta\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			cite := record.HistoryAnswersName + ":3"
			x.put(record.HistoryAnswersName, "# A\n\n## one\nyes\n")
			x.put(requirementsPrecheckTestPRD, strings.Join([]string{
				"- LR-S9-1 other D-4",     // 1
				"- **FR-S9-1** a (CAP-1)", // 2
				"- **FR-S9-2** a (CAP-2)", // 3
				cite + "00 and x.md:1",    // 4
				"- **D-4 pick**",          // 5
				"\"no\" (" + cite + ")",   // 6
				requirementsPrecheckBlock("grep -c alpha data.txt", "1"), // 7-10, 11 blank
			}, "\n"))
			x.put(requirementsPrecheckTestSlot, requirementsPrecheckTestLR+"operator said \"never\"\n"+requirementsPrecheckBlock("grep -c beta data.txt", "7"))
			x.put("specs/s9/a/SPEC.md", "- **CAP-1** x\n"+requirementsPrecheckBlock("grep -c alpha data.txt", "5"))
			prd, slot := requirementsPrecheckOutput+requirementsPrecheckTestPRD, requirementsPrecheckOutput+requirementsPrecheckTestSlot
			const stale = " derived fence records an output its command no longer produces\n"
			x.precheck(1, "PRECHECK FENCE "+requirementsPrecheckOutput+"specs/s9/a/SPEC.md:3"+stale+
				"PRECHECK FENCE "+slot+":4"+stale+
				"PRECHECK MIRROR "+prd+":1 LR-S9-1 differs from the slot's bullet\n"+
				"PRECHECK CAP "+prd+":3 cites CAP-2, which the SPEC does not declare\n"+
				"PRECHECK LOCATOR "+prd+":4 "+cite+"00 exceeds the file (4 lines)\n"+
				"PRECHECK QUOTE "+prd+":6 \"no\" is not in the "+record.HistoryAnswersName+" entry holding :3\n"+
				"PRECHECK ATTRIB "+slot+":2 \"never\" is attributed to the operator and is in neither "+record.HistoryAnswersName+" nor "+record.HistoryRequestsName+"\n"+
				"PRECHECK ANSWERED "+prd+":5 D-4 is named by LR-S9-1 ("+prd+":1) and its heading carries no ANSWERED\n")
		})
	}
}

// Must-not 34: a usage error does no work; a missing input is exit 2 and names it.
func TestRequirementsPrecheckRefusals(t *testing.T) {
	x := newRequirementsPrecheckFx(t)
	for _, verb := range []string{RequirementsPrecheckVerb, RequirementsMirrorLRVerb} {
		for _, args := range [][]string{nil, {""}, {"s9"}, {"9", "9"}, {"--help"}} {
			if e := x.want(verb, 2, "", args...); e != "usage: "+verb+" <N>\n" {
				t.Errorf("%s %q: %q", verb, args, e)
			}
		}
		if e := x.want(verb, 2, "", "8"); !strings.Contains(e, "/s8/") {
			t.Errorf("a missing slot is not named: %q", e)
		}
	}
	x.put(requirementsPrecheckTestPRD, requirementsPrecheckTestLR+"- **FR-S9-1\x00** a\n")
	for _, verb := range []string{RequirementsPrecheckVerb, RequirementsMirrorLRVerb} {
		if e := x.want(verb, 2, "", "9"); !strings.Contains(e, "prd.md holds a NUL byte") {
			t.Errorf("a NUL byte is not named: %q", e)
		}
	}
	if err := os.Remove(record.OutputPath(x.w, requirementsPrecheckTestPRD)); err != nil {
		t.Fatal(err)
	}
	for _, verb := range []string{RequirementsPrecheckVerb, RequirementsMirrorLRVerb} {
		if e := x.want(verb, 2, "", "9"); !strings.Contains(e, "prd.md") {
			t.Errorf("a missing PRD is not named: %q", e)
		}
	}
	if err := os.Mkdir(record.OutputPath(x.w, requirementsPrecheckTestPRD), 0o755); err != nil {
		t.Fatal(err)
	}
	x.precheck(2, "")
}

// Must-not 28: a history that is there and cannot be read, or is empty, leaves no verdict; one that is not
// there is no finding by itself.
func TestRequirementsPrecheckHistories(t *testing.T) {
	for _, name := range []string{record.HistoryAnswersName, record.HistoryRequestsName} {
		x := newRequirementsPrecheckFx(t)
		p := x.put(name, "")
		if e := x.precheck(2, ""); !strings.Contains(e, name) {
			t.Errorf("empty %s: %q", name, e)
		}
		x.put(requirementsPrecheckTestSlot, requirementsPrecheckTestLR+"operator said \"ship it\"\n")
		x.put(name, "## one\nabc\x00ship it\n")
		if e := x.precheck(2, ""); !strings.Contains(e, name+" holds a NUL byte") {
			t.Errorf("a NUL byte in %s: %q", name, e)
		}
		x.put(name, "## one\nabc ship it\n")
		x.precheck(0, "PRECHECK clean\n")
		if err := os.Remove(p); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(p, 0o755); err != nil {
			t.Fatal(err)
		}
		if e := x.precheck(2, ""); !strings.Contains(e, name) {
			t.Errorf("unreadable %s: %q", name, e)
		}
	}
	x := newRequirementsPrecheckFx(t)
	x.put(requirementsPrecheckTestSlot, requirementsPrecheckTestLR+"operator said \"go on\"\n")
	x.precheck(1, "PRECHECK ATTRIB "+requirementsPrecheckOutput+requirementsPrecheckTestSlot+":2 \"go on\" is attributed to the operator and is in neither "+
		record.HistoryAnswersName+" nor "+record.HistoryRequestsName+"\n")
	x.put(record.HistoryRequestsName, "## r\ngo\ton\n")
	x.precheck(0, "PRECHECK clean\n")
}

// Must-not 28: bytes that are not UTF-8 hide no finding, and a digit outside ASCII is no digit.
func TestRequirementsPrecheckBytes(t *testing.T) {
	const prd, slot, lr = requirementsPrecheckTestPRD, requirementsPrecheckTestSlot, requirementsPrecheckTestLR
	const answers, requests = record.HistoryAnswersName, record.HistoryRequestsName
	const prdAt, slotAt = "PRECHECK LOCATOR " + requirementsPrecheckOutput + prd, "PRECHECK QUOTE " + requirementsPrecheckOutput + slot
	for name, c := range map[string]struct {
		files map[string]string
		out   string
	}{
		"PRD":                {map[string]string{prd: lr + "\xff n.md:9\n"}, prdAt + ":2 n.md:9 exceeds the file (1 lines)\n"},
		"PRD, in the file":   {map[string]string{prd: lr + "\xff n.md:1\n"}, ""},
		"slot":               {map[string]string{slot: lr + "\xff\n" + answers + ":2 - \"nope\"\n", answers: "## one\nabc\n"}, slotAt + ":3 \"nope\" is not in the " + answers + " entry holding :2\n"},
		"slot, held":         {map[string]string{slot: lr + "\xff\n" + answers + ":2 - \"abc\"\n", answers: "## one\nabc\n"}, ""},
		"answers":            {map[string]string{slot: lr + answers + ":2 - \"nope\"\n", answers: "## one\nabc\xff\n"}, slotAt + ":2 \"nope\" is not in the " + answers + " entry holding :2\n"},
		"answers, held":      {map[string]string{slot: lr + answers + ":2 - \"abc\"\n", answers: "## one\nabc\xff\n"}, ""},
		"requests":           {map[string]string{slot: lr + "operator said \"nope\"\n", requests: "## r\ngo \xff\n"}, "PRECHECK ATTRIB " + requirementsPrecheckOutput + slot + ":2 \"nope\" is attributed to the operator and is in neither " + answers + " nor " + requests + "\n"},
		"requests, held":     {map[string]string{slot: lr + "operator said \"go\"\n", requests: "## r\ngo \xff\n"}, ""},
		"a locator digit":    {map[string]string{prd: lr + "n.md:\u0669\nn.md:\u00b2\nn.md:\uff19\n"}, ""},
		"after an ASCII one": {map[string]string{prd: lr + "n.md:9\u00b2\n"}, prdAt + ":2 n.md:9 exceeds the file (1 lines)\n"},
		"a cite digit":       {map[string]string{slot: lr + answers + ":\u0662 - \"nope\"\n" + answers + ":2\u00b2 - \"nope\"\n", answers: "## one\nabc\n"}, ""},
	} {
		x := newRequirementsPrecheckFx(t)
		if err := os.WriteFile(filepath.Join(x.w.Root, "n.md"), []byte("a\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		for rel, text := range c.files {
			x.put(rel, text)
		}
		t.Log(name)
		if c.out == "" {
			x.precheck(0, "PRECHECK clean\n")
		} else {
			x.precheck(1, c.out)
		}
	}
}

// Must-not 28: a derivation check that could not finish is no verdict, beside a stale fence too; each document
// gets the whole deadline.
func TestRequirementsPrecheckUnrun(t *testing.T) {
	x := newRequirementsPrecheckFx(t)
	real := x.w.Run
	var given []time.Duration
	x.w.Run = func(c base.Cmd) base.Out {
		given = append(given, c.Timeout)
		if strings.Contains(strings.Join(c.Argv, " "), "beta") {
			return base.Out{Err: base.ErrTimeout}
		}
		return real(c)
	}
	x.put(requirementsPrecheckTestSlot, requirementsPrecheckTestLR+requirementsPrecheckBlock("grep -c alpha nothing.txt", "3")+requirementsPrecheckBlock("grep -c beta nothing.txt", "3"))
	if e := x.precheck(2, ""); !strings.Contains(e, requirementsPrecheckTestSlot) {
		t.Errorf("the document is not named: %q", e)
	}
	if len(given) == 0 {
		t.Fatal("nothing was started")
	}
	for _, d := range given {
		if d != 120*time.Second {
			t.Errorf("a command was given %v", d)
		}
	}
}

// Must-not 33: the last SPEC of this sprint is the one read; none skips CAP; with a name whose place among
// several is not known there is no verdict.
func TestRequirementsPrecheckSpec(t *testing.T) {
	x := newRequirementsPrecheckFx(t)
	x.put(requirementsPrecheckTestPRD, requirementsPrecheckTestLR+"- **FR-S9-1** a (CAP-1)\n")
	x.put("specs/s9/SPEC.md", "not in a directory of its own\n")
	x.put("specs/s8/z/SPEC.md", "- **CAP-8** x\n")
	x.put("specs/s91/z/SPEC.md", "- **CAP-8** x\n")
	x.put("specs/s9/.hidden/SPEC.md", "- **CAP-8** x\n")
	x.put("specs/s9/zz/other.md", "CAP-8\n")
	x.precheck(0, "PRECHECK clean\n")
	missing := "PRECHECK CAP " + requirementsPrecheckOutput + requirementsPrecheckTestPRD + ":2 cites CAP-1, which the SPEC does not declare\n"
	x.put("specs/s9/a/SPEC.md", "- **CAP-1** x\n")
	x.precheck(0, "PRECHECK clean\n")
	x.put("specs/s9/b/SPEC.md", "- **CAP-2** x\n")
	x.precheck(1, missing)
	x.put("specs/s9/a/SPEC.md", "- **CAP-2** x\n")
	x.put("specs/s9/b/SPEC.md", "- **CAP-1** x\n")
	x.precheck(0, "PRECHECK clean\n")
	x.put("specs/s9/b-v2/SPEC.md", "- **CAP-2** x\n")
	x.put("specs/s9/b.x/SPEC.md", "- **CAP-2** x\n")
	x.precheck(0, "PRECHECK clean\n")
	x.put("specs/s9/b/SPEC.md", "- **CAP-1** x\n\x00")
	if why := x.precheck(2, ""); !strings.Contains(why, "specs/s9/b/SPEC.md holds a NUL byte") {
		t.Errorf("a NUL byte in the SPEC: %q", why)
	}
	x.want(RequirementsMirrorLRVerb, 0, "UNCHANGED\n", "9")
	x.put("specs/s9/b/SPEC.md", "- **CAP-1** x\n")
	x.put("specs/s9/c_d/SPEC.md", "- **CAP-2** x\n")
	if why := x.precheck(2, ""); !strings.Contains(why, "more than one SPEC") || !strings.Contains(why, "specs/s9/c_d/SPEC.md") {
		t.Errorf("refused with %q", why)
	}
}

// Must-not 29, 33: a cite is taken from the root, then from the output directory; one that names no file says
// nothing. Another sprint's bullets are no finding.
func TestRequirementsPrecheckPlaces(t *testing.T) {
	x := newRequirementsPrecheckFx(t)
	x.put("notes/n.md", "1\n2\n")
	x.put(requirementsPrecheckTestPRD, requirementsPrecheckTestLR+"notes/n.md:2 gone/n.md:9 notes/n.md/x.md:9\n")
	x.precheck(0, "PRECHECK clean\n")
	if err := os.MkdirAll(filepath.Join(x.w.Root, "notes"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(x.w.Root, "notes/n.md"), []byte("1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	x.precheck(1, "PRECHECK LOCATOR "+requirementsPrecheckOutput+requirementsPrecheckTestPRD+":2 notes/n.md:2 exceeds the file (1 lines)\n")
	// A cited file that cannot be looked at leaves no verdict; one that is a link to nothing is not there.
	loop := filepath.Join(x.w.Root, "loop.md")
	if err := os.Symlink("loop.md", loop); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"loop.md", strings.Repeat("n", 300) + ".md"} {
		x.put(requirementsPrecheckTestPRD, requirementsPrecheckTestLR+name+":9\n")
		if e := x.precheck(2, ""); !strings.Contains(e, name+", which the PRD cites, cannot be read") {
			t.Errorf("%.20s: %q", name, e)
		}
	}
	if err := os.Remove(loop); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("nowhere", loop); err != nil {
		t.Fatal(err)
	}
	x.put(requirementsPrecheckTestPRD, requirementsPrecheckTestLR+"loop.md:9\n")
	x.precheck(0, "PRECHECK clean\n")
	x.put(requirementsPrecheckTestPRD, "- LR-S8-1 theirs\n")
	x.precheck(0, "PRECHECK SKIP MIRROR the PRD carries no LR-S9 bullet\nPRECHECK clean\n")
}
