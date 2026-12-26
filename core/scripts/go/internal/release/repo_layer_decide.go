package release

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
)

// repoIDByte says whether a byte can stand in an id or a code, so that `E1` is not seen in `E10`.
func repoIDByte(c byte) bool {
	return base.IsDigitC(c) || base.IsUpperC(c) || base.IsLowerC(c) || c == '_' || c == '-'
}

// repoNames says whether a text holds a word that is neither preceded nor followed by an id's byte.
func repoNames(text, word string) bool {
	for at := 0; word != ""; {
		i := strings.Index(text[at:], word)
		if i < 0 {
			return false
		}
		from, to := at+i, at+i+len(word)
		if (from == 0 || !repoIDByte(text[from-1])) && (to == len(text) || !repoIDByte(text[to])) {
			return true
		}
		at = from + 1
	}
	return false
}

// repoEnforcers finds each clause whose code nothing raises. The enforcer is a file that is there and holds
// the code, or an old file a verb took the place of. files holds nil for a file that is not there.
func repoEnforcers(clauses []checks.LayerClause, files map[string]*string, replaced func(old string) bool) (out []base.Finding) {
	for _, c := range clauses {
		text := files[c.Enforcer]
		switch {
		case text == nil && !replaced(c.Enforcer):
			out = append(out, repoFind("I36", repoContract, 0, "%s names the enforcer %s, which is not there and which no verb replaces", c.ID, c.Enforcer))
		case text != nil && !repoNames(*text, c.Code):
			out = append(out, repoFind("I36", repoContract, 0, "%s claims the code %s, which its enforcer %s never writes", c.ID, c.Code, c.Enforcer))
		}
	}
	return out
}

// repoPointers is the files the contract pins as pointers: they state no clause and name those of others. A role
// that is not one of the three is an error: its file would be judged as nothing.
func repoPointers(contract string) (out []string, err error) {
	in, path := false, ""
	for _, l := range repoLines(contract) {
		if l != "" && base.IsLowerC(l[0]) {
			in = strings.HasPrefix(l, "absorbed_from:")
		}
		if p, ok := strings.CutPrefix(l, "  - path:"); in && ok {
			path = append(base.FieldsBlank(base.TrimSpaceC(p)), "")[0]
		}
		if r, ok := strings.CutPrefix(l, "    role:"); in && ok {
			switch role := append(base.FieldsBlank(base.TrimSpaceC(r)), "")[0]; role {
			case "pointer":
				out = append(out, path)
			case "home", "none":
			default:
				return nil, fmt.Errorf("%s pins %q with the role %q, which is not home, pointer or none", repoContract, path, role)
			}
		}
	}
	return out, nil
}

