package checks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

func adoptDecl(floor string) string {
	return record.AdoptFileHeader + "\nadopted_from_sprint: " + floor + "\ndeclared_at_sha: abc1234\nrationale: because\n"
}

func adoptPutDecl(t *testing.T, w base.World, text string) {
	t.Helper()
	mutatePut(t, record.AdoptFilePath(w), text, 0o644)
}

func adoptPutRetro(t *testing.T, w base.World, dir string) {
	t.Helper()
	mutatePut(t, filepath.Join(w.Root, "docs", "retro", dir, "retro"+".md"), "retro\n", 0o644)
}

func TestAdoptFileParse(t *testing.T) {
	cases := []struct {
		name, text string
		kind       string // "" reads whole
		floor      string
	}{
		{"whole", adoptDecl("300"), "", "300"},
		{"carriage returns", strings.ReplaceAll(adoptDecl("300"), "\n", "\r\n"), "", "300"},
		{"blanks around the value", record.AdoptFileHeader + "\nadopted_from_sprint:\t 7 \t\ndeclared_at_sha: a\nrationale: b\n", "", "7"},
		{"the first of two floors", record.AdoptFileHeader + "\nadopted_from_sprint: 5\nadopted_from_sprint: 9\ndeclared_at_sha: a\nrationale: b\n", "", "5"},
		{"the header anywhere", "adopted_from_sprint: 5\ndeclared_at_sha: a\nrationale: b\nx " + record.AdoptFileHeader + " y\n", "", "5"},
		{"no header", "adopted_from_sprint: 5\ndeclared_at_sha: a\nrationale: b\n", "header", ""},
		{"a header of another version", strings.Replace(adoptDecl("5"), "v1", "v2", 1), "header", ""},
		{"a header in other letters", strings.Replace(adoptDecl("5"), "SPEC_ADOPTION", "spec_adoption", 1), "header", ""},
		{"no floor", record.AdoptFileHeader + "\ndeclared_at_sha: a\nrationale: b\n", "floor", ""},
		{"a floor that is no number", adoptDecl("s300"), "floor", ""},
		{"a signed floor", adoptDecl("+300"), "floor", ""},
		{"a floor with a wide blank after it", adoptDecl("300\u00a0"), "floor", ""},
		{"a floor in wide digits", adoptDecl("\uff13"), "floor", ""},
		{"an indented floor", record.AdoptFileHeader + "\n adopted_from_sprint: 5\ndeclared_at_sha: a\nrationale: b\n", "floor", ""},
		{"a floor key in capitals", record.AdoptFileHeader + "\nAdopted_From_Sprint: 5\ndeclared_at_sha: a\nrationale: b\n", "floor", ""},
		{"a floor too long to be a sprint", adoptDecl("1234567890123456789"), "floor", ""},
		{"no sha", record.AdoptFileHeader + "\nadopted_from_sprint: 5\nrationale: b\n", "fields", ""},
		{"an empty rationale", record.AdoptFileHeader + "\nadopted_from_sprint: 5\ndeclared_at_sha: a\nrationale:  \t\n", "fields", ""},
		{"a rationale of wide blanks", record.AdoptFileHeader + "\nadopted_from_sprint: 5\ndeclared_at_sha: a\nrationale: \u00a0\u3000\u2003\n", "fields", ""},
		{"a sha of a wide blank", record.AdoptFileHeader + "\nadopted_from_sprint: 5\ndeclared_at_sha: \u00a0\nrationale: b\n", "fields", ""},
		{"a wide blank inside a rationale", record.AdoptFileHeader + "\nadopted_from_sprint: 5\ndeclared_at_sha: a\nrationale: b\u00a0c\n", "", "5"},
		{"a rationale in other letters", record.AdoptFileHeader + "\nadopted_from_sprint: 5\ndeclared_at_sha: a\nrationale: \u00e9\n", "", "5"},
		{"a rationale of a NUL byte", record.AdoptFileHeader + "\nadopted_from_sprint: 5\ndeclared_at_sha: a\nrationale: \x00\n", "text", ""},
		{"a sha of a NUL byte", record.AdoptFileHeader + "\nadopted_from_sprint: 5\ndeclared_at_sha: \x00\nrationale: b\n", "text", ""},
		{"a byte that is not text in the rationale", record.AdoptFileHeader + "\nadopted_from_sprint: 5\ndeclared_at_sha: a\nrationale: a\xffb\n", "text", ""},
		{"a byte that is not text before the fields", "\xff\n" + adoptDecl("5"), "text", ""},
	}
	for _, c := range cases {
		f, problem := record.AdoptFileParse([]byte(c.text))
		kind := ""
		if problem != nil {
			kind = problem.Kind
		}
		if kind != c.kind || c.kind == "" && f.Floor != c.floor {
			t.Errorf("%s: problem %q floor %q, want %q %q", c.name, kind, f.Floor, c.kind, c.floor)
		}
	}
	back, problem := record.AdoptFileParse(record.AdoptFileFormat(record.AdoptFile{Floor: "12", Sha: "abc", Rationale: "why so"}))
	if problem != nil || back.Floor != "12" || back.Sha != "abc" || back.Rationale != "why so" {
		t.Errorf("a written declaration read back: %+v %v", back, problem)
	}
}

