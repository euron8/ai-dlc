package update

import (
	"cmp"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/checks"
)

const classifyLayerAlpha = "The alpha section says one thing in enough letters to be quoted."

// classifyLayerRelease is a release with the real contract and schema and a small rulebook.
func classifyLayerRelease(t *testing.T) (from, theirs classifyFiles) {
	t.Helper()
	real := func(rel string) string {
		text, err := os.ReadFile(filepath.Join("../../../../..", rel))
		must(t, err)
		return string(text)
	}
	core := "core/skills/ai-dlc/"
	head := "# Core\n\n## Purpose\nform\n\n## 1. First gate\nThe first gate reads the same line on both sides.\n\n"
	tail := "## 3. Third gate\nThe third gate keeps every one of its words.\n\n## Alpha section\n" + classifyLayerAlpha + "\n\n## Rule 5 -- Old rule words\nr\n\n### Check AP — Appendix walk\nap\n\n**6. Bold gate words.**\n"
	from = classifyFiles{
		classifyLayerContractRel:          real(classifyLayerContractRel),
		classifyLayerSchemaRel:            real(classifyLayerSchemaRel),
		core + "core-manifest.md":         "# m\n\nrulebook:\n  - steps/*.md\n  - escalations.md\n",
		core + "escalations.md":           "# E\n\n## Purpose\nother form\n",
		core + "steps/core.md":            head + "## 2. Second gate\nThe second gate had an old line of text here.\n### Inner `token-one` part\nin\n\n" + tail,
		core + "steps/same.md":            "# S\n\n## 1. Same gate words\nNothing moves in this file at all.\n\n## Beta section\nb\n",
		core + "steps/stub.md":            "# T\n\n## 1. Stubbed gate\nRead `rule-bodies/x.md` and apply it.\n",
		core + "steps/gone.md":            "# G\n\n## 1. Going gate\ngone\n",
		core + "steps/gate-validation.md": "# V\n\n## 14. Update pipeline snapshot.\nThe snapshot has a set of sections.\nmore\n\n## 15. Another gate\nz\n",
		"core/team-roles/dev.md":          "# D\n\n## Startup\nThe developer starts in this one way.\n",
	}
	theirs = classifyFiles{
		core + "steps/core.md":  head + "## 2. Second gate\nThe second gate has a new line of text here.\n### Inner `token-one` part\nin\n\n" + tail + "\n## 9. Brand new thing\nThe brand new thing is said in this line.\n\n## Gamma section words\nThe gamma section came with this very pull.\n",
		core + "steps/gone.md":  "-",
		core + "steps/added.md": "# A\n\n## 1. Added gate\nThe added gate is said in this line only.\n",
	}
	return from, theirs
}

// classifyLayerReleaseThen is that release with the contract and the schema the shell was asked with.
func classifyLayerReleaseThen(t *testing.T) (from, theirs classifyFiles) {
	t.Helper()
	from, theirs = classifyLayerRelease(t)
	from[classifyLayerContractRel] = classifyOldText(t, "layer-contract.yaml")
	from[classifyLayerSchemaRel] = classifyOldText(t, "layer-adjudication-register.json")
	return from, theirs
}

// classifyLayerCommitted is a project with the one commit that a whole layer is laid on.
var classifyLayerCommitted = basetest.Prepare(func(m *basetest.Making) error {
	t, root := preparing{}, m.World.Root
	put(t, root, "README", "p\n")
	put(t, root, "tests/fixtures/there/run.sh", "x\n")
	gitMade(m.World, root, "add", "-A")
	classifyCommit(t, m.World, root, "-q", "-m", "a commit\tof the project with a subject longer than forty letters")
	return nil
}, basetest.Installed())

// classifyLayerShared is the two releases that more than one test here begins from, each made once and never written.
var classifyLayerShared struct {
	sync.Mutex
	live, then *sharedRelease
}

// classifyLayerReleased is classifyLayerRelease, or with then classifyLayerReleaseThen, as a repository. The first that asks brings
// the files, for only a test can read them.
func classifyLayerReleased(t *testing.T, then bool) *sharedRelease {
	t.Helper()
	read, at := classifyLayerRelease, &classifyLayerShared.live
	if then {
		read, at = classifyLayerReleaseThen, &classifyLayerShared.then
	}
	from, theirs := read(t)
	classifyLayerShared.Lock()
	defer classifyLayerShared.Unlock()
	if *at == nil {
		*at = shareRelease(func() []classifyFiles { return []classifyFiles{from, theirs} })
	}
	return *at
}

