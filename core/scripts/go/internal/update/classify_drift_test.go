package update

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// long is a line the absorption count takes.
func classifyLong(n int) string { return fmt.Sprintf("a line of the project's, number %03d\n", n) }

func classifyMany(from, to int) (out string) {
	for n := from; n < to; n++ {
		out += classifyLong(n)
	}
	return out
}

// classifyDriftCases is one file for each answer: its text in the four releases, "-" for none, and the
// project's. "" repeats the text before it.
var classifyDriftCases = []struct {
	core                     string
	past, from, self, theirs string
	ours                     string
	want                     string // "" for no row
	shell                    string // where the shell says something softer
}{
	{core: "steps/same.md", from: "a\n", theirs: "b\n", ours: "a\n"},
	{core: "steps/gone.md", from: "a\n", ours: "-"},
	{core: "steps/at-theirs.md", from: "a\n", theirs: "b\n", ours: "b\n", want: ClassifyCoreAtTheirs},
	{core: "steps/at-self.md", from: "a\n", self: "s\n", theirs: "b\n", ours: "s\n", want: ClassifyCoreAtSelf},
	{core: "steps/filled.md", from: "a\nrun {deploy_command} now\nb\n", ours: "a\nrun make now\nb\n", want: ClassifyCoreSubstituted},
	{core: "steps/filled-and-added.md", from: "a\nrun {deploy_command} now\nb\n", ours: "a\nrun make now\nmine\nb\n", want: ClassifyCoreSubstituted},
	{core: "steps/filled-and-edited.md", from: "a\nrun {deploy_command} now\nkeep\nb\n", ours: "a\nrun make now\nmine\nb\n", want: ClassifyCoreDrifted, shell: ClassifyCoreSubstituted},
	{core: "steps/filled-and-elsewhere.md", from: "a\nrun {deploy_command} now\nb\nc\n", ours: "a\nrun make now\nb\nmine\n", want: ClassifyCoreDrifted},
	{core: "steps/no-newline.md", from: "a\nb\n", ours: "a\nb", want: ClassifyCoreDrifted},
	{core: "steps/dashes.md", from: "a\n-- x\n++ y\nb\n", ours: "a\n< z\nb\n", want: ClassifyCoreDrifted},
	{core: "../../team-roles/dev.md", from: "# Dev\n## Ownership\nx\ny\n## Responsibilities\nz\n", ours: "# Dev\n## Ownership\nsrc/\nlib/\napp/\n## Responsibilities\nz\n", want: ClassifyCoreSubstituted},
	{core: "../../team-roles/qa.md", from: "# QA\n## Ownership\nx\n## Responsibilities\nz\n", ours: "# QA\n## Ownership\nsrc/\n## Responsibilities\nmine\n", want: ClassifyCoreDrifted},
	{core: "steps/absorbed.md", from: "a\n", theirs: "a\n" + classifyMany(0, 4), ours: "a\n" + classifyMany(0, 6), want: ClassifyCoreAbsorbed},
	{core: "steps/absorbed-two.md", from: "a\n", theirs: "a\n" + classifyMany(0, 2), ours: "a\n" + classifyMany(0, 6), want: ClassifyCoreDrifted},
	{core: "steps/absorbed-under-a-tenth.md", from: "a\n", theirs: "a\n" + classifyMany(0, 3), ours: "a\n" + classifyMany(0, 31), want: ClassifyCoreDrifted},
	{core: "steps/absorbed-short.md", from: "a\n", theirs: "a\nb\nc\nd\ne\n", ours: "a\nb\nc\nd\ne\nf\n", want: ClassifyCoreDrifted},
	{core: "steps/behind.md", past: classifyMany(0, 9), from: classifyMany(20, 29), ours: classifyMany(0, 9) + "mine\n", want: ClassifyCoreBehind},
	{core: "steps/behind-exactly.md", past: "old\n", from: "new\nmore\n", ours: "old\n", want: ClassifyCoreBehind},
	{core: "steps/not-nearer.md", past: "old\n", from: "new\n", ours: "mine\n", want: ClassifyCoreDrifted},
	{core: "steps/theirs-drops-it.md", from: "a\n", theirs: "-", ours: "mine\n", want: ClassifyCoreDrifted},
	{core: "../../hooks/ai-dlc-carried.sh", from: "a\n", theirs: "b\n", ours: "mine\n", want: ClassifyCoreCarried},
	{core: "../../hooks/ai-dlc-carried-behind.sh", past: classifyMany(0, 9), from: classifyMany(20, 29), theirs: classifyMany(30, 39), ours: classifyMany(0, 9) + "mine\n", want: ClassifyCoreBehind},
	{core: "../../hooks/ai-dlc-still.sh", from: "a\n", ours: "mine\n", want: ClassifyCoreDrifted},
	{core: "../../hooks/ai-dlc-carried-part.sh", from: "a\n", theirs: "a\n" + classifyMany(0, 4), ours: "a\n" + classifyMany(0, 6), want: ClassifyCoreCarried},
	{core: "../../hooks/ai-dlc-carried-whole.sh", from: "a\n", theirs: "a\nz\n" + classifyMany(0, 4), ours: "a\n" + classifyMany(0, 4), want: ClassifyCoreAbsorbed},
	{core: "../../hooks/not-machinery.sh", from: "a\n", theirs: "b\n", ours: "mine\n", want: ClassifyCoreDrifted},
	{core: "../../hooks/ai-dlc-carried-nul.sh", from: "a\nb\n", theirs: "b\n", ours: "a\nmi\x00ne\n", want: ClassifyCoreDrifted},
	{core: "../../hooks/ai-dlc-carried-nul-base.sh", from: "a\nb\x00\n", theirs: "b\n", ours: "a\nmine\n", want: ClassifyCoreDrifted},
	// Last in byte order: in a UTF-8 locale the shell stops at it, exit 2.
	{core: "../../team-roles/z-latin.md", from: "a\nrun {deploy_command}\n", ours: "a\nrun mak\xe9\n", want: ClassifyCoreDrifted, shell: ClassifyCoreSubstituted},
	{core: "steps/cr.md", from: "a\nb\n", ours: "a\r\nb\r\n", want: ClassifyCoreDrifted},
	{core: "steps/cr-token.md", from: "a\nrun {deploy_command}\n", ours: "a\nrun make\r\n", want: ClassifyCoreSubstituted},
	{core: "steps/mark.md", from: "a\nb\n", ours: "\ufeffa\nb\n", want: ClassifyCoreDrifted},
	{core: "steps/wide-token.md", from: "a\nrun {deploy\u00a0command}\n", ours: "a\nrun make\n", want: ClassifyCoreDrifted},
	{core: "steps/wide-absorbed.md", from: "a\n", theirs: "a\n" + classifyMany(0, 4), ours: "a\n\u00a0" + strings.ReplaceAll(classifyMany(0, 4), "\n", "\n\u3000") + "\n", want: ClassifyCoreDrifted},
	{core: "steps/control.md", from: "a\nb\n", ours: "a\nb\x01\n", want: ClassifyCoreDrifted},
	{core: "steps/emptied.md", from: "a\nb\n", ours: "=", want: ClassifyCoreDrifted},
	{core: "steps/link.md", from: "a\n", ours: "link:mine\n", want: ClassifyCoreDrifted},
	{core: "steps/link-same.md", from: "a\n", ours: "link:a\n"},
	{core: "steps/link-none.md", from: "a\n", ours: "link:"},
	{core: "steps/dir.md", from: "a\n", ours: "dir:"},
	{core: "steps/behind-dropped.md", past: "old\n", from: "new\nmore\n", theirs: "-", ours: "old\n", want: ClassifyCoreBehind},
	{core: "../../rules/not-scanned.md", from: "a\n", ours: "mine\n"},
	{core: "templates/not-scanned.txt", from: "a\n", ours: "mine\n"},
}