func TestAdoptNumbers(t *testing.T) {
	for s, want := range map[string]bool{"0": true, "08": true, "300": true, "123456789012345678": true, "": false, "1234567890123456789": false,
		"-1": false, "3 ": false, " 3": false, "3a": false, "\u0663": false} {
		if got := record.AdoptFileNumber(s); got != want {
			t.Errorf("%q a sprint number: %v, want %v", s, got, want)
		}
	}
	cmp := []struct {
		a, b string
		want int
	}{{"8", "9", -1}, {"08", "9", -1}, {"09", "8", 1}, {"010", "9", 1}, {"10", "9", 1}, {"9", "10", -1}, {"007", "7", 0}, {"0", "00", 0}, {"100", "99", 1}}
	for _, c := range cmp {
		if got := record.AdoptFileCompare(c.a, c.b); got != c.want {
			t.Errorf("%s against %s: %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestAdoptVerdictAndRefusals(t *testing.T) {
	f := record.AdoptFile{Floor: "300", Sha: "abc"}
	for sprint, want := range map[string]string{"299": AdoptPreAdoption, "300": AdoptInForce, "301": AdoptInForce, "0300": AdoptInForce, "0299": AdoptPreAdoption, "08": AdoptPreAdoption, "1000": AdoptInForce} {
		if got := AdoptVerdict(f, sprint); got != want {
			t.Errorf("sprint %s under floor 300: %s, want %s", sprint, got, want)
		}
	}
	if got := AdoptVerdictLine(f, "299"); got != "SKIPPED-PRE-ADOPTION s299 < s300 (spec layer not in force until s300, declared abc)" {
		t.Errorf("line: %s", got)
	}
	if got := AdoptVerdictLine(f, "300"); got != "IN-FORCE s300 >= s300 (declared abc)" {
		t.Errorf("line: %s", got)
	}
	prev := &record.AdoptFile{Floor: "300"}
	cases := []struct {
		name            string
		sprint, current string
		prev            *record.AdoptFile
		retros          []string
		refused         string // "" may be declared; otherwise what the refusal holds
	}{
		{"first declaration", "300", "", nil, nil, ""},
		{"two ahead", "302", "300", nil, nil, ""},
		{"three ahead", "303", "300", nil, nil, "more than 2 sprints out"},
		{"two ahead of a sprint with a leading zero", "10", "08", nil, nil, ""},
		{"three ahead of a sprint with a leading zero", "11", "08", nil, nil, "Declare s08, s9 or s10."},
		{"behind the current sprint", "1", "300", nil, nil, ""},
		{"lower than the floor", "299", "", prev, nil, "only moves forward"},
		{"the same floor", "300", "", prev, []string{"300"}, ""},
		{"higher, no retro", "301", "", prev, nil, ""},
		{"higher, a retro below the floor", "301", "", prev, []string{"299"}, ""},
		{"higher, a retro at the floor", "301", "", prev, []string{"299", "300"}, "s300/retro"},
		{"higher, a retro past the floor", "301", "", prev, []string{"305"}, "s305/retro"},
		{"the same floor written otherwise, with a retro", "0300", "", prev, []string{"300"}, "already been in force"},
		{"higher, a retro whose number is very long", "301", "", prev, []string{"1000000000000000000"}, "s1000000000000000000/retro"},
		{"too far ahead is said before the floor", "400", "300", prev, nil, "more than 2 sprints out"},
	}
	for _, c := range cases {
		got := AdoptDeclareRefusal(c.sprint, c.current, c.prev, c.retros)
		if c.refused == "" && got != "" || c.refused != "" && !strings.Contains(got, c.refused) {
			t.Errorf("%s: %q, want one holding %q", c.name, got, c.refused)
		}
	}
	for name, want := range map[string]string{"s300": "300", "s08": "08", "ss3": "", "300": "300", "sx": "", "s": "", "S300": "", "s300a": "",
		"s1000000000000000000": "1000000000000000000", "s123456789012345678901234567890": "123456789012345678901234567890", "s\u0663": ""} {
		got, ok := AdoptRetroSprint(name)
		if ok != (want != "") || ok && got != want {
			t.Errorf("retro directory %q: %q %v", name, got, ok)
		}
	}
}

func TestAdoptVerdictRun(t *testing.T) {
	for _, layout := range [][]basetest.Option{nil, {basetest.Installed()}} {
		cases := []struct {
			name, decl string // decl "" writes none
			sprint     string
			exit       int
			status     string
			state      string
			floor      string
		}{
			{"below the floor", adoptDecl("300"), "299", 0, "SKIP", AdoptPreAdoption, "300"},
			{"at the floor", adoptDecl("300"), "300", 0, "", AdoptInForce, "300"},
			{"past the floor", adoptDecl("300"), "302", 0, "", AdoptInForce, "300"},
			{"none", "", "300", 2, "", AdoptUndeclared, ""},
			{"empty", "\n", "300", 1, "", AdoptMalformed, ""},
			{"no rationale", record.AdoptFileHeader + "\nadopted_from_sprint: 300\ndeclared_at_sha: a\n", "300", 1, "", AdoptMalformed, ""},
		}
		for _, c := range cases {
			w, ctl := basetest.World(t, layout...)
			if c.decl != "" {
				adoptPutDecl(t, w, c.decl)
			}
			res := AdoptVerdictRun(w, []string{c.sprint})
			if res.Exit != c.exit || res.Status != c.status || res.Values["state"] != c.state || res.Values["floor"] != c.floor {
				t.Errorf("%s: exit %d status %q values %v\n%s", c.name, res.Exit, res.Status, res.Values, ctl.Stderr())
			}
			if c.status == "SKIP" && (res.Reason != "pre-adoption" || !strings.HasPrefix(ctl.Stdout(), "SKIPPED-PRE-ADOPTION s299 < s300 ")) {
				t.Errorf("%s: reason %q, printed %q", c.name, res.Reason, ctl.Stdout())
			}
			if c.state == AdoptInForce && !strings.HasPrefix(ctl.Stdout(), "IN-FORCE s") {
				t.Errorf("%s: printed %q", c.name, ctl.Stdout())
			}
			if c.exit != 0 && ctl.Stdout() != "" {
				t.Errorf("%s: printed %q on standard output", c.name, ctl.Stdout())
			}
		}
	}
	// Could not run: arguments, and a declaration that is there and cannot be read.
	for _, args := range [][]string{nil, {"x"}, {"300", "301"}, {"-1"}, {""}} {
		w, _ := basetest.World(t)
		adoptPutDecl(t, w, adoptDecl("300"))
		if res := AdoptVerdictRun(w, args); res.Exit != 2 || res.Values["state"] != "" {
			t.Errorf("arguments %q: exit %d values %v", args, res.Exit, res.Values)
		}
	}
	w, _ := basetest.World(t)
	if err := os.MkdirAll(record.AdoptFilePath(w), 0o755); err != nil {
		t.Fatal(err)
	}
	if res := AdoptVerdictRun(w, []string{"300"}); res.Exit != 2 || res.Values["state"] != "" {
		t.Errorf("a directory where the declaration belongs: exit %d values %v", res.Exit, res.Values)
	}
	if os.Getuid() != 0 {
		w, _ := basetest.World(t)
		adoptPutDecl(t, w, adoptDecl("300"))
		os.Chmod(record.AdoptFilePath(w), 0o000)
		if res := AdoptVerdictRun(w, []string{"299"}); res.Exit != 2 || res.Status != "" {
			t.Errorf("an unreadable declaration: exit %d status %q", res.Exit, res.Status)
		}
	}
	// A caller standing below the root is answered from the root's declaration.
	w, _ = basetest.World(t, basetest.In("deep/er"))
	adoptPutDecl(t, w, adoptDecl("300"))
	if res := AdoptVerdictRun(w, []string{"299"}); res.Status != "SKIP" {
		t.Errorf("from a subdirectory: exit %d status %q", res.Exit, res.Status)
	}
	a := AdoptState(w, "300")
	if a.State != AdoptInForce || a.File.Floor != "300" || a.Err != nil {
		t.Errorf("the state as data: %+v", a)
	}
}

func TestAdoptDeclare(t *testing.T) {
	w, ctl := basetest.World(t)
	res := AdoptDeclare(w, []string{"300", "current", "299"})
	if res.Exit != 0 {
		t.Fatalf("exit %d\n%s", res.Exit, ctl.Stderr())
	}
	f, problem, err := record.AdoptFileRead(w)
	if err != nil || problem != nil || f.Floor != "300" || f.Sha == "" || f.Rationale != AdoptRationale("300") {
		t.Fatalf("the declaration read back: %+v %v %v", f, problem, err)
	}
	head := base.Git(w, w.Root, "rev-parse", "--short", "HEAD")
	wantSha := "no-git"
	if head.Err == nil && head.Exit == 0 {
		wantSha = strings.TrimRight(string(head.Stdout), "\n")
	}
	if f.Sha != wantSha {
		t.Errorf("declared at %q, want %q", f.Sha, wantSha)
	}
	if !strings.Contains(ctl.Stdout(), "declared — spec layer in force from sprint 300") {
		t.Errorf("printed %q", ctl.Stdout())
	}
	dirLeft, _ := os.ReadDir(filepath.Dir(record.AdoptFilePath(w)))
	if len(dirLeft) != 1 {
		t.Errorf("%d files beside the declaration, want it alone", len(dirLeft))
	}
	before := mutateRead(t, record.AdoptFilePath(w))

	refused := func(name string, args []string, says string) {
		t.Helper()
		_, ctl := basetest.World(t)
		w2 := w
		w2.Stderr = &strings.Builder{}
		res := AdoptDeclare(w2, args)
		got := w2.Stderr.(*strings.Builder).String()
		if res.Exit != 1 || !strings.Contains(got, says) {
			t.Errorf("%s: exit %d\n%s", name, res.Exit, got)
		}
		if now := mutateRead(t, record.AdoptFilePath(w)); now != before {
			t.Errorf("%s: a refused declaration changed the file", name)
		}
		_ = ctl
	}
	refused("lower", []string{"299"}, "REFUSED — the floor is s300 and only moves forward")
	refused("too far ahead", []string{"303", "current", "300"}, "REFUSED — cannot declare adoption at s303 from s300")

	// Higher with no retro on file is written; with a retro at or past the floor it is refused.
	if res := AdoptDeclare(w, []string{"301"}); res.Exit != 0 {
		t.Fatalf("raising the floor: exit %d", res.Exit)
	}
	before = mutateRead(t, record.AdoptFilePath(w))
	adoptPutRetro(t, w, "s300")
	adoptPutRetro(t, w, "sx")
	if res := AdoptDeclare(w, []string{"302"}); res.Exit != 0 {
		t.Fatalf("a retro below the floor: exit %d", res.Exit)
	}
	before = mutateRead(t, record.AdoptFilePath(w))
	adoptPutRetro(t, w, "s302")
	refused("in force for a retro", []string{"303"}, "REFUSED — the floor s302 has already been in force")
	if res := AdoptDeclare(w, []string{"302"}); res.Exit != 0 {
		t.Errorf("the same floor again: exit %d", res.Exit)
	}

	// A declaration in place that does not read is not written over.
	adoptPutDecl(t, w, "adopted_from_sprint: 1\n")
	before = mutateRead(t, record.AdoptFilePath(w))
	refused("malformed in place", []string{"400"}, "fix or delete it before declaring")
	refused("malformed in place, and too far ahead", []string{"303", "current", "300"}, "REFUSED — cannot declare adoption at s303 from s300")

	for _, args := range [][]string{nil, {"x"}, {"300", "current"}, {"300", "now", "299"}, {"300", "current", ""}, {"300", "current", "x"}, {"300", "current", "1", "2"}} {
		w, _ := basetest.World(t)
		if res := AdoptDeclare(w, args); res.Exit != 2 {
			t.Errorf("arguments %q: exit %d", args, res.Exit)
		}
		if _, err := os.Lstat(record.AdoptFilePath(w)); err == nil {
			t.Errorf("arguments %q: a declaration was written", args)
		}
	}
}

func TestAdoptDeclareUnderAHooksGit(t *testing.T) {
	w, _ := basetest.World(t)
	head := gitCommit(t, w.Root, "2026-01-01T00:00:00Z")
	other, _ := basetest.World(t)
	gitCommit(t, other.Root, "2026-01-02T00:00:00Z")
	gitAway(t, &w, other.Root)
	if res := AdoptDeclare(w, []string{"5"}); res.Exit != 0 {
		t.Fatalf("exit %d", res.Exit)
	}
	if f, _, _ := record.AdoptFileRead(w); f.Sha == "" || !strings.HasPrefix(head, f.Sha) {
		t.Errorf("declared at %q, want the tree's own %q", f.Sha, head)
	}
}

func TestAdoptReport(t *testing.T) {
	for name, decl := range map[string]string{"none": "", "malformed": "x\n", "whole": adoptDecl("300")} {
		w, ctl := basetest.World(t)
		if decl != "" {
			adoptPutDecl(t, w, decl)
		}
		if res := AdoptReport(w, nil); res.Exit != 0 || ctl.Stdout() == "" {
			t.Errorf("%s: exit %d, printed %q", name, res.Exit, ctl.Stdout())
		}
		want := map[string]string{"none": "UNDECLARED", "malformed": "MALFORMED", "whole": "adopted from sprint 300 (declared abc1234)"}[name]
		if !strings.Contains(ctl.Stdout(), want) {
			t.Errorf("%s: printed %q", name, ctl.Stdout())
		}
	}
	w, ctl := basetest.World(t)
	adoptPutDecl(t, w, adoptDecl("300"))
	if os.Getuid() != 0 {
		os.Chmod(record.AdoptFilePath(w), 0)
		if res := AdoptReport(w, nil); res.Exit != 0 || !strings.Contains(ctl.Stdout(), "could not be read") {
			t.Errorf("unreadable: exit %d %q", res.Exit, ctl.Stdout())
		}
	}
	if res := AdoptReport(w, []string{"x"}); res.Exit != 2 {
		t.Errorf("an argument: exit %d", res.Exit)
	}
}

// What `declare` could not read or write is Exit 2, and the declaration in place keeps its bytes.
func TestAdoptDeclareWhatCannotBeRead(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("no directory refuses its owner")
	}
	for _, c := range []struct {
		name string
		shut func(w base.World) string // the path closed for the run; "" closes nothing
		mode os.FileMode
		exit int
		says string
	}{
		{"nothing closed", func(base.World) string { return "" }, 0, 0, ""},
		{"the declaration", record.AdoptFilePath, 0, 2, "the declaration in place could not be read"},
		{"the retro directory", func(w base.World) string { return filepath.Join(w.Root, "docs", "retro") }, 0, 2, "the retros on file could not be listed"},
		{"the declaration's directory, for writing", func(w base.World) string { return filepath.Dir(record.AdoptFilePath(w)) }, 0o555, 2, "the declaration could not be written"},
	} {
		w, ctl := basetest.World(t)
		adoptPutDecl(t, w, adoptDecl("300"))
		adoptPutRetro(t, w, "s299")
		if p := c.shut(w); p != "" {
			st, err := os.Stat(p)
			if err != nil {
				t.Fatal(err)
			}
			was := st.Mode().Perm()
			t.Cleanup(func() { os.Chmod(p, was) })
			if err := os.Chmod(p, c.mode); err != nil {
				t.Fatal(err)
			}
		}
		res := AdoptDeclare(w, []string{"301"})
		if res.Exit != c.exit || !strings.Contains(ctl.Stderr(), c.says) {
			t.Errorf("%s: exit %d\n%s", c.name, res.Exit, ctl.Stderr())
		}
		os.Chmod(filepath.Dir(record.AdoptFilePath(w)), 0o755)
		os.Chmod(record.AdoptFilePath(w), 0o644)
		if kept := mutateRead(t, record.AdoptFilePath(w)) == adoptDecl("300"); kept != (c.exit != 0) {
			t.Errorf("%s: the declaration in place kept its bytes: %v", c.name, kept)
		}
	}
}

func TestAdoptProblemLineNamesWhatIsMissing(t *testing.T) {
	for _, c := range []struct {
		p    record.AdoptFileProblem
		says string
	}{
		{record.AdoptFileProblem{Kind: "floor"}, "(found '<none>')"},
		{record.AdoptFileProblem{Kind: "floor", Found: "s3"}, "(found 's3')"},
		{record.AdoptFileProblem{Kind: "text"}, "is not UTF-8 text, or holds a NUL byte"},
		{record.AdoptFileProblem{Kind: "fields", Sha: "abc"}, "(sha='abc' rationale='<none>')"},
	} {
		if got := AdoptProblemLine(c.p); !strings.Contains(got, c.says) {
			t.Errorf("%+v: %q, want %q", c.p, got, c.says)
		}
	}
}