// classifyLayerProject lays the entries in a copy of classifyLayerCommitted. BASE is the release's older commit, MINE the project's.
func classifyLayerProject(t *testing.T, w base.World, r ClassifyRefs, odds []classifyLayerOddOne) {
	t.Helper()
	mine := git(t, w, w.Root, "rev-parse", "HEAD")
	over := func(name, shadows, sha, body string) {
		put(t, w.Root, classifyLayerOverrides+"/"+name+".md", strings.NewReplacer("BASE", r.Base, "MINE", mine).Replace(
			"---\nid: "+name+"\nshadows: "+shadows+"\nbase_sha: "+sha+"\n---\n"+body))
	}
	own := "## 1. First gate\nOur own first gate line, long enough to quote.\n"
	over("ok", "steps/core.md#1. First gate", "BASE", own)
	over("sect", "steps/core.md#2. Second gate", "BASE", "## 2. Second gate\nmine\n")
	over("whole", "steps/core.md", "BASE", own)
	over("whole-same", "steps/same.md", "BASE", own)
	over("two-a", "steps/core.md#2. Second gate, steps/core.md", "BASE", own)
	over("two-b", "steps/core.md, steps/core.md#2. Second gate", "BASE", own)
	over("last", "steps/core.md#Check AP — Appendix walk", "BASE", own)
	over("list", "steps/core.md#1. First gate, #2. Second gate", "BASE", own)
	over("no-anchor", "steps/core.md#Nowhere at all", "BASE", own)
	over("no-anchor-same", "steps/same.md#Nowhere at all", "BASE", own)
	over("no-file", "steps/none.md#1. First gate", "BASE", own)
	over("gone-file", "steps/gone.md#1. Going gate", "BASE", own)
	over("no-sha", "steps/core.md#1. First gate", "", own)
	over("bad-sha", "steps/core.md#1. First gate", "deadbeef", own)
	over("full-bad-sha", "steps/core.md#1. First gate", strings.Repeat("1", 40), own)
	over("word-sha", "steps/core.md#1. First gate", "not a sha", own)
	over("dash-sha", "steps/core.md#1. First gate", "--all", own)
	over("mine-sha", "steps/core.md#1. First gate", "MINE", own)
	over("no-shadows", "", "BASE", own)
	over("loose", "steps/core.md#1. First gate with more words after", "BASE", own)
	over("ticks", "steps/core.md#2. Second gate", "BASE", "## 2. Second gate\nSee `Token-One` there.\n")
	over("stub", "steps/stub.md#1. Stubbed gate", "BASE", "## 1. Stubbed gate\nmine\n")
	over("survives", "steps/core.md#1. First gate", "BASE", "## 1. First gate\nThe rest of the\n  section  is Unchanged.\n")
	over("unclaimed", "steps/core.md#1. First gate", "BASE", "## 1. First gate\nx\n### deeper\ny\n## Else here\nz\n")
	over("super", "steps/gate-validation.md#14. Update pipeline snapshot.", "BASE", "## 14. Update pipeline snapshot.\nOur snapshot line is a line of its own.\n")
	over("super-two", "steps/gate-validation.md#15. Another gate, steps/gate-validation.md#14. Update pipeline snapshot.", "BASE", own)
	over("role", "team-roles/dev.md#Startup", "BASE", "## Startup\nx\n")
	over("directory", "steps", "BASE", own)
	over("slashes", "steps//core.md#1. First gate", "BASE", own)
	over("slash-after", "steps/core.md/#1. First gate", "BASE", own)
	over("up", "../ai-dlc/steps/core.md#1. First gate", "BASE", own)
	put(t, w.Root, classifyLayerOverrides+"/no-matter.md", "just words\n")
	put(t, w.Root, classifyLayerOverrides+"/README.md", "not an entry\n")
	put(t, w.Root, classifyLayerOverrides+"/note.txt", "not an entry\n")
	must(t, os.Symlink("ok.md", filepath.Join(w.Root, classifyLayerOverrides, "linked.md")))

	ext := func(name, front, body string) {
		put(t, w.Root, classifyLayerExtensions+"/"+name+".md", "---\nid: "+name+"\nkind: check\n"+front+"\n---\n"+body)
	}
	plain := "## Zulu of ours\nThe body of this one is ours and is long.\n"
	ext("drift", "hooks: steps/core.md", plain)
	ext("still", "hooks: steps/same.md", plain)
	ext("deep/below", "hooks: steps/same.md extra words", plain)
	ext("no-hook", "x: y", plain)
	ext("no-file", "hooks: steps/none.md", plain)
	ext("up", "hooks: ../ai-dlc/steps/core.md", plain)
	ext("slashes", "hooks: steps//core.md", plain)
	ext("slash-after", "hooks: steps/core.md/", plain)
	ext(".dot", "hooks: steps/core.md", plain)
	ext("label-first", "hooks: steps/core.md", "## 1. [ext:x] Otherwise named words\nx\n## 1. Our later words\ny\n")
	ext("role", "hooks: team-roles/dev.md", plain)
	ext("added", "hooks: steps/added.md", plain)
	ext("anchor-ok", "hooks: steps/core.md\nextends: '#1. First gate'", plain)
	ext("anchor-moved", "hooks: steps/core.md\nextends: \"#2. Second gate\"", plain)
	ext("anchor-gone", "hooks: steps/core.md\nextends: '#Nowhere at all'", plain)
	ext("anchor-both", "hooks: steps/core.md\nextends: '#Nowhere at all, #2. Second gate'", plain)
	ext("anchor-other", "hooks: steps/core.md\nextends: 'steps/same.md#1. Same gate words'", plain)
	ext("fixtures", "hooks: steps/same.md\nfixtures: there, tests/fixtures/there none ../../x /abs", plain)
	ext("same-old", "hooks: steps/core.md", "## 1. First gate\nx\n")
	ext("same-new", "hooks: steps/core.md", "## 9. Brand new thing\nx\n")
	ext("other", "hooks: steps/core.md", "## 1. Otherwise named words\nx\n")
	ext("other-new", "hooks: steps/core.md", "## 9. Otherwise named words\nx\n")
	ext("labelled", "hooks: steps/core.md", "## 1. [ext:labelled] Otherwise named words\nx\n")
	ext("renumber-old", "hooks: steps/core.md", "## 41. First gate\nx\n")
	ext("renumber-new", "hooks: steps/core.md", "## 41. Brand new thing\nx\n")
	ext("appendix", "hooks: steps/core.md", "## Check AP — Otherwise named words\nx\n")
	ext("bold", "hooks: steps/core.md", "**6. Otherwise named words.**\n")
	ext("rule", "hooks: steps/core.md", "## Rule 5 -- Otherwise named words\nx\n")
	ext("title-old", "hooks: steps/core.md", "## Alpha section\nThe alpha of ours is a longer line here.\n")
	ext("title-new", "hooks: steps/core.md", "### Gamma section words\nx\n\n## Gamma section words\ny\n")
	ext("title-form", "hooks: steps/core.md", "## Purpose\nx\n")
	ext("no-heads", "hooks: steps/same.md", "Only words here.\n")
	ext("deep-heads", "hooks: steps/same.md", "##### Only a deep one\nx\n")
	put(t, w.Root, classifyLayerExtensions+"/open.md", "---\nhooks: steps/same.md\n## Zulu of ours\n")

	// What ends a word in one reader and not in another, in places where a line of an entry is read.
	odd := map[string]func(name, odd string){
		"shadows": func(n, c string) { over(n, "steps/core.md#1. First"+c+"gate", "BASE", own) },
		"end":     func(n, c string) { over(n, "steps/core.md#1. First gate"+c, "BASE", own) },
		"sha":     func(n, c string) { over(n, "steps/core.md#1. First gate", "BASE"+c, own) },
		"file":    func(n, c string) { over(n, "steps/core.md"+c, "BASE", own) },
		"hook":    func(n, c string) { ext(n, "hooks: "+c+"steps/core.md", plain) },
		"behind":  func(n, c string) { ext(n, "hooks: steps/core.md"+c, plain) },
		"head":    func(n, c string) { ext(n, "hooks: steps/core.md", "## 1."+c+"Otherwise"+c+"named words\nx\n") },
		"mark":    func(n, c string) { ext(n, "hooks: steps/core.md", "##"+c+"1. Otherwise named words\nx\n") },
		"title":   func(n, c string) { ext(n, "hooks: steps/core.md", "## Alpha"+c+"section\nx\n") },
	}
	for _, o := range odds {
		for _, place := range strings.Fields(o.places) {
			odd[place]("odd-"+place+"-"+o.name, o.text)
		}
	}
}

type classifyLayerOddOne struct{ name, text, places string }

var classifyLayerOdd = []classifyLayerOddOne{
	{"nbsp", "\u00a0", "hook mark sha"}, {"wide", "\u3000", "hook title end"}, {"tab", "\t", "file head shadows"}, {"cr", "\r", "mark behind sha"},
	{"bom", "\ufeff", "hook head sha"}, {"ctl", "\x01", "shadows title behind"}, {"vt", "\v", "mark end file"},
}

// classifyLayerShell is the rows of the shell's detector, sorted; in place of its detail each has the detail's key.
func classifyLayerShell(t *testing.T, old classifyOld, r ClassifyRefs, locale string, flag ...string) []string {
	t.Helper()
	root := r.Proj.Root()
	out := old.ask(t, locale, root, "layer-drift.sh", append(slices.Clone(flag), r.Dist.Dir(), r.Base, r.Theirs, root)...)
	if out.Err != nil || out.Exit != 0 {
		t.Fatalf("the shell ended %d %v: %s", out.Exit, out.Err, out.Stderr)
	}
	return strings.Split(strings.TrimSuffix(string(out.Stdout), "\n"), "\n")
}

func classifyLayerGo(rows []ClassifyLayer) (out []string) {
	for _, l := range rows {
		key := "-"
		if l.Clause != "" {
			key = l.Clause + " " + l.Digest + " " + l.Read
		}
		if l.Verdict != "" {
			key += " " + ClassifyAdjudicatedToken + "=" + l.Verdict
		}
		out = append(out, strings.Join([]string{l.Entry, l.Status, l.Target, key}, " | "))
	}
	slices.Sort(out)
	return out
}

