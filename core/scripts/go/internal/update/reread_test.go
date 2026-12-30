package update

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

const (
	rereadOwn  = "The project adds this one line of its own words here."
	rereadBoth = "Run `scripts/ai-dlc/PART --map f` before the first pass is sent.\n"
	rereadNew  = "Run `scripts/ai-dlc/go/ai-dlc part map f` before the first pass is sent.\n"
)

// rereadFiles is a release in which three core files change: names in names.md, its meaning too in both.md, and in
// parts.md names in the first section and the meaning of a child of the second.
func rereadFiles(t *testing.T) (from, theirs classifyFiles) {
	t.Helper()
	from, theirs = classifyLayerRelease(t)
	steps := "core/skills/ai-dlc/steps/"
	parts := "# P\n\n## 1. Only names\nRUN\n## 2. A parent\nIt stands.\n\n### 2a. Its child\nRUN\nLimit: NUM.\n\n## 3. Alike\nsame\n"
	from["VERSION"], theirs["VERSION"] = "1.0.0\n", "2.0.0\n"
	for name, text := range map[string]string{"names.md": "# N\n\nRUN\nIt stands.\n", "both.md": "# B\n\nRUN\nThe limit is NUM.\n", "parts.md": parts} {
		from[steps+name] = rereadOldNames.Replace(strings.NewReplacer("RUN", rereadBoth, "NUM", "3").Replace(text))
		theirs[steps+name] = strings.NewReplacer("RUN", rereadNew, "NUM", "4").Replace(text)
	}
	return from, theirs
}

// rereadShared is that release for every test here. The first that asks brings the files, for only a test can read them.
var rereadShared struct {
	sync.Mutex
	*sharedRelease
}

func rereadReleased(t *testing.T) *sharedRelease {
	t.Helper()
	from, theirs := rereadFiles(t)
	rereadShared.Lock()
	defer rereadShared.Unlock()
	if rereadShared.sharedRelease == nil {
		rereadShared.sharedRelease = shareRelease(func() []classifyFiles { return []classifyFiles{from, theirs} })
	}
	return rereadShared.sharedRelease
}

// rereadWorld is a project over that release, which its test changes in its files alone. The program stands outside the project.
func rereadWorld(t *testing.T, more classifyFiles) (w base.World, c *basetest.Control, dist string, r ClassifyRefs) {
	t.Helper()
	w, c = basetest.World(t, basetest.Installed())
	return rereadOver(t, w, c, more)
}

// rereadWorldToChange is rereadWorld for a test that commits in the project.
func rereadWorldToChange(t *testing.T, why basetest.WhyChange) (w base.World, c *basetest.Control, dist string, r ClassifyRefs) {
	t.Helper()
	w, c = basetest.WorldToChange(t, why, basetest.Installed())
	return rereadOver(t, w, c, nil)
}

func rereadOver(t *testing.T, w base.World, c *basetest.Control, more classifyFiles) (base.World, *basetest.Control, string, ClassifyRefs) {
	t.Helper()
	files := classifyFiles{}
	for name, front := range map[string]string{"names": "steps/names.md", "both": "steps/both.md",
		"first": "steps/parts.md\nextends: '#1. Only names'", "parent": "steps/parts.md\nextends: '#2. A parent'",
		"alike": "steps/parts.md\nextends: '#3. Alike'", "nowhere": "steps/parts.md\nextends: '#1. Only names, #9. Gone'"} {
		files[rereadEntry(name)] = rereadText(name, front, "")
	}
	for name, text := range more {
		files[name] = text
	}
	r := rereadReleased(t).over(t, w, files)
	put(t, w.Root, StampRel, "version: 1.0.0\ncommit: "+r.Base+"\n")
	w.Cwd, w.Root = w.Root, t.TempDir()
	return w, c, r.Dist.Dir(), r
}

func rereadEntry(name string) string { return classifyLayerExtensions + "/" + name + ".md" }

func rereadText(name, hooks, more string) string {
	return "---\nid: " + name + "\nkind: step\nhooks: " + hooks + "\n---\n## Ours " + name + "\n" + rereadOwn + "\n" + more
}

