package update

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/state"
)

// applyAfterCount opens the last line of the answer; the number of rows above it follows.
const applyAfterCount = "AFTER-WRITE rows="

// applyAfterPrint is the rows as `apply after-write` prints them. Rows that applyAfterParse would not read back are
// an error.
func applyAfterPrint(rows []ApplyRow) (string, error) {
	var b strings.Builder
	for _, r := range rows {
		line, err := ApplyRowLine(r)
		if err != nil {
			return "", fmt.Errorf("the row %q cannot be printed: %w", r.Code, err)
		}
		b.WriteString(line + "\n")
	}
	b.WriteString(applyAfterCount + strconv.Itoa(len(rows)) + "\n")
	if _, err := applyAfterParse([]byte(b.String())); err != nil {
		return "", err
	}
	return b.String(), nil
}

// applyAfterParse reads what `apply after-write` of another build printed. It is whole only when every line but the
// last is a row and the last one counts them; anything else is an error and no row. The program's exit says what
// the rows say, never whether they are all there. Every row is Advisory.
func applyAfterParse(out []byte) ([]ApplyRow, error) {
	fault := func(format string, a ...any) ([]ApplyRow, error) {
		return nil, fmt.Errorf("the answer of %s is not whole: %w", ApplyAfterVerb, fmt.Errorf(format, a...))
	}
	if !utf8.Valid(out) {
		return fault("it is not UTF-8")
	}
	text, ended := strings.CutSuffix(string(out), "\n")
	if !ended {
		return fault("it does not end with a line end")
	}
	lines := strings.Split(text, "\n")
	last := lines[len(lines)-1]
	lines = lines[:len(lines)-1]
	var rows []ApplyRow
	for i, l := range lines {
		r, ok := ApplyRowParse(l)
		if !ok {
			return fault("line %d is no row: %q", i+1, l)
		}
		r.Advisory = true
		rows = append(rows, r)
	}
	if last != applyAfterCount+strconv.Itoa(len(rows)) {
		return fault("it holds %d rows and closes with %q", len(rows), last)
	}
	return rows, nil
}

// applyAfterExit is 0 with no row, 2 when a check could not tell, and else 1. A check that could not tell is the
// only thing a DECISION row says here.
func applyAfterExit(rows []ApplyRow) int {
	exit := 0
	for _, r := range rows {
		if r.Kind == ApplyDecide {
			return 2
		}
		exit = 1
	}
	return exit
}

// applyAfterPull is the pull whose tree is judged, for the commands the rows name.
type applyAfterPull struct {
	Dist         string          // the repository of releases
	Given        bool            // the caller named it
	Base, Theirs string          // full commit ids
	Hooks        map[string]bool // the names of the hook files theirs holds
	InFlight     bool            // the marker stands, so the pull is not stamped yet
}

const (
	applyHooksDir      = ".claude/hooks/"
	applySettingsLocal = ".claude/settings.local.json"
	applyAgentsAt      = ".claude/agents/"
	applyTaughtAt      = ".claude/schemas/provenance-block.json"
	applyIgnoreAt      = ".gitignore"
	applyUnknown       = " is UNKNOWN, and unknown reads exactly like clean. "
)

// applyRun is a command of this program as a row shows it.
func applyRun(verb string, words ...string) string { return "`" + NextStep(verb, words...) + "`" }

// refs is the pull as an option list.
func (p applyAfterPull) refs() []string {
	words := []string{"--base", p.Base, "--theirs", p.Theirs}
	if p.Given {
		words = append([]string{"--dist", p.Dist}, words...)
	}
	return words
}

// record says how a file changed after the finish gets into the pull's record.
func (p applyAfterPull) record() string {
	return " A file this changes after the finish is recorded by moving your own edits aside, then ONE `" + NextStep("pull record", p.Base, p.Theirs) +
		" -- <path>...` naming every file this pull's rows had you edit; run it before the pull is delivered."
}

