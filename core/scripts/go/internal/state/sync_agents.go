package state

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"time"

	"ai-dlc/internal/base"
)

// SyncAgentsVerb writes, or with --check compares, the agent definitions rendered from the project's
// settings; with --prefix it prints how a generated definition's marker line starts.
const SyncAgentsVerb = "sync agents"

// The rules sync agents reports under.
const (
	syncAgentsRuleMissing      = "sync-agents-missing"
	syncAgentsRuleNotGenerated = "sync-agents-not-generated"
	syncAgentsRuleDrifted      = "sync-agents-drifted"
	syncAgentsRuleRoleFile     = "sync-agents-role-file"
	syncAgentsRuleDeparted     = "sync-agents-departed"
	syncAgentsRuleUndefined    = "sync-agents-undefined"
	syncAgentsRuleModelKey     = "sync-agents-model-key"
)

const (
	syncAgentsSettings = ".claude/settings.json"
	syncAgentsDir      = ".claude/agents"
	// syncAgentsKeptDir holds the project's own files that a definition was written over. It gets an ignore
	// file, unless the project has one there, so no commit takes them. No agent is read from it.
	syncAgentsKeptDir = ".claude/agents-replaced"
	// syncAgentsKeptLock is held while a run picks free names there and writes to them, so that two runs at one moment
	// cannot pick the same name.
	syncAgentsKeptLock = syncAgentsKeptDir + "/.lock"
	syncAgentsKeptWait = 10 * time.Second
)

func init() {
	base.Register(base.Verb{Name: SyncAgentsVerb, Usage: "[--check] [--role <r>] | --prefix", Run: SyncAgents})
}

// syncRegular reports whether a path leads to a plain file. A path that leads nowhere is false; a path
// that cannot be asked about is an error.
func syncRegular(w base.World, p string) (bool, error) {
	st, err := w.FS.Stat(p)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	return st.IsRegular, nil
}

// syncAgentsArgs reads the arguments. ok is false for anything the verb does not take.
func syncAgentsArgs(args []string) (check, prefix bool, role string, hasRole, ok bool) {
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--check":
			if check {
				return false, false, "", false, false
			}
			check = true
		case "--prefix":
			if prefix {
				return false, false, "", false, false
			}
			prefix = true
		case "--role":
			if hasRole || i+1 >= len(args) {
				return false, false, "", false, false
			}
			i++
			role, hasRole = args[i], true
		default:
			return false, false, "", false, false
		}
	}
	if prefix && (check || hasRole) {
		return false, false, "", false, false
	}
	return check, prefix, role, hasRole, true
}

// syncAgentsRoleFile finds the role file a definition embeds: the installed copy, else the distribution's.
// rel is its path from the root; has is false when the role has neither.
func syncAgentsRoleFile(w base.World, role string) (rel string, data []byte, has bool, err error) {
	for _, dir := range []string{".claude/team-roles/", "core/team-roles/"} {
		rel = dir + role + ".md"
		is, err := syncRegular(w, w.Root+"/"+rel)
		if err != nil {
			return "", nil, false, fmt.Errorf("%s: %v", base.ShownName(rel), err)
		}
		if !is {
			continue
		}
		data, err = w.FS.ReadFile(w.Root + "/" + rel)
		if err != nil {
			return "", nil, false, fmt.Errorf("%s: %v", base.ShownName(rel), err)
		}
		return rel, data, true, nil
	}
	return "", nil, false, nil
}

// syncAgentsOne is one role's definition as a render writes it now, and the role files it came from.
type syncAgentsOne struct {
	role    syncAgentsRole
	files   syncAgentsFiles
	ownRel  string // the role file, from the root; the installed place when there is none
	baseRel string
	want    []byte
}