func rereadCall(w base.World, c *basetest.Control, args ...string) (r base.Result, out, told string) {
	a, b := len(c.Stdout()), len(c.Stderr())
	r = Reread(w, args)
	return r, c.Stdout()[a:], c.Stderr()[b:]
}

func rereadRegister(t *testing.T, w base.World) (text string, lines []rereadLine) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(w.Cwd, KeyRegisterRel))
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	must(t, err)
	for _, l := range strings.Split(strings.TrimSuffix(string(b), "\n"), "\n") {
		var one rereadLine
		must(t, json.Unmarshal([]byte(l), &one))
		lines = append(lines, one)
	}
	return string(b), lines
}

func rereadOpenNow(t *testing.T, w base.World, r ClassifyRefs) (out []string) {
	t.Helper()
	a := ClassifyLayers(w, r)
	must(t, a.Err())
	for _, l := range a.Rows {
		if l.Status == ClassifyVerdictMissing {
			out = append(out, strings.TrimSuffix(filepath.Base(l.Entry), ".md"))
		}
	}
	slices.Sort(out)
	return out
}

func TestReread(t *testing.T) {
	basetest.Beside(t)
	w, c, dist, r := rereadWorld(t, nil)
	if got := rereadOpenNow(t, w, r); !slices.Equal(got, []string{"both", "first", "names", "nowhere", "parent"}) {
		t.Fatalf("asked before: %v", got)
	}

	// A look writes nothing.
	res, out, told := rereadCall(w, c, "--dist", dist, "--theirs", r.Theirs)
	if text, _ := rereadRegister(t, w); res.Exit != 0 || told != "" || text != "" || res.Values["recorded"] != "0" || !strings.HasPrefix(out, "asked\n") {
		t.Fatalf("exit %d, %v, told %q, register %q, printed\n%s", res.Exit, res.Values, told, text, out)
	}
	for _, want := range []string{"without a reading, no earlier decision: 2\n", "still asked: 3\n",
		"\n  -5 The limit is 3.\n  +5 The limit is 4.\n", "\n### 2a. Its child\n", "parent.md, '2. A parent': every passage below\n",
		"partition-document" + ".sh --map -> ai-dlc part map: 3\n", `"verdict":"","recorded_utc":"","reason":"","read":{"entry_line":"","core_line":""}}`} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
	if strings.Contains(out, "alike.md") || strings.Contains(out, "+3 Run") {
		t.Errorf("shown though nothing of it is asked:\n%s", out)
	}

	// The release as a project has it, in a bare repository. The shared one is locked: a copy can be removed again.
	bare := basetest.EmptyBareAt(t, w, filepath.Join(t.TempDir(), "clone"))
	for _, held := range []string{"objects", "refs"} {
		kept := keptTree(t, filepath.Join(dist, ".git", held))
		for _, f := range kept {
			if f.Mode.IsDir() {
				f.Mode |= 0o700
			}
		}
		layTree(t, filepath.Join(bare, held), kept)
	}
	res, out, told = rereadCall(w, c, "--record", "--dist", bare, "--theirs", r.Theirs)
	if res.Exit != 0 || told != "" || res.Values["recorded"] != "2" || res.Values["asked"] != "3" || !strings.Contains(out, "\nrecorded without a reading, no earlier decision: 2\n") {
		t.Fatalf("exit %d, %v, told %q, printed\n%s", res.Exit, res.Values, told, out)
	}
	if got := rereadOpenNow(t, w, r); !slices.Equal(got, []string{"both", "nowhere", "parent"}) {
		t.Errorf("asked after: %v", got)
	}
	text, lines := rereadRegister(t, w)
	if len(lines) != 2 || lines[0].Entry != rereadEntry("names") || lines[0].Clause != "LC-E4" || lines[1].Entry != rereadEntry("first") || lines[1].Clause != "LC-E14" {
		t.Fatalf("register: %s", text)
	}
	for _, l := range lines {
		if l.By != "ai-dlc-update reread, release 2.0.0" || l.Verdict != ClassifyKeepVerdict || l.Recorded == "" || len(l.Proof) != 1 || l.Proof[0].Places != 1 ||
			l.Read.Entry != rereadOwn || !strings.Contains(l.Reason, "since the project's version, 1.0.0 ("+r.Base[:12]+")") ||
			!strings.Contains(l.Reason, "Nobody read the entry; no earlier decision existed.") {
			t.Errorf("record %+v", l)
		}
	}
	res, _, _ = rereadCall(w, c, "--record", "--dist", dist, "--theirs", r.Theirs)
	if again, _ := rereadRegister(t, w); again != text || res.Values["recorded"] != "0" {
		t.Errorf("a second call wrote: %v\n%s", res.Values, again)
	}
}