// classifyLayerDiff is what only one of two sorted lists has.
func classifyLayerDiff(a, b []string) (onlyA, onlyB []string) {
	left := map[string]int{}
	for _, s := range b {
		left[s]++
	}
	for _, s := range a {
		if left[s]--; left[s] < 0 {
			onlyA = append(onlyA, s)
		}
	}
	for _, s := range b {
		if left[s] > 0 {
			left[s]--
			onlyB = append(onlyB, s)
		}
	}
	return onlyA, onlyB
}

// classifyLayerStricter is where the Go answers more than the shell, by entry: the shell's rows, then the Go's.
// The shell passes over a linked entry, lets a later part of shadows: weaken an earlier one, does not join a
// lettered number or a bold heading, loses a heading whose marks are followed by a blank that is no space and no tab, and in one locale
// finds no file for a name with a no-break space before it. A retire row that a verdict clears says so here only.
var classifyLayerStricter = map[string]bool{
	"overrides/linked": true, "overrides/two-a": true, "overrides/odd-file-tab": true, "extensions/appendix": true,
	"extensions/odd-mark-cr": true, "extensions/odd-mark-nbsp": true,
	"extensions/odd-hook-nbsp": true, "extensions/odd-hook-wide": true, "extensions/odd-mark-vt": true, "extensions/bold": true, "extensions/v/retire": true,
}

// The three tests named AgainstRecordedAnswers hold the Go to what the deleted shell engine answered on frozen inputs: the
// release is laid with the contract and the schema of that day (classifyLayerReleaseThen), not with the live ones. The live
// ones are read by TestClassifyLayersOfAProject and the tests after it.
func TestClassifyLayersAgainstRecordedAnswers(t *testing.T) {
	answers := classifyRecorded(t, 2)
	classifyBoth(t, func(t *testing.T, env []string) {
		odds := classifyLayerOdd
		if env[0] == "LC_ALL=C" { // the shell refuses the whole run on such a byte in shadows: in the other locale, and so does the Go in both
			odds = append(slices.Clone(odds), classifyLayerOddOne{"byte", "\xff", "head title"})
		}
		w, _, _ := classifyLayerCommitted.Copy(t)
		r := classifyLayerReleased(t, true).over(t, w, nil)
		classifyLayerProject(t, w, r, odds)
		classifyLayerRecorded(t, w, r)
		a := ClassifyLayers(w, r)
		if err := a.Err(); err != nil {
			t.Fatal(err)
		}
		for _, l := range a.Rows {
			if strings.ContainsAny(l.Detail, "\t\n\r") || strings.Contains(l.Detail, w.Root) {
				t.Errorf("a detail that is no plain line: %q", l.Detail)
			}
		}
		want := classifyLayerShell(t, answers.of(t, r.Dist.Dir(), w.Root), r, env[0])
		if len(want) < 90 {
			t.Fatalf("only %d rows from the shell", len(want))
		}
		shell, mine := classifyLayerDiff(want, classifyLayerGo(a.Rows))
		met := map[string]bool{}
		for from, rows := range map[string][]string{"shell": shell, "go": mine} {
			for _, s := range rows {
				path, _, _ := strings.Cut(s, " | ")
				name := strings.TrimSuffix(strings.TrimPrefix(path, ".claude/skills/ai-dlc/"), ".md")
				if met[name] = true; !classifyLayerStricter[name] {
					t.Errorf("only the %s: %q", from, s)
				}
			}
		}
		t.Logf("differences met: %v\nshell %q\ngo %q", met, shell, mine)
	})
}

// classifyLayerEscapes are entries whose shadows: or extends: holds a backslash. The shell reads its escapes, cuts the
// text into lines and takes each line for a part, and reads the escapes of an anchor once more when it looks for it.
var classifyLayerEscapes = map[string]string{
	"next-part":     `steps/core.md#1. First gate\nsteps/core.md\t2. Second gate`,
	"next-words":    `steps/core.md#1. First gate\n and more`,
	"next-row":      `steps/core.md#x\nHARD-FAKE  y`,
	"next-same":     `steps/core.md#1. First gate\nsteps/core.md\t3. Third gate`,
	"next-empty":    `steps/core.md#1. First gate\n\n`,
	"next-loose":    `steps/core.md#1. First gate\nsteps/core.md\t3. Third gate and more words`,
	"next-retire":   `steps/core.md#1. First gate\nsteps/gate-validation.md\t14. Update pipeline snapshot.`,
	"next-no-file":  `steps/core.md#1. First gate\n\t2. Second gate`,
	"next-whole":    `steps/core.md#1. First gate\nsteps/core.md\t`,
	"next-of-list":  `steps/core.md#1. First gate\nsteps/core.md\t2. Second gate, #3. Third gate`,
	"next-in-file":  `steps/\ncore.md#1. First gate`,
	"tab":           `steps/core.md#2. Second\tgate`,
	"tab-in-file":   `steps/core.md\t2. Second gate`,
	"zero":          `steps/core.md#2. Second gate\000 x`,
	"octal":         `steps/core.md#\062. Second gate`,
	"twice-next":    `steps/core.md#2. Second\\ngate`,
	"twice-octal":   `steps/core.md#\\062. Second gate`,
	"twice-moved":   `steps/core.md#2. Second gate\\nof ours`,
	"return":        `steps/core.md#2. Second\rgate`,
	"tab-words":     `steps/core.md#2. Second\tzebra`,
	"letter":        `steps/core.md#2. Second gate\303\251`,
	"twice-byte":    `steps/core.md#2. Second gate\\351`,
	"zero-part":     `steps/core.md#2. Second gate\000, #3. Third gate`,
	"zero-more":     `steps/core.md#1. First gate\000, #2. Second gate`,
	"zero-file":     `steps/core.md\000x#2. Second gate`,
	"kelvin":        "steps/core.md#2. Second\u212agate",
	"kelvin-escape": `steps/core.md#Alpha\342\204\252section`,
	"dotted":        "steps/core.md#3. Third\u0130gate",
	"dotted-escape": `steps/core.md#1. First\304\260gate`,
	"super-kelvin":  `steps/gate-validation.md#14. Update\342\204\252pipeline snapshot.`,
	"super-dotted":  "steps/gate-validation.md#14. Update\u0130pipeline snapshot.",
	"plain":         `steps/core.md#2. Second gate`,
}