// classifyDriftLay lays the project's file of one case, and what it leads to.
func classifyDriftLay(t *testing.T, root, core, ours string) {
	t.Helper()
	rel, _ := base.MapToInstalled(core)
	full := filepath.Join(root, rel)
	to, link := strings.CutPrefix(ours, "link:")
	switch {
	case ours == "-":
	case ours == "=":
		put(t, root, rel, "")
	case ours == "dir:":
		must(t, os.MkdirAll(full, 0o755))
	case link:
		must(t, os.MkdirAll(filepath.Dir(full), 0o755))
		if to != "" {
			put(t, root, "elsewhere/"+filepath.Base(rel), to)
		}
		must(t, os.Symlink(filepath.Join(root, "elsewhere", filepath.Base(rel)), full))
	default:
		put(t, root, rel, ours)
	}
}

func classifyDriftWorld(t *testing.T) (w base.World, r ClassifyRefs, want, shell []string) {
	t.Helper()
	dw, _ := basetest.WorldToChange(t, basetest.OnlyThisTest)
	w, _ = basetest.World(t, basetest.Installed())
	for i, at := range []string{"past", "base", "self", "theirs"} {
		for _, c := range classifyDriftCases {
			core := filepath.Join("core/skills/ai-dlc", c.core)
			text := [4]string{c.past, c.from, c.self, c.theirs}[i]
			switch text {
			case "":
			case "-":
				must(t, os.Remove(filepath.Join(dw.Root, core)))
			default:
				put(t, dw.Root, core, text)
			}
			if i > 0 {
				continue
			}
			classifyDriftLay(t, w.Root, core, c.ours)
			if c.want != "" {
				row := "\t" + strings.TrimPrefix(core, "core/")
				want = append(want, c.want+row)
				if c.shell == "" {
					c.shell = c.want
				}
				shell = append(shell, c.shell+row)
			}
		}
		git(t, dw, dw.Root, "add", "-A")
		classifyCommit(t, dw, dw.Root, "-q", "--allow-empty", "-m", at)
	}
	put(t, w.Root, StampRel, "version: 1\ncommit: "+git(t, dw, dw.Root, "rev-parse", "HEAD~2")+"\nskill_version: 2\nskill_commit: "+
		git(t, dw, dw.Root, "rev-parse", "HEAD~1")+"\ninstalled_at: 2030-01-01T00:00:00Z\nupstream: x\n")
	r, err := ClassifyOpen(w, dw.Root, "HEAD~2", "HEAD", w.Root)
	must(t, err)
	slices.Sort(want)
	slices.Sort(shell)
	return w, r, want, shell
}

