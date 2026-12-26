package checks

import (
	"regexp"
	"strings"

	"ai-dlc/internal/base"
)

// Join (2a): every capability is bound by an architecture decision, or the spine says why none is needed.

var (
	specJoinSpineItem = regexp.MustCompile(`^` + specJoinB + `*[-*]` + specJoinB + `*\*\*(Binds|No-AD):\*\*`)
	specJoinSpineEnd  = regexp.MustCompile(`^(?:#|` + specJoinB + `*(?:>|\||---|===|___|\*\*\*))`)
	specJoinSpineKey  = regexp.MustCompile(`\*\*[A-Za-z][A-Za-z-]*:\*\*`)
	specJoinSpineAll  = regexp.MustCompile(`^` + specJoinB + `*[-*]` + specJoinB + `*\*\*[Bb][Ii][Nn][Dd][Ss]:\*\*` + specJoinB + `*[Aa][Ll][Ll]` + specJoinB + `*\.?` + specJoinB + `*$`)
	specJoinCapDigit  = regexp.MustCompile(`CAP-[0-9]`)
	specJoinCapToken  = regexp.MustCompile(`CAP-[0-9]+[a-z]*`)
)

const specJoinReason = "REASON:"

// specJoinIndent is where a line's text begins.
func specJoinIndent(l string) int { return len(l) - len(strings.TrimLeft(l, " \t")) }

// specJoinSpineItems lists a spine's `**Binds:**` and `**No-AD:**` list items, each with the lines that
// continue it. An item ends at a blank line, a heading, a quotation, a table row, a rule, a fence and a list
// marker that is not deeper than its own. Fenced lines hold no item. at is the first line, counted from 1, that
// ends an item only when a wide blank in it is taken for a blank, 0 for none.
func specJoinSpineItems(lines []string) (binds, noAD []string, at int) {
	item, key, indent, fence := "", "", 0, false
	ends := func(l string) bool {
		return specJoinBlankLine.MatchString(l) || specJoinSpineEnd.MatchString(l) ||
			specJoinStart.MatchString(l) && specJoinIndent(l) <= indent
	}
	end := func() {
		switch key {
		case "Binds":
			binds = append(binds, item)
		case "No-AD":
			noAD = append(noAD, item)
		}
		key = ""
	}
	for i, l := range lines {
		if specJoinFence.MatchString(l) {
			end()
			fence = !fence
			continue
		}
		if fence {
			continue
		}
		if m := specJoinSpineItem.FindStringSubmatch(l); m != nil {
			end()
			item, key, indent = l, m[1], specJoinIndent(l)
			continue
		}
		if key == "" {
			continue
		}
		plain := specJoinPlain(l)
		stops := ends(l)
		if stops != ends(plain) || specJoinStart.MatchString(l) != specJoinStart.MatchString(plain) {
			return nil, nil, i + 1
		}
		if stops {
			end()
			continue
		}
		item += " " + base.TrimLeftSpaceC(l)
	}
	end()
	return binds, noAD, 0
}

// specJoinNoAD is one `**No-AD:**` item taken apart.
type specJoinNoAD struct {
	line    string
	reason  string   // the text after REASON:
	problem string   // why it disposes of nothing, "" when it disposes
	ids     []string // the capabilities it disposes of
	owed    []string // the capabilities it must answer for: ids, and any beside a letter outside ASCII
}

func specJoinReadNoAD(line string) specJoinNoAD {
	d := specJoinNoAD{line: line}
	at := strings.Index(line, specJoinReason)
	if at < 0 {
		d.problem = "with no 'REASON:' at all, so it disposes nothing and every capability it names still fails this join. The form is '- **No-AD:** <CAP ids> — REASON: <why>'."
		return d
	}
	head := line[:at]
	d.reason = line[at+len(specJoinReason):]
	ids := specJoinIDs(specJoinCapID, head, true)
	marker := specJoinSpineItem.FindString(head)
	switch {
	case !SpecJoinIsReason(d.reason):
		d.problem = "whose 'REASON:' has no text, so it disposes nothing and every capability it names still fails this join. The form is '- **No-AD:** <CAP ids> — REASON: <why>'."
	case len(ids) == 0:
		d.problem = "that names no capability before its 'REASON:'. The ids come from the segment BEFORE 'REASON:', so writing the fields in the other order disposes nothing and the capabilities it was meant to cover still fail this join, with nothing pointing at the bullet. The form is '- **No-AD:** <CAP ids> — REASON: <why>'."
	case specJoinHasAlnum(specJoinCapToken.ReplaceAllString(head[len(marker):], "")):
		d.problem = "whose id segment is not an id list. Everything before 'REASON:' must be CAP ids and separators only — a capability named there is DISPOSED by this bullet, so a parenthetical or an explanatory clause naming a capability it does not dispose would either excuse it silently or fail the gate for a contradiction that is not one. Move the commentary after 'REASON:', where prose belongs."
	default:
		d.ids, d.owed = ids, specJoinIDs(specJoinCapID, head, false)
	}
	return d
}