// The project is one for both locales: its bytes are the same in each, and so is the Go's answer. The shell's differ.
func TestClassifyLayerEscapesAgainstRecordedAnswers(t *testing.T) {
	answers := classifyRecorded(t, 2)
	w, _ := basetest.World(t, basetest.Installed())
	r := classifyLayerReleased(t, true).over(t, w, nil)
	for name, value := range classifyLayerEscapes {
		put(t, w.Root, classifyLayerOverrides+"/"+name+".md", "---\nid: "+name+"\nshadows: "+value+"\nbase_sha: "+r.Base+"\n---\n## 2. Second gate\nmine\n### deeper\nx\n## Else here\n"+classifyLayerMine+"\n")
		put(t, w.Root, classifyLayerExtensions+"/"+name+".md", "---\nid: "+name+"\nkind: check\nhooks: steps/core.md\nextends: '"+value+"'\n---\n## Zulu of ours\n"+classifyLayerMine+"\n")
	}
	for name, sign := range map[string]string{"brand-kelvin": "\u212a", "brand-dotted": "\u0130"} { // one of core's titles that this pull brings
		put(t, w.Root, classifyLayerExtensions+"/"+name+".md", "---\nid: "+name+"\nkind: check\nhooks: steps/core.md\n---\n## 9. Brand"+sign+"new thing\n"+classifyLayerMine+"\n")
		put(t, w.Root, classifyLayerExtensions+"/"+strings.Replace(name, "brand", "prose", 1)+".md", "---\nid: prose\nkind: check\nhooks: steps/core.md\n---\n## Alpha"+sign+"section\n"+classifyLayerMine+"\n")
	}
	var lines string // a line of a section behind an escaped line end clears what is drifted there; one of another file, or of a part after a NUL, clears nothing
	rows := ClassifyLayers(w, r).Rows
	for _, v := range []struct{ entry, clause, core string }{
		{classifyLayerExtensions + "/next-part.md", "LC-E14", classifyLayerCores},
		{classifyLayerOverrides + "/next-retire.md", "LC-O15", "The snapshot has a set of sections."},
		{classifyLayerExtensions + "/zero-part.md", "LC-E14", "The third gate keeps every one of its words."},
	} {
		for _, l := range rows {
			if l.Entry == v.entry && l.Status == ClassifyVerdictMissing {
				lines += fmt.Sprintf(`{"entry":%q,"clause":%q,"subject_digest":%q,"verdict":%q,"reason":"r","recorded_utc":"2030-01-01T00:00:00Z","read":{"entry_line":%q,"core_line":%q}}`+"\n",
					v.entry, v.clause, l.Digest, ClassifyKeepVerdict, classifyLayerMine, v.core)
			}
		}
	}
	put(t, w.Root, KeyRegisterRel, lines)
	a := ClassifyLayers(w, r)
	if err := a.Err(); err != nil {
		t.Fatal(err)
	}
	for name, hard := range map[string]string{"next-part": classifyLayerSectionDrift, "next-words": "", "next-row": "", "twice-next": classifyLayerSectionDrift} {
		for _, l := range a.Rows {
			if l.Entry == classifyLayerOverrides+"/"+name+".md" && (l.Status == classifyLayerOverrideOK || l.Hard != (l.Status == hard)) {
				t.Errorf("%s: %+v", name, l)
			}
		}
	}
	if n := strings.Count(lines, "\n"); n != 3 || classifyLayerCount(a.Rows, ClassifyVerdictMissing) != classifyLayerCount(rows, ClassifyVerdictMissing)-1 {
		t.Errorf("%d verdicts written, and they do not clear one row", n)
	}
	classifyBoth(t, func(t *testing.T, env []string) {
		want := classifyLayerShell(t, answers.of(t, r.Dist.Dir(), w.Root), r, env[0])
		if len(want) < 2*len(classifyLayerEscapes) {
			t.Fatalf("only %d rows from the shell", len(want))
		}
		shell, mine := classifyLayerDiff(want, classifyLayerGo(a.Rows))
		for _, s := range shell {
			t.Errorf("only the shell: %q", s)
		}
		for _, s := range mine {
			if env[0] != "LC_ALL=C" && strings.Contains(s, "/prose-") { // the shell matches such a title in the C locale alone
				continue
			}
			t.Errorf("only the go: %q", s)
		}
	})
}

// The Kelvin sign and the dotted capital I are separators to the shell's section reader, in a heading and in an anchor.
func TestClassifySectionSignsAgainstTheShell(t *testing.T) {
	words := []string{"Second gate", "Second"}
	for _, k := range []string{"\u212a", "\u0130"} {
		words = append(words, "Second"+k+"gate", k+"Second gate", "Second gate"+k, "Second "+k+" gate", k, "abc"+k, "abcd"+k, "abc"+k+"d")
	}
	anchors := append(slices.Clone(words), "abc and more", "abcd and more", "a second gate of ours")
	answers := classifyRecorded(t, 2)
	classifyBoth(t, func(t *testing.T, env []string) {
		var asked, mine []string
		found := 0
		for _, heading := range words {
			for _, anchor := range anchors {
				asked = append(asked, heading, anchor)
				first, last, ok := SectSpan([]byte("## Zero\nz\n## "+heading+"\nx\n## Last\ny\n"), anchor)
				if !ok {
					mine = append(mine, "")
					continue
				}
				found++
				mine = append(mine, fmt.Sprint(first, last))
			}
		}
		shell := strings.Split(strings.TrimSuffix(string(answers.of(t, "{NONE}", "{NONE2}").ask(t, env[0], "", "lib.sh span_of", asked...).Stdout), "\n"), "\n")
		if len(shell) != len(mine) || found < 40 || found > len(mine)-40 {
			t.Fatalf("%d answers of the shell, %d of the Go, %d found", len(shell), len(mine), found)
		}
		for i := range mine {
			if mine[i] != shell[i] {
				t.Errorf("heading %q, anchor %q: %q, the shell says %q", asked[2*i], asked[2*i+1], mine[i], shell[i])
			}
		}
	})
}

// Every subject a verdict can be recorded on, as the shell listed them.
func TestClassifyAdjudicableAgainstRecordedAnswers(t *testing.T) {
	answers := classifyRecorded(t, 2)
	w, _ := basetest.World(t, basetest.Installed())
	r := classifyLayerReleased(t, true).over(t, w, nil)
	classifyLayerRecorded(t, w, r)
	put(t, w.Root, classifyLayerOverrides+"/lost.md", "---\nshadows: steps/carry-over-evaluation.md#2. Item Evaluation\nbase_sha: "+r.Base+"\n---\n## 2. Item Evaluation\nx\n")
	s := ClassifyAdjudicable(w, r)
	must(t, s.Err())
	subjects := []string{}
	add := func(to *[]string, f ...string) {
		*to = append(*to, strings.Join(f, " | "))
	}
	for _, x := range s.Rows {
		said := cmp.Or(strings.Join(x.Verdicts, ","), "(none)")
		if x.NotClearing != "" {
			said = "(recorded, not clearing: " + x.NotClearing + ")"
		}
		add(&subjects, x.Entry, x.Target, cmp.Or(x.Digest, "(unkeyable: entry or target unreadable)"), said, strings.Join(x.Clauses, ","))
	}
	classifyBoth(t, func(t *testing.T, env []string) {
		listed := []string{}
		for _, l := range classifyLayerShell(t, answers.of(t, r.Dist.Dir(), w.Root), r, env[0], "--list-adjudications") {
			if f := strings.Split(l, "\t"); f[0] == "ADJUDICABLE" {
				clauses := strings.Split(f[5], ",")
				slices.Sort(clauses)
				f[5] = strings.Join(clauses, ",")
				add(&listed, f[1:]...)
			}
		}
		// A core file that theirs does not have has no blob to key a verdict on; the shell hashes git's complaint about it.
		lost := func(rows []string) bool { return len(rows) == 1 && strings.Contains(rows[0], "/lost.md") }
		if shell, mine := classifyLayerDiff(listed, subjects); !lost(shell) || !lost(mine) || !strings.Contains(mine[0], "unkeyable") || len(listed) != len(classifyLayerVerdictsOf)+5 {
			t.Errorf("%d subjects; only of the shell: %q\nonly of the Go: %q", len(listed), shell, mine)
		}
	})
}

