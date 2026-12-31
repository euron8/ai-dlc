package update

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// A project's values stand in lines of prose too, and its command has two lines. Each reader takes such a copy for the release's text:
// the first apply merges it by itself, a second apply and the finish pass, and so does the check after the write. Text of the project's
// anywhere else outside the sites passes at none of the four.
func TestFilledProseAtEachReader(t *testing.T) {
	basetest.Beside(t)
	const far = "\nfar 1\nfar 2\nfar 3\n"
	k := newNewerKit(t)
	at, _ := base.MapToInstalled(siteDeploy)
	from := siteDeployText + far
	theirs := strings.Replace(from, "far 3\n", "far 3\n"+classifyMany(0, 4), 1)
	tree := siteTree()
	tree[siteDeploy] = from
	k.at(k.typedRelease(tree, classifyFiles{siteDeploy: theirs}), k.b)
	fill := strings.NewReplacer("{x}", "make one", "{deploy_command}", "make one\nmake two", "{smoke_command}", "make smoke").Replace
	put(t, k.w.Root, at, fill(from))
	// The other files that setup fills in are filled too, or the finish would be held for them.
	roles := strings.Replace(siteDevText, "{own_paths}", "src", 1)
	for core, text := range map[string]string{siteImpl: fill(siteImplText), siteDev: roles, siteQA: roles} {
		to, _ := base.MapToInstalled(core)
		put(t, k.w.Root, to, text)
	}
	k.commit()
	pair := []string{k.b, k.th}
	read := func() string { return k.read(filepath.Join(k.w.Root, at)) }
	gate := func() string {
		r := base.Call(k.w, ApplyGatesVerb, "--base", k.b, "--theirs", k.th, "--dist", k.r.Dist.dir)
		if r.Values[applyGateSites] == "FAIL" && !strings.Contains(string(r.Printed), "| "+ClassifySiteDrift+"\t"+at+":") {
			return "FAIL for another file"
		}
		return r.Values[applyGateSites]
	}
	refs, err := ClassifyOpen(k.w, k.r.Dist.dir, k.b, k.th, k.w.Root)
	must(t, err)
	merges := func(text string) bool {
		return applySitesMatch(ClassifySiteText(k.w, refs, siteDeploy, k.b, []byte(text)))
	}

	mine := fill(from)
	if !merges(mine) {
		t.Error("the first apply does not take the project's copy for the base's")
	}
	k.step("first apply", pullApply, 0, false, pair, nil, []string{"WORK classify " + siteDeploy})
	if read() != fill(theirs) {
		t.Fatalf("the first apply left:\n%s", read())
	}
	k.step("second apply", pullApply, 0, false, pair, nil, []string{"WORK classify " + siteDeploy, "HARD-"})

	// Each later reader decides by a function of its own. The first row goes through the three whole verbs; the others ask the functions.
	passes := func() (apply, gate, finish bool) {
		apply, gate = true, true
		drift := ClassifyCoreDrift(k.w, refs, nil)
		must(t, drift.Err())
		for _, r := range drift.Rows {
			apply = apply && !(r.Project == at && r.Status == ClassifyCoreAbsorbed)
		}
		sites := ClassifySites(k.w, refs)
		must(t, sites.Err())
		for _, r := range sites.Rows {
			gate = gate && !(r.Project == at && r.Failing)
		}
		finish, err := (&applyPull{w: k.w, refs: refs}).siteSettled(siteDeploy)
		must(t, err)
		return apply, gate, finish
	}
	if apply, gate, finish := passes(); !apply || !gate || !finish {
		t.Errorf("the merged file: the second apply %v, the gate %v, the finish %v", apply, gate, finish)
	}

	merged := read()
	marker := k.read(filepath.Join(k.w.Root, applyMarkerRel))
	prose := strings.Split(fill(siteDeployText), "\n")[1]
	if !strings.Contains(prose, "make one") {
		t.Fatalf("line 2 is no filled line of prose: %q", prose)
	}
	for i, c := range []struct{ name, from, to string }{
		{"a word on a line of prose", prose, prose + " and more"},
		{"a line under a line of prose", prose + "\n", prose + "\nmine\n"},
		{"a line between two sites", "after\n", "after\nmine\n"},
		{"a word between two sites", "after\n", "after all\n"},
		{"a line far from every site", "far 1\n", "far 1\nmine\n"},
	} {
		if strings.Count(merged, c.from) != 1 || strings.Count(mine, c.from) != 1 {
			t.Fatalf("%s: %q is not once in the text", c.name, c.from)
		}
		if merges(strings.Replace(mine, c.from, c.to, 1)) {
			t.Errorf("%s: the first apply would merge it by itself", c.name)
		}
		put(t, k.w.Root, at, strings.Replace(merged, c.from, c.to, 1))
		if apply, gate, finish := passes(); apply || gate || finish {
			t.Errorf("%s: the second apply passes it %v, the gate %v, the finish %v", c.name, apply, gate, finish)
		}
		if i > 0 {
			continue
		}
		put(t, k.w.Root, applyMarkerRel, marker)
		k.step(c.name+", second apply", pullApply, 1, false, pair, []string{ClassifyCoreAbsorbed}, nil)
		if got := gate(); got != "FAIL" {
			t.Errorf("%s: the gate says %s", c.name, got)
		}
		k.unmarked("filled-hashes: 0\n", "")
		k.step(c.name+", finish", pullFinish, 1, false, pair, []string{"finish-filled-unrecorded " + at}, nil)
	}

	put(t, k.w.Root, at, merged)
	k.step("finish", pullFinish, 0, false, pair, nil, []string{"finish-filled"})
	if got := gate(); got != "PASS" {
		t.Errorf("the gate says %s of the merged file", got)
	}
}