// classifyPlain says whether a text is printable ASCII and line ends, which every locale reads alike.
func classifyPlain(texts ...string) bool {
	return !strings.ContainsFunc(strings.Join(texts, ""), func(r rune) bool { return r != '\n' && (r < ' ' || r > '~') })
}

// The shell's run in the UTF-8 locale was given only the files a locale can tell apart: the others are taken out of the project for it, and
// put back for the remedies.
func TestClassifyCoreDriftAgainstTheShell(t *testing.T) {
	basetest.Beside(t)
	w, r, want, softer := classifyDriftWorld(t)
	a := ClassifyCoreDrift(w, r, nil)
	if err := a.Err(); err != nil {
		t.Fatal(err)
	}
	// The counts a row rests on, in the order the two texts give them.
	counts := regexp.MustCompile(`\d+ of \d+ lines|by \d+ lines|but from [0-9a-f]+ \([0-9-]+\)|by only \d+|-?\d+ lines vs`)
	facts := map[string]string{}
	var got []string
	for _, d := range a.Rows {
		row := strings.TrimPrefix(d.Core, "core/")
		got = append(got, d.Status+"\t"+row)
		facts[row] = strings.Join(counts.FindAllString(d.Detail, -1), "|")
		if d.Hard != strings.HasPrefix(d.Status, "HARD-") || (d.Bucket != "") != (d.Status == ClassifyCoreCarried) || d.Detail == "" {
			t.Errorf("%+v", d)
		}
	}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	dist, root := r.Dist.Dir(), r.Proj.Root()
	laid, removed := classifyDigest(t, root), classifyDriftCases[:0:0]
	old := classifyRecorded(t, 2).of(t, dist, root)
	// One after the other: the second run takes files out of the project the first one reads.
	for _, locale := range []string{"C", "en_US.UTF-8"} {
		env := []string{"LC_ALL=" + locale}
		softer, ends, alike := softer, 0, 2
		if strings.Contains(env[0], "UTF-8") {
			softer, ends, alike = slices.DeleteFunc(slices.Clone(softer), func(s string) bool { return strings.Contains(s, "z-latin") }), 2, 0
			for _, c := range classifyDriftCases {
				if !classifyPlain(c.past, c.from, c.self, c.theirs, c.ours) {
					continue
				}
				core := filepath.Join("core/skills/ai-dlc", c.core)
				rel, _ := base.MapToInstalled(core)
				must(t, os.RemoveAll(filepath.Join(w.Root, rel)))
				removed = append(removed, c)
				softer = slices.DeleteFunc(softer, func(s string) bool { return strings.HasSuffix(s, "\t"+strings.TrimPrefix(core, "core/")) })
			}
			if len(softer) < 6 {
				t.Fatalf("only %q are left for this locale", softer)
			}
			// There sed trims a no-break space too. Both rows block; the Go does not advise the revert.
			wide := "\tskills/ai-dlc/steps/wide-absorbed.md"
			softer[slices.Index(softer, ClassifyCoreDrifted+wide)] = ClassifyCoreAbsorbed + wide
			slices.Sort(softer)
		}
		out := old.ask(t, env[0], root, "unregistered-drift.sh", dist, r.Base, root, r.Theirs)
		if out.Exit != ends {
			t.Fatalf("the shell ended %d: %s", out.Exit, out.Stderr)
		}
		var rows []string
		same := 0
		for _, line := range strings.Split(strings.TrimSuffix(string(out.Stdout), "\n"), "\n") {
			f := strings.SplitN(line, "\t", 3)
			if f[0] == "CORE-OK" {
				same++
				continue
			}
			rows = append(rows, f[0]+"\t"+f[1])
			if said := strings.Join(counts.FindAllString(f[2], -1), "|"); said != facts[f[1]] && slices.Contains(got, f[0]+"\t"+f[1]) {
				t.Errorf("%s: the shell counts %q, the Go %q", f[1], said, facts[f[1]])
			}
		}
		slices.Sort(rows)
		if same != alike || !slices.Equal(rows, softer) {
			t.Errorf("the shell in %s, %d the same:\n%s\nexpected\n%s", locale, same, strings.Join(rows, "\n"), strings.Join(softer, "\n"))
		}
	}

	// A row that tells the session to run something can be run as it stands, from the project root. The project is again as it was
	// laid: a remedy writes over the file that has drifted.
	for _, c := range removed {
		classifyDriftLay(t, root, filepath.Join("core/skills/ai-dlc", c.core), c.ours)
	}
	if now := classifyDigest(t, root); len(removed) == 0 || now != laid {
		t.Fatalf("%d files were put back, and the project is not as it was laid", len(removed))
	}
	n := 0
	for _, d := range a.Rows {
		_, rest, is := strings.Cut(d.Detail, "from the project root: `")
		if !is {
			continue
		}
		n++
		command, _, _ := strings.Cut(rest, "`. This still blocks")
		if out := w.Run(base.Cmd{Dir: w.Root, Argv: []string{"bash", "-c", command}}); out.Exit != 0 {
			t.Errorf("%s: %s", command, out.Stderr)
		}
		theirs, _, err := r.Dist.Blob(r.Theirs, d.Core)
		must(t, err)
		if ours, _, err := r.Proj.Hash(d.Project); err != nil || ours != theirs {
			t.Errorf("%s did not put theirs in place: %v", command, err)
		}
	}
	if n != 5 {
		t.Errorf("%d rows with a command", n)
	}
}

