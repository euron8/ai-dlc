package update

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// applyKitProgram is a program of the kit, in the project. No release ships one of that name.
const applyKitProgram = "scripts/ai-dlc/one." + "sh"

// applyKitLaunch stands for the incoming release's own program: it builds, and has nothing to say of the tree.
const applyKitLaunch = `#!/bin/bash
case "$1 $2" in
--build*) [ ! -e "$(dirname "$0")/broken" ] ;;
"ai-dlc-update version") cat "$AI_DLC_PROJECT_ROOT/VERSION" ;;
"ai-dlc-update apply") printf 'AFTER-WRITE rows=0\n'; [ ! -e "$AI_DLC_PROJECT_ROOT/odd" ] ;;
"ai-dlc-update differential") [ ! -e "$AI_DLC_PROJECT_ROOT/unmeasured" ] || exit 2; printf 'VERDICT\tnone-broken\tx\n' ;;
*) exit 7 ;;
esac
`

// applyKitSkills is a file with a list of skills.
func applyKitSkills(names ...string) string {
	return "{\n  \"known_skills\": [\n    \"" + strings.Join(names, "\",\n    \"") + "\"\n  ]\n}\n"
}

// applyKit is one release repository and one project. Each case lays the project out again.
type applyKit struct {
	w         base.World
	r         ClassifyRefs
	from, now classifyFiles
}

// newApplyKit has a release of the test's own, which it may commit to, and an empty project. newPullKit calls it for
// makeNewerKit and for a test of its own in TestPullApplyAgain's file, so two callers begin from one state: the two releases
// are prepared.
func newApplyKit(t *testing.T, opts ...basetest.Option) *applyKit {
	t.Helper()
	from, theirs := applyKitFiles(t)
	why := basetest.OtherChange("each caller commits further releases on the prepared two, and has a project of its own with git over them")
	_, _, places := applyPair.CopyToChange(t, why)
	w, _ := basetest.WorldToChange(t, why, append(opts, basetest.Installed())...)
	return applyKitOf(w, releaseRefs(t, w, places["release"], applyPairIDs), from, theirs)
}

// applyPairIDs is the commits of applyPair: base, and theirs, where its HEAD is.
var applyPairIDs []string

// applyPair is the release of applyKitFiles, beside an empty project.
var applyPair = basetest.Prepare(func(m *basetest.Making) error {
	dir := m.Place("release")
	must(preparing{}, os.Mkdir(dir, 0o755))
	gitMade(m.World, dir, "init", "-q", "-b", "main")
	from, theirs := applyKitFiles(preparing{})
	applyPairIDs = releaseCommits(m.World, dir, []classifyFiles{from, theirs})
	return nil
})

// newApplyKitCopy is that kit with a copy of the prepared release and an empty project: an apply and a finish write into the git directory of
// the release.
func newApplyKitCopy(t *testing.T) *applyKit {
	t.Helper()
	w, _, places := applyReleased.Copy(t)
	return applyKitCopied(t, w, places, applyReleasedIDs)
}

func applyKitCopied(t *testing.T, w base.World, places basetest.Places, ids []string) *applyKit {
	t.Helper()
	from, theirs := applyKitFiles(t)
	return applyKitOf(w, releaseRefs(t, w, places["release"], ids), from, theirs)
}

func applyKitOf(w base.World, r ClassifyRefs, from, theirs classifyFiles) *applyKit {
	now := maps.Clone(from)
	maps.Copy(now, theirs)
	return &applyKit{w: w, r: r, from: from, now: now}
}

// applyReleasedIDs is the commits of applyReleased: base, theirs, and the later one, where its HEAD is.
var applyReleasedIDs []string

// applyReleased is an empty project, and beside it the release of applyKit with the later one of applyOpenKit.
var applyReleased = basetest.Prepare(func(m *basetest.Making) error {
	applyReleasedIDs = applyReleaseBeside(m)
	return nil
}, basetest.Installed())

func applyReleaseBeside(m *basetest.Making) (ids []string) {
	t, dir := preparing{}, m.Place("release")
	must(t, os.Mkdir(dir, 0o755))
	gitMade(m.World, dir, "init", "-q", "-b", "main")
	from, theirs := applyKitFiles(t)
	return releaseCommits(m.World, dir, []classifyFiles{from, theirs, applyOpenLater()})
}