// Every entry here stands on the file in which names alone changed. Each row says what a register or an entry holds, and
// whether a program may still answer.
func TestRereadHeld(t *testing.T) {
	basetest.Beside(t)
	old := "It calls " + rereadOldNames.Replace("PART") + " by hand.\n"
	w, c, dist, r := rereadWorld(t, classifyFiles{
		rereadEntry("a-old-name"): rereadText("a-old-name", "steps/names.md", old),
		rereadEntry("d-library"):  rereadText("d-library", "steps/names.md", "It calls runner"+".py by hand.\n"),
		rereadEntry("e-library"):  rereadText("e-library", "steps/names.md", "It calls tools/runner"+".py by hand.\n"),
		rereadEntry("f-library"):  rereadText("f-library", "steps/names.md", "It calls scripts/ai-dlc/ai_dlc/runner"+".py by hand.\n"),
		rereadEntry("h-flag"):     rereadText("h-flag", "steps/names.md", "It adds `--strict` behind `--map f`.\n"),
		rereadEntry("i-second"):   rereadText("i-second", "steps/names.md steps/both.md", ""),
		rereadEntry("j-extends"):  rereadText("j-extends", "steps/names.md\nextends: 'steps/both.md#B'", ""),
		rereadEntry("l-more"):     rereadText("l-more", "steps/names.md\n  steps/both.md", ""),
		rereadEntry("m-quoted"):   rereadText("m-quoted", "steps/names.md\n\"extends\": steps/both.md", ""),
		rereadEntry("n-body"):     rereadText("n-body", "steps/names.md", "See steps/both.md too.\n"),
		rereadEntry("o-full"):     rereadText("o-full", "steps/names.md\nsee: core/skills/ai-dlc/steps/names.md\nand: .claude/skills/ai-dlc/steps/names.md", ""),
		rereadEntry("p-yaml"):     rereadText("p-yaml", "steps/names.md\nsee: core-manifest.yaml", ""),
		rereadEntry("k-itself"):   rereadText("k-itself", "steps/names.md, ./steps/names.md", ""),
		rereadEntry("g-like-it"):  rereadText("g-like-it", "steps/names.md", "It calls our-runner"+".py and runner"+".pyc by hand.\n"),
		rereadEntry("b-title"):    rereadText("b-title", "steps/names.md", "\n## N of ours\n"),
		rereadEntry("c-short"):    "---\nid: c\nkind: step\nhooks: steps/names.md\n---\n## Ours\nshort\n",
	})
	names := []string{"dotted", "last-keep", "last-other", "old-key", "new-key", "other-key", "edited", "other-core", "older-core", "capitals", "unread"}
	var register strings.Builder
	line := func(name, digest, verdict string) {
		b, err := json.Marshal(map[string]any{"clause": "LC-E4", "entry": rereadEntry(name), "subject_digest": digest, "verdict": verdict, "recorded_utc": "2026-05-06T07:08:09Z", "reason": "r", "read": map[string]string{"entry_line": rereadOwn, "core_line": "It stands."}})
		must(t, err)
		register.WriteString(string(b) + "\n")
	}
	core := func(ref, name string) string {
		return git(t, w, dist, "rev-parse", ref+":core/skills/ai-dlc/steps/"+name)
	}
	namesWas, namesNow, bothWas := core(r.Base, "names.md"), core(r.Theirs, "names.md"), core(r.Base, "both.md")
	for _, name := range names {
		text := rereadText(name, "steps/names.md", "")
		put(t, w.Cwd, rereadEntry(name), text)
		blob := projBlobID([]byte(text))
		was, now := classifyLayerDigest(blob, namesWas), classifyLayerDigest(blob, namesNow)
		switch name {
		case "last-other":
			line(name, "1", ClassifyKeepVerdict)
			line(name, "2", "contradicts-core")
		case "old-key":
			line(name, was, "contradicts-core")
		case "new-key":
			line(name, now, "retire")
		case "dotted":
			register.WriteString(strings.Replace(`{"clause":"LC-E4","entry":"ENTRY","subject_digest":"9","verdict":"contradicts-core","recorded_utc":"x","reason":"r"}`, "ENTRY", "./"+rereadEntry(name), 1) + "\n")
		case "other-key":
			line(name, "3", "retire")
		case "edited":
			line(name, classifyLayerDigest(projBlobID([]byte(text+"before")), namesWas), ClassifyKeepVerdict)
		case "other-core":
			line(name, classifyLayerDigest(blob, bothWas), ClassifyKeepVerdict)
		case "older-core":
			line(name, classifyLayerDigest(blob, projBlobID([]byte("older"))), ClassifyKeepVerdict)
		case "unread":
			register.WriteString(strings.NewReplacer("ENTRY", rereadEntry(name), "DIGEST", was).Replace(`{"clause":"LC-E4","entry":"ENTRY","subject_digest":"DIGEST","verdict":"still-additive","recorded_utc":"x","reason":"r"}`) + "\n")
		case "capitals":
			line(strings.ToUpper(name), "5", "retire")
		}
		if name == "last-keep" || name == "other-key" || name == "old-key" || name == "new-key" {
			line(name, was, ClassifyKeepVerdict)
		}
	}
	put(t, w.Cwd, KeyRegisterRel, strings.TrimSuffix(register.String(), "\n")) // no line end
	res, out, told := rereadCall(w, c, "--record", "--dist", dist, "--theirs", r.Theirs)
	if res.Exit != 0 || told != "" {
		t.Fatalf("exit %d, told %q\n%s", res.Exit, told, out)
	}
	open := rereadOpenNow(t, w, r)
	for name, why := range map[string]string{"last-keep": "", "other-key": "", "names": "", "b-title": "",
		"d-library": ", at line 8", "e-library": ", at line 8", "f-library": "itself, at line 8", "g-like-it": "",
		"h-flag": "it holds `--map, which may mean a deleted file or how one was called, at line 8", "i-second": "its front matter names steps/both.md too", "j-extends": "its front matter names steps/both.md too", "k-itself": "", "n-body": "", "o-full": "", "p-yaml": "its front matter names core-manifest.yaml too", "m-quoted": "its front matter names steps/both.md too", "l-more": "its front matter names steps/both.md too", "unread": "the decision recorded on it was made on another text",
		"edited": "the decision recorded on it was made on another text", "other-core": "the decision recorded on it was made on another text", "older-core": "the decision recorded on it was made on another text",
		"capitals":   "the last decision recorded on it says retire",
		"a-old-name": "itself, at line 8", "c-short": "no line of it or of its core text", "last-other": "the last decision recorded on it says contradicts-core",
		"dotted":  "the last decision recorded on it says contradicts-core",
		"old-key": "a decision recorded on it says contradicts-core", "new-key": "a decision recorded on it says retire"} {
		if slices.Contains(open, name) != (why != "") {
			t.Errorf("%s: asked %v", name, why == "")
		}
		if why != "" && !strings.Contains(out, "asked because "+why) && !strings.Contains(out, why) {
			t.Errorf("%s: no word of %q in\n%s", name, why, out)
		}
	}
	if !strings.Contains(out, "the earlier decision carried: 2\n") {
		t.Errorf("what was carried is not told:\n%s", out)
	}
	_, lines := rereadRegister(t, w)
	if i := slices.IndexFunc(lines, func(l rereadLine) bool { return l.By != "" && l.Entry == rereadEntry("last-keep") }); i < 0 ||
		!strings.Contains(lines[i].Reason, "the earlier decision of 2026-05-06T07:08:09Z is carried") {
		t.Errorf("the carried record: %+v", lines)
	}
}