// then says what follows once the taught examples are right.
func (p applyAfterPull) then() string {
	gates := applyRun(ApplyGatesVerb, p.refs()...)
	if p.InFlight {
		return "then run " + gates + " again, then " + applyRun("pull finish", p.Base, p.Theirs) + applyCarriedHint
	}
	return "then run " + gates + " again; this pull is stamped already, so no stamp is owed"
}

// applyAfterSaid is lines a check printed as the end of a row's detail.
func applyAfterSaid(lines []string) string {
	var out []string
	for _, l := range lines {
		out = append(out, base.ShownName(strings.ReplaceAll(l, "\t", " ")))
	}
	if len(out) == 0 {
		return "The check said nothing."
	}
	return "Detail: " + strings.Join(out, " | ")
}

func applyAfterFound(found []base.Finding) string {
	var lines []string
	for _, f := range found {
		lines = append(lines, base.FindingLine(f))
	}
	return applyAfterSaid(lines)
}

// applyAfterRules sorts what a check found by the rule's name into the groups given. rest is what no group takes.
func applyAfterRules(found []base.Finding, groups map[string]string) (by map[string][]base.Finding, rest []base.Finding) {
	by = map[string][]base.Finding{}
	for _, f := range found {
		if g, known := groups[f.Rule]; known {
			by[g] = append(by[g], f)
		} else {
			rest = append(rest, f)
		}
	}
	return by, rest
}

// applyAfterUnknown is the row of a check that gave no answer this unit can read.
func applyAfterUnknown(code, subject, what, verb string, args []string, res base.Result, rest []base.Finding) ApplyRow {
	why, said := "The check could not run.", applyAfterSaid(applyCheckLines(res))
	switch {
	case res.Status != "":
		why = "The check had nothing to look at."
	case res.Exit == 1:
		why = "The check found something this row cannot name."
		if len(rest) > 0 {
			said = applyAfterFound(rest)
		}
	}
	return ApplyRow{Kind: ApplyDecide, Code: code, Subject: subject, Advisory: true,
		Detail: "whether " + what + applyUnknown + why + " Fix what the detail shows, then run " + applyRun(verb, args...) + " until it exits 0. " + said}
}