func TestClassifyCoreDriftRefuses(t *testing.T) {
	basetest.Beside(t)
	steps := "core/skills/ai-dlc/steps/"
	w, _, r := classifyPair(t, classifyFiles{steps + "a.md": "1\n", steps + "b.md": "1\n", "core/hooks/ai-dlc-x.sh": "1\n"},
		classifyFiles{steps + "a.md": "2\n", "core/hooks/ai-dlc-x.sh": "2\n"},
		classifyFiles{".claude/skills/ai-dlc/steps/a.md": "mine\n", ".claude/skills/ai-dlc/steps/b.md": "mine\n", ".claude/hooks/ai-dlc-x.sh": "mine\n"})
	if a := ClassifyCoreDrift(w, r, nil); a.Err() != nil || len(a.Rows) != 3 {
		t.Fatalf("control: %+v", a)
	}
	closed := filepath.Join(r.Proj.Root(), ".claude/skills/ai-dlc/steps/a.md")
	must(t, os.Chmod(closed, 0))
	a := ClassifyCoreDrift(w, r, nil)
	must(t, os.Chmod(closed, 0o644))
	if a.State != ClassifyPartial || a.Err() == nil || len(a.Rows) != 2 {
		t.Errorf("an unreadable file: %+v", a)
	}
	// Buckets that stopped short do not say whether the machinery file is carried: it blocks, and that is said.
	short := ClassifyAnswer[ClassifyFile]{Refusals: []ClassifyRefusal{{Detector: "buckets", Cause: "x", Text: "x"}}}
	a = ClassifyCoreDrift(w, r, &short)
	if a.Err() == nil || len(a.Rows) != 3 || a.Rows[0].Core != "core/hooks/ai-dlc-x.sh" || !a.Rows[0].Hard {
		t.Errorf("buckets unknown: %+v", a)
	}
	// Neither text that is no text is let through as carried, which is what the machinery file is.
	hook := filepath.Join(r.Proj.Root(), ".claude/hooks/ai-dlc-x.sh")
	for text, want := range map[string]string{"mine\n": ClassifyCoreCarried, "mi\x00ne\n": ClassifyCoreDrifted, "min\xe9\n": ClassifyCoreDrifted} {
		must(t, os.WriteFile(hook, []byte(text), 0o644))
		if a := ClassifyCoreDrift(w, r, nil); a.Err() != nil || len(a.Rows) != 3 || a.Rows[0].Status != want || a.Rows[0].Hard != (want == ClassifyCoreDrifted) {
			t.Errorf("%q: %+v", text, a.Rows)
		}
	}
	bad := r
	bad.Base = strings.Repeat("0", 40)
	if ClassifyCoreDrift(w, bad, nil).Err() == nil {
		t.Error("a commit that is not there gives no refusal")
	}
	w, _, r = classifyPair(t, classifyFiles{"core/rules/a.md": "1"}, nil, nil)
	if ClassifyCoreDrift(w, r, nil).Err() == nil {
		t.Error("a base with nothing to look at reads as clean")
	}
}