// What an entry says of old files holds it back, however it says it; what is no name of one does not. Two entries of one
// text share their digest: when one is asked, so is the other.
func TestRereadSigns(t *testing.T) {
	basetest.Beside(t)
	more, want := classifyFiles{}, []string{"both", "nowhere", "parent"}
	for i, row := range oldSignsAsked {
		name := fmt.Sprintf("asked-%02d", i)
		more[rereadEntry(name)] = rereadText(name, "steps/names.md", oldSignsPut.Replace(row[1])+"\n")
		want = append(want, name)
	}
	for i, text := range oldSignsQuiet {
		name := fmt.Sprintf("quiet-%02d", i)
		if i%12 == 0 { // a sentence, a list and a path; TestRereadQuiet asks of every one
			more[rereadEntry(name)] = rereadText(name, "steps/names.md", oldSignsPut.Replace(text)+"\n")
		}
	}
	more[rereadEntry("twin-1")] = rereadText("twin", "steps/names.md", "")
	more[rereadEntry("twin-2")] = more[rereadEntry("twin-1")]
	w, c, dist, r := rereadWorld(t, more)
	b, err := json.Marshal(map[string]any{"clause": "LC-E4", "entry": rereadEntry("twin-1"), "subject_digest": "1", "verdict": "retire", "recorded_utc": "x", "reason": "r"})
	must(t, err)
	put(t, w.Cwd, KeyRegisterRel, string(b)+"\n")
	res, out, told := rereadCall(w, c, "--record", "--dist", dist, "--theirs", r.Theirs)
	if res.Exit != 0 || !strings.Contains(out, "twin-2.md, the whole file: no passage: nothing but names, line breaks or blanks at the end of a line changed; asked because another entry with the same text is asked") {
		t.Fatalf("exit %d, told %q\n%s", res.Exit, told, out)
	}
	want = append(want, "twin-1", "twin-2")
	slices.Sort(want)
	if got := rereadOpenNow(t, w, r); !slices.Equal(got, want) {
		t.Errorf("asked\n%v, want\n%v", got, want)
	}
}

