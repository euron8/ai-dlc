package update

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// Two outcomes of `settings unmerge`: no file was there, and this run removed it.
const (
	settingsAbsent  = "absent"
	settingsRemoved = "removed"
)

// settingsArgs is what a settings verb was asked. A path that was not given is "".
type settingsArgs struct{ settings, template, prior, dist, theirs, base string }

// settingsParseArgs reads a settings verb's arguments. problem is "" when they can be used.
func settingsParseArgs(args []string, unmerge bool) (a settingsArgs, problem string) {
	takes := map[string]*string{"--settings": &a.settings, "--template": &a.template}
	if !unmerge {
		takes["--prior-template"], takes["--dist"] = &a.prior, &a.dist
		takes["--theirs"], takes["--base"] = &a.theirs, &a.base
	}
	for i := 0; i < len(args); i += 2 {
		to, ok := takes[args[i]]
		switch {
		case !ok:
			return a, "unknown argument: " + base.ShownName(args[i])
		case i+1 == len(args) || args[i+1] == "":
			return a, args[i] + " needs a value"
		case *to != "":
			return a, args[i] + " is given twice"
		}
		*to = args[i+1]
	}
	switch {
	case unmerge && (a.settings == "" || a.template == ""):
		return a, "--settings and --template are both needed"
	case (a.template == "") == (a.theirs == ""):
		if !unmerge {
			return a, "one of --template and --theirs is needed, and not both"
		}
	case a.template != "" && (a.dist != "" || a.base != ""):
		return a, "--dist and --base go with --theirs, not with --template"
	case a.theirs != "" && a.prior != "":
		return a, "--prior-template goes with --template; with --theirs give --base"
	}
	return a, ""
}

// settingsRoleLines is the report of the role keys a merge writes, filled ones first.
func settingsRoleLines(m settingsMerged) []string {
	var out []string
	for _, r := range m.Filled {
		out = append(out, fmt.Sprintf("settings-merge: filled %s into %s.%s", strings.Join(r.Keys, ","), settingsRoles,
			base.ShownName(r.Role)))
	}
	for _, r := range m.Replaced {
		out = append(out, fmt.Sprintf("settings-merge: replaced %s in %s.%s (the file held the prior template value)",
			strings.Join(r.Keys, ","), settingsRoles, base.ShownName(r.Role)))
	}
	return out
}

// settingsCheckLines is what `settings check` prints.
func settingsCheckLines(m settingsMerged) []string {
	out := settingsRoleLines(m)
	if m.Retired {
		out = append(out, "enabledPlugins: this project's context-mode enable is retired (context-mode is installed once"+
			" at user scope); every user of this project needs it: claude plugin install "+settingsContextMode+" --scope user")
	}
	v := settingsValues(m, "")
	declared := v["declared"]
	if declared == "" {
		declared = "<none>"
	}
	out = append(out,
		fmt.Sprintf("sensor_wired=%t", m.Sensor),
		"declared_model_windows="+declared,
		"model_window_needed="+v["model_window_needed"],
		"suite_admission_probe="+v["probe"])
	if !m.Probe {
		out = append(out,
			"optional: "+settingsProbe+" in .claude/settings.json env names a shell command that exits 0 to admit a suite run and 3 to refuse it;",
			"optional:   with it, suite runs wait their turn instead of starving a loaded box. Leaving it unset changes nothing. The reconcile never writes env.")
	}
	if len(m.Declared) == 0 {
		out = append(out,
			"ask: This project's context sensor has no model window declared.",
			"ask:   It assumes a 200,000-token ceiling for an undeclared model family:",
			"ask:   yellow/red fire early on a larger model and imminent stays off.",
			"ask:   Declare one window per family you run, in .claude/settings.json env,",
			"ask:   e.g. \"AI_DLC_MODEL_OPUS_WINDOW\": \"1m\" -- also FABLE, SONNET, HAIKU",
			"ask:   and OTHER (any id naming no Claude family). The reconcile never",
			"ask:   writes env; add them yourself. Leaving them unset is safe but noisy.")
	}
	return out
}

// settingsMergeLines is what `settings merge` prints once the file stands; check is the command that says more.
func settingsMergeLines(m settingsMerged, check string) []string {
	out := append([]string{"settings.json reconciled (ai-dlc hooks upserted; user config preserved)"}, settingsRoleLines(m)...)
	if len(m.Declared) > 0 {
		return append(out, "  env model windows declared for: "+strings.Join(m.Declared, " ")+" (consumer-owned, untouched)")
	}
	return append(out, "  no env.AI_DLC_MODEL_<FAMILY>_WINDOW declared; the sensor assumes a 200,000-token ceiling until one is"+
		" (see `"+check+"`)")
}

// settingsUnmergeLines is what `settings unmerge` prints for its outcome: a line for each entry that stays, and one that
// says whether this run removed the file.
func settingsUnmergeLines(outcome string, u settingsUnmerged) []string {
	switch outcome {
	case settingsAbsent:
		return []string{"no settings file is there; nothing to un-merge", "removed=no"}
	case settingsRemoved:
		return []string{"settings.json held only what the install wrote; removed", "removed=yes"}
	}
	said := "Un-merged AI/DLC hooks and config from .claude/settings.json (your own entries kept)"
	if outcome == "current" {
		said = "nothing of AI/DLC to take out of .claude/settings.json; it was left as it was"
	}
	out := []string{said}
	for _, k := range u.Kept {
		out = append(out, "kept="+k)
	}
	return append(out, "removed=no")
}

// settingsValues is what a caller of the check or the merge reads. filled and replaced hold a line for each
// role: its name, "=", its keys with commas between.
func settingsValues(m settingsMerged, outcome string) map[string]string {
	word := func(yes bool, is, not string) string {
		if yes {
			return is
		}
		return not
	}
	roles := func(rs []settingsRole) string {
		var out []string
		for _, r := range rs {
			out = append(out, base.ShownName(r.Role)+"="+strings.Join(r.Keys, ","))
		}
		return strings.Join(out, "\n")
	}
	return map[string]string{
		"outcome":             outcome,
		"model_window_needed": word(len(m.Declared) == 0, "yes", "no"),
		"declared":            strings.Join(m.Declared, " "),
		"probe":               word(m.Probe, "declared", "none"),
		"retired":             word(m.Retired, "yes", "no"),
		"filled":              roles(m.Filled),
		"replaced":            roles(m.Replaced),
	}
}

// settingsNext is the check a merge with these arguments points at. It is run from the project's root, so a path
// given from another directory is written whole.
func settingsNext(root, cwd string, args []string) string {
	words := append([]string{}, args...)
	for i := 0; i+1 < len(words); i += 2 {
		if ref := words[i] == "--theirs" || words[i] == "--base"; !ref && cwd != root && words[i+1][0] != '/' {
			words[i+1] = cwd + "/" + words[i+1]
		}
	}
	return NextStep(SettingsCheckVerb, words...)
}