// SyncAgents is the verb.
func SyncAgents(w base.World, args []string) base.Result {
	check, prefix, only, hasOnly, ok := syncAgentsArgs(args)
	if !ok {
		return base.Usage(w, SyncAgentsVerb)
	}
	if prefix {
		fmt.Fprintln(w.Stdout, SyncAgentsPrefix)
		return base.Result{}
	}
	if hasOnly && !syncAgentsRoleName(only) {
		return base.Refuse(w, "%s: --role needs a role name: a lower-case letter, then lower-case letters and hyphens", SyncAgentsVerb)
	}

	settings := w.Root + "/" + syncAgentsSettings
	st, err := w.FS.Stat(settings)
	if err != nil {
		if _, lerr := w.FS.Lstat(settings); errors.Is(err, fs.ErrNotExist) && errors.Is(lerr, fs.ErrNotExist) {
			fmt.Fprintf(w.Stdout, "%s: %s does not exist, so no roles are pinned here\n", SyncAgentsVerb, syncAgentsSettings)
			return base.Result{Status: "SKIP", Reason: "empty"}
		}
		return base.Refuse(w, "%s: %s cannot be read: %v", SyncAgentsVerb, syncAgentsSettings, err)
	}
	if !st.IsRegular {
		return base.Refuse(w, "%s: %s is not a plain file", SyncAgentsVerb, syncAgentsSettings)
	}
	data, err := w.FS.ReadFile(settings)
	if err != nil {
		return base.Refuse(w, "%s: %s cannot be read: %v", SyncAgentsVerb, syncAgentsSettings, err)
	}
	plan, err := syncAgentsPlanOf(data)
	if errors.Is(err, errSyncAgentsNone) {
		fmt.Fprintf(w.Stdout, "%s: %s declares no aiDlcRoles, so no roles are pinned here\n", SyncAgentsVerb, syncAgentsSettings)
		return base.Result{Status: "SKIP", Reason: "empty"}
	}
	if err != nil {
		return base.Refuse(w, "%s: %s is %v; nothing is rendered from it and nothing is removed", SyncAgentsVerb, syncAgentsSettings, err)
	}

	// Everything is read before anything is written: what cannot be read stops the run with no file changed.
	var ones []syncAgentsOne
	rendered := map[string]bool{}
	noDef := map[string]string{}
	var findings []base.Finding
	var notes []string
	for _, r := range plan.Roles {
		if hasOnly && r.Name != only {
			continue
		}
		if r.Why != "" {
			noDef[r.Name] = r.Why
			if r.Why != syncAgentsWhyName && r.Why != syncAgentsWhyNoModel {
				findings = append(findings, base.Finding{Rule: syncAgentsRuleModelKey, Path: syncAgentsSettings,
					Text: "role " + r.Name + ": " + r.Why + " in aiDlcModels, so it has no definition and its spawns keep the session's effort"})
			}
			continue
		}
		one := syncAgentsOne{role: r, ownRel: ".claude/team-roles/" + r.Name + ".md"}
		rel, own, has, err := syncAgentsRoleFile(w, r.Name)
		if err != nil {
			return base.Refuse(w, "%s: %v", SyncAgentsVerb, err)
		}
		if has {
			one.ownRel = rel
		}
		one.files = syncAgentsFiles{Own: own, HasOwn: has, Base: syncAgentsBaseRole(r.Name, own, has)}
		if b := one.files.Base; b != "" {
			one.baseRel = ".claude/team-roles/" + b + ".md"
			brel, bdata, bhas, err := syncAgentsRoleFile(w, b)
			if err != nil {
				return base.Refuse(w, "%s: %v", SyncAgentsVerb, err)
			}
			if bhas {
				one.baseRel, one.files.BaseData = brel, bdata
			}
			if !syncAgentsBaseHeld(one.files) {
				notes = append(notes, fmt.Sprintf("%s: base role file %s is missing or empty, so the %s definition embeds no copy of it", SyncAgentsVerb, one.baseRel, r.Name))
			}
		}
		one.want = syncAgentsRender(r, one.files)
		rendered[r.Name] = true
		ones = append(ones, one)
	}

	type write struct {
		path string
		data []byte
		to   string // where the system opens the path: a definition that is a link is written where it leads
	}
	var writes []write
	var overwrote []string
	var saves []syncAgentsSave
	current := 0
	for _, one := range ones {
		rel := syncAgentsDir + "/" + one.role.Name + ".md"
		target := w.Root + "/" + rel
		is, err := syncRegular(w, target)
		if err != nil {
			return base.Refuse(w, "%s: %s: %v", SyncAgentsVerb, base.ShownName(rel), err)
		}
		var have []byte
		if is {
			if have, err = w.FS.ReadFile(target); err != nil {
				return base.Refuse(w, "%s: %s: %v", SyncAgentsVerb, base.ShownName(rel), err)
			}
		}
		if !check {
			if !is {
				// Something that is no plain file stands at the name: nothing is written over or into it,
				// and no other definition is written first.
				if st, serr := w.FS.Stat(target); serr == nil && !st.IsRegular {
					return base.Refuse(w, "%s: %s is there and is not a plain file; nothing is written", SyncAgentsVerb, base.ShownName(rel))
				}
			}
			switch {
			case is && bytes.Equal(have, one.want):
				current++
			default:
				if is && !SyncAgentsGenerated(have) {
					overwrote = append(overwrote, one.role.Name)
					mode := uint32(0o600)
					if st, serr := w.FS.Stat(target); serr == nil {
						mode = st.Mode & 0o777
					}
					saves = append(saves, syncAgentsSave{one.role.Name, have, mode})
				}
				to := target
				if _, lerr := w.FS.Lstat(target); lerr == nil {
					// Resolved before anything is written: a link that leads nowhere a file can be made stops the run here.
					if to, err = base.PhysicalPath(w.FS, w.Cwd, target); err != nil {
						return base.Refuse(w, "%s: %s cannot be written where it leads (%v); nothing is written", SyncAgentsVerb, base.ShownName(rel), err)
					}
				}
				writes = append(writes, write{target, one.want, to})
			}
			continue
		}
		switch {
		case !is:
			findings = append(findings, base.Finding{Rule: syncAgentsRuleMissing, Path: rel,
				Text: "no definition file for pinned role " + one.role.Name})
		case !SyncAgentsGenerated(have):
			findings = append(findings, base.Finding{Rule: syncAgentsRuleNotGenerated, Path: rel,
				Text: "not a generated definition; a render keeps a copy of it in " + syncAgentsKeptDir + " and overwrites it (to keep it in use, move it to a name that is no pinned role first)"})
		default:
			d := syncAgentsCompare(one.role.Name, one.want, have, one.files)
			if d.Current {
				current++
				continue
			}
			if d.OwnFile {
				findings = append(findings, base.Finding{Rule: syncAgentsRuleRoleFile, Path: rel,
					Text: "embeds a copy of " + one.ownRel + " that is not that file now (the role file was changed, added or removed, or the copy was edited by hand); keep the role-file edit and render again"})
			}
			if d.BaseFile {
				findings = append(findings, base.Finding{Rule: syncAgentsRuleRoleFile, Path: rel,
					Text: "embeds a copy of " + one.baseRel + " that is not that file now (the role file was changed, added or removed, or the copy was edited by hand); keep the role-file edit and render again"})
			}
			if d.Drifted {
				findings = append(findings, base.Finding{Rule: syncAgentsRuleDrifted, Path: rel,
					Text: "differs from what aiDlcRoles." + one.role.Name + " renders (a settings change or a hand edit)"})
			}
		}
	}

	// A generated definition whose role renders none now: the role left aiDlcRoles, or is still declared
	// and has no definition. A file with no marker line is somebody's own and is never looked at further.
	var remove, departed, undefined []string
	if !hasOnly {
		names, err := w.FS.ReadDir(w.Root + "/" + syncAgentsDir)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return base.Refuse(w, "%s: %s: %v", SyncAgentsVerb, syncAgentsDir, err)
		}
		listed := map[string]bool{} // the names as the directory holds them
		for _, n := range names {
			listed[n] = true
		}
		for _, n := range names {
			role, isMd := strings.CutSuffix(n, ".md")
			if !isMd || strings.HasPrefix(n, ".") || rendered[role] {
				continue
			}
			// On a volume that takes two letter cases as one name, a file listed under the role's name in another
			// letter case, with no file listed under the exact name, is that role's own definition: neither reported nor removed.
			mine := false
			for _, one := range ones {
				if same, serr := w.FS.SameFile(w.Root+"/"+syncAgentsDir+"/"+n, w.Root+"/"+syncAgentsDir+"/"+one.role.Name+".md"); serr == nil && same && syncPathsLower(role) == one.role.Name && !listed[one.role.Name+".md"] {
					mine = true
				}
			}
			if mine {
				continue
			}
			rel := syncAgentsDir + "/" + n
			is, err := syncRegular(w, w.Root+"/"+rel)
			if err != nil {
				return base.Refuse(w, "%s: %s: %v", SyncAgentsVerb, base.ShownName(rel), err)
			}
			if !is {
				continue
			}
			have, err := w.FS.ReadFile(w.Root + "/" + rel)
			if err != nil {
				return base.Refuse(w, "%s: %s: %v", SyncAgentsVerb, base.ShownName(rel), err)
			}
			if !SyncAgentsGenerated(have) {
				continue
			}
			if why, declared := noDef[role]; declared {
				undefined = append(undefined, role+"("+why+")")
				if check {
					findings = append(findings, base.Finding{Rule: syncAgentsRuleUndefined, Path: rel,
						Text: "a generated definition for a role still declared in aiDlcRoles that renders none (" + why + ")"})
				}
			} else {
				departed = append(departed, role)
				if check {
					findings = append(findings, base.Finding{Rule: syncAgentsRuleDeparted, Path: rel,
						Text: "a generated definition for a role no longer in aiDlcRoles"})
				}
			}
			remove = append(remove, w.Root+"/"+rel)
		}
	}
	if hasOnly && !rendered[only] {
		findings = append(findings, base.Finding{Rule: syncAgentsRuleUndefined, Path: syncAgentsDir + "/" + only + ".md",
			Text: "role " + only + " has no rendered definition (not in aiDlcRoles, no model, or a model key that does not resolve)"})
	}

	for _, n := range notes {
		fmt.Fprintln(w.Stderr, base.ShownName(n))
	}
	say := func(what string, list []string) {
		if len(list) > 0 {
			fmt.Fprintf(w.Stderr, "%s: %s: %s\n", SyncAgentsVerb, what, base.ShownName(strings.Join(list, " ")))
		}
	}
	if !hasOnly {
		say("aiDlcRoles key(s) outside the role-name grammar, skipped", plan.BadNames)
	}
	say("invalid effort level(s), left out of the rendered definition (valid: low medium high xhigh max)", syncAgentsOnly(plan.BadEffort, only, hasOnly))
	say("invalid omitClaudeMd value(s), left out of the rendered definition (valid: true false)", syncAgentsOnly(plan.BadOmit, only, hasOnly))
	say("invalid disallowedTools value(s), left out of the rendered definition (valid: a JSON string of tool names joined by ', ')", syncAgentsOnly(plan.BadTools, only, hasOnly))

	noModel := 0
	for _, why := range noDef {
		if why == syncAgentsWhyNoModel {
			noModel++
		}
	}
	if !hasOnly {
		// A key that pins a model under a name no role can have is never in step: a check and a write both say so.
		for _, n := range plan.BadPinned {
			findings = append(findings, base.Finding{Rule: syncAgentsRuleUndefined, Path: syncAgentsSettings,
				Text: "aiDlcRoles key " + n + " pins a model and is outside the role-name grammar (a lower-case ASCII letter, then lower-case ASCII letters or hyphens), so no definition can stand for it; rename or remove it"})
		}
	}
	if check {
		if len(findings) > 0 {
			return base.Result{Exit: 1, Findings: findings}
		}
		fmt.Fprintf(w.Stdout, "%s: %d definition(s) current, %d role(s) with no model left undefined\n", SyncAgentsVerb, current, noModel)
		return base.Result{}
	}

	// Every copy is made before the first definition is written: with one that cannot be made, nothing is overwritten.
	if err := syncAgentsKeep(w, saves); err != nil {
		return base.Refuse(w, "%s: a file of the project's own could not be kept (%v); no definition is written", SyncAgentsVerb, err)
	}
	if len(writes) > 0 {
		if err := w.FS.Mkdir(w.Root+"/"+syncAgentsDir, 0o755); err != nil {
			return base.Refuse(w, "%s: cannot make %s: %v", SyncAgentsVerb, syncAgentsDir, err)
		}
	}
	for _, wr := range writes {
		if err := w.FS.WriteFile(wr.to, wr.data, 0o644); err != nil {
			return base.Refuse(w, "%s: cannot write %s: %v", SyncAgentsVerb, base.ShownName(strings.TrimPrefix(wr.path, w.Root+"/")), err)
		}
	}
	for _, p := range remove {
		if err := w.FS.Remove(p); err != nil {
			return base.Refuse(w, "%s: cannot remove %s: %v", SyncAgentsVerb, base.ShownName(strings.TrimPrefix(p, w.Root+"/")), err)
		}
	}
	fmt.Fprintf(w.Stdout, "%s: %d definition(s) written, %d already current, %d role(s) with no model left undefined\n", SyncAgentsVerb, len(writes), current, noModel)
	tell := func(what string, list []string) {
		if len(list) > 0 {
			fmt.Fprintf(w.Stdout, "  %s: %s\n", what, base.ShownName(strings.Join(list, " ")))
		}
	}
	tell("overwrote file(s) at a pinned role's name that were not generated definitions", overwrote)
	tell("removed generated definition(s) for role(s) still declared in aiDlcRoles that render no definition", undefined)
	tell("removed generated definition(s) for role(s) no longer in aiDlcRoles", departed)
	if len(findings) > 0 {
		return base.Result{Exit: 1, Findings: findings}
	}
	return base.Result{}
}

