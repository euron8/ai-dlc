package update

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

func TestApplyAfterParse(t *testing.T) {
	basetest.Beside(t)
	rows := []ApplyRow{
		{Kind: ApplyWorklist, Code: "a", Subject: "s", Detail: "AFTER-WRITE rows=9", Advisory: true},
		{Kind: ApplyNote, Code: "b", Advisory: true},
	}
	whole, err := applyAfterPrint(rows)
	must(t, err)
	if got, err := applyAfterParse([]byte(whole)); err != nil || !reflect.DeepEqual(got, rows) {
		t.Errorf("%q gives %+v, %v", whole, got, err)
	}
	if got, err := applyAfterParse([]byte("AFTER-WRITE rows=0\n")); err != nil || len(got) != 0 {
		t.Errorf("no rows: %+v, %v", got, err)
	}
	for i := 0; i < len(whole); i++ {
		if got, err := applyAfterParse([]byte(whole[:i])); err == nil || got != nil {
			t.Errorf("cut to %q it gives %+v, %v", whole[:i], got, err)
		}
	}
	const row = "NOTE\ta\ts\n"
	for _, c := range []string{
		row, "\n" + row + "AFTER-WRITE rows=1\n", row + "AFTER-WRITE rows=0\n", row + "AFTER-WRITE rows=2\n", row + "AFTER-WRITE rows=01\n",
		row + "AFTER-WRITE rows=1 \n", row + "AFTER-WRITE rows=1\r\n", row + "AFTER-WRITE rows=1\n\n", row + "AFTER-WRITE rows=1\n" + row,
		"AFTER-WRITE rows=0\nAFTER-WRITE rows=0\n", "a warning\n" + row + "AFTER-WRITE rows=1\n", "a warning\nAFTER-WRITE rows=0\n",
		"GONE\ta\ts\nAFTER-WRITE rows=1\n", "NOTE\ta\t\x00\nAFTER-WRITE rows=1\n", "NOTE\ta\t\xff\nAFTER-WRITE rows=1\n",
		"\ufeffAFTER-WRITE rows=0\n", "not built\n",
	} {
		if got, err := applyAfterParse([]byte(c)); err == nil || got != nil {
			t.Errorf("%q gives %+v, %v", c, got, err)
		}
	}
	for _, bad := range []ApplyRow{{Kind: ApplyNote, Code: "a", Detail: "\xff"}, {Kind: ApplyNote, Code: "a", Detail: "a\nb"}} {
		if text, err := applyAfterPrint([]ApplyRow{bad}); err == nil {
			t.Errorf("%+v is printed: %q", bad, text)
		}
	}
}

// applyCodes is the kind and the code of each row, and whether each may be printed and never holds the stamp.
func applyCodes(t *testing.T, rows []ApplyRow) string {
	t.Helper()
	if _, err := applyAfterPrint(rows); err != nil {
		t.Error(err)
	}
	var out []string
	for _, r := range rows {
		if !r.Advisory {
			t.Errorf("%s holds the stamp", r.Code)
		}
		out = append(out, r.Kind[:1]+" "+r.Code)
	}
	return strings.Join(out, ", ")
}