// applyAfterHooks is the rows about the registration of the hook program in the project's settings.
func applyAfterHooks(res base.Result, p applyAfterPull) (rows []ApplyRow) {
	const what, verb = "this pull's hooks are wired", checks.HookregVerb
	unknown := func(code string, rest []base.Finding) ApplyRow {
		return applyAfterUnknown("hook-registration-"+code, settingsPath, what, verb, nil, res, rest)
	}
	switch {
	case res.Status != "":
		return []ApplyRow{unknown("unchecked", nil)}
	case res.Exit == 0:
		return nil
	case res.Exit != 1:
		return []ApplyRow{unknown("unreadable", nil)}
	}
	work := func(code, subject, detail string, found []base.Finding) {
		rows = append(rows, ApplyRow{Kind: ApplyWorklist, Code: code, Subject: subject, Advisory: true,
			Detail: detail + " " + applyRun(verb) + " must exit 0 before the pull is delivered. " + applyAfterFound(found)})
	}
	by, rest := applyAfterRules(res.Findings, map[string]string{
		"hook-unregistered": "merge", "hook-dangling": "entry", "hook-disabled": "off", "hook-stale": "stale"})
	var files, kept, local []base.Finding
	for _, f := range by["stale"] {
		switch {
		case strings.HasPrefix(f.Path, applyHooksDir) && p.Hooks[f.Path[len(applyHooksDir):]]:
			kept = append(kept, f)
		case strings.HasPrefix(f.Path, applyHooksDir) && len(f.Path) > len(applyHooksDir):
			files = append(files, f)
		case f.Path == settingsPath:
			by["merge"] = append(by["merge"], f)
		case f.Path == applySettingsLocal:
			local = append(local, f)
		default:
			rest = append(rest, f)
		}
	}
	if found := by["merge"]; len(found) > 0 {
		work("settings-merge", settingsPath, "the hooks registered in the settings are not the ones this release has: an event that does not run the hook program "+
			"runs none of its rules, and nothing says so. The merge writes our registrations, takes out the older ones and leaves the project's own values alone. "+
			"Show the operator what "+applyRun(SettingsCheckVerb, p.refs()...)+" says, then run "+applyRun(SettingsMergeVerb, p.refs()...)+"."+p.record(), found)
	}
	if found := by["entry"]; len(found) > 0 {
		at := applyHooksDir + base.FrameHookFile
		how := "theirs does not hold it either, so this release cannot put it back: tell the operator."
		if p.Hooks[base.FrameHookFile] {
			how = "put it back: `mkdir -p .claude/hooks && git -C " + nextQuote(p.Dist) + " show " + p.Theirs + ":core/hooks/" + base.FrameHookFile + " > " + at + " && chmod 755 " + at + "`." + p.record()
		}
		work("hook-entry", at, "events are registered on the hook program's entry file, and it is missing or cannot be run, so no hook of ours runs. The settings merge does not write it; "+how, found)
	}
	if len(files) > 0 {
		var paths []string
		for _, f := range files {
			paths = append(paths, nextQuote(f.Path))
		}
		work("hook-unshipped", applyHooksDir, "hook files in our name space (ai-dlc-) that this release does not have. One of two for each: (1) delete it, if it is left from an older release: `rm -- "+
			strings.Join(paths, " ")+"`; (2) if it is the project's own, give it a name that does not open with ai-dlc- and register it under that name."+p.record(), files)
	}
	if len(kept) > 0 {
		rows = append(rows, ApplyRow{Kind: ApplyDecide, Code: "hook-shipped", Subject: applyHooksDir, Advisory: true,
			Detail: "theirs holds these hook files, and its own check calls them left over from an older release: the release contradicts itself. Do not delete them, the pull wrote them; tell the operator. " + applyAfterFound(kept)})
	}
	if len(local) > 0 {
		work("settings-local-dangling", applySettingsLocal, "older registrations of ours stand in the settings of this machine, which the settings merge never touches: take each out of "+
			applySettingsLocal+" by hand, on every machine that has one.", local)
	}
	if found := by["off"]; len(found) > 0 {
		work("hook-disabled", settingsPath, "every hook is turned off, so nothing of ours runs: take disableAllHooks out of each file the detail names.", found)
	}
	if len(rest) > 0 || len(res.Findings) == 0 {
		rows = append(rows, unknown("unparsed", rest))
	}
	return rows
}

// applyAfterIgnore is the rows about the block of ignore patterns for the pipeline's own state.
func applyAfterIgnore(res base.Result, p applyAfterPull) (rows []ApplyRow) {
	unknown := func(code string, rest []base.Finding) ApplyRow {
		return applyAfterUnknown("transient-ignore-"+code, applyIgnoreAt, "the state paths this release declares are ignored", state.SyncIgnoreVerb, []string{"--check"}, res, rest)
	}
	switch {
	case res.Status != "":
		return []ApplyRow{unknown("unchecked", nil)}
	case res.Exit == 0:
		return nil
	case res.Exit != 1:
		return []ApplyRow{unknown("unreadable", nil)}
	}
	by, rest := applyAfterRules(res.Findings, map[string]string{"sync-ignore-missing": "never", "sync-ignore-stale": "stale"})
	for _, g := range []struct{ name, text string }{
		{"never", "this project has never had the block of ignore patterns for pipeline state. Nothing drifted: the block does not exist"},
		{"stale", "the block of ignore patterns for pipeline state is not what this release declares"},
	} {
		if found := by[g.name]; len(found) > 0 {
			rows = append(rows, ApplyRow{Kind: ApplyWorklist, Code: "transient-ignore", Subject: applyIgnoreAt, Advisory: true,
				Detail: g.text + ", so a broad `git add` commits per-run state as a tracked file, and an old marker then stands in sessions that never wrote it. Write it: " +
					applyRun(state.SyncIgnoreVerb) + ". It changes only its own marked lines, and names what is tracked already. A block that begins and is not closed is closed or removed by hand first." +
					p.record() + " " + applyAfterFound(found)})
		}
	}
	if len(rest) > 0 || len(res.Findings) == 0 {
		rows = append(rows, unknown("unparsed", rest))
	}
	return rows
}

