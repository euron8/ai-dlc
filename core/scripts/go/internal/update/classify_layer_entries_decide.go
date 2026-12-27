package update

import (
	"bytes"
	"fmt"
	"slices"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
)

// classifyLayerNames is a list as a row prints it.
func classifyLayerNames(names []string) string {
	var out []string
	for _, n := range names {
		out = append(out, base.ShownName(n))
	}
	return strings.Join(out, ", ")
}

func classifyLayerPart(p checks.LayerPart) string { return p.File + "#" + p.Anchor }

// classifyLayerKey is what two spellings of one shadowed place have in common.
func classifyLayerKey(p checks.LayerPart) string {
	return checks.LayerNorm(p.File) + "#" + sectNorm(p.Anchor)
}

// override judges one override against the core text it replaces, from its own base_sha.
func (j *classifyLayerJudge) override(e classifyLayerEntry) {
	in := j.in
	shadows, sha := checks.LayerField(e.Text, "shadows"), checks.LayerField(e.Text, "base_sha")
	target := classifyLayerTarget(shadows)
	say := func(status, format string, a ...any) {
		j.emit(e, ClassifyLayer{Status: status, Target: target, Detail: fmt.Sprintf(format, a...)})
	}
	if target == "" {
		target = "?"
		say(classifyLayerUnresolved, "its shadows: names no core file")
		return
	}
	from := in.Bases[sha]
	switch {
	case sha == "":
		say(classifyLayerBaseUnresolved, "it has no base_sha, so no change of core can be told from it")
		return
	case from.Project:
		say(classifyLayerBaseProject, "base_sha %s is a commit of this project (%s); it has to be one of the release", base.ShownName(sha), base.ShownName(from.Subject))
		return
	case from.Release == "":
		text := "base_sha " + base.ShownName(sha) + " names no commit of the release"
		if from.Unasked == "" {
			text += " and none of this project"
		} else {
			text += "; whether it is one of this project could not be asked (" + from.Unasked + ")"
		}
		say(classifyLayerBaseUnresolved, "%s", text)
		return
	}
	parts := classifyLayerParts(shadows)
	j.superseded(e, target, from.Release, parts)
	if !in.at(in.Theirs, target).There {
		say(classifyLayerUnresolved, "%s is not in the release at theirs", base.ShownName(target))
		return
	}

	body := classifyLayerBody(e.Text)
	ticks := classifyLayerTicks(body)
	worst := classifyLayerOverrideOK
	var whole, drifted, unproven, unresolved, delegated, stubs, loose []string
	for _, p := range parts {
		id := "#" + p.Anchor
		if p.File != target {
			id = classifyLayerPart(p)
		}
		core := in.at(in.Theirs, p.File)
		if !core.There {
			worst = classifyLayerWorst(worst, classifyLayerUnresolved)
			unresolved = append(unresolved, classifyLayerPart(p)+" (no such file at theirs)")
			continue
		}
		moved := in.moved(from.Release, p.File)
		if p.Anchor == "" {
			if moved {
				worst = classifyLayerWorst(worst, classifyLayerFileDrift)
				whole = append(whole, p.File)
			}
			continue
		}
		if arm, heading := checks.LayerAnchorArm(p.Anchor, core.Text); arm == checks.LayerArmReverse {
			loose = append(loose, id+" -> '"+heading+"'")
		}
		now, ok := classifyLayerSection(core.Text, p.Anchor)
		if !ok {
			if moved {
				worst = classifyLayerWorst(worst, classifyLayerFileDrift)
				unproven = append(unproven, id)
			} else {
				worst = classifyLayerWorst(worst, classifyLayerUnresolved)
				unresolved = append(unresolved, id)
			}
			continue
		}
		if was, _ := classifyLayerSection(in.at(from.Release, p.File).Text, p.Anchor); was != now {
			worst = classifyLayerWorst(worst, classifyLayerSectionDrift)
			drifted = append(drifted, id)
		}
		var inner []string
		for i, l := range strings.Split(now, "\n") {
			if i > 0 && classifyLayerAnyHead.MatchString(l) {
				inner = append(inner, l)
			}
		}
		if both := slices.DeleteFunc(classifyLayerTicks(strings.Join(inner, "\n")), func(t string) bool { return !slices.Contains(ticks, t) }); len(both) > 0 {
			delegated = append(delegated, id+" -> "+strings.Join(both, " "))
		}
		if names := checks.RepoRuleBodyPointers(bytes.TrimRight([]byte(now), "\n")); len(names) > 0 {
			stubs = append(stubs, id+" -> rule-bodies/"+strings.Join(names, " rule-bodies/"))
		}
	}

	var detail []string
	part := func(what string, names []string) {
		if len(names) > 0 {
			detail = append(detail, fmt.Sprintf("%d %s: %s", len(names), what, classifyLayerNames(names)))
		}
	}
	part("whole file(s) it replaces changed since its base_sha", whole)
	part("section(s) it replaces changed since its base_sha, so the rule it stands for is no longer core's", drifted)
	part("anchor(s) are no heading at theirs in a file that changed, so nothing shows them unchanged", unproven)
	part("anchor(s) not found at theirs", unresolved)
	if len(detail) == 0 {
		detail = []string{"what it replaces is unchanged since its base_sha"}
	}
	if worst == classifyLayerSectionDrift {
		detail = append(detail, "see the change with "+in.Next("apply readopt", "--theirs", in.Theirs, e.Path))
	}
	say(worst, "%s", strings.Join(detail, "; "))

	if len(delegated) > 0 {
		say(classifyLayerDelegates, "its body sends the reader to what is defined inside the section it replaces, and that is gone when it is loaded: %s. Restate it here, name only the sub-headings really rewritten in shadows:, or point outside the section.", strings.Join(delegated, "; "))
	}
	if len(stubs) > 0 {
		say(classifyLayerStub, "what it replaces only points at the file that holds the rule: %s. That file has none of this entry's change. Retire the entry with %s and file its change upstream.",
			strings.Join(stubs, "; "), in.Next("apply readopt-stamp", "--theirs", in.Theirs, e.Path, "retire"))
	}
	if classifyLayerAsserts(body) {
		say(classifyLayerSurvives, "its body says that the rest of the section still stands, and an override replaces the whole section. Name only the sub-heading really rewritten in shadows:, or restate the rest here.")
	}
	if left := classifyLayerUnclaimed(body, parts); len(left) > 0 {
		say(classifyLayerBodyUnclaimed, "body section(s) that no anchor of its shadows: reaches, so nothing applies them: %s. Name them in shadows:, move the text, or delete it.", strings.Join(left, "; "))
	}
	if len(loose) > 0 {
		say(classifyLayerLoose, "anchor(s) that hold a heading instead of being held by one, so each stands for that whole section: %s. Write the heading itself, or name the sub-heading.", strings.Join(loose, "; "))
	}
}

