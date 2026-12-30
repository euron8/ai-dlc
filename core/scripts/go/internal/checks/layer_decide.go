package checks

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// layerDoc is a file that was read. Path is from the project's root.
type layerDoc struct{ Path, Text string }

// layerMaybe is a file that may not be there. Lost: it could not be read, so nothing is said of it.
type layerMaybe struct {
	Path, Text  string
	There, Lost bool
}

// What git can say of a project's history.
const (
	layerGitOK = iota
	layerGitNone
	layerGitShallow
)

// layerInput is everything the rule judges. An entry or a rule file that could not be read is not in it: the caller
// names it and refuses, and Unread withholds what would rest on it.
type layerInput struct {
	Contract, Manifest    layerMaybe
	Clauses               []LayerClause     // of the contract
	Top                   map[string]string // its own values
	Overrides, Extensions []layerDoc
	Core, Roles           []layerDoc            // the skill file and the steps; the team roles
	Targets               map[string]layerMaybe // by the name an entry gives it
	Hooks                 map[string]string     // text by file name
	Crosswalk, OldRows    layerMaybe            // the declared file; the place the rows used to be in
	Machinery             layerMaybe
	Exists, Tracked       map[string]bool // paths the entries and the inventory name
	Git                   int
	History               map[string]string // every line an extension ever had, by path; only tracked ones
	Commits               map[string]string // an override's base_sha that is a commit here, and its subject
	Roots                 []string          // where artifacts live
	Stories, Slot         string            // the declared stories directory, and what in it stands for the sprint
	Refs                  bool              // list the undecided citations
	Unread                bool              // something could not be read
}

// layerWarn is a finding that does not fail the run.
type layerWarn struct {
	Code, Path, Text string
	Line             int
}

type layerAnswer struct {
	Errors                      []base.Finding
	Warns                       []layerWarn
	Notes                       []string // what was not judged, and the undecided citations
	Entries, Behind, Undeclared int
	Undecided                   int
	Unclaimed                   []string // reported codes no clause of the contract has
}

func (a *layerAnswer) err(code, path, format string, v ...any) {
	a.Errors = append(a.Errors, base.Finding{Rule: code, Path: path, Text: checksLine(format, v...)})
}

func (a *layerAnswer) warn(code, path, format string, v ...any) {
	a.Warns = append(a.Warns, layerWarn{Code: code, Path: path, Text: checksLine(format, v...)})
}

func (a *layerAnswer) note(format string, v ...any) {
	a.Notes = append(a.Notes, checksLine(format, v...))
}

// layerFirst is the first word of a value.
func layerFirst(s string) string {
	return append(base.FieldsBlank(s), "")[0]
}

func layerDecide(in layerInput) layerAnswer {
	var a layerAnswer
	a.receipts(in)
	for _, f := range in.Overrides {
		a.override(in, f)
	}
	if in.Git != layerGitOK && len(in.Overrides) > 0 {
		a.note("NOT JUDGED: E2, whether a base_sha is a commit of this project: there is no whole git history here")
	}
	rows := a.crosswalk(in)
	a.machinery(in)
	a.extensions(in, rows)
	if in.Unread {
		a.note("NOT JUDGED: retired ids (E16) and what the rules and the entries refer to (W3, W7, W9, W11, W12), because something could not be read")
	} else {
		a.references(in, rows)
	}

	if in.Contract.There {
		var codes, fired []string
		for _, c := range in.Clauses {
			codes = append(codes, c.Code)
		}
		for _, f := range a.Errors {
			fired = append(fired, f.Rule)
		}
		for _, f := range a.Warns {
			fired = append(fired, f.Code)
		}
		a.Unclaimed = slices.DeleteFunc(layerSet(fired), func(c string) bool { return slices.Contains(codes, c) })
	}
	return a
}