// Nothing holds an entry back for a text that is no sign, asked of the function that decides it for each entry of a pull.
func TestRereadQuiet(t *testing.T) {
	const target = "steps/names.md"
	at := classifyLayerCorePath(target)
	from, theirs := rereadFiles(t)
	in := &classifyLayerInput{Base: "b", Theirs: "t", Core: map[classifyLayerAt]classifyLayerCore{
		{"b", at}: {There: true, Text: from[at], Blob: projBlobID([]byte(from[at]))}, {"t", at}: {There: true, Text: theirs[at], Blob: projBlobID([]byte(theirs[at]))}}}
	names := rereadTestNames()
	held := func(text string) string {
		e := classifyLayerEntry{Path: rereadEntry("one"), Text: rereadText("one", target, oldSignsPut.Replace(text)+"\n")}
		e.Blob = projBlobID([]byte(e.Text))
		r := classifyLayerReading{Entry: e.Path, Target: target, Status: classifyLayerHookDrift, Digest: classifyLayerDigest(e.Blob, in.at("t", target).Blob)}
		why, _ := rereadHeld(in, e, r, names, []classifyLayerReading{r}, nil)
		return why
	}
	if from[at] == "" || theirs[at] == "" || from[at] == theirs[at] {
		t.Fatalf("%s holds %q, then %q", at, from[at], theirs[at])
	}
	// The control names no old file, which would be told before any sign is asked for.
	control := [2]string{"folder", "Read `reconcile/` first."}
	if !slices.Contains(oldSignsAsked, control) {
		t.Fatalf("%q is no sign of the table", control)
	}
	if why := held(control[1]); !strings.HasPrefix(why, "it holds `reconcile/") || !strings.HasSuffix(why, ", which may mean a deleted file or how one was called, at line 8") {
		t.Errorf("%s: %q is not that it holds a sign", control[1], why)
	}
	for _, text := range oldSignsQuiet {
		if why := held(text); why != "" {
			t.Errorf("%s: %s", text, why)
		}
	}
}

// One digest stands for every decision on an entry and its core file. An open one that is not proven holds the entry back.
func TestRereadOneDigest(t *testing.T) {
	basetest.Beside(t)
	w, c, dist, r := rereadWorld(t, classifyFiles{
		rereadEntry("titled"): "---\nid: titled\nkind: step\nhooks: steps/parts.md\nextends: '#1. Only names'\n---\n## Its child\n" + rereadOwn + "\n",
	})
	res, out, _ := rereadCall(w, c, "--record", "--dist", dist, "--theirs", r.Theirs)
	if res.Exit != 0 || res.Values["recorded"] != "2" || !strings.Contains(out, "it is asked about EXTENSION-TITLE-MATCHES-CORE too") {
		t.Errorf("exit %d %v\n%s", res.Exit, res.Values, out)
	}
}