func TestClassifyAbsorbedCountsBothWays(t *testing.T) {
	wide := "" // 24 characters, 25 bytes
	for _, c := range "xyz" {
		wide += strings.Repeat(string(c), 23) + "é\n"
	}
	if _, _, yes := classifyAbsorbed([]byte(wide), nil, []byte(wide), false); yes {
		t.Error("lines that are long only in bytes were counted")
	}
	long := classifyMany(0, 3)
	if hits, total, yes := classifyAbsorbed([]byte(long+long), nil, []byte("  "+long), false); !yes || hits != 3 || total != 3 {
		t.Errorf("control: %d of %d, %v", hits, total, yes)
	}
}

func TestClassifyOnlySetupHoldsAtTheEdges(t *testing.T) {
	block := func(first int, a ...string) []ClassifyBlock {
		return []ClassifyBlock{{AFirst: first, A: a, B: []string{"mine"}}}
	}
	in := [][2]int{{3, 5}}
	for _, c := range []struct {
		name   string
		blocks []ClassifyBlock
		want   bool
	}{
		{"none", nil, false}, {"inside", block(3, "x", "y", "z"), true}, {"above", block(2, "x", "y"), false},
		{"below", block(5, "x", "y"), false}, {"added after the last", block(5), true}, {"added before the heading", block(2), false},
		{"one of two", append(block(3, "x"), block(9, "x")...), false},
	} {
		if got := classifyOnlySetup(c.blocks, in); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}

// The count without a process is the size of the blocks git cuts.
func TestClassifyDistanceIsTheSizeOfTheBlocks(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t)
	rnd := rand.New(rand.NewPCG(1, 2))
	text := func() (out string) {
		for range rnd.IntN(14) {
			out += string(rune('a'+rnd.IntN(4))) + "\n"
		}
		if rnd.IntN(4) == 0 {
			out = strings.TrimSuffix(out, "\n")
		}
		return out
	}
	differ := 0
	for range 50 {
		a, b := text(), text()
		blocks, err := ClassifyBlocks(w, []byte(a), []byte(b))
		must(t, err)
		want := 0
		for _, c := range blocks {
			want += len(c.A) + len(c.B)
		}
		if want > 0 {
			differ++
		}
		for _, below := range []int{100, want + 1, want, 1} {
			if got := classifyDistance(classifyLines([]byte(a)), classifyLines([]byte(b)), below); got != min(want, below) {
				t.Fatalf("%q %q below %d: %d, the blocks hold %d", a, b, below, got, want)
			}
		}
	}
	if differ < 33 {
		t.Errorf("only %d pairs differ", differ)
	}
}

