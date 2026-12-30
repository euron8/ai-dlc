package hooks

import (
	"encoding/json"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// WriteCoreSite is one place in a core file that setup fills: the lines a pattern matches, or a block of
// lines from a heading up to the next one.
type WriteCoreSite struct {
	ID, File      string // File as the setup sites write it, from the distribution's root
	Block         bool
	Match         string // not Block: the pattern of the line
	Heading, Next string // Block: how its first line begins, and how the first line after it begins
}

var (
	writeCoreSiteID   = regexp.MustCompile(`^[ \t]*-[ \t]+id:[ \t]*`)
	writeCoreSiteName = regexp.MustCompile(`^[ \t]*[a-z_]+:[ \t]*`)
)

// WriteCoreSites reads the setup sites out of their file.
func WriteCoreSites(text string) []WriteCoreSite {
	var out []WriteCoreSite
	var id, file, heading string
	for _, line := range strings.Split(text, "\n") {
		if at := writeCoreSiteID.FindStringIndex(line); at != nil {
			id, file, heading = writeCoreValue(line[at[1]:]), "", ""
			continue
		}
		value := writeCoreValue(line[len(writeCoreSiteName.FindString(line)):])
		if strings.HasPrefix(line, "    file:") {
			file = value
		}
		if file == "" {
			continue
		}
		switch {
		case strings.HasPrefix(line, "    match:"):
			out = append(out, WriteCoreSite{ID: id, File: file, Match: value})
		case strings.HasPrefix(line, "    heading:"):
			heading = value
		case strings.HasPrefix(line, "    next_heading:"):
			out = append(out, WriteCoreSite{ID: id, File: file, Block: true, Heading: heading, Next: value})
		}
	}
	return out
}

// writeCoreValue is a value without the spaces and tabs after it and without one pair of quotes around it.
func writeCoreValue(s string) string {
	s = strings.TrimRight(s, base.Blanks)
	if len(s) >= 2 && (s[0] == '\'' || s[0] == '"') && s[len(s)-1] == s[0] {
		return s[1 : len(s)-1]
	}
	return s
}

// writeCoreVerdict: Deny says the edit is refused; BadSite names a site whose pattern is not taken (Why).
// Such a site declares no line, so an edit that needs its lines is refused.
type writeCoreVerdict struct {
	Deny         bool
	BadSite, Why string
}

// writeCoreJudge judges an edit of the core file rel. text is the file as it is now, old every text the edit
// replaces.
func writeCoreJudge(sites []WriteCoreSite, rel, text string, readable bool, old []string) writeCoreVerdict {
	key, ok := writeCoreKey(rel)
	if !ok {
		return writeCoreVerdict{Deny: true}
	}
	var mine []WriteCoreSite
	for _, s := range sites {
		if s.File == key {
			mine = append(mine, s)
		}
	}
	if len(mine) == 0 {
		return writeCoreVerdict{Deny: true}
	}
	if !readable {
		return writeCoreVerdict{}
	}
	lines, bad, why := writeCoreRegion(mine, text)
	for _, o := range old {
		for _, line := range strings.Split(o, "\n") {
			if base.TrimBlank(line) != "" && !lines[line] {
				return writeCoreVerdict{Deny: true, BadSite: bad, Why: why}
			}
		}
	}
	return writeCoreVerdict{BadSite: bad, Why: why}
}

// writeCoreKey is how the setup sites name an installed file; ok is false for a file they cannot name.
func writeCoreKey(rel string) (key string, ok bool) {
	for _, top := range []string{"team-roles/", "skills/ai-dlc/"} {
		if rest, under := strings.CutPrefix(rel, ".claude/"+top); under {
			return "core/" + top + rest, true
		}
	}
	return "", false
}

// writeCoreRegion is every line of text that a site declares. A site with an empty pattern or heading
// declares none, and neither does one with a tab in it, nor one whose pattern is not taken: bad is the
// first of those.
func writeCoreRegion(sites []WriteCoreSite, text string) (lines map[string]bool, bad, why string) {
	lines = map[string]bool{}
	all := strings.Split(text, "\n")
	for _, s := range sites {
		if s.Block {
			if s.Heading == "" || s.Next == "" || strings.ContainsAny(s.Heading+s.Next, "\t\\") {
				continue
			}
			in := false
			for _, line := range all {
				if !in && strings.HasPrefix(line, s.Heading) {
					in = true
				} else if in && strings.HasPrefix(line, s.Next) {
					in = false
				}
				if in {
					lines[line] = true
				}
			}
			continue
		}
		re, odd := WriteCoreSitePattern(s.Match)
		if re == nil {
			if bad == "" {
				bad, why = s.ID, odd
			}
			continue
		}
		if s.Match == "" || strings.Contains(s.Match, "\t") || !utf8.ValidString(text) {
			continue
		}
		for _, line := range all {
			if re.Declares(line) {
				lines[line] = true
			}
		}
	}
	for line := range lines {
		if strings.Contains(line, "\x00") {
			delete(lines, line)
		}
	}
	return lines, bad, why
}

// writeCoreOld is every text the call replaces: Edit's one, or one for each of MultiEdit's edits.
func writeCoreOld(p Payload) []string {
	if p.ToolName == "Edit" {
		return []string{writeCoreOldOf(p)}
	}
	raw, _ := writeField(p, "edits")
	var list []json.RawMessage
	if json.Unmarshal(raw, &list) != nil {
		var named map[string]json.RawMessage
		if json.Unmarshal(raw, &named) != nil {
			return nil
		}
		for _, e := range named {
			list = append(list, e)
		}
	}
	var out []string
	for _, e := range list {
		out = append(out, writeCoreOldOf(Payload{ToolInput: e}))
	}
	return out
}

// writeCoreCaptured is a name a call gives, the tool's or the file's, without NUL bytes and without line ends
// after it: with them it would name no tool and no core file, and could still lead to one.
func writeCoreCaptured(name string) string {
	return strings.TrimRight(strings.ReplaceAll(name, "\x00", ""), "\n")
}

// writeCoreBare drops every "/" and "./" a path below the root begins with.
func writeCoreBare(rel string) string {
	for {
		short := strings.TrimPrefix(strings.TrimLeft(rel, "/"), "./")
		if short == rel {
			return rel
		}
		rel = short
	}
}

// writeCoreHomes is where a project keeps what core has no layer for, each ending in "/".
type writeCoreHomes struct{ Scripts, Templates string }

const (
	writeCoreScripts     = "scripts/" + "ai-dlc" + "/"
	writeCoreScriptsHome = "scripts/" + "ai-dlc" + "-local/"
	writeCoreTemplates   = ".claude/skills/ai-dlc/templates"
)

// writeCoreHomesOf reads the two homes from the first of the manifests that declares each.
func writeCoreHomesOf(manifests ...string) writeCoreHomes {
	home := func(name, fallback string) string {
		for _, text := range manifests {
			for _, line := range strings.Split(text, "\n") {
				if v, ok := strings.CutPrefix(line, name+":"); ok {
					if v = strings.TrimRight(strings.Trim(v, " \t\r"), "/"); v != "" {
						return base.ShownName(v + "/")
					}
					break
				}
			}
		}
		return fallback
	}
	return writeCoreHomes{
		Scripts:   home("consumer_machinery_home", writeCoreScriptsHome),
		Templates: home("templates_local_home", writeCoreTemplates+"-local/"),
	}
}

// writeCoreRoute is the refusal for a core file: the reason, which says where the change belongs, and the
// context beside it.
func writeCoreRoute(rel string, homes writeCoreHomes) (reason, ctx string) {
	const guard = "AI/DLC core-layer guard: "
	shown := base.ShownName(rel)
	const clobber = "Do NOT edit it in place; the next /ai-dlc-update overwrites core and clobbers the change. "
	switch {
	case strings.HasPrefix(rel, ".claude/hooks/"):
		return shown + " is an upstream-owned CORE hook (Rule 27 core-manifest). Hooks are machinery, not rulebook — there is NO consumer layer for them: no overrides/ shadow and no extensions/ entry applies to a hook. " + clobber +
				"To change hook behavior, take the change upstream and pull it with /ai-dlc-update (which writes core through the reconcile engine, not the editor). If the behavior you need has no setting, that is a gap to raise upstream, not a reason to edit the file.",
			guard + "the core hooks under .claude/hooks/ are upstream-owned machinery with no consumer layer. Reconciled by /ai-dlc-update, never hand-edited. If a hook must behave differently, contribute the change upstream; there is no overrides/ or extensions/ entry for a hook."
	case strings.HasPrefix(rel, writeCoreScripts):
		return shown + " is an upstream-owned CORE validator (Rule 27 core-manifest). Scripts are machinery, not rulebook — there is NO consumer layer for them: no overrides/ shadow and no extensions/ entry applies to a validator. " + clobber +
				"An edited validator is also a weakened gate: every check that cites it is only as good as the copy on disk. To change its behavior, take the change upstream and pull it with /ai-dlc-update; if a setting you need does not exist, say so upstream and it gets added. If this is YOUR script rather than ours, it is in the wrong directory — " +
				writeCoreScripts + " is core-owned in its entirety, so this deny stands whether or not the distribution ships a file by that name; consumer-authored pipeline tooling goes in " + homes.Scripts + ", which core never reads, never writes and never overwrites.",
			guard + "everything under " + writeCoreScripts + " is upstream-owned with no consumer layer. Reconciled by /ai-dlc-update, never hand-edited — an edited enforcer silently changes what every gate citing it actually checks. Contribute the change upstream. Consumer-authored ai-dlc tooling belongs in " + homes.Scripts + "."
	case strings.HasPrefix(rel, writeCoreTemplates+"/"):
		return shown + " is an upstream-owned CORE template (Rule 27 core-manifest, glob `templates/*.md`). A template is an artifact SHAPE, not rulebook and not machinery — there is NO consumer layer for one: no overrides/ entry shadows a template and no extensions/ entry adds one. " + clobber +
				"If the SHAPE is wrong, that is an upstream change — take it upstream and pull it with /ai-dlc-update. If this is YOUR template rather than ours, it is in the wrong directory: `templates/*.md` is core-owned as a glob, so this deny stands whether or not the distribution ships a file by that name — and a consumer-authored file here is worse than clobbered, because the rule-file audit will report it as a [core] finding whose only sanctioned disposition is a push candidate against a file upstream does not have. Consumer-authored templates go in `" +
				homes.Templates + "` (`templates_local_home:` in core-manifest.md), which core never reads, never writes and never overwrites.",
			guard + writeCoreTemplates + "/*.md is core-owned as a GLOB, so the deny stands whether or not upstream ships this name. A template has no overrides/ or extensions/ grain — it is an artifact shape, so the generic layer-routing advice does not apply. Consumer templates belong in " + homes.Templates + "."
	case strings.HasPrefix(rel, "tests/fixtures/"):
		return shown + " is an upstream-owned CORE fixture (Rule 27 core-manifest). A fixture is TEST DATA — not rulebook, not machinery — and NO consumer layer applies: there is no overrides/ shadow for a seed and no extensions/ entry for an assertion. " + clobber +
				"Worse, a fixture's CONTENT is the input its own assertions read — the stub markers, the anchor counts, the malformed stanzas are the payload, not untidiness — so an edit that looks like a cleanup can VACATE the fixture, leaving it passing while it proves nothing, and nothing downstream can tell a vacated fixture from a working one. If the fixture is wrong, or its assertion is too strict, that is an UPSTREAM defect: take it upstream and pull it with /ai-dlc-update. If this is YOUR test rather than ours, it is in the wrong directory — this fixture directory is core-owned; a consumer's own fixtures go in tests/fixtures/<your-own-name>/, which core never reads, never writes and never overwrites, and which the pre-push suite drives exactly the same way.",
			guard + "tests/fixtures/<core-name>/ is upstream test data with no consumer layer — no overrides/ and no extensions/, so the generic layer-routing advice does not apply. Reconciled by /ai-dlc-update, never hand-edited: a fixture's markers and counts ARE its assertion's input, so editing one can leave it green while it tests nothing. A consumer's own fixtures live in tests/fixtures/<their-own-name>/ and the pre-push suite drives those too. If the core fixture itself is wrong, fix it upstream."
	}
	return shown + " is an upstream-owned CORE file (Rule 27 core-manifest); a layered consumer MUST NOT edit it in place — an in-place edit is exactly what makes the next /ai-dlc-update clobber your change or raise a false BOTH-CHANGED conflict. Route it to the layer instead: a change to an EXISTING core rule/check -> an overrides/ entry that shadows it (see .claude/skills/ai-dlc/rule-authoring.md); a NET-NEW consumer rule/check/step -> an additive extensions/ entry (see .claude/skills/ai-dlc/extensions/README.md). To pull an UPSTREAM core change, run /ai-dlc-update — it writes core through the reconcile engine, not the editor, so core stays byte-reconcilable with upstream.",
		guard + "core files are upstream-owned and reconciled by /ai-dlc-update, never hand-edited. Put the change in overrides/ (shadow a core rule) or extensions/ (additive). The retro-gate core-layer-immutability check is the backstop; this hook is the primary. Editing a declared /ai-dlc-setup config region (the ## Ownership block of the dev and qa roles, a deploy/smoke command) is allowed — this deny means the edit fell outside every such region."
}

// writeCoreUntold is the refusal for a project whose core manifest is there and does not say what is core
// (why): the file may be core, and it cannot be told that it is not.
func writeCoreUntold(rel, why string) (reason, ctx string) {
	return "AI/DLC core-layer guard: it cannot be told whether " + base.ShownName(rel) + " is an upstream-owned CORE file, because the core manifest of this project does not read (" + writeWhy(why) + "). " +
			"No Edit, Write or MultiEdit of a file of this project is let through while that is so: an in-place edit of a core file is what makes the next /ai-dlc-update clobber the change. " +
			"Run /ai-dlc-update to put the manifest back (it writes core through the reconcile engine, not the editor), then repeat this edit.",
		"AI/DLC core-layer guard: the core manifest of this project is there and does not say which files are core, so this guard refuses every Edit, Write and MultiEdit inside the project until it does. " +
			"The manifest is itself a core file, reconciled by /ai-dlc-update and never hand-edited."
}

// writeCoreBadSite tells the operator of a setup site whose pattern is not taken, for the core file rel.
func writeCoreBadSite(v writeCoreVerdict, rel string) string {
	return "AI/DLC core guard: the pattern of setup site " + base.ShownName(v.BadSite) + " in " + writeCoreSetup +
		" is not taken (" + writeWhy(v.Why) + "), so that site declares no line of " + base.ShownName(rel) + "."
}

// writeCoreLists is every file the core set can rest on when it was read from the manifest used: that one, the
// manifest that is asked first, and the fixture list that stands beside a setup-sites file.
func writeCoreLists(used string) []string {
	lists := []string{writeCoreManifest, used}
	if skill, ok := strings.CutSuffix(used, "/reconcile/setup-sites.md"); ok {
		lists = append(lists, skill+"/fixture-manifest.md")
	}
	return lists
}

// writeCorePlain says whether a manifest is text every reader reads alike.
func writeCorePlain(text string) bool {
	return strings.IndexByte(text, 0) < 0 && utf8.ValidString(text)
}

// writeCoreUnread is the refusal for a call the guard could not judge, because something the answer rests on
// could not be read (why).
func writeCoreUnread(target, why string) (reason, ctx string) {
	return "AI/DLC core-layer guard: it cannot be told whether this edit of " + base.ShownName(target) + " changes an upstream-owned CORE file (" + writeWhy(why) + "). " +
			"An edit that cannot be judged is refused. Make what is named there readable, then repeat this edit.",
		"AI/DLC core-layer guard: something this guard reads before it answers could not be read, so it refused the call without judging the file. " +
			"That says nothing about whether the file is core."
}

// writeCoreOldOf is the text one edit replaces. Only a string is text: a list, an object, a number or a true
// is given as a line no region holds, so the edit is refused. A null and a false replace nothing.
func writeCoreOldOf(p Payload) string {
	raw, _ := writeField(p, "old_string")
	t := strings.TrimLeft(string(raw), " \t\r\n")
	if t == "" || t[0] == 0x22 || strings.HasPrefix(t, "null") || strings.HasPrefix(t, "false") {
		return writeText(raw)
	}
	return "\x00"
}

// WriteCoreSitePattern is a setup site pattern as the guard takes it, or why it is not taken. A backslash
// before a mark is dropped and the mark read as the pattern's own; a backslash-s is the letter s. Not taken:
// a backslash before another letter or digit, before a second backslash or at the end; a group that begins
// with a question mark or is empty; an empty alternative; a brace; a bracket; a caret that is not the
// pattern's first character; a dollar that is not its last; a repeat mark right after the caret; and what
// Go's regexp does not compile. A pattern that is not taken declares no line.
func WriteCoreSitePattern(match string) (re *WriteCorePattern, why string) {
	var b strings.Builder
	for i := 0; i < len(match); i++ {
		c := match[i]
		if c != 0x5c {
			b.WriteByte(c)
			continue
		}
		if i+1 == len(match) {
			return nil, "a backslash at the end"
		}
		i++
		c = match[i]
		switch {
		case c == 0x73:
		case c == 0x5c:
			return nil, "a doubled backslash"
		case c >= 0x30 && c <= 0x39 || c >= 0x41 && c <= 0x5a || c >= 0x61 && c <= 0x7a:
			return nil, "a backslash before " + string(c)
		}
		b.WriteByte(c)
	}
	plain := b.String()
	for _, odd := range [][2]string{
		{"(?", "a group that begins with a question mark"}, {"()", "an empty group"},
		{"||", "an empty alternative"}, {"(|", "an empty alternative"}, {"|)", "an empty alternative"},
		{"{", "a brace"}, {"}", "a brace"}, {"[", "a bracket"}, {"]", "a bracket"},
	} {
		if strings.Contains(plain, odd[0]) {
			return nil, odd[1]
		}
	}
	if strings.HasPrefix(plain, "|") || strings.HasSuffix(plain, "|") {
		return nil, "an empty alternative"
	}
	for i := 1; i < len(plain); i++ {
		if (plain[i] == 0x2a || plain[i] == 0x2b || plain[i] == 0x3f) && plain[i-1] == 0x5e {
			return nil, "a repeat mark after the caret"
		}
		if plain[i] == 0x5e {
			return nil, "a caret past the start"
		}
		if plain[i-1] == 0x24 {
			return nil, "a dollar before the end"
		}
	}
	whole, err := regexp.Compile(plain)
	if err != nil {
		return nil, err.Error()
	}
	bytes, err := regexp.Compile(writeCoreByteText(plain))
	if err != nil {
		return nil, err.Error()
	}
	return &WriteCorePattern{whole: whole, bytes: bytes}, ""
}

// WriteCorePattern is a setup site pattern that is taken. It declares a line that it matches both with a
// character counted as one and with each byte counted as one.
type WriteCorePattern struct{ whole, bytes *regexp.Regexp }

// Declares says whether the pattern declares line.
func (p *WriteCorePattern) Declares(line string) bool {
	return p.whole.MatchString(line) && p.bytes.MatchString(writeCoreByteText(line))
}

// writeCoreByteText is s with each byte as one character.
func writeCoreByteText(s string) string {
	r := make([]rune, len(s))
	for i := 0; i < len(s); i++ {
		r[i] = rune(s[i])
	}
	return string(r)
}