func TestRereadOverride(t *testing.T) {
	basetest.Beside(t)
	w, c, dist, r := rereadWorldToChange(t, basetest.BetweenRuns)
	put(t, w.Cwd, classifyLayerOverrides+"/ours.md", "---\nshadows: steps/parts.md#1. Only names\nbase_sha: "+r.Base+"\n---\n## 1. Only names\n"+rereadOwn+"\n")
	res, out, _ := rereadCall(w, c, "--record", "--dist", dist, "--theirs", r.Theirs)
	if res.Exit != 0 || res.Values["recorded"] != "2" || res.Values["asked"] != "4" || !strings.Contains(out, "overrides/ours.md, '1. Only names': no passage") ||
		!strings.Contains(out, "settle it, from the project's root, with\n") {
		t.Fatalf("exit %d %v\n%s", res.Exit, res.Values, out)
	}
	// The command is typed as it is printed.
	_, after, _ := strings.Cut(out, "with\n    ")
	typed, _, _ := strings.Cut(after, "\n")
	args, ok := strings.CutPrefix(typed, NextProgram+" "+ApplyReadoptVerb+" ")
	w.Root = w.Cwd
	git(t, w, w.Root, "add", "-A")
	git(t, w, w.Root, "commit", "-q", "--allow-empty", "-m", "project")
	told := len(c.Stderr())
	if res := applyReadoptVerb(w, strings.Fields(args)); !ok || res.Exit != 0 {
		t.Errorf("%s: exit %d, told %q", typed, res.Exit, c.Stderr()[told:])
	}
}

func TestRereadRefuses(t *testing.T) {
	basetest.Beside(t)
	w, c, dist, r := rereadWorld(t, nil)
	refused := func(label, says string, w base.World, args ...string) {
		t.Helper()
		before, _ := os.ReadFile(filepath.Join(w.Cwd, KeyRegisterRel))
		res, out, told := rereadCall(w, c, args...)
		after, _ := os.ReadFile(filepath.Join(w.Cwd, KeyRegisterRel))
		if res.Exit != 2 || out != "" || !strings.Contains(told, says) || string(before) != string(after) {
			t.Errorf("%s: exit %d, printed %q, told %q", label, res.Exit, out, told)
		}
	}
	good := []string{"--record", "--dist", dist, "--theirs", r.Theirs}
	refused("no --theirs", "--theirs <commit> is missing", w, "--dist", dist)
	refused("no clone", "--dist", w, "--theirs", r.Theirs)
	refused("a release nobody has", "none-such", w, "--dist", dist, "--theirs", "none-such")
	put(t, w.Cwd, KeyRegisterRel, "{\n")
	refused("a register that is no register", "register", w, good...)
	must(t, os.Remove(filepath.Join(w.Cwd, KeyRegisterRel)))
	stamp, err := os.ReadFile(filepath.Join(w.Cwd, StampRel))
	must(t, err)
	must(t, os.Remove(filepath.Join(w.Cwd, StampRel)))
	refused("no stamp", "names a commit", w, good...)
	put(t, w.Cwd, StampRel, string(stamp))
	deaf := w
	deaf.FS = rereadDeaf{releaseListed{w.FS, dist}}
	refused("an append that did not happen", "does not read back", deaf, good...)
	if res, _, told := rereadCall(w, c, good...); res.Exit != 0 || res.Values["recorded"] != "2" {
		t.Errorf("the same call with nothing wrong: exit %d, told %q", res.Exit, told)
	}
}

// releaseListed is the file system of a World that lists the way to the release at dist too: above the test's own directory a World lists
// only what leads there, and one that is wrapped resolves every path by those lists.
type releaseListed struct {
	base.FS
	dist string
}

func (f releaseListed) ReadDir(p string) ([]string, error) {
	names, err := f.FS.ReadDir(p)
	if down, above := strings.CutPrefix(f.dist, strings.TrimSuffix(p, "/")+"/"); err == nil && above {
		if name, _, _ := strings.Cut(down, "/"); !slices.Contains(names, name) {
			names = append(slices.Clone(names), name)
		}
	}
	return names, err
}