// superseded finds the parts that core says it now does itself, one row for each declaration that meets one.
func (j *classifyLayerJudge) superseded(e classifyLayerEntry, target, from string, parts []checks.LayerPart) {
	in := j.in
	for _, s := range in.Known.Supers {
		for _, d := range classifyLayerParts(s.Shadows) {
			i := slices.IndexFunc(parts, func(p checks.LayerPart) bool { return classifyLayerKey(p) == classifyLayerKey(d) })
			if i < 0 {
				continue
			}
			name := classifyLayerPart(parts[i])
			l := ClassifyLayer{Status: classifyLayerSuperseded, Target: target, ReplacesWith: s.Env}
			how := "nothing has to be set first"
			if len(s.Env) > 0 {
				how = "first set " + strings.Join(s.Env, " and ") + " in .claude/settings.json; override_supersessions in layer-contract.yaml says how its value is derived"
			}
			do := "retire it with " + in.Next("apply readopt-stamp", "--theirs", in.Theirs, e.Path, "retire")
			if len(parts) > 1 {
				l.RetireAnchor = name
				do = fmt.Sprintf("take %s out of its shadows: and leave the other %d as they are. Do not retire the entry: that deletes the whole file",
					base.ShownName(name), len(parts)-1)
			}
			l.Detail = fmt.Sprintf("core %s does what this entry's %s was written for: %s, then %s. %s", s.Since, base.ShownName(name), how, do,
				classifyLayerSurplus(e.Text, in.at(from, parts[i].File).Text, parts[i].Anchor))
			j.emit(e, l)
		}
	}
}