// releaseCommits makes a commit in dir for each of changes, which says what it changes in the one before, and returns their ids. The first two
// have the ids that classifyPair gives them. It is for a preparation, which has no test.
func releaseCommits(w base.World, dir string, changes []classifyFiles) (ids []string) {
	const day = "2026-01-02T03:04:05Z"
	t := preparing{}
	w = inheriting(w, "GIT_AUTHOR_DATE="+day, "GIT_COMMITTER_DATE="+day)
	for i, change := range changes {
		for name, text := range change {
			if text == "-" {
				must(t, os.Remove(filepath.Join(dir, name)))
				continue
			}
			put(t, dir, name, text)
			if name == incomingGo+"/launch" {
				must(t, os.Chmod(filepath.Join(dir, name), 0o755))
			}
		}
		gitMade(w, dir, "add", "-A")
		gitMade(w, dir, "commit", "-q", "--allow-empty", "-m", []string{"base", "theirs", "later"}[min(i, 2)])
		ids = append(ids, gitMade(w, dir, "rev-parse", "HEAD"))
	}
	return ids
}

// releaseRefs opens the project of w, and the release at dist for it, from the first of ids to the second.
func releaseRefs(t *testing.T, w base.World, dist string, ids []string) ClassifyRefs {
	t.Helper()
	p, err := ProjOpen(w, w.Root)
	must(t, err)
	return ClassifyRefs{Dist: DistOpen(w, dist), Proj: p, Base: ids[0], Theirs: ids[1]}
}

// sharedRelease is one release repository that tests read and none can write (docs/go-unit-standards.md 5.10, degree 2).
type sharedRelease struct {
	*basetest.Shared
	ids []string // of its commits, the oldest first
}

// shareRelease makes the commits of releaseCommits.
func shareRelease(files func() []classifyFiles) *sharedRelease {
	s := &sharedRelease{}
	s.Shared = basetest.Share(func(m *basetest.Making) error {
		s.ids = releaseCommits(m.World, m.World.Root, files())
		return nil
	})
	return s
}

// over lays files in the project of w, and opens that project and the release for it, from the first commit to the second.
func (s *sharedRelease) over(t *testing.T, w base.World, files classifyFiles) ClassifyRefs {
	t.Helper()
	_, _, places := s.ReadOnly(t)
	files.lay(t, w.Root)
	return releaseRefs(t, w, places[basetest.Project], s.ids)
}

func applyKitFiles(t testing.TB) (from, theirs classifyFiles) {
	t.Helper()
	list, err := os.ReadFile("../../../../skills/ai-dlc/core-manifest.md")
	must(t, err)
	from = classifyFiles{
		"VERSION":                             "1.0.0\n",
		incomingGo + "/launch":                applyKitLaunch,
		incomingGo + "/a.go":                  "package a\n",
		"core/scripts/one.sh":                 "one 1\n",
		applySkillSchema:                      applyKitSkills("core"),
		"core/hooks/ai-dlc-h.sh":              "hook 1\n",
		"core/skills/ai-dlc/core-manifest.md": string(list),
		"core/skills/ai-dlc/steps/both.md":    "a\nb\nc\nd\ne\nf\ng\n",
		"core/skills/ai-dlc/steps/plain.md":   "plain 1\n",
		// A release whose rulebook holds no status word is refused. No release of the kit changes this file.
		"core/skills/ai-dlc/rule-authoring.md": "KEPT-STATE\n",
	}
	theirs = classifyFiles{
		"VERSION":                           "1.1.0\n",
		incomingGo + "/a.go":                "package a // two\n",
		"core/scripts/one.sh":               "one 2\n",
		"core/skills/ai-dlc/steps/both.md":  "a\nb\nc\nd\ne\nf\ng 2\n",
		"core/skills/ai-dlc/steps/plain.md": "plain 2\n",
		"core/skills/ai-dlc/steps/new.md":   "new\n## 7. A gate\n",
	}
	return from, theirs
}

// lay makes the project what the release's files make it, with the stamp still at base.
func (k *applyKit) lay(t testing.TB, release classifyFiles) {
	t.Helper()
	for _, dir := range []string{".claude", "scripts", "_bmad-output"} {
		must(t, os.RemoveAll(filepath.Join(k.w.Root, dir)))
	}
	for name, text := range release {
		rel, ok := base.MapToInstalled(name)
		if !ok || !strings.HasPrefix(name, "core/") {
			continue
		}
		put(t, k.w.Root, rel, text)
		if strings.HasSuffix(name, "/launch") {
			must(t, os.Chmod(filepath.Join(k.w.Root, rel), 0o755))
		}
	}
	put(t, k.w.Root, StampRel, "version: 1.0.0\ncommit: "+k.r.Base+"\nskill_version: 1.0.0\nskill_commit: "+k.r.Base+"\n")
}