// The answers the project comes to that the shell does not hold the Go to.
func TestClassifyLayersOfAProject(t *testing.T) {
	basetest.Beside(t)
	w, _, _ := classifyLayerCommitted.Copy(t)
	r := classifyLayerReleased(t, false).over(t, w, nil)
	classifyLayerProject(t, w, r, classifyLayerOdd)
	a := ClassifyLayers(w, r)
	if err := a.Err(); err != nil {
		t.Fatal(err)
	}
	if !slices.IsSortedFunc(a.Rows, func(a, b ClassifyLayer) int {
		return cmp.Or(cmp.Compare(a.Entry, b.Entry), cmp.Compare(a.Status, b.Status), cmp.Compare(a.Target, b.Target))
	}) {
		t.Error("the rows are not in order")
	}
	if again := ClassifyLayers(w, r); fmt.Sprint(again) != fmt.Sprint(a) {
		t.Error("a second run has other rows")
	}
	for _, c := range []struct {
		entry, status string
		hard          bool
	}{
		{"two-a", classifyLayerSectionDrift, true}, // whichever part comes first
		{"two-b", classifyLayerSectionDrift, true},
		{"list", classifyLayerSectionDrift, true},
		{"last", classifyLayerOverrideOK, false}, // what follows the section is new, and the section is not
		{"ok", classifyLayerOverrideOK, false},
		{"linked", classifyLayerOverrideOK, false},
		{"added", classifyLayerHookDrift, false}, // the file is not there at base
		{"up", classifyLayerHookMissing, false},
		{"appendix", classifyLayerCollision, false},
		{"odd-mark-nbsp", classifyLayerCollision, false},
		{"odd-hook-nbsp", ClassifyVerdictMissing, true},
	} {
		if l, is := classifyLayerRow(a.Rows, c.entry, c.status); !is || l.Hard != c.hard {
			t.Errorf("%s has no row %s, or it blocks %v", c.entry, c.status, l.Hard)
		}
	}
	if l, _ := classifyLayerRow(a.Rows, "super-two", classifyLayerSuperseded); l.RetireAnchor != "steps/gate-validation.md#14. Update pipeline snapshot." ||
		!slices.Equal(l.ReplacesWith, []string{"AI_DLC_SNAPSHOT_EXTRA_SECTIONS"}) {
		t.Errorf("super-two: %+v", l)
	}
	if l, _ := classifyLayerRow(a.Rows, "super", classifyLayerSuperseded); l.RetireAnchor != "" || !strings.Contains(l.Detail, "has 2 lines that are not blank") {
		t.Errorf("super: %+v", l)
	}
}

// classifyLayerRow is the row of an entry with a status, and whether there is one.
func classifyLayerRow(rows []ClassifyLayer, entry, status string) (ClassifyLayer, bool) {
	i := slices.IndexFunc(rows, func(l ClassifyLayer) bool { return strings.HasSuffix(l.Entry, "/"+entry+".md") && l.Status == status })
	if i < 0 {
		return ClassifyLayer{}, false
	}
	return rows[i], true
}

const (
	classifyLayerMine  = "The body of this one is ours and is long."
	classifyLayerCores = "The second gate has a new line of text here."
)

// classifyLayerVerdictsOf is the records the register test lays, by entry; each is a drift of steps/core.md. The
// second value is the token its row has, or the verdict it is cleared by.
var classifyLayerVerdictsOf = []struct {
	name, want string
	change     func(m map[string]any)
}{
	{"cleared", ClassifyKeepVerdict, func(m map[string]any) {}},
	{"twice", ClassifyKeepVerdict, func(m map[string]any) {}},
	{"retired", "retire", func(m map[string]any) { m["verdict"] = "retire" }},
	{"old-line", ClassifyKeepVerdict, func(m map[string]any) {
		m["read"] = map[string]any{"entry_line": classifyLayerMine, "core_line": "The second gate had an old line of text here."}
	}},
	{"padded", ClassifyKeepVerdict, func(m map[string]any) {
		m["read"] = map[string]any{"entry_line": "  " + classifyLayerMine + "\t", "core_line": classifyLayerCores}
	}},
	{"not-recorded", classifyLayerUnrecorded, nil},
	{"other-digest", classifyLayerUnrecorded, func(m map[string]any) { m["subject_digest"] = strings.Repeat("0", 40) }},
	{"unknown-verdict", classifyLayerUnrecorded, func(m map[string]any) { m["verdict"] = "fine" }},
	{"no-verdict", classifyLayerUnrecorded, func(m map[string]any) { delete(m, "verdict") }},
	{"wide-key", classifyLayerUnrecorded, func(m map[string]any) { delete(m, "verdict"); m["Verdict"] = ClassifyKeepVerdict }},
	{"no-read", classifyLayerNoRead, func(m map[string]any) { delete(m, "read") }},
	{"read-text", classifyLayerNoRead, func(m map[string]any) { m["read"] = "yes" }},
	{"no-entry-line", classifyLayerNoEntry, func(m map[string]any) { m["read"] = map[string]any{"core_line": classifyLayerCores} }},
	{"part-line", classifyLayerNoEntry, func(m map[string]any) {
		m["read"] = map[string]any{"entry_line": "The body of this one is ours and is", "core_line": classifyLayerCores}
	}},
	{"front-line", classifyLayerNoEntry, func(m map[string]any) {
		m["read"] = map[string]any{"entry_line": "hooks: steps/core.md", "core_line": classifyLayerCores}
	}},
	{"heading", classifyLayerNoEntry, func(m map[string]any) {
		m["read"] = map[string]any{"entry_line": "## Zulu of ours and more words", "core_line": classifyLayerCores}
	}},
	{"no-core-line", classifyLayerNoCore, func(m map[string]any) { m["read"] = map[string]any{"entry_line": classifyLayerMine} }},
	{"still-line", classifyLayerNoCore, func(m map[string]any) {
		m["read"] = map[string]any{"entry_line": classifyLayerMine, "core_line": classifyLayerAlpha}
	}},
}