// classifyLayerSurplus says how much of an override's section core never had: what is lost when it goes.
func classifyLayerSurplus(entry, core, anchor string) string {
	mine, a := classifyLayerSection(entry, anchor)
	was, b := classifyLayerSection(core, anchor)
	if !a || !b {
		return "How much of it core never had could not be measured: that section is not in both the entry and core at its base_sha. Read both."
	}
	lines := func(s string) []string {
		return slices.DeleteFunc(strings.Split(s, "\n"), func(l string) bool { return base.TrimSpaceC(l) == "" })
	}
	own, cores := lines(mine), lines(was)
	only := 0
	for _, l := range own {
		if !slices.Contains(cores, l) {
			only++
		}
	}
	return fmt.Sprintf("Its section has %d lines that are not blank, core's had %d at its base_sha, and %d of its own are nowhere in core's: they are "+
		"lost with it. To keep them, record %s with a reason.", len(own), len(cores), only, ClassifyKeepVerdict)
}

// double finds a place that two overrides replace.
func (j *classifyLayerJudge) double() {
	type claim struct {
		label   string
		entries []classifyLayerEntry
	}
	claims := map[string]*claim{}
	for _, e := range j.in.Overrides {
		shadows := checks.LayerField(e.Text, "shadows")
		target := classifyLayerTarget(shadows)
		if target == "" || j.in.Bases[checks.LayerField(e.Text, "base_sha")].Release == "" || !j.in.at(j.in.Theirs, target).There {
			continue
		}
		for _, p := range classifyLayerParts(shadows) {
			if !j.in.at(j.in.Theirs, p.File).There {
				continue
			}
			k := classifyLayerKey(p)
			if claims[k] == nil {
				claims[k] = &claim{label: strings.TrimSuffix(classifyLayerPart(p), "#")}
			}
			if c := claims[k]; !slices.Contains(c.entries, e) {
				c.entries = append(c.entries, e)
			}
		}
	}
	for _, k := range classifyLayerSorted(claims) {
		c := claims[k]
		if len(c.entries) < 2 {
			continue
		}
		var names []string
		for _, e := range c.entries {
			names = append(names, e.Path)
		}
		file, _, _ := strings.Cut(c.label, "#")
		for _, e := range c.entries {
			j.emit(e, ClassifyLayer{Status: classifyLayerDouble, Target: file, Detail: fmt.Sprintf(
				"%d overrides replace %s: %s. Only one of them is loaded there, and none says which. Narrow one, or make them one entry.",
				len(names), base.ShownName(c.label), classifyLayerNames(names))})
		}
	}
}