// receipts judges the contract, and the version of it each entry says it was brought to.
func (a *layerAnswer) receipts(in layerInput) {
	c := in.Contract
	if c.Lost {
		return
	}
	if !c.There {
		a.err("E17", c.Path, "the layer contract is not there. It ships with the skill, so this install is broken or partial; no entry's conforms_to was judged. Run the update skill, or restore the file.")
		return
	}
	version := layerVersion(in.Top["contract_version"])
	if version == 0 {
		a.err("E17", c.Path, "no usable contract_version (it reads '%s'). Every receipt is compared with it, so none was judged.", in.Top["contract_version"])
		return
	}
	least := version
	var behind []string
	for _, f := range slices.Concat(in.Extensions, in.Overrides) {
		a.Entries++
		word := layerField(f.Text, "conforms_to")
		switch n := layerVersion(word); {
		case manifestTrim(word) == "":
			a.Undeclared++
			a.err("E17", f.Path, "no conforms_to: in its frontmatter, so nobody can say which clauses it was ever read against. Write conforms_to: %d once it holds every clause, or the lower version it was last brought to.", version)
		case n == 0:
			a.err("E17", f.Path, "conforms_to '%s' is not a positive whole number. It names a contract version.", word)
		case n > version:
			a.err("E17", f.Path, "conforms_to %d is a contract version that does not exist; the contract is at %d.", n, version)
		case n < version:
			behind = append(behind, fmt.Sprintf("%s@%d", f.Path, n))
			least = min(least, n)
		}
	}
	if a.Behind = len(behind); a.Behind == 0 {
		return
	}
	var owed []string
	for _, c := range in.Clauses {
		if c.Since > least {
			owed = append(owed, c.ID)
		}
	}
	a.warn("W6", c.Path, "%d of %d entries are behind contract version %d: %s. The clauses that came after the lowest of them, %d, are what they still have to be read against: %s. That number exempts an entry from none of them: each is judged by the check that enforces it, this one or another.",
		a.Behind, a.Entries, version, strings.Join(behind, " "), least, strings.Join(owed, " "))
}

var layerSha = regexp.MustCompile(`^[0-9a-f]{7,40}$`)

const layerNeverCloses = "its frontmatter opens with '---' and never closes, so its headings are read as part of the frontmatter and not as sections."

func (a *layerAnswer) override(in layerInput, f layerDoc) {
	if layerOpen(f.Text) {
		a.err("E1", f.Path, layerNeverCloses)
	}
	shadows, sha := layerField(f.Text, "shadows"), layerField(f.Text, "base_sha")
	if manifestTrim(shadows) == "" {
		a.err("E1", f.Path, "no shadows: in its frontmatter.")
	}
	subject, ours := in.Commits[sha]
	switch {
	case manifestTrim(sha) == "":
		a.err("E1", f.Path, "no base_sha: in its frontmatter, so a change of the core text it replaces cannot be seen.")
	case !layerSha.MatchString(sha):
		a.err("E1", f.Path, "base_sha '%s' is not 7 to 40 small hex digits.", sha)
	case ours:
		a.err("E2", f.Path, "base_sha '%s' is a commit of this project (\"%s\"). It has to be the distribution's commit of the core text when the override was written; with this one a change of that text is never seen.", sha, subject)
	}
	if manifestTrim(layerField(f.Text, "reason")) == "" {
		a.err("E8", f.Path, "no reason: in its frontmatter. It is the only record of why the project differs from core here.")
	}
	parts := LayerShadowParts(shadows)
	if len(parts) == 0 && manifestTrim(shadows) != "" {
		a.err("E3", f.Path, "shadows: '%s' names nothing.", shadows)
	}
	for _, p := range parts {
		if p.File == "" {
			a.err("E3", f.Path, "shadows part '#%s' names no file and no part before it does, so it replaces nothing.", p.Anchor)
			continue
		}
		if !p.fileNamed() {
			a.err("E3", f.Path, "shadows '%s', a name with a tab, a line end or a NUL in it, so it replaces nothing.", p.File)
			continue
		}
		t := in.Targets[p.File]
		if t.Lost {
			continue
		}
		if !t.There {
			a.err("E3", f.Path, "shadows '%s', which is not there (%s).", p.File, t.Path)
			continue
		}
		if p.Anchor == "" {
			continue
		}
		switch arm, real := LayerAnchorArm(p.Anchor, t.Text); arm {
		case LayerArmReverse:
			a.err("E7", f.Path, "shadows anchor '%s' is no heading of %s; it contains the heading '%s', so it would replace that whole section. Write the anchor as '%s', or name the headings below it that you rewrote.", p.Anchor, p.File, real, real)
		case LayerArmNone:
			a.err("E7", f.Path, "shadows anchor '%s' matches no heading of %s, so the override replaces nothing.", p.Anchor, p.File)
		}
	}
}