// classifyLayerRecorded lays the entries of the register test, below v/, and the register. The digests are git's: it is asked once for the
// ids of the entries, once for those of what they stand on, and once for the ids of the pairs.
func classifyLayerRecorded(t *testing.T, w base.World, r ClassifyRefs) (digest map[string]string) {
	t.Helper()
	type entry struct {
		name, at, clause, core string
		change                 func(m map[string]any)
	}
	var entries []entry
	var ats, cores []string
	lay := func(name, dir, front, body, clause, core string, change func(m map[string]any)) {
		at := dir + "/v/" + name + ".md"
		put(t, w.Root, at, "---\nid: "+name+"\nkind: check\n"+front+"\n---\n"+body+"\n"+classifyLayerMine+"\n")
		file, _, _ := strings.Cut(strings.SplitN(front, " ", 3)[1], "\n")
		file, _, _ = strings.Cut(file, "#")
		entries = append(entries, entry{name, at, clause, core, change})
		ats, cores = append(ats, at), append(cores, r.Theirs+":core/skills/ai-dlc/"+file)
	}
	same := func(map[string]any) {}
	for _, v := range classifyLayerVerdictsOf {
		lay(v.name, classifyLayerExtensions, "hooks: steps/core.md", "## Zulu of ours and more words", "LC-E4", classifyLayerCores, v.change)
	}
	lay("retire", classifyLayerExtensions, "hooks: steps/core.md", "## 9. Brand new thing", "LC-E6", "The brand new thing is said in this line.", same)
	lay("anchor", classifyLayerExtensions, "hooks: steps/core.md\nextends: '#2. Second gate'", "## Zulu", "LC-E14", classifyLayerCores, same)
	lay("title", classifyLayerExtensions, "hooks: steps/core.md", "## Alpha section", "LC-E19", classifyLayerAlpha, same)
	lay("super", classifyLayerOverrides, "shadows: steps/gate-validation.md#14. Update pipeline snapshot.\nbase_sha: "+r.Base, "## 14. Update pipeline snapshot.",
		"LC-O15", "The snapshot has a set of sections.", same)

	ids := func(dir string, args ...string) []string { // git answers in the order it is asked
		t.Helper()
		out := strings.Split(git(t, w, dir, args...), "\n")
		if len(out) != len(entries) {
			t.Fatalf("git %s gave %d ids for %d entries", args[0], len(out), len(entries))
		}
		return out
	}
	mine := ids(w.Root, append([]string{"hash-object", "--no-filters", "--"}, ats...)...)
	theirs := ids(r.Dist.Dir(), append([]string{"rev-parse"}, cores...)...)
	pairs, names := t.TempDir(), []string{}
	for i := range entries {
		pair, name := mine[i]+"\n"+theirs[i]+"\n", fmt.Sprint(i)
		put(t, pairs, name, pair)
		names = append(names, filepath.Join(pairs, name))
		if i == len(entries)-1 {
			put(t, w.Root, "two-ids", pair) // the recorded answers were given beside this file
		}
	}
	digest = map[string]string{}
	var lines []string
	for i, id := range ids(w.Root, append([]string{"hash-object", "--no-filters", "--"}, names...)...) {
		e := entries[i]
		if digest[e.name] = id; e.change == nil {
			continue
		}
		m := map[string]any{"entry": e.at, "clause": e.clause, "subject_digest": id, "verdict": ClassifyKeepVerdict, "reason": "r",
			"recorded_utc": "2030-01-01T00:00:00Z", "read": map[string]any{"entry_line": classifyLayerMine, "core_line": e.core}}
		e.change(m)
		b, err := json.Marshal(m)
		must(t, err)
		lines = append(lines, string(b))
	}
	for _, l := range lines { // a second verdict that does not say what it overturns
		if strings.Contains(l, "/twice.md") {
			lines = append(lines, strings.Replace(l, ClassifyKeepVerdict, "retire", 1))
		}
	}
	put(t, w.Root, KeyRegisterRel, strings.Join(lines, "\n")+"\n\n")
	return digest
}

func TestClassifyLayerVerdicts(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t, basetest.Installed())
	r := classifyLayerReleased(t, false).over(t, w, nil)
	digest := classifyLayerRecorded(t, w, r)
	// What a sprint left behind is no subject of this.
	put(t, w.Root, classifyOut+"sprint-1/gate-log.md", "## Zulu\nhooks: steps/none.md\n")
	a, s := ClassifyLayers(w, r), ClassifyAdjudicable(w, r)
	if a.Err() != nil || s.Err() != nil {
		t.Fatal(a.Err(), s.Err())
	}
	for _, v := range classifyLayerVerdictsOf {
		row, _ := classifyLayerRow(a.Rows, v.name, classifyLayerHookDrift)
		missing, asked := classifyLayerRow(a.Rows, v.name, ClassifyVerdictMissing)
		if token := row.Verdict + missing.Read; token != v.want || asked == (row.Verdict != "") ||
			asked && (!missing.Hard || missing.Digest != digest[v.name] || missing.Clause != "LC-E4") {
			t.Errorf("%s: verdict %q, token %q, want %q", v.name, row.Verdict, missing.Read, v.want)
		}
	}
	for name, status := range map[string]string{"retire": classifyLayerRetire, "anchor": classifyLayerAnchorDrift, "super": classifyLayerSuperseded} {
		if row, _ := classifyLayerRow(a.Rows, name, status); row.Verdict != ClassifyKeepVerdict {
			t.Errorf("%s is not cleared: %+v", name, row)
		}
	}
	if row, is := classifyLayerRow(a.Rows, "title", classifyLayerTitleMatch); is {
		t.Errorf("a cleared title still has its row: %+v", row)
	}
	if len(a.Rows) != len(s.Rows)+classifyLayerCount(a.Rows, ClassifyVerdictMissing)+3 { // super is OK too, retire drifted too, and twice is contradicted
		t.Errorf("%d rows, %d subjects", len(a.Rows), len(s.Rows))
	}
	for _, x := range s.Rows {
		if (x.NotClearing != "" || len(x.Verdicts) == 0) != strings.Contains("not-recorded other-digest unknown-verdict no-verdict wide-key no-read read-text no-entry-line part-line front-line heading no-core-line still-line title",
			strings.TrimSuffix(filepath.Base(x.Entry), ".md")) {
			t.Errorf("a subject that is open and does not say so, or the other way: %+v", x)
		}
	}
}

func classifyLayerCount(rows []ClassifyLayer, status string) (n int) {
	for _, l := range rows {
		if l.Status == status {
			n++
		}
	}
	return n
}

// classifyLayerSmallFiles is a project with one entry that a verdict can clear, for the tests that take one thing away.
func classifyLayerSmallFiles() classifyFiles {
	return classifyFiles{
		classifyLayerExtensions + "/one.md": "---\nid: one\nkind: check\nhooks: steps/core.md\n---\n## 1. Our words\n" + classifyLayerMine + "\n",
		KeyRegisterRel:                      "",
	}
}

// classifyLayerSmallCleared records the verdict that clears that entry.
func classifyLayerSmallCleared(t *testing.T, w base.World, r ClassifyRefs) {
	t.Helper()
	row, _ := classifyLayerRow(ClassifyLayers(w, r).Rows, "one", ClassifyVerdictMissing)
	put(t, w.Root, KeyRegisterRel, classifyLayerLine1(row.Digest, ClassifyKeepVerdict, ""))
	if a := ClassifyLayers(w, r); a.Err() != nil || len(a.Rows) != 2 || a.Rows[1].Verdict != ClassifyKeepVerdict {
		t.Fatalf("%v %+v", a.Err(), a.Rows)
	}
}

func classifyLayerLine1(digest, verdict, more string) string {
	return fmt.Sprintf(`{"entry":%q,"clause":"LC-E4","subject_digest":%q,"verdict":%q,"read":{"entry_line":%q,"core_line":%q}%s}`+"\n",
		classifyLayerExtensions+"/one.md", digest, verdict, classifyLayerMine, classifyLayerCores, more)
}