func TestApplyAfterRowsOfEachCheck(t *testing.T) {
	basetest.Beside(t)
	pull := applyAfterPull{Dist: "/r", Base: "b1", Theirs: "t1", Hooks: map[string]bool{base.FrameHookFile: true, "ai-dlc-kept": true}}
	found := func(rulePath ...string) base.Result {
		r := base.Result{Exit: 1}
		for i := 0; i < len(rulePath); i += 2 {
			r.Findings = append(r.Findings, base.Finding{Rule: rulePath[i], Path: rulePath[i+1], Text: "x\ty\nz\xff"})
		}
		return r
	}
	skip, two := base.Result{Status: "SKIP", Reason: "empty"}, base.Result{Exit: 2, PrintedErr: []byte("no\n")}
	owed := func(p string) (bool, error) {
		if p == "bad" {
			return false, errors.New("why\nnot")
		}
		return p == "owed", nil
	}
	hooks := func(r base.Result) []ApplyRow { return applyAfterHooks(r, pull) }
	ignore := func(r base.Result) []ApplyRow { return applyAfterIgnore(r, pull) }
	agents := func(r base.Result) []ApplyRow { return applyAfterAgents(r, pull) }
	taught := func(r base.Result) []ApplyRow { return applyAfterTaught(r, pull, owed) }
	entry := ".claude/hooks/" + base.FrameHookFile
	for _, c := range []struct {
		name string
		rows []ApplyRow
		want string
		says string // the first row's detail holds it
	}{
		{"hooks right", hooks(base.Result{}), "", ""},
		{"hooks skipped", hooks(skip), "D hook-registration-unchecked", "nothing to look at"},
		{"hooks unread", hooks(two), "D hook-registration-unreadable", "Detail: no"},
		{"no event", hooks(found("hook-unregistered", settingsPath)), "W settings-merge", "settings merge --base b1 --theirs t1`"},
		{"an old registration", hooks(found("hook-stale", settingsPath)), "W settings-merge", "settings check --base b1 --theirs t1`"},
		{"no entry file", hooks(found("hook-dangling", entry)), "W hook-entry", "git -C /r cat-file -e t1:core/hooks/" + base.FrameHookFile + " && git -C /r show t1:core/hooks/" + base.FrameHookFile + " > " + entry},
		{"an old hook file", hooks(found("hook-stale", ".claude/hooks/ai-dlc-it's")), "W hook-unshipped", `rm -- '.claude/hooks/ai-dlc-it'\''s'`},
		{"an old one that theirs holds", hooks(found("hook-stale", ".claude/hooks/ai-dlc-kept", "hook-stale", ".claude/hooks/ai-dlc-x")), "W hook-unshipped, D hook-shipped", "rm -- .claude/hooks/ai-dlc-x`"},
		{"an old one of this machine", hooks(found("hook-stale", applySettingsLocal)), "W settings-local-dangling", "by hand"},
		{"turned off", hooks(found("hook-disabled", applySettingsLocal)), "W hook-disabled", "disableAllHooks"},
		{"an old one elsewhere", hooks(found("hook-stale", "x")), "D hook-registration-unparsed", `Detail: "hook-stale`},
		{"a new rule beside a known one", hooks(found("hook-disabled", settingsPath, "hook-new", "x")), "W hook-disabled, D hook-registration-unparsed", ""},
		{"exit 1 and nothing found", hooks(found()), "D hook-registration-unparsed", "The check said nothing."},

		{"ignore right", ignore(base.Result{}), "", ""},
		{"ignore skipped", ignore(skip), "D transient-ignore-unchecked", ""},
		{"ignore unread", ignore(two), "D transient-ignore-unreadable", "sync ignore --check`"},
		{"no block", ignore(found("sync-ignore-missing", applyIgnoreAt)), "W transient-ignore", "never had"},
		{"an old block", ignore(found("sync-ignore-stale", applyIgnoreAt)), "W transient-ignore", "is not what this release declares"},
		{"ignore, a new rule", ignore(found("sync-ignore-new", applyIgnoreAt)), "D transient-ignore-unparsed", ""},

		{"agents right", agents(base.Result{}), "", ""},
		{"no role is pinned", agents(skip), "", ""},
		{"agents unread", agents(two), "D agent-definitions-unreadable", ""},
		{"agents drifted", agents(found("sync-agents-drifted", "a")), "W agent-definitions", "sync agents`"},
		{"a model key", agents(found("sync-agents-drifted", "a", "sync-agents-model-key", "b")), "W agent-definitions", "FIRST mend"},
		{"agents, a new rule", agents(found("sync-agents-new", "a")), "D agent-definitions-unparsed", ""},

		{"taught right", taught(base.Result{}), "", ""},
		{"taught skipped", taught(skip), "D taught-schema-unchecked", ""},
		{"taught unread", taught(two), "D taught-schema-unreadable", ""},
		{"stale", taught(found("sync-taught-stale", "a", "sync-taught-stale", "a", "sync-taught-stale", "b c")), "W taught-schema", "sync taught-schema`"},
		{"stale and owed", taught(found("sync-taught-stale", "owed", "sync-taught-stale", "a")), "N taught-schema-merge-first, W taught-schema", "Merge first"},
		{"stale and not known", taught(found("sync-taught-stale", "bad")), "D taught-schema-unreadable", `Detail: "why\nnot"`},
		{"by hand", taught(found("sync-taught-hand-written", "a", "sync-taught-profile", "b", "sync-taught-unclosed", "c")), "W taught-schema-region", "Edit each file"},
		{"taught, a new rule", taught(found("sync-taught-new", "a")), "D taught-schema-unparsed", ""},

		{"nothing tracked", applyAfterTracked(nil, nil), "", ""},
		{"tracked", applyAfterTracked([]applyAfterTrack{{"o/.driver/", 2}, {"o/.x*", 1}}, nil), "W transient-ignore-tracked", "o/.driver/(2) o/.x*(1). "},
		{"not known", applyAfterTracked(nil, errors.New("no git")), "D transient-ignore-tracked-unreadable", "no git"},
	} {
		if got := applyCodes(t, c.rows); got != c.want {
			t.Errorf("%s: rows %q, not %q", c.name, got, c.want)
		} else if len(c.rows) > 0 && !strings.Contains(c.rows[0].Detail, c.says) {
			t.Errorf("%s: %s\ndoes not say %q", c.name, c.rows[0].Detail, c.says)
		}
	}
	if got := applyAfterPaths(found("r", "a", "r", "a", "r", "b c").Findings); got != "a 'b c'" {
		t.Errorf("paths %s", got)
	}
	pull.Hooks = nil
	if d := hooks(found("hook-dangling", entry))[0].Detail; !strings.Contains(d, "tell the operator") || strings.Contains(d, "git -C") {
		t.Error(d)
	}
	pull.InFlight, pull.Given = true, true
	if d := taught(found("sync-taught-stale", "a"))[0].Detail; !strings.Contains(d, "apply gates --dist /r --base b1 --theirs t1`") || !strings.Contains(d, "pull finish b1 t1`") {
		t.Error(d)
	}
	for exit, rows := range [][]ApplyRow{nil, {{Kind: ApplyNote}}, {{Kind: ApplyDecide}, {Kind: ApplyWorklist}}} {
		if got := applyAfterExit(rows); got != exit {
			t.Errorf("%+v: exit %d", rows, got)
		}
	}
}