// syncAgentsSave is a file of the project's own that a definition is about to be written over.
type syncAgentsSave struct {
	role string
	data []byte
	mode uint32
}

// syncAgentsKeep copies each file into syncAgentsKeptDir and prints where. An earlier copy is never written over: a
// role's second copy is <role>.2.md, and so on. A role name holds no dot, so no two roles share a name there.
func syncAgentsKeep(w base.World, saves []syncAgentsSave) error {
	if len(saves) == 0 {
		return nil
	}
	dir := w.Root + "/" + syncAgentsKeptDir
	if err := w.FS.Mkdir(dir, 0o755); err != nil {
		return fmt.Errorf("%s: %v", syncAgentsKeptDir, err)
	}
	unlock, err := w.Lock(base.LockSpec{Dir: w.Root + "/" + syncAgentsKeptLock, Wait: syncAgentsKeptWait})
	if err != nil {
		return fmt.Errorf("%s: %v", syncAgentsKeptLock, err)
	}
	defer unlock()
	free := func(p string) (bool, error) {
		_, err := w.FS.Lstat(p)
		if errors.Is(err, fs.ErrNotExist) {
			return true, nil
		}
		return false, err
	}
	ignore := dir + "/.gitignore"
	switch is, err := free(ignore); {
	case err != nil:
		return fmt.Errorf("%s/.gitignore: %v", syncAgentsKeptDir, err)
	case is:
		if err := w.FS.WriteFile(ignore, []byte("*\n"), 0o644); err != nil {
			return fmt.Errorf("%s/.gitignore: %v", syncAgentsKeptDir, err)
		}
	}
	for _, s := range saves {
		name := s.role + ".md"
		for n := 2; ; n++ {
			is, err := free(dir + "/" + name)
			if err != nil {
				return fmt.Errorf("%s/%s: %v", syncAgentsKeptDir, name, err)
			}
			if is {
				break
			}
			name = fmt.Sprintf("%s.%d.md", s.role, n)
		}
		if err := w.FS.WriteFile(dir+"/"+name, s.data, s.mode); err != nil {
			return fmt.Errorf("%s/%s: %v", syncAgentsKeptDir, name, err)
		}
		fmt.Fprintf(w.Stdout, "%s: kept your own %s/%s.md as %s/%s\n", SyncAgentsVerb, syncAgentsDir, s.role, syncAgentsKeptDir, name)
	}
	return nil
}

// syncAgentsOnly keeps the "<role>(<value>)" entries of the one role a run is limited to.
func syncAgentsOnly(list []string, only string, hasOnly bool) []string {
	if !hasOnly {
		return list
	}
	var out []string
	for _, e := range list {
		if strings.HasPrefix(e, only+"(") {
			out = append(out, e)
		}
	}
	return out
}