type rereadDeaf struct{ base.FS }

func (rereadDeaf) Append(string, []byte, uint32) error { return nil }

// A judgement with the new records in it that answers less, or more, than they were written for stops the write.
func TestRereadAgain(t *testing.T) {
	reading := func(entry, status, verdict string) classifyLayerReading {
		return classifyLayerReading{Entry: entry, Digest: "d", Status: status, Verdict: verdict}
	}
	before := &classifyLayerJudge{read: []classifyLayerReading{reading("a", "s", ""), reading("b", "s", ""), reading("c", "s", "x")}}
	wrote := []rereadAsk{{Entry: "a", Digest: "d"}}
	for name, row := range map[string]struct {
		read []classifyLayerReading
		good bool
	}{
		"as wanted":     {[]classifyLayerReading{reading("a", "s", "x"), reading("b", "s", ""), reading("c", "s", "x")}, true},
		"not answered":  {[]classifyLayerReading{reading("a", "s", ""), reading("b", "s", "")}, false},
		"another one":   {[]classifyLayerReading{reading("a", "s", "x"), reading("b", "s", "x")}, false},
		"one taken off": {[]classifyLayerReading{reading("a", "s", "x"), reading("c", "s", "")}, false},
	} {
		if wrong := rereadAgain(before, &classifyLayerJudge{read: row.read}, wrote); (wrong == "") != row.good {
			t.Errorf("%s: %q", name, wrong)
		}
	}
}

// What leaves a section for another place is shown to who stands on the section, and a section that itself goes under
// another heading is asked although its own text changed in names only.
func TestRereadMoved(t *testing.T) {
	names := rereadTestNames()
	was := rereadOldNames.Replace("## 1. Alpha\n" + rereadBoth + "\nAlways ask first. Never push.\n\n### 1a. Its child\n" + rereadBoth + "\n## 2. Beta\nTwo.\n")
	left := "## 1. Alpha\n" + rereadNew + "\n### 1a. Its child\n" + rereadNew + "\n## 2. Beta\nTwo.\n\nAlways ask first. Never push.\n"
	under := "## 1. Alpha\n" + rereadNew + "\nAlways ask first. Never push.\n\n## 2. Beta\nTwo.\n\n### 1a. Its child\n" + rereadNew
	stays := strings.Replace(under, "\n## 2. Beta\nTwo.\n", "", 1) + "\n## 2. Beta\nTwo.\n"
	ask := func(now, section string) (rereadAsk, string) {
		t.Helper()
		in := &classifyLayerInput{Theirs: "t", Core: map[classifyLayerAt]classifyLayerCore{
			{"b", classifyLayerCorePath("steps/x.md")}: {There: true, Text: was}, {"t", classifyLayerCorePath("steps/x.md")}: {There: true, Text: now}}}
		a := rereadAsk{Entry: "e", Status: classifyLayerAnchorDrift, Clause: "LC-E14", Pair: rereadPair{"b", "steps/x.md"}, Sections: []string{section}}
		rereadProve(&a, in, names)
		text, err := rereadShown{Plan: rereadPlan{Ask: []rereadAsk{a}}, Theirs: "t", Names: names,
			Core: func(ref, target string) string { return in.at(ref, target).Text }}.Text()
		must(t, err)
		return a, text
	}
	if a, text := ask(left, "1. Alpha"); a.Proven || !strings.Contains(text, " Always ask first.\n") || !strings.Contains(text, ": every passage below\n") {
		t.Errorf("two sentences left: proven %v\n%s", a.Proven, text)
	}
	if a, text := ask(under, "1a. Its child"); a.Proven || !a.Moved || !strings.Contains(text, "stands under another heading") {
		t.Errorf("under another parent: %+v\n%s", a, text)
	}
	if a, _ := ask(stays, "1a. Its child"); !a.Proven || a.Moved {
		t.Errorf("under its own parent: %+v", a)
	}
}