// crosswalk reads the rows that say what a retired id became.
func (a *layerAnswer) crosswalk(in layerInput) []layerRow {
	if in.Contract.There && in.Crosswalk.Path == "" {
		a.err("E16", in.Contract.Path, "no consumer_crosswalk_file:. The table of retired ids is found by it alone, so it was not read, and E16 and W7 were not judged against it.")
	}
	if old := layerRows(in.OldRows.Text, false); len(old) > 0 {
		var ids []string
		for _, r := range old {
			ids = append(ids, manifestTrim(layerWiden(r.ID)))
		}
		ids = layerSet(ids)
		a.warn("W8", in.OldRows.Path, "%d crosswalk rows are in the place they used to be in: %s. That file is core's and the next pull compares it with core's own, so they read as a change of core. They still count today; move them to %s.",
			len(ids), strings.Join(ids, ", "), layerOr(in.Crosswalk.Path, "the declared crosswalk file"))
	}
	return slices.Concat(layerRows(in.Crosswalk.Text, true), layerRows(in.OldRows.Text, true))
}

func layerOr(s, other string) string {
	if s == "" {
		return other
	}
	return s
}

func layerHasRow(rows []layerRow, ids ...string) bool {
	return slices.ContainsFunc(rows, func(r layerRow) bool { return slices.Contains(ids, r.ID) })
}

// layerInventory is the paths a machinery inventory lists: the lines of its fenced blocks.
func layerInventory(text string) []string {
	var out []string
	in := false
	for _, l := range strings.Split(text, "\n") {
		if strings.HasPrefix(l, "```") {
			in = !in
		} else if l = strings.TrimRight(l, " \t\v\f\r"); in && l != "" {
			out = append(out, l)
		}
	}
	return out
}

func layerHome(manifest string) string { return layerKey(manifest, "consumer_machinery_home") }

func (a *layerAnswer) machinery(in layerInput) {
	home, m := layerHome(in.Manifest.Text), in.Machinery
	switch {
	case in.Manifest.Lost || in.Contract.Lost || m.Lost:
		return
	case in.Manifest.There && manifestTrim(home) == "":
		a.err("E18", in.Manifest.Path, "no consumer_machinery_home:, so where the project's own AI/DLC scripts have to live is unknown and E18 and W10 were not judged.")
		return
	case !in.Manifest.There || in.Contract.There && m.Path == "":
		a.note("NOT JUDGED: E18 and W10, the project's own AI/DLC scripts: %s", map[bool]string{
			true: "the contract declares no consumer_machinery_file:", false: in.Manifest.Path + " is not there"}[in.Manifest.There])
		return
	case !in.Contract.There:
		return // E17 has said that nothing of it was judged
	case !m.There:
		a.warn("W10", m.Path, "the inventory of the project's own AI/DLC scripts is not there. The next pull writes it from core's template; until then nothing says which scripts those are.")
		return
	}
	paths := layerInventory(m.Text)
	if len(paths) == 0 {
		a.warn("W10", m.Path, "it has no inventory. List one path a line inside the fenced block, or the word none.")
	}
	if len(paths) == 1 && paths[0] == "none" {
		return
	}
	for _, p := range paths {
		switch {
		case strings.HasPrefix(p, "#"):
		case !strings.HasPrefix(p, strings.TrimRight(home, "/")+"/") || slices.Contains(strings.Split(p, "/"), ".."):
			a.err("E18", p, "declared in %s as AI/DLC machinery, and not under its home %s. Move the file there and change every reference to it; if it would still have a job with AI/DLC removed, take the line out of the inventory instead.", m.Path, home)
		case !in.Exists[p]:
			a.err("E18", p, "declared in %s as AI/DLC machinery, and not there. Take out the line, or name where the file went.", m.Path)
		case in.Git != layerGitNone && !in.Tracked[strings.TrimRight(p, "/")]:
			a.err("E18", p, "declared in %s as AI/DLC machinery; something is at that path and git tracks no file there, so a fresh clone does not have it. Take out the line, or commit the file.", m.Path)
		}
	}
}