// applyAfterTrack is a pattern of per-run state and how many tracked files it takes in.
type applyAfterTrack struct {
	Pattern string
	Files   int
}

// applyAfterTracked is the row about per-run state that git tracks. err: it could not be told.
func applyAfterTracked(tracked []applyAfterTrack, err error) []ApplyRow {
	if err != nil {
		return []ApplyRow{{Kind: ApplyDecide, Code: "transient-ignore-tracked-unreadable", Subject: applyIgnoreAt, Advisory: true,
			Detail: "whether git tracks per-run pipeline state" + applyUnknown + applyAfterSaid([]string{err.Error()})}}
	}
	if len(tracked) == 0 {
		return nil
	}
	var said, words []string
	for _, t := range tracked {
		said = append(said, fmt.Sprintf("%s(%d)", base.ShownName(t.Pattern), t.Files))
		words = append(words, nextQuote(base.ShownName(strings.TrimSuffix(t.Pattern, "/"))))
	}
	return []ApplyRow{{Kind: ApplyWorklist, Code: "transient-ignore-tracked", Subject: applyIgnoreAt, Advisory: true,
		Detail: "git tracks per-run pipeline state, and an ignore rule does nothing to a tracked file: " + strings.Join(said, " ") +
			". Each comes back on every checkout of this branch, so a marker no session wrote is there for the hooks that read it. Take it out of the index and commit: `git rm -r -f --cached --ignore-unmatch -- " +
			strings.Join(words, " ") + "`. The files stay on the disk as they are, and what is staged of them is dropped. It is not done here: the index is the operator's."}}
}

// applyAfterAgents is the rows about the agent definitions rendered from the project's settings.
func applyAfterAgents(res base.Result, p applyAfterPull) (rows []ApplyRow) {
	unknown := func(code string, rest []base.Finding) ApplyRow {
		return applyAfterUnknown("agent-definitions-"+code, applyAgentsAt, "this project's roles run at the effort set for them", state.SyncAgentsVerb, []string{"--check"}, res, rest)
	}
	switch {
	case res.Exit == 0: // skipped too: the settings pin no role, so there is no definition to be right
		return nil
	case res.Exit != 1:
		return []ApplyRow{unknown("unreadable", nil)}
	}
	by, rest := applyAfterRules(res.Findings, map[string]string{
		"sync-agents-model-key": "key",
		"sync-agents-missing":   "render", "sync-agents-not-generated": "render", "sync-agents-drifted": "render", "sync-agents-role-file": "render",
		"sync-agents-departed": "render", "sync-agents-undefined": "render"})
	first := ""
	if len(by["key"]) > 0 {
		first = "FIRST mend the entry of each role whose model key does not resolve, in aiDlcRoles or aiDlcModels of " + settingsPath +
			": the command below does not mend it, and it deletes that role's generated definition. "
	}
	if found := append(by["key"], by["render"]...); len(found) > 0 {
		rows = append(rows, ApplyRow{Kind: ApplyWorklist, Code: "agent-definitions", Subject: applyAgentsAt, Advisory: true,
			Detail: "the rendered agent definitions are not current. On a pull the usual cause is a role file that changed under the copy a definition embeds; a definition edited by hand and a changed setting " +
				"look the same, so look at any definition you edited before you run the command. A role with a missing or different definition runs at the session's effort, not at its own, and an old embedded copy gives it the old role text. " +
				first + "Render them: " + applyRun(state.SyncAgentsVerb) + ". It writes over the definition of every role the settings pin with a model, written by hand or not (a file without our marker line is first copied into .claude/agents-replaced/; hand edits in a generated one are not), and removes its own generated file of every role it does not render; " +
				"an unmarked file of another name is left alone." + p.record() + " " + applyAfterFound(found)})
	}
	if len(rest) > 0 || len(res.Findings) == 0 {
		rows = append(rows, unknown("unparsed", rest))
	}
	return rows
}