func TestClassifyPastAnswersAreReadWhole(t *testing.T) {
	id := strings.Repeat("a", 40)
	if got, ok := classifyBatchParse([]byte(id+" blob 3\na\nb\nx:y missing\n"+id+" blob 0\n\n"), 3); !ok || string(got[0]) != "a\nb" || got[1] != nil || got[2] == nil {
		t.Errorf("%q %v", got, ok)
	}
	for _, bad := range []string{"", id + " blob 3\nab", id + " blob 3\nabcd\n", id + " tree 1\na\n", id + " blob 1\na\nmore\n", id + " blob x\na\n"} {
		if _, ok := classifyBatchParse([]byte(bad), 1); ok {
			t.Errorf("%q was read", bad)
		}
	}
	if past, ok := classifyPastParse(""); !ok || past != nil {
		t.Error("no earlier version is an answer")
	}
	if _, ok := classifyPastParse("warning\n"); ok {
		t.Error("a line that is no version was read")
	}
}

// A file that setup fills values into, once the release's text is merged into it: the values alone are no drift, and
// one line, or one word, of the project's outside them still is. The release puts lines above every place that is filled, so no
// place is at the line where the base has it.
func TestClassifyMergedFilledFileIsNoDrift(t *testing.T) {
	basetest.Beside(t)
	const (
		dev, step, other = "core/team-roles/dev.md", "core/skills/ai-dlc/steps/deploy-validate.md", "core/skills/ai-dlc/steps/route.md"
		devText          = "# Dev\nintro\n## Ownership\nYours:\n- {ownership_paths}\n## Responsibilities\nwork\n"
		stepText         = "# Deploy\nintro\nit runs `{deploy_command}` once\nRun the project's deployment command:\n```\n{deploy_command}\n```\nthen\n```\n{smoke_test_command} 2>&1 | tee test-results/smoke-test-output.txt\n```\nend\n"
	)
	fresh := func(text string) string { return strings.Replace(text, "\n", "\n"+classifyMany(0, 4), 1) }
	fill := strings.NewReplacer("- {ownership_paths}", "- src/\n- lib/", "{deploy_command}", "make deploy", "{smoke_test_command}", "make smoke").Replace
	with := func(text, from, to string) string {
		if strings.Count(text, from) != 1 {
			t.Fatalf("%q is not once in the text", from)
		}
		return strings.Replace(text, from, to, 1)
	}
	devDone, stepDone := fill(fresh(devText)), fill(fresh(stepText))
	w, _, r := classifyPair(t, classifyFiles{dev: devText, step: stepText, other: stepText},
		classifyFiles{dev: fresh(devText), step: fresh(stepText), other: fresh(stepText)}, nil)
	gone, _, err := r.Dist.Show(r.Base, dev)
	must(t, err)
	if string(gone) != devText {
		t.Fatalf("the base holds %q", gone)
	}
	const cost = "ALSO DELETES THE VALUES THAT SETUP FILLED IN"
	for _, c := range []struct{ name, core, ours, want string }{
		{"a block, merged", dev, devDone, ClassifyCoreSubstituted},
		{"lines, merged", step, stepDone, ClassifyCoreSubstituted},
		{"lines, merged, the value in its own places only", step, with(stepDone, "runs `make deploy` once", "runs `{deploy_command}` once"), ClassifyCoreSubstituted},
		{"filled and not merged", dev, fill(devText), ClassifyCoreSubstituted},
		{"a line at the end", dev, devDone + "mine\n", ClassifyCoreAbsorbed},
		{"a line above the block", dev, with(devDone, "intro\n", "intro\nmine\n"), ClassifyCoreAbsorbed},
		{"a word outside", dev, with(devDone, "work", "work!"), ClassifyCoreAbsorbed},
		{"one line of the release's gone", dev, with(devDone, "intro\n", ""), ClassifyCoreAbsorbed},
		{"a line more of the command", step, with(stepDone, "\nmake deploy\n", "\nmake deploy\nmine\n"), ClassifyCoreSubstituted},
		{"a line under a filled line of prose", step, with(stepDone, "it runs `make deploy` once\n", "it runs `make deploy` once\nmine\n"), ClassifyCoreAbsorbed},
		{"a word on a filled line of prose", step, with(stepDone, "` once\n", "` once more\n"), ClassifyCoreAbsorbed},
		{"the text after a value gone", step, with(stepDone, " | tee test-results/smoke-test-output.txt", ""), ClassifyCoreAbsorbed},
		{"part of the merge", dev, fill(strings.Replace(fresh(devText), classifyMany(1, 4), "", 1)), ClassifyCoreDrifted},
		{"a file setup does not fill", other, stepDone, ClassifyCoreAbsorbed},
		{"a file setup does not fill, a line of its own", other, stepText + "mine\n", ClassifyCoreDrifted},
	} {
		must(t, os.RemoveAll(filepath.Join(w.Root, ".claude/team-roles")))
		must(t, os.RemoveAll(filepath.Join(w.Root, ".claude/skills/ai-dlc/steps")))
		rel, _ := base.MapToInstalled(c.core)
		put(t, w.Root, rel, c.ours)
		a := ClassifyCoreDrift(w, r, nil)
		if a.Err() != nil || len(a.Rows) != 1 {
			t.Errorf("%s: %+v", c.name, a)
			continue
		}
		d := a.Rows[0]
		if d.Status != c.want || d.Hard != (c.want != ClassifyCoreSubstituted) {
			t.Errorf("%s: %s, hard %v, want %s", c.name, d.Status, d.Hard, c.want)
		}
		if strings.Contains(d.Detail, cost) != (d.Hard && c.core != other) {
			t.Errorf("%s: what a revert costs is in the wrong rows: %s", c.name, d.Detail)
		}
	}
}