// applyTree is a release of two commits and a project that a pull has brought to the second: hooks registered,
// schemas in place, the ignore block written.
func applyTree(t *testing.T, both ...string) (base.World, *basetest.Control, ClassifyRefs) {
	t.Helper()
	return applyTreeOver(t, func(from, theirs, project classifyFiles) (base.World, *basetest.Control, ClassifyRefs) {
		if len(both) == 0 { // the release is then the same for every caller
			return applyTreeRelease.pair(t, project)
		}
		return classifyPair(t, from, theirs, project)
	}, both...)
}

// applyTreeToChange is applyTree for a test that then changes the project with git.
func applyTreeToChange(t *testing.T, why basetest.WhyChange) (base.World, *basetest.Control, ClassifyRefs) {
	t.Helper()
	return applyTreeOver(t, func(_, _, project classifyFiles) (base.World, *basetest.Control, ClassifyRefs) {
		w, c := basetest.WorldToChange(t, why, basetest.Installed())
		return w, c, applyTreeRelease.over(t, w, project)
	})
}

// applyTreeFiles is the two releases of applyTree with no file of core/ in them.
func applyTreeFiles() (from, theirs classifyFiles) {
	return classifyFiles{"VERSION": "1\n"}, classifyFiles{"core/hooks/" + base.FrameHookFile: "hook\n"}
}

// applyTreeRelease is the release of applyTreeFiles.
var applyTreeRelease = shareRelease(func() []classifyFiles {
	from, theirs := applyTreeFiles()
	return []classifyFiles{from, theirs}
})