// The first apply hands back what it cannot tell from the release's text, and writes nothing: a line of the project's under a filled
// line of prose, text past the end of the command's block of code, and a clause that the release took out of a filled line.
func TestFirstApplyHandsAFilledFileBack(t *testing.T) {
	basetest.Beside(t)
	at, _ := base.MapToInstalled(siteDeploy)
	fill := strings.NewReplacer("{x}", "make one", "{deploy_command}", "make one", "{smoke_command}", "make smoke").Replace
	longer := strings.Replace(siteDeployText, "{x} is", "{x} and then {smoke_command} is", 1)
	last := strings.Replace(siteDeployText, "last\n", "last\nlast 2\n", 1)
	prose := strings.Split(fill(siteDeployText), "\n")[1] + "\n"
	for _, c := range []struct{ name, from, theirs, ours string }{
		{"a line under a line of prose", siteDeployText, last, strings.Replace(fill(siteDeployText), prose, prose+"mine\n", 1)},
		{"text past the command's block", siteDeployText, last, strings.Replace(fill(siteDeployText), "make one\n```\n", "make one\n```\nLook.\n```\nmake two\n```\n", 1)},
		{"a clause taken out", longer, siteDeployText, fill(longer)},
	} {
		k := newNewerKit(t)
		tree := siteTree()
		tree[siteDeploy] = c.from
		k.at(k.typedRelease(tree, classifyFiles{siteDeploy: c.theirs}), k.b)
		put(t, k.w.Root, at, c.ours)
		k.commit()
		out := k.step(c.name, pullApply, 0, false, []string{k.b, k.th}, []string{"WORK classify " + siteDeploy}, []string{"setup-site-merge " + at})
		if now := k.read(filepath.Join(k.w.Root, at)); now != c.ours {
			t.Errorf("%s: it wrote\n%s\n%s", c.name, now, out)
		}
	}
}