// live is every id a reader of the rendered rules can still find: core's and the extensions' own.
func (a *layerAnswer) live(in layerInput) (anchors, rules []string) {
	take := func(text string) {
		anchors = append(anchors, layerAnchors(text, true)...)
		rules = append(rules, LayerDefinedRules(text)...)
	}
	for _, f := range in.Extensions {
		take(f.Text)
		// An extension's target is kept under its path alone: with words after the path the value names no file, and
		// no id is taken as still there.
		take(in.Targets[layerField(f.Text, "hooks")].Text)
	}
	if !in.Unread && len(in.Extensions) > 0 && len(anchors)+len(rules) == 0 {
		a.err("E16", in.Extensions[0].Path, "neither the %d extensions nor the core files they hook define any id, so every id an entry ever had would read as retired. E16 has no meaning in this run.", len(in.Extensions))
	}
	return layerSet(anchors), layerSet(rules)
}

func (a *layerAnswer) extensions(in layerInput, rows []layerRow) {
	anchors, rules := a.live(in)
	var unread []string
	for _, f := range in.Extensions {
		if !a.extension(in, f) || in.Unread {
			continue
		}
		if in.Git != layerGitOK {
			unread = append(unread, f.Path)
			continue
		}
		past, tracked := in.History[f.Path]
		if !tracked {
			continue // never committed: it has no past
		}
		text, past := layerWiden(f.Text), layerWiden(past)
		for _, s := range []struct {
			what, label     string
			mine, was, live []string
		}{
			{"sections", "", LayerDefinedAnchors(text), LayerDefinedAnchors(past), anchors},
			{"rules", "Rule ", LayerDefinedRules(text), LayerDefinedRules(past), rules},
		} {
			if len(s.mine) > 0 && len(s.was) == 0 {
				unread = append(unread, f.Path+" ("+s.what+")")
				continue
			}
			for _, id := range s.was {
				as := layerOr(s.label, "Check ") + id
				if slices.Contains(s.live, id) || layerHasRow(rows, id, as) {
					continue
				}
				a.err("E16", f.Path, "it used to define '%s%s' and no longer does, and the crosswalk file (%s) has no row for it. What was written while it was live names it for good; add a row with '%s%s', the id it became and its title.",
					s.label, id, layerOr(in.Crosswalk.Path, "not declared"), s.label, id)
			}
		}
	}
	if len(unread) > 0 {
		why := "git tracks it and its history has none of the ids it defines"
		switch in.Git {
		case layerGitNone:
			why = "the project is not in a git work tree"
		case layerGitShallow:
			why = "this is a shallow clone, and an id retired before its first commit cannot be seen"
		}
		a.err("E16", unread[0], "retired ids were not judged for %d: %s, because %s. Run it again in a full clone.", len(unread), strings.Join(unread, ", "), why)
	}
}

var (
	layerGateMark = regexp.MustCompile(`^` + layerWS + `*<!-- GATE_TYPES:`)
	layerGateGood = regexp.MustCompile(`^<!-- GATE_TYPES:` + layerWS + `*[a-z][a-z-]*(?:` + layerWS + `*,` + layerWS + `*[a-z][a-z-]*)*` + layerWS + `*-->` + layerWS + `*$`)
	layerOnly     = regexp.MustCompile(`only[^.\n]{0,60}(?:are|is) valid|is not subject to|are the only valid`)
)