func TestClassifyLayersRefuse(t *testing.T) {
	basetest.Beside(t)
	// The release is this test's own: the last case moves one of its objects.
	from, theirs := classifyLayerRelease(t)
	loose := basetest.OtherChange("a refusal is tried by moving one loose object of the release, and a prepared copy holds its objects packed")
	w, _, r := classifyPairOver(t, loose, from, theirs, classifyLayerSmallFiles(), func() (base.World, *basetest.Control) {
		return basetest.World(t, basetest.Installed())
	})
	classifyLayerSmallCleared(t, w, r)
	register, err := os.ReadFile(filepath.Join(w.Root, KeyRegisterRel))
	must(t, err)
	in := func(rel string) string { return filepath.Join(w.Root, rel) }
	shut := func(rel string) func() func() {
		return func() func() {
			must(t, os.Chmod(in(rel), 0))
			return func() { must(t, os.Chmod(in(rel), 0o755)) }
		}
	}
	link := func(to, rel string) func() func() {
		return func() func() {
			must(t, os.MkdirAll(filepath.Dir(in(rel)), 0o755))
			must(t, os.Symlink(to, in(rel)))
			return func() { must(t, os.Remove(in(rel))) }
		}
	}
	write := func(rel, text, back string) func() func() {
		return func() func() {
			put(t, w.Root, rel, text)
			return func() {
				if back == "-" {
					must(t, os.Remove(in(rel)))
					os.Remove(filepath.Dir(in(rel))) // a directory only this case made
				} else {
					put(t, w.Root, rel, back)
				}
			}
		}
	}
	for name, c := range map[string]struct {
		cause string
		do    func() func()
	}{
		"register shut":           {"register-unreadable", shut(KeyRegisterRel)},
		"register line cut":       {"register-unreadable", write(KeyRegisterRel, string(register)+"{\"entry\":\n", string(register))},
		"register line no object": {"register-unreadable", write(KeyRegisterRel, string(register)+"[1]\n", string(register))},
		"register line null":      {"register-unreadable", write(KeyRegisterRel, "null\n", string(register))},
		"entry shut":              {"entry-unreadable", shut(classifyLayerExtensions + "/one.md")},
		"entry zero byte":         {"entry-unreadable", write(classifyLayerExtensions+"/two.md", "---\nhooks: steps/core.md\n---\n\x00\n", "-")},
		"shadows no UTF-8":        {"entry-unreadable", write(classifyLayerOverrides+"/two.md", "---\nshadows: steps/co\xffre.md\n---\n", "-")},
		"shadows byte escape":     {"entry-unreadable", write(classifyLayerOverrides+"/two.md", "---\nshadows: steps/core.md#2. Second gate\\351\n---\n", "-")},
		"extends byte escape":     {"entry-unreadable", write(classifyLayerExtensions+"/two.md", "---\nhooks: steps/core.md\nextends: '#2. Second gate\\351'\n---\n", "-")},
		"layer shut":              {"layer-unreadable", shut(classifyLayerExtensions)},
		"layer link to nothing":   {"layer-unreadable", link("nowhere", classifyLayerOverrides)},
		"entry link to nothing":   {"layer-unreadable", link("nowhere", classifyLayerExtensions+"/lost.md")},
		"plain file for a layer":  {"layer-unreadable", write(classifyLayerOverrides, "x", "-")},
		"link to nothing":         {"layer-unreadable", link("nowhere", classifyLayerExtensions+"/lost")},
		"directory link":          {"layer-unreadable", link(".", classifyLayerExtensions+"/sub")},
		"stamp damaged":           {"stamp-unreadable", write(StampRel, "commit: \n\x00", "-")},
	} {
		back := c.do()
		for _, a := range []interface {
			Err() error
			Clean() bool
		}{ClassifyLayers(w, r), ClassifyAdjudicable(w, r)} {
			if a.Err() == nil || a.Clean() {
				t.Errorf("%s: no refusal", name)
			}
		}
		if a := ClassifyLayers(w, r); a.State != ClassifyPartial || len(a.Refusals) == 0 || a.Refusals[0].Cause != c.cause {
			t.Errorf("%s: %+v", name, a.Refusals)
		}
		back()
	}
	if a := ClassifyLayers(w, r); a.Err() != nil {
		t.Fatalf("a case was not taken back: %v", a.Err())
	}

	// A layer directory that is itself a link is read, and one that is not there is an ordinary state.
	must(t, os.Rename(in(classifyLayerExtensions), in("kept")))
	if a := ClassifyLayers(w, r); a.Err() != nil || len(a.Rows) != 0 {
		t.Errorf("no layer directory: %v %+v", a.Err(), a.Rows)
	}
	must(t, os.Symlink(in("kept"), in(classifyLayerExtensions)))
	if a := ClassifyLayers(w, r); a.Err() != nil || len(a.Rows) != 2 {
		t.Errorf("a linked layer directory: %v %+v", a.Err(), a.Rows)
	}

	// An object of the release that is gone.
	r.Dist = DistOpen(w, r.Dist.Dir()) // the reader keeps a text it has read once
	id := git(t, w, r.Dist.Dir(), "rev-parse", r.Theirs+":core/skills/ai-dlc/steps/core.md")
	aside(t, object(r.Dist.Dir(), id), func() {
		a := ClassifyLayers(w, r)
		said := 0 // once by the search for shared headings, once by the entry's own core text
		for _, f := range a.Refusals {
			if f.Cause == "release-unreadable" && strings.HasSuffix(f.Text, "steps/core.md and its object cannot be read") {
				said++
			}
		}
		if said != 2 {
			t.Errorf("a core text that cannot be read: %+v", a.Refusals)
		}
	})
}

func TestClassifyLayersRefuseTheRelease(t *testing.T) {
	basetest.Beside(t)
	from, theirs := classifyLayerRelease(t)
	contract := from[classifyLayerContractRel]
	entry := "---\nhooks: steps/core.md\n---\n## Zulu\nx\n"
	for name, c := range map[string]struct{ path, text, cause string }{
		"contract cut":       {classifyLayerContractRel, strings.Replace(contract, "    level: ", "    lvl: ", 1), "contract-unreadable"},
		"supersessions lost": {classifyLayerContractRel, strings.ReplaceAll(contract, "  - shadows:", "  - shadow:"), "contract-unreadable"},
		"no vocabulary":      {classifyLayerSchemaRel, "-", "vocabulary-unreadable"},
		"other vocabulary":   {classifyLayerSchemaRel, `{"properties":{"verdict":{"enum":["fine"]}}}`, "vocabulary-unreadable"},
		"schema cut":         {classifyLayerSchemaRel, "{", "vocabulary-unreadable"},
	} {
		w, _, r := classifyPair(t, from, classifyFiles{c.path: c.text, "core/skills/ai-dlc/steps/core.md": theirs["core/skills/ai-dlc/steps/core.md"]},
			classifyFiles{classifyLayerExtensions + "/one.md": entry})
		a := ClassifyLayers(w, r)
		_, drift := classifyLayerRow(a.Rows, "one", classifyLayerHookDrift)
		if a.State != ClassifyPartial || a.Refusals[0].Cause != c.cause || !drift {
			t.Errorf("%s: %+v %+v", name, a.Refusals, a.Rows)
		}
	}
	// A release that has no contract yet asks for nothing.
	w, _, r := classifyPair(t, from, classifyFiles{classifyLayerContractRel: "-", classifyLayerSchemaRel: "-",
		"core/skills/ai-dlc/steps/core.md": theirs["core/skills/ai-dlc/steps/core.md"]}, classifyFiles{classifyLayerExtensions + "/one.md": entry})
	if a := ClassifyLayers(w, r); a.Err() != nil || len(a.Rows) != 1 || a.Rows[0].Status != classifyLayerHookDrift {
		t.Errorf("no contract: %v %+v", a.Err(), a.Rows)
	}
	if s := ClassifyAdjudicable(w, r); s.Err() != nil || len(s.Rows) != 1 || len(s.Rows[0].Clauses) != 0 {
		t.Errorf("a clause that no contract has: %+v", s.Rows)
	}
	// What asks for a verdict and what blocks is the contract's to say.
	level := func(id, from, to string) string {
		return strings.Replace(contract, "  - id: "+id+"\n    subject: extension\n    level: "+from, "  - id: "+id+"\n    subject: extension\n    level: "+to, 1)
	}
	for _, c := range []struct {
		contract, status string
		rows             int
		hard             bool
	}{
		{level("LC-E4", "ADJUDICATED", "WARN"), classifyLayerHookDrift, 1, false},
		{level("LC-E4", "ADJUDICATED", "ERROR"), classifyLayerHookDrift, 1, false},
	} {
		w, _, r := classifyPair(t, from, classifyFiles{classifyLayerContractRel: c.contract, "core/skills/ai-dlc/steps/core.md": theirs["core/skills/ai-dlc/steps/core.md"]},
			classifyFiles{classifyLayerExtensions + "/one.md": entry})
		if a := ClassifyLayers(w, r); a.Err() != nil || c.contract == contract || len(a.Rows) != c.rows || a.Rows[0].Status != c.status || a.Rows[0].Hard != c.hard {
			t.Errorf("another level: %v %+v", a.Err(), a.Rows)
		}
	}
}