// Spine is join (2a). path and text are the spine's, kernel is how a finding names the spec's kernel.
func (b *SpecJoinBook) Spine(path, text, kernel string, caps []string) {
	form := "no-ad-form:" + specJoinBase(path)
	path = base.ShownName(path)
	lines := specJoinLines(text)
	for i, l := range lines {
		if specJoinDoubt(l, specJoinFence, specJoinSpineItem) {
			b.Refuse("%s", specJoinWideLine(path, i+1))
			return
		}
	}
	binds, noAD, at := specJoinSpineItems(lines)
	if at > 0 {
		b.Refuse("%s", specJoinWideLine(path, at))
		return
	}

	// A second marker inside an item is a marker that was folded into it: what follows it is not bound.
	eaten := ""
	for i, item := range binds {
		value := strings.Index(item, "**Binds:**") + len("**Binds:**")
		at := specJoinSpineKey.FindStringIndex(item[value:])
		if at == nil {
			continue
		}
		if eaten == "" && specJoinCapDigit.MatchString(item[value+at[1]:]) {
			eaten = item
		}
		binds[i] = item[:value+at[0]]
	}
	if eaten != "" {
		b.failJoin(form, "%s names a capability AFTER a second '**<Key>:**' marker inside a '- **Binds:**' bullet. A continuation line carrying a marker folds into the Binds bullet, so a sentence like 'see **No-AD:** below for CAP-2' makes those capabilities read as BOUND — silently, with no note and no failure. An entry must start its own bullet: '- **No-AD:** <CAP ids> — REASON: <why>'. Offending bullet: %s", path, specJoinCut(eaten, 120))
	}
	if len(binds) == 0 {
		b.Refuse("DISARMED — EXAMINED NOTHING — %s contains no '- **Binds:**' entries, so no AD declares what it governs. Either this is not an ARCHITECTURE-SPINE.md or the AD entry shape changed; both would close this join against an empty set.", path)
		return
	}

	// `all` counts as the whole value on the marker's own line, outside a fence. A disposition answers for
	// one written anywhere.
	all, allSomewhere, fence := false, false, false
	for _, l := range lines {
		if specJoinFence.MatchString(l) {
			fence = !fence
		}
		all = all || !fence && specJoinSpineAll.MatchString(l)
		allSomewhere = allSomewhere || specJoinSpineAll.MatchString(specJoinPlain(l))
	}

	var disposals []specJoinNoAD
	for _, l := range noAD {
		disposals = append(disposals, specJoinReadNoAD(l))
	}
	if all {
		b.note("%s declares '**Binds:** all', so join (2a) closes spine-wide for all %d capability(ies) without checking any of them individually.", path, len(caps))
	} else {
		for _, c := range caps {
			if specJoinAnyNames(binds, c) {
				continue
			}
			if reason, ok := specJoinExcused(c, disposals); ok {
				b.note("%s is dispositioned No-AD in %s —%s", c, path, reason)
				continue
			}
			b.failJoin("ad:"+c, "%s is defined in SPEC.md but no architecture decision in %s binds it. A capability no AD governs was never designed — it reaches implementation with no invariant constraining how. If no AD is the deliberate decision — the capability extends an existing pattern and introduces no new mechanism class — record it in %s as '- **No-AD:** %s — REASON: <why>' rather than authoring an AD to satisfy this join or baselining a failure with no cause to fix.", c, path, path, c)
		}
	}

	var owed []string
	for _, d := range disposals {
		if d.problem != "" {
			b.failJoin(form, "%s carries a '- **No-AD:**' bullet %s Offending bullet: %s", path, d.problem, specJoinCut(d.line, 120))
		}
		owed = append(owed, d.owed...)
	}
	defined := map[string]bool{}
	for _, c := range caps {
		defined[c] = true
	}
	for _, id := range specJoinCapSorted(owed) {
		if !defined[id] {
			b.failJoin("no-ad:"+id, "%s carries a '- **No-AD:**' disposition for '%s', which %s does not define. A disposition for an id that is not a capability excuses nothing — it is a typo, or it outlived the capability it named. Delete it from the bullet.", path, id, kernel)
		} else if allSomewhere || specJoinAnyNames(binds, id) {
			b.failJoin("no-ad-stale:"+id, "%s carries a '- **No-AD:**' disposition for '%s' AND an architecture decision that binds it. The spine asserts both, and this join reads only the one that does not fire, so the contradiction is invisible from here. The decision not to write an AD was overtaken; delete '%s' from the No-AD bullet.", path, id, id)
		}
	}
}

func specJoinExcused(id string, disposals []specJoinNoAD) (reason string, ok bool) {
	for _, d := range disposals {
		for _, got := range d.ids {
			if got == id {
				return d.reason, true
			}
		}
	}
	return "", false
}