// extension judges one extension. false: it hooks nothing, so nothing more can be said of it.
func (a *layerAnswer) extension(in layerInput, f layerDoc) bool {
	kind, id := layerField(f.Text, "kind"), layerField(f.Text, "id")
	hooks := layerFirst(layerField(f.Text, "hooks"))
	if layerOpen(f.Text) {
		a.err("E4", f.Path, layerNeverCloses)
	}
	if manifestTrim(kind) == "" {
		a.err("E4", f.Path, "no kind: in its frontmatter.")
	}
	if manifestTrim(id) == "" {
		a.err("E4", f.Path, "no id: in its frontmatter.")
	}
	switch push := layerField(f.Text, "push_candidate"); push {
	case "true", "false":
	case "":
		a.err("E9", f.Path, "no push_candidate: in its frontmatter. What is offered to core is read from it, so this entry is never offered and never retired.")
	default:
		a.err("E9", f.Path, "push_candidate '%s' is not true or false.", push)
	}
	if manifestTrim(hooks) == "" {
		a.err("E4", f.Path, "no hooks: in its frontmatter.")
		return false
	}
	core := in.Targets[hooks]
	if core.Lost {
		return false
	}
	if !core.There {
		a.err("E5", f.Path, "hooks '%s', which is not there (%s).", hooks, core.Path)
		return false
	}
	if manifestTrim(kind) != "" && !slices.Contains(LayerKinds, kind) {
		a.err("E10", f.Path, "kind '%s' is none of: %s. An entry is loaded by its kind, so nothing reads this one.", kind, strings.Join(LayerKinds, ", "))
	}
	a.placement(f, kind, hooks, core.Text)
	a.numbers(f, kind, id, hooks, core.Text)
	if layerOnly.MatchString(base.LowerASCII(f.Text)) {
		a.warn("W2", f.Path, "it says that only something is valid, or that something is not subject to a rule. An extension adds; what restricts core belongs in overrides/ with a base_sha, so that a change of core's text is seen.")
	}
	return true
}

// placement judges where an extension says it belongs in the file it hooks, and which gates load it.
func (a *layerAnswer) placement(f layerDoc, kind, hooks, core string) {
	extends, position := LayerUnquote(layerField(f.Text, "extends")), LayerUnquote(layerField(f.Text, "position"))
	parts := LayerShadowParts(extends)
	switch {
	case extends == "":
	case len(parts) == 0:
		a.err("E11", f.Path, "extends: '%s' names nothing.", extends)
	case len(parts) > 1 && kind == "qualifier":
		a.err("E11", f.Path, "extends: names %d anchors ('%s') and the kind is qualifier, which goes inside one section of core and takes one.", len(parts), extends)
	default:
		for _, p := range parts {
			if p.File != "" && p.File != hooks {
				a.err("E11", f.Path, "extends: names '%s' and hooks: names '%s'. The anchor has to be in the file the entry hooks.", p.File, hooks)
				continue
			}
			if p.Anchor == "" {
				a.err("E11", f.Path, "extends: '%s' has a part with no '#anchor', which says no more than hooks: does.", extends)
				continue
			}
			switch arm, real := LayerAnchorArm(p.Anchor, core); arm {
			case LayerArmReverse:
				a.err("E11", f.Path, "extends: anchor '%s' is no heading of %s; it contains the heading '%s', so it would stand for that whole section. Write the anchor as '%s'.", p.Anchor, hooks, real, real)
			case LayerArmNone:
				a.err("E11", f.Path, "extends: anchor '%s' matches no heading of %s, so a change of the section it adds to is never seen.", p.Anchor, hooks)
			}
		}
	}
	if kind == "qualifier" {
		if extends == "" {
			a.err("E12", f.Path, "kind qualifier needs extends:, the section of core it goes inside.")
		}
		if position == "" {
			a.err("E12", f.Path, "kind qualifier needs position:, whether it goes before or after core's own text.")
		}
	} else if position != "" {
		a.err("E12", f.Path, "position '%s' on kind '%s', which does not go inside a section of core, so nothing reads it.", position, kind)
	}
	if position != "" && position != "append" && position != "prepend" {
		a.err("E13", f.Path, "position '%s' is not append or prepend.", position)
	}
	if gates := LayerUnquote(layerField(f.Text, "gate_types")); gates != "" && kind != "check" {
		a.err("E14", f.Path, "gate_types '%s' on kind '%s'. Only a check is loaded by gate type, so nothing reads it.", gates, kind)
	}
	marks, bad := 0, ""
	for _, l := range strings.Split(f.Text, "\n") {
		if layerGateMark.MatchString(layerWiden(l)) {
			if marks++; bad == "" && !layerGateGood.MatchString(l) {
				bad = l
			}
		}
	}
	if marks > 0 && kind != "check" {
		a.err("E14", f.Path, "a GATE_TYPES marker on kind '%s'. Only a check is loaded by gate type, so nothing reads it.", kind)
	}
	if bad != "" {
		a.err("E14", f.Path, "a GATE_TYPES marker that is not '<!-- GATE_TYPES: type[, type] -->' with types in small letters: %s", bad)
	}
}