// applyTreeOver lays that tree in the pair that pair gives.
func applyTreeOver(t *testing.T, pair func(from, theirs, project classifyFiles) (base.World, *basetest.Control, ClassifyRefs), both ...string) (base.World, *basetest.Control, ClassifyRefs) {
	t.Helper()
	var hooks []string
	for _, e := range base.FrameEvents {
		hooks = append(hooks, `"`+e+`":[{"hooks":[{"type":"command","command":"`+base.FrameHookCommand(e)+`"}]}]`)
	}
	project := classifyFiles{
		".claude/settings.json":               `{"hooks":{` + strings.Join(hooks, ",") + `}}`,
		".claude/hooks/" + base.FrameHookFile: "hook\n",
		".claude/team-roles/dev.md":           "a role\n",
	}
	schemas := "../../../../schemas"
	names, err := os.ReadDir(schemas)
	must(t, err)
	for _, n := range names {
		data, err := os.ReadFile(filepath.Join(schemas, n.Name()))
		must(t, err)
		project[".claude/schemas/"+n.Name()] = string(data)
	}
	from, theirs := applyTreeFiles()
	for _, core := range both { // files of this tree's own core/, in both releases, and in the project
		text, err := os.ReadFile("../../../../" + strings.TrimPrefix(core, "core/"))
		must(t, err)
		from[core] = string(text)
		at, ok := base.MapToInstalled(core)
		if !ok {
			t.Fatal(core)
		}
		project[at] = strings.NewReplacer("{ownership_paths}", "src", "{qa_ownership_paths}", "tests").Replace(string(text)) // as setup fills them in
	}
	w, c, r := pair(from, theirs, project)
	must(t, os.Chmod(filepath.Join(w.Root, ".claude/hooks", base.FrameHookFile), 0o755))
	if got := base.Call(w, "sync ignore"); got.Exit != 0 {
		t.Fatalf("the ignore block: %d %s", got.Exit, got.PrintedErr)
	}
	return w, c, r
}

func applyAt(t *testing.T, w base.World, name, text string, f func()) {
	t.Helper()
	at := filepath.Join(w.Root, name)
	was, err := os.ReadFile(at)
	put(t, w.Root, name, text)
	f()
	if err != nil {
		must(t, os.Remove(at))
		return
	}
	must(t, os.WriteFile(at, was, 0o644))
}