// repoHomes holds the prose to the clauses: each clause's id stands in its home; a clause's bullet leads with
// the clause's level; and prose that names a code names the clause that owns it. A home answers for the codes
// it is home to, a pointer for every code.
func repoHomes(clauses []checks.LayerClause, pointers []string, files map[string]*string) (out []base.Finding) {
	level, all := map[string]string{}, map[string][]string{}
	home := map[string]map[string][]string{}
	for _, c := range clauses {
		level[c.ID] = c.Level
		all[c.Code] = append(all[c.Code], c.ID)
		if home[c.ProseHome] == nil {
			home[c.ProseHome] = map[string][]string{}
		}
		home[c.ProseHome][c.Code] = append(home[c.ProseHome][c.Code], c.ID)
		text := files[c.ProseHome]
		switch {
		case text == nil:
			out = append(out, repoFind("I38", repoContract, 0, "%s names the prose home %s, which is not there", c.ID, c.ProseHome))
		case !repoNames(*text, c.ID):
			out = append(out, repoFind("I38", c.ProseHome, 0, "the file is the prose home of %s and never names it", c.ID))
		}
	}
	paths := append([]string{}, pointers...)
	for p := range home {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	bullets := 0
	for _, p := range renderOnce(paths) {
		if files[p] == nil {
			if home[p] == nil {
				out = append(out, repoFind("I62", repoContract, 0, "the contract pins the pointer %s, which is not there", p))
			}
			continue
		}
		codes := home[p]
		if codes == nil {
			codes = all
		} else {
			f, n := repoBullets(p, *files[p], level)
			out, bullets = append(out, f...), bullets+n
		}
		out = append(out, repoUnowned(p, *files[p], codes)...)
	}
	if bullets == 0 {
		out = append(out, repoFind("I61", repoContract, 0, "no prose home holds a clause bullet `- **[LC-<id>]** <LEVEL>`"))
	}
	return out
}

// repoBullets holds each clause bullet's level word to the contract; n is how many bullets there are.
func repoBullets(path, text string, level map[string]string) (out []base.Finding, n int) {
	for i, l := range repoLines(text) {
		rest, ok := strings.CutPrefix(l, "- **[LC-")
		if !ok {
			continue
		}
		id, after, _ := strings.Cut(rest, "]**")
		n++
		id, after = "LC-"+id, base.TrimSpaceC(after)
		end := 0
		for end < len(after) && base.IsUpperC(after[end]) {
			end++
		}
		switch want, known := level[id]; {
		case !known:
			out = append(out, repoFind("I61", path, i+1, "the bullet states the clause %s, which the contract does not hold", id))
		case after[:end] != want:
			out = append(out, repoFind("I61", path, i+1, "the bullet of %s leads with %q, and the contract says %s", id, after[:end], want))
		}
	}
	return out, n
}

// repoUnowned finds each unit of prose, a list item or a paragraph, that names a code and none of its clauses.
func repoUnowned(path, text string, codes map[string][]string) (out []base.Finding) {
	var names []string
	for c := range codes {
		names = append(names, c)
	}
	sort.Strings(names)
	var unit []string
	start := 1
	flush := func() {
		body := strings.Join(unit, "\n")
		for _, c := range names {
			owned := !repoNames(body, c)
			for _, id := range codes[c] {
				owned = owned || repoNames(body, id)
			}
			if !owned {
				out = append(out, repoFind("I62", path, start, "the text names the code %s and not its clause %s", c, strings.Join(codes[c], ", ")))
			}
		}
	}
	fence := false
	for i, l := range repoLines(text) {
		if strings.HasPrefix(l, "```") {
			fence = !fence
		}
		if _, item := repoItem(l); !fence && (item && !strings.HasPrefix(l, "    ") || repoBlank(l)) {
			flush()
			unit, start = nil, i+1
			if repoBlank(l) {
				start++
			}
		}
		unit = append(unit, l)
	}
	flush()
	return out
}

// repoItem is a list item's text: after its indent, a dash, a star, a plus or a number with a dot, and a space.
func repoItem(l string) (text string, ok bool) {
	s := strings.TrimLeft(l, base.Blanks)
	n := 0
	for n < len(s) && base.IsDigitC(s[n]) {
		n++
	}
	switch {
	case n > 0 && n < len(s) && s[n] == '.', n == 0 && s != "" && strings.IndexByte("-*+", s[0]) >= 0:
		n++
	default:
		return "", false
	}
	if n == len(s) || !base.IsBlank(s[n]) {
		return "", false
	}
	return strings.TrimLeft(s[n:], base.Blanks), true
}

// repoVersionExample holds the entry an author copies to the contract's version.
func repoVersionExample(top map[string]string, readme string) []base.Finding {
	want, ok := top["contract_version"]
	if !ok {
		return []base.Finding{repoFind("I78", repoContract, 0, "the contract has no contract_version")}
	}
	for i, l := range repoLines(readme) {
		if v, ok := strings.CutPrefix(l, "conforms_to:"); ok {
			got := append(base.FieldsBlank(v), "")[0]
			if got != want {
				return []base.Finding{repoFind("I78", repoExtReadme, i+1, "the example says conforms_to %q, and the contract is at version %s", got, want)}
			}
			return nil
		}
	}
	return []base.Finding{repoFind("I78", repoExtReadme, 0, "there is no example line `conforms_to: <version>`")}
}

// repoSeeds holds each file the contract places in a consumer to its template and to the installer, which
// reads the place from the contract and never writes it out.
func repoSeeds(top map[string]string, install string, templates map[string]bool) (out []base.Finding) {
	for _, k := range []struct{ id, key string }{{"I67", "consumer_crosswalk_file"}, {"I70", "consumer_pr_class_file"}, {"I73", "consumer_story_fields_file"}} {
		place, ok := top[k.key]
		if !ok {
			out = append(out, repoFind(k.id, repoContract, 0, "the contract has no %s", k.key))
			continue
		}
		if name := place[strings.LastIndexByte(place, '/')+1:]; !templates[name] {
			out = append(out, repoFind(k.id, repoContract, 0, "%s is %s, and %s holds no %q to seed it from", k.key, place, repoTemplates, name))
		}
		if !strings.Contains(install, k.key+":") {
			out = append(out, repoFind(k.id, repoInstall, 0, "the installer does not read %s", k.key))
		}
		if strings.Contains(install, place) {
			out = append(out, repoFind(k.id, repoInstall, 0, "the installer writes out %s, which it is to read from %s", place, k.key))
		}
	}
	return out
}

// repoID is an id a heading takes, with its line.
type repoID struct {
	ID   string
	Line int
}

const (
	repoGap  = base.SpaceEitherClass
	repoSlim = `[` + base.Blanks + `]`
)

var (
	// Older files write a check's number as a bold label that no words follow.
	repoCheckBold = regexp.MustCompile(`^\*\*(?:Check` + repoSlim + `+)?([0-9]+[a-z-]*)\.`)
	repoBoldItem  = regexp.MustCompile(`^\*\*[^*]*\*\*` + repoSlim + `*[^` + base.Blanks + `]`)
	repoRuleHead  = regexp.MustCompile(`^#{2,4}` + repoGap + `+Rule` + repoGap + `+([0-9]+)`)
)

// repoCheckIDs is the ids the check headings of a text take.
func repoCheckIDs(text string) (out []repoID) {
	for i, l := range repoLines(text) {
		id, ok := checks.ManifestCheckHeadID(l)
		if m := repoCheckBold.FindStringSubmatch(l); !ok && m != nil && !repoBoldItem.MatchString(l) {
			id, ok = m[1], true
		}
		if ok {
			out = append(out, repoID{ID: id, Line: i + 1})
		}
	}
	return out
}

// repoRuleIDs is the numbers the `Rule <n>` headings of a text take.
func repoRuleIDs(text string) (out []repoID) {
	for i, l := range repoLines(text) {
		if m := repoRuleHead.FindStringSubmatch(l); m != nil {
			out = append(out, repoID{ID: m[1], Line: i + 1})
		}
	}
	return out
}

// repoInBand finds each id core took from the consumer's band: a number from the floor up, whatever follows
// it, or a word that opens with the band's letter.
func repoInBand(path string, ids []repoID, floor int, letter string) (out []base.Finding) {
	for _, id := range ids {
		n, digits := 0, 0
		for digits < len(id.ID) && base.IsDigitC(id.ID[digits]) {
			if n < floor {
				n = n*10 + int(id.ID[digits]-'0')
			}
			digits++
		}
		if digits > 0 && n >= floor || strings.HasPrefix(id.ID, letter) {
			out = append(out, repoFind("I45", path, id.Line, "core takes the id %s, and ids from %d up or opening with %s are the consumer's", id.ID, floor, letter))
		}
	}
	return out
}

// repoBackfill holds the one backfill subject the retro step gives to the subject the schema licenses.
func repoBackfill(path, text string, licensed func(subject string) bool) (out []base.Finding) {
	const open = "`chore(s<N>): backfill"
	seen := 0
	for i, l := range repoLines(text) {
		for rest := l; ; {
			_, after, ok := strings.Cut(rest, open)
			if !ok {
				break
			}
			tail, next, shut := strings.Cut(after, "`")
			rest = next
			if !shut {
				break
			}
			seen++
			subject := strings.NewReplacer("<N>", "299", "<PR>", "828").Replace(open[1:] + tail)
			if !licensed(subject) {
				out = append(out, repoFind("I51", path, i+1, "the step gives the subject %q, which the anchors schema does not license", open[1:]+tail))
			}
		}
	}
	if seen != 1 {
		out = append(out, repoFind("I51", path, 0, "the step gives %d backfill subjects in backticks, and it is to give one", seen))
	}
	return out
}