// numbers judges the section ids and rule numbers an extension defines against those of the file it hooks.
func (a *layerAnswer) numbers(f layerDoc, kind, id, hooks, core string) {
	mine, theirs := layerFirsts(layerHeads, f.Text), layerFirsts(layerHeads, core)
	myRules, coreRules := layerFirsts(LayerRuleHeads, f.Text), layerFirsts(LayerRuleHeads, core)
	text, core := layerWiden(f.Text), layerWiden(core)
	taken := LayerDefinedAnchors(core)
	for _, n := range LayerDefinedAnchors(text) {
		heads := mine(n)
		if slices.Contains(taken, n) {
			copied, other := false, false
			for _, head := range heads {
				for _, was := range theirs(n) {
					switch {
					case head.Title == "" || was.Title == "" || layerSameTitle(head.Title, was.Title):
						if !copied {
							a.warn("W1", f.Path, "it repeats section '%s.' of core's %s (\"%s\"). A copy does not follow core's changes. If it adds to that section, hook the file without the number; if it restricts it, it belongs in overrides/ with a base_sha.", n, hooks, layerOr(was.Title, n))
						}
						copied = true
					case head.Labelled || other:
					default:
						say := a.warn
						if kind == "check" {
							say = a.err
						}
						say(map[bool]string{true: "E6", false: "W1"}[kind == "check"], f.Path, "'%s.' is \"%s\" here and \"%s\" in core's %s. Both are in the rules a session reads, so a bare \"Check %s\" names two things. Name the catalog in the heading: \"### %s. [ext:%s] ...\".", n, head.Title, was.Title, hooks, n, n, id)
						other = true
					}
				}
			}
		}
		a.band(f, n, layerOr(heads[len(heads)-1].Form, n), hooks, slices.Contains(taken, n), "section id")
	}
	rules := LayerDefinedRules(core)
	for _, n := range LayerDefinedRules(text) {
		copied, other := false, false
		for _, head := range myRules(n) {
			for _, was := range coreRules(n) {
				switch {
				case head.Title == "" || was.Title == "":
				case layerSameTitle(head.Title, was.Title):
					if !copied {
						a.warn("W4", f.Path, "it repeats core's Rule %s (\"%s\") of %s. A copy does not follow core's changes.", n, was.Title, hooks)
					}
					copied = true
				case !head.Labelled && !other:
					a.warn("W4", f.Path, "Rule %s is \"%s\" here and \"%s\" in core's %s, so a bare \"Rule %s\" names two things. Name the catalog in the heading: \"## Rule %s [ext:%s] -- ...\".", n, head.Title, was.Title, hooks, n, n, id)
					other = true
				}
			}
		}
		a.band(f, n, "Rule "+n, hooks, slices.Contains(rules, n), "rule number")
	}
}

// band says that an id is in core's range.
func (a *layerAnswer) band(f layerDoc, id, form, hooks string, taken bool, what string) {
	instead, out := LayerOutOfBand(id)
	if !out {
		return
	}
	state := "Core's %s does not have it today; the release in which it does gives everything already written two meanings."
	if taken {
		state = "Core's %s has it too, so everything already written with it has two meanings, and a label in the heading does not change that."
	}
	a.err("E15", f.Path, "%s '%s' is in core's range. "+state+" A project's own start at %d, or with the letter %s: call it '%s' or the next free one, and add a crosswalk row for '%s'.",
		what, form, hooks, LayerBandFloor, LayerBandAlphaPrefix, strings.Replace(form, id, instead, 1), id)
}

// layerCount is a number for Values.
func layerCount(n int) string { return strconv.Itoa(n) }