// The real checks answer on a real tree: a rule of theirs that gets another name comes out as unparsed here.
func TestApplyAfterWrite(t *testing.T) {
	basetest.Beside(t)
	w, _, r := applyTreeToChange(t, basetest.BetweenRuns)
	args := []string{"--dist", r.Dist.Dir(), "--base", r.Base, "--theirs", r.Theirs}
	ask := func(name string, exit int, want string) []ApplyRow {
		t.Helper()
		got := base.Call(w, ApplyAfterVerb, args...)
		rows, err := applyAfterParse(got.Printed)
		if err != nil || got.Exit != exit {
			t.Fatalf("%s: exit %d, %v\n%s%s", name, got.Exit, err, got.Printed, got.PrintedErr)
		}
		if codes := applyCodes(t, rows); codes != want {
			t.Errorf("%s: %q, not %q\n%s", name, codes, want, got.Printed)
		}
		return rows
	}
	settings, err := os.ReadFile(filepath.Join(w.Root, settingsPath))
	must(t, err)
	first := base.FrameEvents[0]

	ask("right", 0, "")
	applyAt(t, w, settingsPath, strings.Replace(string(settings), `"`+first+`":`, `"Other":`, 1), func() {
		ask("an event not registered", 1, "W settings-merge")
	})
	applyAt(t, w, settingsPath, `{"disableAllHooks":true,`+string(settings)[1:], func() { ask("turned off", 1, "W hook-disabled") })
	applyAt(t, w, settingsPath, "{", func() { ask("settings unread", 2, "D hook-registration-unreadable, D agent-definitions-unreadable") })
	applyAt(t, w, settingsPath, string(settings)[:len(settings)-1]+`,"aiDlcModels":{"m":"x"},"aiDlcRoles":{"dev":{"model":"m","effort":"high"},"qa":{"model":"none","effort":"high"}}}`, func() {
		ask("agents to render", 1, "W agent-definitions")
	})
	applyAt(t, w, ".claude/hooks/ai-dlc-old"+".sh", "x", func() { ask("an old hook file", 1, "W hook-unshipped") })
	hook := filepath.Join(w.Root, ".claude/hooks", base.FrameHookFile)
	must(t, os.Chmod(hook, 0o644))
	ask("an entry file nobody may run", 1, "W hook-entry")
	must(t, os.Chmod(hook, 0o755))
	applyAt(t, w, applyIgnoreAt, "mine\n", func() { ask("no ignore block", 1, "W transient-ignore") })
	ignore, err := os.ReadFile(filepath.Join(w.Root, applyIgnoreAt))
	must(t, err)
	applyAt(t, w, applyIgnoreAt, strings.Replace(string(ignore), "/.driver/", "/.other/", 1), func() { ask("an old ignore block", 1, "W transient-ignore") })

	state, err := record.StatefileSchemaRead(w)
	must(t, err)
	put(t, w.Root, state.Root+"/.driver/x", "x")
	git(t, w, w.Root, "add", "-f", state.Root+"/.driver/x")
	if rows := ask("state that git tracks", 1, "W transient-ignore-tracked"); !strings.Contains(rows[0].Detail, state.Root+"/.driver/(1)") {
		t.Error(rows[0].Detail)
	}
	git(t, w, w.Root, "rm", "-q", "-r", "--cached", state.Root+"/.driver")

	// Taught examples: a region that is not what the schema renders, first alone, then in a file that owes a merge.
	role := ".claude/team-roles/dev.md"
	const begin = "<!-- BEGIN GENERATED: provenance-block/retro-party-mode — source: .claude/schemas/provenance-block.json; do not edit by hand -->"
	const end = "<!-- END GENERATED: provenance-block -->"
	applyAt(t, w, role, "a role\n"+begin+"\nold\n"+end+"\n", func() {
		blob, _, err := r.Proj.Hash(role)
		must(t, err)
		ask("a stale example", 1, "W taught-schema")
		mark := func(blob, mode string) {
			t.Helper()
			must(t, applyMarkerWrite(w, applyMarker{Base: r.Base, Theirs: r.Theirs,
				Classify: applyMarkerSet{State: applyMarkerRecorded, Files: []applyMarkerFile{{blob, mode, role}}}, Template: applyMarkerSet{State: applyMarkerRecorded}}))
		}
		mark(blob, "644")
		ask("stale, and its merge undone", 1, "N taught-schema-merge-first")
		mark("-", "")
		ask("stale, its bytes never read", 1, "N taught-schema-merge-first")
		mark(blob, "755")
		ask("stale, its mode changed since", 1, "W taught-schema")
		mark(strings.Repeat("0", 40), "644")
		if rows := ask("stale, and merged", 1, "W taught-schema"); !strings.Contains(rows[0].Detail, "pull finish") {
			t.Error(rows[0].Detail)
		}
		must(t, os.WriteFile(record.StatefileApplyingPath(w), []byte("not a marker\n"), 0o644))
		ask("stale, and the marker unread", 2, "D taught-schema-unreadable")
		must(t, os.Remove(record.StatefileApplyingPath(w)))
	})
	applyAt(t, w, role, "a role\n"+begin+"\nold\n", func() { ask("a region never closed", 1, "W taught-schema-region") })
	applyAt(t, w, applyTaughtAt, "{", func() { ask("a schema that is not one", 2, "D taught-schema-unreadable") })
	applyAt(t, w, ".git/index", "no index", func() { ask("git cannot answer", 2, "D transient-ignore-tracked-unreadable") })
	ask("right again", 0, "")

	for _, bad := range [][]string{nil, args[:4], append([]string{"--dist"}, args...), {"--base", r.Base, "--theirs", ""}, append(args[:4:4], "--theirs", "none")} {
		if got := base.Call(w, ApplyAfterVerb, bad...); got.Exit != 2 || len(got.Printed) > 0 || len(got.PrintedErr) == 0 {
			t.Errorf("%q: exit %d, %q", bad, got.Exit, got.Printed)
		}
	}
}