// extension judges one extension against the core file it adds to, from the pull's base.
func (j *classifyLayerJudge) extension(e classifyLayerEntry) {
	in := j.in
	hook := classifyLayerHook(e.Text)
	say := func(status, format string, a ...any) {
		j.emit(e, ClassifyLayer{Status: status, Target: hook, Detail: fmt.Sprintf(format, a...)})
	}
	if hook == "" {
		hook = "?"
		say(classifyLayerHookMissing, "its hooks: names no core file")
		return
	}
	theirs, was := in.at(in.Theirs, hook), in.at(in.Base, hook)
	if !theirs.There {
		say(classifyLayerHookMissing, "%s is not in the release at theirs", base.ShownName(hook))
		return
	}
	for _, f := range classifyLayerFixtures(e.Text) {
		switch dir, ok := classifyLayerFixtureDir(f); {
		case !ok:
			say(classifyLayerFixture, "its fixtures: names %s, which leads out of tests/fixtures/, so it binds none", base.ShownName(f))
		case !in.Fixtures[dir]:
			say(classifyLayerFixture, "its fixtures: names %s, which is no directory of this project, so a check counted as tested is not", base.ShownName(dir))
		}
	}

	j.numbered(e, hook, theirs.Text, was.Text, say)
	titles := classifyLayerProseTitles(e.Text)
	j.titled(e, hook, titles, theirs.Text, was.Text)
	if len(titles) == 0 && !slices.ContainsFunc(strings.Split(e.Text, "\n"), classifyLayerHeaded) {
		say(classifyLayerNoHeadings, "it has no heading, so nothing can tell when core takes its content up. Give its sections headings if that should be watched.")
	}

	from, to := classifyLayerShort(in.Base), classifyLayerShort(in.Theirs)
	anchors := classifyLayerExtends(e.Text, hook)
	switch {
	case !in.moved(in.Base, hook):
		say(classifyLayerExtensionOK, "its core file is unchanged")
	case len(anchors) == 0:
		say(classifyLayerHookDrift, "its core file changed %s..%s and it names no section in extends:, so read it again against the whole change", from, to)
	default:
		var gone, moved []string
		for _, a := range anchors {
			now, ok := classifyLayerSection(theirs.Text, a)
			before, _ := classifyLayerSection(was.Text, a)
			if !ok {
				gone = append(gone, a)
			} else if now != before {
				moved = append(moved, a)
			}
		}
		if len(gone) > 0 {
			say(classifyLayerAnchorMissing, "its extends: names what is no heading of %s at theirs: %s. Name the heading that took its place, or retire the entry.", base.ShownName(hook), classifyLayerNames(gone))
		}
		if len(moved) > 0 {
			say(classifyLayerAnchorDrift, "the section(s) its extends: names changed %s..%s: %s. Read it again against them.", from, to, classifyLayerNames(moved))
		}
		if len(gone)+len(moved) == 0 {
			say(classifyLayerExtensionOK, "its core file changed and the section(s) its extends: names did not: %s", classifyLayerNames(anchors))
		}
	}
}

// classifyLayerExtends is the sections of its core file an extension names in extends:. None when it names none, or
// names one that is not there to compare: then the whole file is its subject.
func classifyLayerExtends(text, hook string) []string {
	var out []string
	for _, p := range classifyLayerParts(checks.LayerUnquote(checks.LayerField(text, "extends"))) {
		words, _, _ := strings.Cut(p.Anchor, "\t") // the shell takes the second field
		if p.File != "" && p.File != hook || words == "" {
			return nil
		}
		out = append(out, words)
	}
	return out
}

func classifyLayerFixtures(text string) []string {
	return base.FieldsAwk(strings.ReplaceAll(checks.LayerField(text, "fixtures"), ",", " "))
}

// classifyLayerFixtureDir is the directory a fixtures: word names; not ok when it leads out of the place they are in.
func classifyLayerFixtureDir(word string) (string, bool) {
	if strings.HasPrefix(word, "/") || strings.Contains("/"+word+"/", "/../") {
		return "", false
	}
	if strings.HasPrefix(word, "tests/fixtures/") {
		return word, true
	}
	return "tests/fixtures/" + word, true
}