// Every remedy that writes a release's copy over a file setup fills says so, whichever row gives it, and no other file's does.
func TestClassifyRevertSaysWhatItCosts(t *testing.T) {
	basetest.Beside(t)
	const dev, other = "team-roles/dev.md", "team-roles/other.md"
	const text = "# Dev\n## Ownership\n- {ownership_paths}\n## Responsibilities\nwork\n"
	for _, c := range []struct{ name, past, from, ours, want string }{
		{"behind", classifyMany(0, 9), text + classifyMany(20, 29), classifyMany(0, 9) + "mine\n", ClassifyCoreBehind},
		{"not text", text, text, text + "\x00\n", ClassifyCoreDrifted},
		{"edited", text, text, text + "mine\n", ClassifyCoreDrifted},
	} {
		dw, _ := basetest.WorldToChange(t, basetest.OnlyThisTest)
		w, _ := basetest.World(t, basetest.Installed())
		for _, release := range []string{c.past, c.from} {
			put(t, dw.Root, "core/"+dev, release)
			put(t, dw.Root, "core/"+other, release)
			git(t, dw, dw.Root, "add", "-A")
			classifyCommit(t, dw, dw.Root, "-q", "--allow-empty", "-m", "x")
		}
		put(t, w.Root, ".claude/"+dev, c.ours)
		put(t, w.Root, ".claude/"+other, c.ours)
		r, err := ClassifyOpen(w, dw.Root, "HEAD", "HEAD", w.Root)
		must(t, err)
		a := ClassifyCoreDrift(w, r, nil)
		if a.Err() != nil || len(a.Rows) != 2 {
			t.Fatalf("%s: %+v", c.name, a)
		}
		for _, d := range a.Rows {
			if d.Status != c.want || strings.Contains(d.Detail, "VALUES THAT SETUP FILLED IN") != (d.Core == "core/"+dev) {
				t.Errorf("%s: %s %s: %s", c.name, d.Core, d.Status, d.Detail)
			}
		}
	}
}