// What stands at a command's place and is no value: the site check, which the gate, the apply and the finish share the measure with.
func TestFilledValueIsACommand(t *testing.T) {
	basetest.Beside(t)
	at, _ := base.MapToInstalled(siteDeploy)
	long := "{x} and then {smoke_command} is a token above the site\n"
	from := strings.NewReplacer("{x} is a token above the site\n", long, "{deploy_command}", "set -e\n{deploy_command}").Replace(siteDeployText)
	theirs := strings.Replace(siteDeployText, "last\n", "last\n"+classifyMany(0, 4), 1)
	fill := strings.NewReplacer("{x}", "make one", "{deploy_command}", "make one\nmake two", "{smoke_command}", "make smoke").Replace
	w, _, r := classifyPair(t, classifyFiles{siteDeploy: from}, classifyFiles{siteDeploy: theirs}, nil)
	const cmd = "```\nmake one\nmake two\n```\n"
	for _, c := range []struct {
		name, old, now string
		quiet, hard    bool
	}{
		{"a command of two lines", "", "", true, false},
		{"a blank line in it", cmd, "```\nmake one\n\nmake two\n```\n", true, false},
		{"a line that the release took out", cmd, "```\nset -e\nmake one\nmake two\n```\n", false, true},
		{"two blank lines", cmd, "```\n\n\n```\n", false, true},
		{"text past its block of code", cmd, cmd + "Look.\n```\nmake three\n```\n", false, true},
		{"text before its block of code", cmd, "```\nmake login\n``` \nAsk.\n" + cmd, false, true},
		{"a block of code that a line of the command writes", cmd, "```\ncat <<X\n    ```\nX\n```\n", true, false},
		{"marks of a conflict", cmd, "```\n<<<<<<< ours\nmake one\n=======\nmake two\n>>>>>>> theirs\n```\n", false, true},
		{"a clause that the release took out", fill("{x} is a token above the site\n"), fill(long), false, true},
		{"a word of the clause in the value", "make one is", "make one, and more is", true, false},
	} {
		ours := fill(theirs)
		if strings.Count(ours, c.old) != 1 && c.old != "" {
			t.Fatalf("%s: %q is not once in the text", c.name, c.old)
		}
		put(t, w.Root, at, strings.Replace(ours, c.old, c.now, 1))
		a := ClassifyCoreDrift(w, r, nil)
		if a.Err() != nil || len(a.Rows) != 1 || a.Rows[0].Hard != c.hard {
			t.Errorf("%s: %+v", c.name, a)
		}
		if got := applySitesMatch(ClassifySiteFile(w, r, siteDeploy, r.Theirs)); got != c.quiet {
			t.Errorf("%s: the site check says %v", c.name, got)
		}
	}
}