// numbered joins the entry's numbered headings with core's, by number and by title.
func (j *classifyLayerJudge) numbered(e classifyLayerEntry, hook, theirs, was string, say func(status, format string, a ...any)) {
	mine := classifyLayerFirst(classifyLayerHeads(e.Text), ClassifySpaceCheck)
	core := classifyLayerFirst(classifyLayerHeads(theirs), ClassifySpaceCheck)
	before := classifyLayerFirst(classifyLayerHeads(was), ClassifySpaceCheck)
	hits := map[int]ClassifyHit{}
	for _, h := range classifyCollisionHits(e.Path, e.Text, []string{theirs}, was) {
		hits[h.Line] = h
	}
	for _, id := range classifyLayerSorted(mine) {
		head := mine[id]
		if h, meets := hits[head.Line]; meets {
			switch {
			case h.SameTitle && h.NewThisPull:
				say(classifyLayerRetire, "NEW-THIS-PULL: core now has '%s. %s', which this entry has too. Retire the project's copy.", id, core[id].Title)
				continue
			case h.SameTitle:
				say(classifyLayerRestates, "PRE-EXISTING: it has '%s. %s', and core had it at base already. If it only repeats core, retire it; if it restricts core, make it an override with a base_sha.", id, head.Title)
				continue
			case h.Labelled:
				continue
			}
			when := map[bool]string{true: "NEW-THIS-PULL", false: "PRE-EXISTING"}[h.NewThisPull]
			say(classifyLayerCollision, "%s: '%s' is \"%s\" here and \"%s\" in core, so a bare \"Check %s\" names two checks. Name the catalog in the heading: see %s.",
				when, id, head.Title, core[id].Title, id, j.in.Next(ClassifyVerb, "--only", "collisions", "--base", j.in.Base, "--theirs", j.in.Theirs))
		}
		for _, other := range classifyLayerSorted(core) {
			if other == id || !checks.LayerSameTitle(head.Title, core[other].Title) {
				continue
			}
			if _, had := before[other]; had {
				say(classifyLayerRestates, "PRE-EXISTING (renumbered): its '%s. %s' is core's '%s. %s'. Retire it, or make it an override if it restricts core.", id, head.Title, other, core[other].Title)
			} else {
				say(classifyLayerRetire, "NEW-THIS-PULL (renumbered): core now has its '%s. %s' as '%s'. Retire the project's copy.", id, head.Title, other)
			}
			break
		}
	}
}

// titled joins the headings that have no number with core's, by title. It is the weaker claim: such a heading may
// name the section it adds to, so the row asks for a reading and never says to delete.
func (j *classifyLayerJudge) titled(e classifyLayerEntry, hook string, titles []classifyLayerTitle, theirs, was string) {
	core, before := classifyLayerTitles(theirs), classifyLayerTitles(was)
	deepest := map[string]classifyLayerTitle{} // by core's title: one section written at two depths is one claim
	for _, t := range titles {
		i := slices.IndexFunc(core, func(c string) bool { return checks.LayerSameTitle(t.Title, c) })
		if j.in.Shared[t.Title] || i < 0 {
			continue
		}
		if t.Depth > deepest[core[i]].Depth {
			deepest[core[i]] = t
		}
	}
	for _, c := range classifyLayerSorted(deepest) {
		t := deepest[c]
		r := j.lookup(classifyLayerTitleMatch, e, hook)
		if r.Verdict != "" {
			continue
		}
		when := "NEW-THIS-PULL"
		if slices.ContainsFunc(before, func(b string) bool { return checks.LayerSameTitle(t.Title, b) }) {
			when = "PRE-EXISTING"
		}
		text := fmt.Sprintf("%s: its heading '%s' names the same section as core's '%s'. If the body repeats core's, retire the entry. If it repeats it to add to it, "+
			"make it kind: qualifier with extends: '#%s' and position: append. If it adds to it without repeating it, record that: ", when, t.Title, c, c)
		if r.Recorded != "" {
			text += j.why(r) + ". "
		}
		j.emit(e, ClassifyLayer{Status: classifyLayerTitleMatch, Target: hook, Detail: text + j.how(r) + j.spent(e, r)})
	}
}