// Wherever Markdown is read wrong, two lines made one are still two lines made one: such a text is asked. An item that
// begins with code right behind another item is a shape that the blocks do not tell.
func TestRereadLined(t *testing.T) {
	names := rereadTestNames()
	text := "# T\n\n" + rereadBoth + "\n## 1. A\n" + rereadBoth + "- z\n-     a # x\n      b\n\n## 2. B\n" + rereadBoth
	text += "\n```\nscripts/ai-dlc/PART --map f\n```\n\nRun `scripts/ai-dlc/PART --map f\ng` or `scripts/ai-dlc/PART --map h`.\n"
	renamed := strings.ReplaceAll(strings.ReplaceAll(text, rereadBoth, rereadNew), "scripts/ai-dlc/PART --map", "PROGRAM part map")
	was, now := rereadOldNames.Replace(text), rereadOldNames.Replace(renamed)
	joined := strings.Replace(now, "a # x\n      b", "a # x b", 1)
	if _, ok := names.proven(names.pieces(was, false), names.pieces(joined, false)); !ok {
		t.Fatal("the blocks tell this shape now: take another one")
	}
	for _, row := range []struct {
		status, now, section string
		good                 bool
	}{
		{classifyLayerHookDrift, now, "", true}, {classifyLayerHookDrift, joined, "", false},
		{classifyLayerAnchorDrift, now, "1. A", true}, {classifyLayerAnchorDrift, joined, "1. A", false}, {classifyLayerAnchorDrift, joined, "2. B", true},
	} {
		in := &classifyLayerInput{Theirs: "t", Core: map[classifyLayerAt]classifyLayerCore{
			{"b", classifyLayerCorePath("steps/x.md")}: {There: true, Text: was}, {"t", classifyLayerCorePath("steps/x.md")}: {There: true, Text: row.now}}}
		a := rereadAsk{Status: row.status, Pair: rereadPair{"b", "steps/x.md"}}
		if row.section != "" {
			a.Sections = []string{row.section}
		}
		if rereadProve(&a, in, names); a.Proven != row.good {
			t.Errorf("%s %q: proven %v", row.status, row.section, a.Proven)
		}
	}
}

// A flag that the core text had and has no longer is a sign although the table of old names does not hold it.
func TestRereadDroppedFlag(t *testing.T) {
	at := classifyLayerCorePath("steps/x.md")
	in := &classifyLayerInput{Base: "b", Theirs: "t", Core: map[classifyLayerAt]classifyLayerCore{
		{"b", at}: {There: true, Text: "Run it --gone-now --kept-on"}, {"t", at}: {There: true, Text: "Run it --kept-on"}}}
	r := classifyLayerReading{Entry: "e", Digest: "d", Target: "steps/x.md"}
	for flag, want := range map[string]string{"--gone-now": "it holds --gone-now, which its core text no longer has", "--kept-on": "", "--gone-now-not": ""} {
		if why, _ := rereadHeld(in, classifyLayerEntry{Path: "e", Text: "Add `" + flag + "` here."}, r, rereadTestNames(), nil, nil); why != want {
			t.Errorf("%s: %q", flag, why)
		}
	}
}

// rereadClone is a project's clone of the release that rereadReleased shares. A clone is a shape: it is made once and copied (5.10). A
// test asks for it after rereadReleased.
var rereadClone = basetest.Prepare(func(m *basetest.Making) error {
	places, err := m.ReadOnly(rereadShared.Shared)
	if err != nil {
		return err
	}
	_, err = CloneFetch(m.World, CloneSpec{Project: m.World.Root, Upstream: "file://" + places[basetest.Project]})
	return err
}, basetest.Installed())

// With the project's own clone, the project is opened once.
func TestRereadOpensTheProjectOnce(t *testing.T) {
	basetest.Beside(t)
	w, c, _, r := rereadWorld(t, nil)
	_, _, places := rereadClone.Copy(t)
	at := filepath.Join(".git", cloneDir)
	must(t, os.CopyFS(filepath.Join(w.Cwd, at), os.DirFS(filepath.Join(places[basetest.Project], at))))
	counted, count := startsOf(w)
	if got, out, told := rereadCall(counted, c, "--theirs", r.Theirs); got.Exit != 0 || out == "" {
		t.Errorf("%+v %q %q", got, out, told)
	}
	placedOnce(t, w.Cwd, count)
}