// applyAfterTaught is the rows about the examples rendered from the taught schemas. owed says of a file, by its path
// from the project's root, whether a merge handed back for it is still to be done; an error says that this cannot be told.
func applyAfterTaught(res base.Result, p applyAfterPull, owed func(path string) (bool, error)) (rows []ApplyRow) {
	unknown := func(code string, rest []base.Finding) ApplyRow {
		return applyAfterUnknown("taught-schema-"+code, applyTaughtAt, "the examples the agents read match the schemas", state.SyncTaughtSchemaVerb, []string{"--check"}, res, rest)
	}
	switch {
	case res.Status != "":
		return []ApplyRow{unknown("unchecked", nil)}
	case res.Exit == 0:
		return nil
	case res.Exit != 1:
		return []ApplyRow{unknown("unreadable", nil)}
	}
	by, rest := applyAfterRules(res.Findings, map[string]string{
		"sync-taught-stale": "stale", "sync-taught-hand-written": "region", "sync-taught-profile": "region", "sync-taught-unclosed": "region"})
	if len(rest) > 0 || len(res.Findings) == 0 {
		rows = append(rows, unknown("unparsed", rest))
	}
	var first, stale []base.Finding
	var why []error
	for _, f := range by["stale"] {
		is, err := owed(f.Path)
		switch {
		case err != nil:
			why = append(why, err)
		case is:
			first = append(first, f)
		default:
			stale = append(stale, f)
		}
	}
	again := applyRun(state.SyncTaughtSchemaVerb, "--check")
	if len(why) > 0 {
		rows = append(rows, ApplyRow{Kind: ApplyDecide, Code: "taught-schema-unreadable", Subject: applyTaughtAt, Advisory: true,
			Detail: "examples rendered from the schemas are stale, and whether their files still owe a merge" + applyUnknown +
				"Do not render them before that is known: rendering changes the file, and an undone merge then looks done. Mend what the detail shows, then run " + again + ". " +
				applyAfterSaid([]string{errors.Join(why...).Error()})})
	}
	if len(first) > 0 {
		rows = append(rows, ApplyRow{Kind: ApplyNote, Code: "taught-schema-merge-first", Subject: applyAfterPaths(first), Advisory: true,
			Detail: "stale examples in files that still owe a merge. Merge first: the merge brings theirs' example. Rendering before it would change the file, and the undone merge would look done. Run " + again + " after the merge."})
	}
	if len(stale) > 0 {
		rows = append(rows, ApplyRow{Kind: ApplyWorklist, Code: "taught-schema", Subject: applyAfterPaths(stale), Advisory: true,
			Detail: "examples rendered from the schemas are stale against the schemas this pull brought, and the push runs the same check and refuses. Only after every semantic-merge and finish-unapplied row is done, run " +
				applyRun(state.SyncTaughtSchemaVerb) + "; it changes only the rendered examples, " + p.then() + "." + p.record()})
	}
	if found := by["region"]; len(found) > 0 {
		rows = append(rows, ApplyRow{Kind: ApplyWorklist, Code: "taught-schema-region", Subject: applyAfterPaths(found), Advisory: true,
			Detail: "examples that rendering cannot mend: one written by hand, one of an unknown profile, or one never closed. While one of the last two stands no file is rendered. Edit each file as the detail says, run " +
				again + ", " + p.then() + "." + p.record() + " " + applyAfterFound(found)})
	}
	return rows
}

// applyAfterPaths is the files of what was found, each once, with a blank between them.
func applyAfterPaths(found []base.Finding) string {
	var out []string
	seen := map[string]bool{}
	for _, f := range found {
		if !seen[f.Path] {
			seen[f.Path] = true
			out = append(out, nextQuote(base.ShownName(f.Path)))
		}
	}
	return strings.Join(out, " ")
}