// A command that stands in a line of a list, and in no block of code, is one line.
func TestSiteFilledTakesOneCommand(t *testing.T) {
	w, _ := basetest.World(t)
	last := func(s string) string { return s + "new\n" }
	deploy := strings.NewReplacer("{x}", "make one", "{deploy_command}", "make one", "{smoke_command}", "make smoke").Replace(siteDeployText)
	impl := strings.Replace(siteImplText, "{smoke_command}", "make smoke", 1)
	const line = "  (make smoke) and log output in the story file. Reports\n"
	for _, c := range []struct {
		name, core, from, ours string
		want                   bool
	}{
		{"a command", siteDeploy, siteDeployText, deploy, true},
		{"a command in a list", siteImpl, siteImplText, impl, true},
		{"paragraphs in a list", siteImpl, siteImplText, strings.Replace(impl, line, "  (make smoke) once.\n\n## Mine\n\nPage them.\n\n"+line, 1), false},
	} {
		theirs := last(c.from)
		blocks, err := ClassifyBlocks(w, []byte(theirs), []byte(last(c.ours)))
		must(t, err)
		if got := classifySiteFilled(c.core, []byte(c.from), []byte(theirs), blocks); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}

// A clause that the release adds to a filled line reads as a value of the base's shorter line too. The merged copy is still the release's.
func TestFilledLineWithAClauseAdded(t *testing.T) {
	basetest.Beside(t)
	at, _ := base.MapToInstalled(siteDeploy)
	theirs := strings.Replace(siteDeployText, "{x} is", "{x} and then {smoke_command} is", 1)
	w, _, r := classifyPair(t, classifyFiles{siteDeploy: siteDeployText}, classifyFiles{siteDeploy: theirs}, nil)
	put(t, w.Root, at, strings.NewReplacer("{x}", "make one", "{deploy_command}", "make one", "{smoke_command}", "make smoke").Replace(theirs))
	if a := ClassifySiteFile(w, r, siteDeploy, r.Theirs); !applySitesMatch(a) {
		t.Errorf("the merged copy: %+v", a)
	}
}

// A filled file that still names a place under a variable which the release stopped using is left to the session, with
// the place named; its twin, whose release keeps the place, is merged by the first apply.
func TestFirstApplyHoldsARetiredPlace(t *testing.T) {
	basetest.Beside(t)
	const token = "$ROOT/old/place"
	from := siteDevText + "\nfar 1\nfar 2\nfar 3\np=" + token + "\n"
	gone := strings.Replace(from, "p="+token, "p=$NEW/place", 1)
	kept := strings.Replace(from, "far 3\n", "far 3\nfar 4\n", 1)
	// Every file that setup fills in is filled, or the finish would be held for its tokens.
	fill := strings.NewReplacer("{own_paths}", "src", "{x}", "make one", "{deploy_command}", "make one", "{smoke_command}", "make smoke").Replace
	held, _ := base.MapToInstalled(siteDev)
	twin, _ := base.MapToInstalled(siteQA)
	k := newNewerKit(t)
	tree := siteTree()
	tree[siteDev], tree[siteQA] = from, from
	k.at(k.typedRelease(tree, classifyFiles{siteDev: gone, siteQA: kept}), k.b)
	put(t, k.w.Root, held, fill(from))
	put(t, k.w.Root, twin, fill(from))
	for core, text := range map[string]string{siteDeploy: siteDeployText, siteImpl: siteImplText} {
		to, _ := base.MapToInstalled(core)
		put(t, k.w.Root, to, fill(text))
	}
	k.commit()
	// What the merge is owed is read where the plan takes it from: a place has no line to be named by.
	refs, err := ClassifyOpen(k.w, k.r.Dist.dir, k.b, k.th, k.w.Root)
	must(t, err)
	for core, want := range map[string][]string{siteDev: {token}, siteQA: nil} {
		at, _ := base.MapToInstalled(core)
		x := &applyFile{Core: core, Project: at}
		must(t, (&applyPull{w: k.w, refs: refs}).mergeFacts(x))
		if !slices.Equal(x.Retired, want) {
			t.Errorf("%s owes %q, want %q", core, x.Retired, want)
		}
	}
	out := k.step("first apply", pullApply, 0, false, []string{k.b, k.th},
		[]string{"WORK classify " + siteDev, "setup-site-merge " + twin}, []string{"WORK classify " + siteQA, "setup-site-merge " + held})
	if now := k.read(filepath.Join(k.w.Root, held)); now != fill(from) {
		t.Errorf("the held file was written:\n%s\n%s", now, out)
	}
	if now := k.read(filepath.Join(k.w.Root, twin)); now != fill(kept) {
		t.Errorf("the twin was left:\n%s\n%s", now, out)
	}
	// The finish holds the file while it is as the pull found it, and lets it through once the session has merged it.
	const unmerged = "finish-filled-unmerged "
	k.step("finish, not cleared", pullFinish, 1, false, []string{k.b, k.th}, []string{unmerged + held}, []string{unmerged + twin})
	put(t, k.w.Root, held, fill(gone))
	k.step("finish, cleared", pullFinish, 0, false, []string{k.b, k.th}, nil, []string{unmerged})
	x := &applyFile{Core: siteDev, Project: held}
	must(t, (&applyPull{w: k.w, refs: refs}).mergeFacts(x))
	settled, err := (&applyPull{w: k.w, refs: refs}).siteSettled(siteDev)
	must(t, err)
	if len(x.Retired) > 0 || !settled {
		t.Errorf("the cleared file owes %q, settled %v", x.Retired, settled)
	}
}