func (k *applyKit) mark(t *testing.T, change func(*applyMarker)) {
	t.Helper()
	m := applyMarker{Base: k.r.Base, Theirs: k.r.Theirs, Classify: applyMarkerSet{State: applyMarkerRecorded}, Template: applyMarkerSet{State: applyMarkerRecorded}}
	if change != nil {
		change(&m)
	}
	must(t, applyMarkerWrite(k.w, m))
}

// held is every file of the project by its text.
func (k *applyKit) held(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	must(t, filepath.WalkDir(k.w.Root, func(at string, e os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if e.IsDir() {
			if e.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		if e.Type()&os.ModeSymlink != 0 {
			to, err := os.Readlink(at)
			out[strings.TrimPrefix(at, k.w.Root+"/")] = "-> " + to
			return err
		}
		text, err := os.ReadFile(at)
		out[strings.TrimPrefix(at, k.w.Root+"/")] = string(text)
		return err
	}))
	return out
}

func applyRowCodes(rows []ApplyRow) (codes []string) {
	for _, r := range rows {
		codes = append(codes, r.Code)
	}
	slices.Sort(codes)
	return codes
}

func TestApplyFinish(t *testing.T) {
	basetest.Beside(t)
	k := newApplyKitCopy(t)
	both := ".claude/skills/ai-dlc/steps/both.md"
	schema, _ := base.MapToInstalled(applySkillSchema)
	request := ApplyRequest{Dist: k.r.Dist, Base: k.r.Base, Theirs: k.r.Theirs}
	owed := func(t *testing.T) applyMarkerFile {
		s, err := applyProjectSide(k.r.Proj, both)
		must(t, err)
		return applyMarkerFile{Blob: s.Blob, Mode: s.Mode, Path: both}
	}
	stamp := func(commit string) string {
		return "version: 1.0.0\ncommit: " + commit + "\nskill_version: 1.0.0\nskill_commit: " + k.r.Base + "\n"
	}
	done := []string{"consistent", "restamp"}
	short := git(t, k.w, k.r.Dist.Dir(), "rev-parse", "--short", k.r.Theirs)
	for _, c := range []struct {
		name    string
		change  func(t *testing.T) // of the project as the pull left it, the marker included
		request func(*ApplyRequest)
		outcome string // "error" for exit 2
		codes   []string
		says    string // in the rows' details
	}{
		{name: "all written", outcome: ApplyFinished, codes: done},
		{name: "the tool came too", request: func(r *ApplyRequest) { r.Carried = true }, outcome: ApplyFinished, codes: append([]string{"restamp-machinery"}, done...)},
		{name: "no marker", change: func(t *testing.T) { must(t, os.Remove(filepath.Join(k.w.Root, applyMarkerRel))) }, outcome: ApplyMismatch, codes: []string{"finish-not-applied"}, says: "pull apply " + k.r.Base + " " + k.r.Theirs},
		{name: "no stamp", change: func(t *testing.T) { must(t, os.Remove(filepath.Join(k.w.Root, StampRel))) }, outcome: "error"},
		{name: "a marker that cannot be read", change: func(t *testing.T) { put(t, k.w.Root, applyMarkerRel, "nothing\n") }, outcome: "error"},
		{name: "the marker of another release", change: func(t *testing.T) { k.mark(t, func(m *applyMarker) { m.Theirs = k.r.Base }) }, outcome: ApplyMismatch, codes: []string{"restamp-identity-mismatch"}, says: "pull finish " + k.r.Base + " " + k.r.Base},
		{name: "the marker of a release that is not there", change: func(t *testing.T) { k.mark(t, func(m *applyMarker) { m.Theirs = strings.Repeat("1", 40) }) }, outcome: "error"},
		{name: "a file still as it was", change: func(t *testing.T) { put(t, k.w.Root, ".claude/skills/ai-dlc/steps/plain.md", "plain 1\n") }, outcome: ApplyWithheld, codes: []string{"finish-unapplied"}, says: "pull apply " + k.r.Base + " " + k.r.Theirs},
		{name: "a file that never came", change: func(t *testing.T) { must(t, os.Remove(filepath.Join(k.w.Root, ".claude/skills/ai-dlc/steps/new.md"))) }, outcome: ApplyWithheld, codes: []string{"finish-unapplied"}, says: "steps/new.md"},
		{name: "a file no pull brings that is gone", change: func(t *testing.T) { must(t, os.Remove(filepath.Join(k.w.Root, ".claude/hooks/ai-dlc-h.sh"))) }, outcome: ApplyWithheld, codes: []string{"finish-declared-missing"}, says: "> .claude/hooks/ai-dlc-h.sh"},
		{name: "a merge nobody made", change: func(t *testing.T) {
			put(t, k.w.Root, both, "a mine\nb\nc\nd\ne\nf\ng\n")
			k.mark(t, func(m *applyMarker) { m.Classify.Files = []applyMarkerFile{owed(t)} })
		}, outcome: ApplyWithheld, codes: []string{"finish-classify-unmerged"}, says: "lower the number on the `classify-hashes:` line by one"},
		{name: "a merge that was made", change: func(t *testing.T) {
			put(t, k.w.Root, both, "a mine\nb\nc\nd\ne\nf\ng\n")
			k.mark(t, func(m *applyMarker) { m.Classify.Files = []applyMarkerFile{owed(t)} })
			put(t, k.w.Root, both, "a mine\nb\nc\nd\ne\nf\ng 2\n")
		}, outcome: ApplyFinished, codes: done},
		{name: "a merge that could not be recorded", change: func(t *testing.T) {
			k.mark(t, func(m *applyMarker) { m.Classify.Files = []applyMarkerFile{{Blob: "-", Path: both}} })
		}, outcome: ApplyWithheld, codes: []string{"finish-classify-unverified"}},
		{name: "a scan that was refused", change: func(t *testing.T) { k.mark(t, func(m *applyMarker) { m.Template.State = applyMarkerRefused }) }, outcome: ApplyWithheld, codes: []string{"finish-template-unscanned"}},
		{name: "a marker of an older engine", change: func(t *testing.T) { k.mark(t, func(m *applyMarker) { m.Classify.State = applyMarkerUnrecorded }) }, outcome: ApplyFinished, codes: append([]string{"finish-classify-unrecorded"}, done...)},
		{name: "a program that may not be run", change: func(t *testing.T) { must(t, os.Chmod(filepath.Join(k.w.Root, applyKitProgram), 0o755)) }, outcome: ApplyWithheld, codes: []string{"finish-unapplied"}, says: "chmod -x " + applyKitProgram},
		{name: "one that no pull brings", change: func(t *testing.T) { must(t, os.Chmod(filepath.Join(k.w.Root, ".claude/hooks/ai-dlc-h.sh"), 0o755)) }, outcome: ApplyWithheld, codes: []string{"finish-exec-owed"}, says: "chmod -x .claude/hooks/ai-dlc-h.sh"},
		{name: "a skill added to core's list", change: func(t *testing.T) { put(t, k.w.Root, schema, applyKitSkills("core", "mine")) }, outcome: ApplyWithheld, codes: []string{"finish-refile-owed"}, says: "mine. Add each"},
		{name: "and to the project's own, in another form", change: func(t *testing.T) {
			put(t, k.w.Root, schema, applyKitSkills("core", "mine"))
			put(t, k.w.Root, applySkillsRel, "[ \"\\u006dine\" ]\n")
		}, outcome: ApplyFinished, codes: done},
		{name: "and one whose name only begins like it", change: func(t *testing.T) {
			put(t, k.w.Root, schema, applyKitSkills("core", "mine"))
			put(t, k.w.Root, applySkillsRel, "[ \"mine-too\" ]\n")
		}, outcome: ApplyWithheld, codes: []string{"finish-refile-owed"}},
		{name: "the old Go tree", change: func(t *testing.T) { put(t, k.w.Root, "scripts/ai-dlc/go/a.go", "package a\n") }, outcome: ApplyWithheld, codes: []string{"finish-go-tree"}},
		{name: "an exchange of the Go tree that was stopped", change: func(t *testing.T) { put(t, k.w.Root, "scripts/ai-dlc/go.incoming/a.go", "x") }, outcome: ApplyWithheld, codes: []string{"finish-go-tree"}, says: "go.incoming"},
		{name: "what an older engine left", change: func(t *testing.T) {
			put(t, k.w.Root, "scripts/ai-dlc/go/go.incoming.12", "tree "+k.r.Theirs+":core/scripts/go\n\na.go\n")
		}, outcome: ApplyFinished, codes: append([]string{"stray-removed"}, done...)},
		{name: "the project's own file under such a name", change: func(t *testing.T) { put(t, k.w.Root, "scripts/ai-dlc/go/go.incoming.12", "x") }, outcome: ApplyWithheld, codes: []string{"finish-go-tree"}, says: "go.incoming.12"},
		{name: "stamped, and the mark still stands", change: func(t *testing.T) { put(t, k.w.Root, StampRel, stamp(k.r.Theirs)) }, outcome: ApplyFinished, codes: done},
		{name: "and the release given as its own base", change: func(t *testing.T) { put(t, k.w.Root, StampRel, stamp(k.r.Theirs)) }, request: func(r *ApplyRequest) { r.Base = k.r.Theirs }, outcome: ApplyWithheld, codes: []string{"finish-base-unverified"}, says: "pull finish " + k.r.Base + " " + k.r.Theirs},
		{name: "a second finish", change: func(t *testing.T) {
			put(t, k.w.Root, StampRel, stamp(k.r.Theirs))
			must(t, os.Remove(filepath.Join(k.w.Root, applyMarkerRel)))
		}, outcome: ApplyWithheld, codes: []string{"finish-base-unverified"}, says: "deliver"},
		{name: "a release that is not there", request: func(r *ApplyRequest) { r.Theirs = strings.Repeat("1", 40) }, outcome: "error"},
	} {
		k.lay(t, k.now)
		k.mark(t, nil)
		if c.change != nil {
			c.change(t)
		}
		req := request
		if c.request != nil {
			c.request(&req)
		}
		before := k.held(t)
		rep, err := ApplyFinish(k.w, req)
		after := k.held(t)
		got, exit := rep.Outcome, 1
		if err != nil {
			got = "error"
		}
		switch got {
		case "error":
			exit = 2
		case ApplyFinished:
			exit = 0
		}
		want := slices.Clone(c.codes)
		slices.Sort(want)
		if got != c.outcome || rep.Exit != exit || !slices.Equal(applyRowCodes(rep.Rows), want) {
			t.Errorf("%s: %q exit %d, rows %v, %v; want %q exit %d, rows %v", c.name, got, rep.Exit, applyRowCodes(rep.Rows), err, c.outcome, exit, want)
		}
		var said strings.Builder
		for _, r := range rep.Rows {
			line, err := ApplyRowLine(r)
			must(t, err)
			said.WriteString(line + "\n")
		}
		if !strings.Contains(said.String(), c.says) {
			t.Errorf("%s: no %q in\n%s", c.name, c.says, said.String())
		}
		_, marked := after[applyMarkerRel]
		if moved := strings.HasPrefix(after[StampRel], "version: 1.1.0\ncommit: "+short+"\n"); moved != (exit == 0) || moved && marked {
			t.Errorf("%s: the stamp moved: %v, the marker stands: %v:\n%s", c.name, moved, marked, after[StampRel])
		}
		if tool := strings.Contains(after[StampRel], "skill_commit: "+short); tool != req.Carried {
			t.Errorf("%s: the tool's commit moved: %v", c.name, tool)
		}
		for _, m := range []map[string]string{before, after} {
			delete(m, StampRel)
			delete(m, applyMarkerRel)
			delete(m, "scripts/ai-dlc/go/go.incoming.12")
		}
		for name, text := range before {
			if after[name] != text {
				t.Errorf("%s: it changed %s", c.name, name)
			}
		}
		if rep.Wrote != (exit == 0) {
			t.Errorf("%s: wrote is %v", c.name, rep.Wrote)
		}
	}

	// A release whose program does not build moves no stamp.
	k.lay(t, k.now)
	k.mark(t, nil)
	w := k.w
	w.Run = func(c base.Cmd) base.Out {
		if slices.ContainsFunc(c.Argv, func(s string) bool { return strings.HasPrefix(s, "--build") }) {
			return base.Out{Exit: 1}
		}
		return k.w.Run(c)
	}
	before := k.held(t)
	if rep, err := ApplyFinish(w, request); err == nil || rep.Exit != 2 || rep.Wrote || k.held(t)[StampRel] != before[StampRel] || k.held(t)[applyMarkerRel] == "" {
		t.Errorf("a release that does not build: %+v, %v", rep, err)
	}
}

// unfilledCase is one of the core files that setup fills in: the lines of it that setup writes a value over, each by a
// text that only that line holds, and what the text becomes.
type unfilledCase struct {
	core  string
	sites [][2]string
}

var unfilledCases = []unfilledCase{
	{siteDeploy, [][2]string{
		{"\n{deploy_command}\n", "\nmake ship\n"},
		{"\n{smoke_test_command} 2>&1 | tee", "\nmake smoke 2>&1 | tee"},
	}},
	{siteImpl, [][2]string{{"({smoke_test_command}) and log output", "(make smoke) and log output"}}},
	{siteDev, [][2]string{{"\n- {ownership_paths}\n", "\n- `src/`\n"}}},
	{siteQA, [][2]string{{"\n- {qa_ownership_paths}\n", "\n- `tests/`\n"}}},
}

// unfilledCore is the core's own copy of each of those files, so that a release that loses a site is seen here.
func unfilledCore(t testing.TB) classifyFiles {
	t.Helper()
	out := classifyFiles{}
	for _, c := range unfilledCases {
		text, err := os.ReadFile("../../../../" + strings.TrimPrefix(c.core, "core/"))
		must(t, err)
		out[c.core] = string(text)
	}
	return out
}

// unfilledFill is text with the value of each of sites written in.
func unfilledFill(t testing.TB, text string, sites ...[2]string) string {
	t.Helper()
	for _, s := range sites {
		if strings.Count(text, s[0]) != 1 {
			t.Fatalf("%q is not once in the text", s[0])
		}
		text = strings.Replace(text, s[0], s[1], 1)
	}
	return text
}

// unfilledAt is "line token" of the line of text that a site's text is on.
func unfilledAt(t testing.TB, text string, site [2]string) (line int, token string) {
	t.Helper()
	at := strings.Index(text, site[0])
	if at < 0 || strings.Count(text, site[0]) != 1 {
		t.Fatalf("%q is not once in the text", site[0])
	}
	at += len(site[0]) - len(strings.TrimPrefix(site[0], "\n"))
	token = classifySiteToken.FindString(site[0])
	return strings.Count(text[:at], "\n") + 1, token
}

func unfilledSaid(hits []applyTokenHit) (out []string) {
	for _, h := range hits {
		out = append(out, strconv.Itoa(h.Line)+" "+strings.Join(h.Tokens, " "))
	}
	return out
}

// A line of the project's copy is a hit when it is still a line of the release's site with its token, and no other is:
// not a token in prose, in a comment or in a value.
func TestApplyUnfilled(t *testing.T) {
	basetest.Beside(t)
	core := unfilledCore(t)
	for _, c := range unfilledCases {
		raw := core[c.core]
		var want []string
		for _, s := range c.sites {
			line, token := unfilledAt(t, raw, s)
			want = append(want, strconv.Itoa(line)+" "+token)
		}
		filled := unfilledFill(t, raw, c.sites...)
		check := func(name, ours string, want []string) {
			t.Helper()
			hits, err := applyUnfilled(c.core, []byte(raw), []byte(ours))
			if got := unfilledSaid(hits); err != nil || !slices.Equal(got, want) {
				t.Errorf("%s, %s: %q %v, want %q", c.core, name, got, err, want)
			}
		}
		check("raw", raw, want)
		check("filled", filled, nil)
		for i := range c.sites {
			others := slices.Delete(slices.Clone(c.sites), i, i+1)
			check("all but one site filled", unfilledFill(t, raw, others...), want[i:i+1])
		}
		for _, s := range c.sites {
			named := [2]string{s[0], strings.Replace(s[1], "make", "make {name}", 1)}
			named[1] = strings.Replace(named[1], "src/", "src/{name}/", 1)
			named[1] = strings.Replace(named[1], "tests/", "tests/{name}/", 1)
			if !strings.Contains(named[1], "{name}") {
				t.Fatalf("no value with a token in braces: %q", named[1])
			}
			check("a value that holds braces", unfilledFill(t, filled, [2]string{s[1], named[1]}), nil)
		}
		check("raw with CRLF", strings.ReplaceAll(raw, "\n", "\r\n"), want)
		check("raw with blanks after its lines", strings.ReplaceAll(raw, "\n", " \t\n"), want)
		check("raw with a no-break space after its lines", strings.ReplaceAll(raw, "\n", "\u00a0\n"), want)
		// Bytes that are no text on another line hide nothing.
		var moved []string
		for _, w := range want {
			n, rest, _ := strings.Cut(w, " ")
			line, err := strconv.Atoi(n)
			must(t, err)
			moved = append(moved, strconv.Itoa(line+1)+" "+rest)
		}
		check("raw after a line that is no UTF-8", "\xff\xfe\n"+raw, moved)
		check("no copy", "", nil)
		if _, err := applyUnfilled(c.core, []byte(raw), []byte(filled+"\x00")); err == nil || !strings.Contains(err.Error(), "NUL") {
			t.Errorf("%s: a copy with a NUL: %v", c.core, err)
		}
	}

	// The prose and the comments of the step files hold the tokens still once their sites are filled.
	deploy := unfilledFill(t, core[siteDeploy], unfilledCases[0].sites...)
	for _, kept := range []string{"`{deploy_command}` runs", "<!-- {deploy_command}:", "<!-- {smoke_test_command}:"} {
		if !strings.Contains(deploy, kept) {
			t.Errorf("the near-miss %q is not in the filled text", kept)
		}
	}

	// A release whose site is not there is not judged.
	lost := strings.Replace(core[siteDev], "\n## Ownership\n", "\n## Owned\n", 1)
	if _, err := applyUnfilled(siteDev, []byte(lost), []byte(core[siteDev])); lost == core[siteDev] || err == nil || !strings.Contains(err.Error(), "cannot be found") {
		t.Errorf("a release with no heading: %v", err)
	}
	// A block of the release with no token in it has nothing to find.
	done := unfilledFill(t, core[siteDev], unfilledCases[2].sites...)
	if hits, err := applyUnfilled(siteDev, []byte(done), []byte(core[siteDev])); err != nil || len(hits) != 0 {
		t.Errorf("a release with no token in its block: %v %v", hits, err)
	}
}

// The finish holds the stamp while a file that setup fills in still has a line of the release's with its token, whether
// the pull wrote the file or not.
func TestApplyFinishSitedFiles(t *testing.T) {
	basetest.Beside(t)
	core := unfilledCore(t)
	from, theirs := applyKitFiles(t)
	maps.Copy(from, core)
	// Later releases are committed between two runs of the finish.
	w, _, r := classifyPairOver(t, basetest.BetweenRuns, from, theirs, nil, func() (base.World, *basetest.Control) {
		return basetest.WorldToChange(t, basetest.BetweenRuns, basetest.Installed())
	})
	k := applyKitOf(w, r, from, theirs)
	request := ApplyRequest{Dist: k.r.Dist, Base: k.r.Base, Theirs: k.r.Theirs}
	at := map[string]string{}
	for _, c := range unfilledCases {
		at[c.core], _ = base.MapToInstalled(c.core)
	}
	// laid is the project as the pull left it, with each of the files as fill makes it.
	laid := func(t *testing.T, fill func(c unfilledCase) string) {
		t.Helper()
		k.lay(t, k.now)
		k.mark(t, nil)
		for _, c := range unfilledCases {
			put(t, k.w.Root, at[c.core], fill(c))
		}
	}
	raw := func(c unfilledCase) string { return core[c.core] }
	filled := func(c unfilledCase) string { return unfilledFill(t, core[c.core], c.sites...) }
	// withheld is the rows that hold the stamp, as "subject token".
	withheld := func(t *testing.T) (out []string) {
		t.Helper()
		stamp := k.held(t)[StampRel]
		rep, err := ApplyFinish(k.w, request)
		must(t, err)
		if rep.Outcome != ApplyWithheld || k.held(t)[StampRel] != stamp {
			t.Errorf("the finish: %s, the stamp %q", rep.Outcome, k.held(t)[StampRel])
		}
		for _, row := range rep.Rows {
			if row.Code != "finish-token-unfilled" || row.Kind != ApplyWorklist {
				t.Errorf("another row: %+v", row)
				continue
			}
			token := classifySiteToken.FindString(row.Detail)
			for _, s := range []string{"rule 3 of the ai-dlc-setup skill", "ask the operator", PullFinishVerb} {
				if !strings.Contains(row.Detail, s) {
					t.Errorf("%s: no %q in %q", row.Subject, s, row.Detail)
				}
			}
			out = append(out, row.Subject+" "+token)
		}
		slices.Sort(out)
		return out
	}
	rows := func(c unfilledCase, sites ...[2]string) (out []string) {
		for _, s := range sites {
			line, token := unfilledAt(t, core[c.core], s)
			out = append(out, at[c.core]+":"+strconv.Itoa(line)+" "+token)
		}
		return out
	}
	stamps := func(t *testing.T) {
		t.Helper()
		rep, err := ApplyFinish(k.w, request)
		must(t, err)
		if got := applyRowCodes(rep.Rows); rep.Outcome != ApplyFinished || !slices.Equal(got, []string{"consistent", "restamp"}) {
			t.Errorf("the finish: %s %q", rep.Outcome, got)
		}
		if !strings.Contains(k.held(t)[StampRel], "version: 1.1.0\n") {
			t.Errorf("the stamp: %q", k.held(t)[StampRel])
		}
	}

	t.Run("raw, then filled", func(t *testing.T) {
		laid(t, raw)
		var want []string
		for _, c := range unfilledCases {
			want = append(want, rows(c, c.sites...)...)
		}
		slices.Sort(want)
		if got := withheld(t); !slices.Equal(got, want) {
			t.Errorf("%q, want %q", got, want)
		}
		for _, c := range unfilledCases {
			put(t, k.w.Root, at[c.core], filled(c))
		}
		stamps(t)
	})
	deploy := unfilledCases[0]
	for i, name := range []string{"the deploy command alone is left", "the smoke command alone is left"} {
		t.Run(name, func(t *testing.T) {
			laid(t, func(c unfilledCase) string {
				if c.core == siteDeploy {
					return unfilledFill(t, core[c.core], c.sites[1-i])
				}
				return filled(c)
			})
			if got, want := withheld(t), rows(deploy, deploy.sites[i]); !slices.Equal(got, want) {
				t.Errorf("%q, want %q", got, want)
			}
		})
	}
	t.Run("a value that holds braces", func(t *testing.T) {
		laid(t, func(c unfilledCase) string {
			return strings.Replace(filled(c), "make ship", "make ship ENV={name}", 1)
		})
		stamps(t)
	})
	t.Run("a file that is gone is the missing files' row", func(t *testing.T) {
		laid(t, filled)
		must(t, os.Remove(filepath.Join(k.w.Root, at[siteDev])))
		rep, err := ApplyFinish(k.w, request)
		must(t, err)
		if got := applyRowCodes(rep.Rows); rep.Outcome != ApplyWithheld || !slices.Equal(got, []string{"finish-declared-missing"}) {
			t.Errorf("the finish: %s %q", rep.Outcome, got)
		}
	})
	// refused holds that the finish answers an error that says these, with exit 2 and the stamp as it was.
	refused := func(t *testing.T, request ApplyRequest, says ...string) {
		t.Helper()
		stamp := k.held(t)[StampRel]
		rep, err := ApplyFinish(k.w, request)
		if err == nil || rep.Exit != 2 {
			t.Fatalf("no refusal: %+v %v", rep, err)
		}
		for _, s := range says {
			if !strings.Contains(err.Error(), s) {
				t.Errorf("no %q in %v", s, err)
			}
		}
		if rep.Wrote || k.held(t)[StampRel] != stamp {
			t.Errorf("it wrote: %q", k.held(t)[StampRel])
		}
	}
	t.Run("a file that cannot be read", func(t *testing.T) {
		laid(t, filled)
		file := filepath.Join(k.w.Root, at[siteDev])
		must(t, os.Chmod(file, 0))
		defer func() { must(t, os.Chmod(file, 0o644)) }()
		stamp, err := os.ReadFile(filepath.Join(k.w.Root, StampRel))
		must(t, err)
		rep, err := ApplyFinish(k.w, request)
		if err == nil || rep.Exit != 2 || rep.Wrote || !strings.Contains(err.Error(), "whether "+at[siteDev]+" still holds a {token}") {
			t.Errorf("no refusal that names it: %+v %v", rep, err)
		}
		if now, err := os.ReadFile(filepath.Join(k.w.Root, StampRel)); err != nil || string(now) != string(stamp) {
			t.Errorf("the stamp moved: %q %v", now, err)
		}
	})

	// Each later release stands on the one before it.
	release := func(t *testing.T, files classifyFiles) (ApplyRequest, classifyFiles) {
		t.Helper()
		dist := k.r.Dist.Dir()
		held := maps.Clone(k.now)
		for name, text := range files {
			if text == "-" {
				must(t, os.Remove(filepath.Join(dist, name)))
				delete(held, name)
				continue
			}
			put(t, dist, name, text)
			held[name] = text
		}
		git(t, k.w, dist, "add", "-A")
		classifyCommit(t, k.w, dist, "-q", "-m", "later")
		later := request
		later.Theirs = git(t, k.w, dist, "rev-parse", "HEAD")
		k.lay(t, held)
		k.mark(t, func(m *applyMarker) { m.Theirs = later.Theirs })
		return later, held
	}
	t.Run("a release whose site cannot be found", func(t *testing.T) {
		later, _ := release(t, classifyFiles{siteDev: strings.Replace(core[siteDev], "\n## Ownership\n", "\n## Owned\n", 1)})
		refused(t, later, "whether "+at[siteDev]+" still holds a {token}", "cannot be found")
	})
	t.Run("a release whose list of core files names none of its files", func(t *testing.T) {
		none := classifyFiles{"core/skills/ai-dlc/core-manifest.md": "core_manifest:\n  - nothing-here.md\n", siteDev: core[siteDev]}
		for name := range k.now {
			if strings.HasPrefix(name, "core/scripts/") {
				none[name] = "-"
			}
		}
		later, _ := release(t, none)
		refused(t, later, "names none of its files")
	})
}