func TestClassifyLayersStandAlone(t *testing.T) {
	basetest.Beside(t)
	w, c := basetest.World(t, basetest.Installed())
	// The test writes the release's settings: a copy of the shared one's files.
	released := classifyLayerReleased(t, false)
	_, _, places := released.ReadOnly(t)
	dist := filepath.Join(filepath.Dir(w.Root), "release")
	must(t, os.CopyFS(dist, os.DirFS(places[basetest.Project])))
	classifyLayerSmallFiles().lay(t, w.Root)
	r := releaseRefs(t, w, dist, released.ids)
	classifyLayerSmallCleared(t, w, r)
	want := fmt.Sprint(ClassifyLayers(w, r))
	for k, v := range map[string]string{"GIT_DIR": "/nowhere", "GIT_WORK_TREE": "/nowhere", "GIT_LITERAL_PATHSPECS": "0", "GIT_ICASE_PATHSPECS": "1",
		"GIT_EXTERNAL_DIFF": "false", "GIT_DIFF_OPTS": "-U9", "GIT_CONFIG_COUNT": "1", "GIT_CONFIG_KEY_0": "diff.noprefix", "GIT_CONFIG_VALUE_0": "true"} {
		c.SetEnv(k, v)
	}
	for _, root := range []string{w.Root, r.Dist.Dir()} {
		at := filepath.Join(root, ".git/config")
		text, err := os.ReadFile(at)
		must(t, err)
		must(t, os.WriteFile(at, append(text, "[diff]\n\texternal = false\n\tinterHunkContext = 50\n\tnoprefix = true\n[color]\n\tui = always\n"...), 0o644))
	}
	if got := fmt.Sprint(ClassifyLayers(w, r)); got != want {
		t.Errorf("the environment changes the answer:\n%s\n%s", want, got)
	}

	row, _ := classifyLayerRow(ClassifyLayers(w, r).Rows, "one", classifyLayerHookDrift)
	digest := projBlobID([]byte(projBlobID([]byte("---\nid: one\nkind: check\nhooks: steps/core.md\n---\n## 1. Our words\n"+classifyLayerMine+"\n")) + "\n" +
		git(t, w, r.Dist.Dir(), "rev-parse", r.Theirs+":core/skills/ai-dlc/steps/core.md") + "\n"))
	put(t, w.Root, KeyRegisterRel, classifyLayerLine1(digest, ClassifyKeepVerdict, "")+classifyLayerLine1(digest, "retire", ""))
	a := ClassifyLayers(w, r)
	if l, is := classifyLayerRow(a.Rows, "one", classifyLayerContradiction); !is || !l.Hard || l.Target != "LC-E4" || row.Verdict != ClassifyKeepVerdict {
		t.Errorf("two verdicts: %+v", a.Rows)
	}
	put(t, w.Root, KeyRegisterRel, classifyLayerLine1(digest, ClassifyKeepVerdict, "")+classifyLayerLine1(digest, "retire", `,"supersedes":"the first","reason":"r"`))
	a = ClassifyLayers(w, r)
	if _, is := classifyLayerRow(a.Rows, "one", classifyLayerContradiction); is {
		t.Errorf("a verdict that says what it overturns: %+v", a.Rows)
	}
	r.Base = r.Theirs
	if a = ClassifyLayers(w, r); a.Err() != nil || len(a.Notes) != 1 || !strings.HasPrefix(a.Notes[0], "DRIFT-RANGE-DEGENERATE") {
		t.Errorf("one commit on both sides: %v %q", a.Err(), a.Notes)
	}
}

// Every code this detector has is a code of the contract, and every code of the contract for a layer entry is one of its.
func TestClassifyLayerCodes(t *testing.T) {
	from, _ := classifyLayerRelease(t)
	clauses, err := checks.LayerClauses(from[classifyLayerContractRel])
	must(t, err)
	var want []string
	for _, c := range clauses {
		if strings.HasPrefix(c.Code, "HARD-") || strings.HasPrefix(c.Code, "OVERRIDE-") || strings.HasPrefix(c.Code, "EXTENSION-") {
			want = append(want, c.Code)
		}
	}
	slices.Sort(want)
	want = slices.Compact(want)
	if got := ClassifyLayerCodes(); !slices.Equal(got, want) {
		a, b := classifyLayerDiff(want, got)
		t.Errorf("only in the contract: %v; only here: %v", a, b)
	}
}

// Every number a reader of the landed package finds in a text has a heading here.
func TestClassifyLayerHeads(t *testing.T) {
	var lines []string
	for _, marks := range []string{"#", "##", "###", "####", "#####", "**", "- **", "> ## "} {
		for _, gap := range []string{"", " ", "\t", "  ", "\u00a0", "\u3000", "\r", "\ufeff", "\xff"} {
			for _, id := range []string{"1", "12", "3b", "4-a", "AP", "A1", "Check 5", "Check AP", "Rule 7", "Rule  8a", "x", "Words"} {
				for _, end := range []string{". T", " . T", " — T", " -- T", ": T", ".", "", " [ext:e] — T", ". [core] T", ".** T"} {
					lines = append(lines, marks+gap+id+end)
				}
			}
		}
	}
	met := 0
	for _, l := range lines {
		var got, rules []string
		for _, h := range classifyLayerHeads(l) {
			if met++; h.Space == ClassifySpaceCheck {
				got = append(got, h.ID)
			} else {
				rules = append(rules, h.ID)
			}
			if h.Prefix != "" {
				made := h.Prefix + "[ext:e] " + l[len(h.Prefix):]
				if again := classifyLayerHeads(made); !h.Labelled && (len(again) != 1 || !again[0].Labelled || again[0].ID != h.ID || again[0].Title != h.Title) {
					t.Errorf("%q, labelled %q, reads as %+v", l, made, again)
				}
			}
		}
		if want := checks.LayerDefinedAnchors(l); !slices.Equal(got, want) {
			t.Errorf("%q: numbers %q, want %q", l, got, want)
		}
		if want := checks.LayerDefinedRules(classifyLayerPlain(l)); !slices.Equal(rules, want) {
			t.Errorf("%q: rules %q, want %q", l, rules, want)
		}
	}
	if met < 300 {
		t.Fatalf("only %d headings met", met)
	}
}

// The two readers this package takes from package checks answer as the ones the layer check uses.
func TestClassifyLayerReadersOfChecks(t *testing.T) {
	const text = "---\nid: a\nshadows: \tsteps/x.md \nshadows: later\n---\nhooks: body\n"
	if a, b, c := checks.LayerField(text, "shadows"), checks.LayerField(text, "hooks"), checks.LayerField("x\n"+text, "id"); a != "steps/x.md " || b != "" || c != "" {
		t.Errorf("fields %q %q %q", a, b, c)
	}
	if !checks.LayerSameTitle("review the story gate", "review story") || checks.LayerSameTitle("the gate", "the gates") || checks.LayerSameTitle("review story", "deploy story") {
		t.Error("titles")
	}
}
