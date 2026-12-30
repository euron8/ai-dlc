package checks

import (
	"slices"
	"strings"
	"unicode/utf8"

	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
)

var (
	tablesPlanning  = record.OutputName + "/planning-artifacts"
	tablesPRD       = tablesPlanning + "/prd.md"
	tablesArchitect = "docs/" + "architecture" + ".md"
)

// tablesText is a file's lines, which of them a code fence holds, and the line, from 1, that opened a fence
// nothing closes, 0 for none.
func tablesText(data []byte) (lines []string, fenced []bool, open int) {
	lines = tablesLines(data)
	fenced, open = round.MergeReviewFenceLines(data)
	for len(fenced) < len(lines) { // a last line that is empty but for a NUL
		fenced = append(fenced, false)
	}
	return lines, fenced, open
}

// Table 4.

var (
	tablesPlaceholder = regexp.MustCompile(`\{\{.*\}\}|\[TODO\]|\[TBD\]|<placeholder>`)
	tablesRecordHead  = regexp.MustCompile(`^#+[ \t]+.*Dev Agent Record`)
	tablesHeading     = regexp.MustCompile(`^#+[ \t]`)
	tablesBullet      = regexp.MustCompile(`^[ \t]*[-*][ \t]`)
	tablesField       = regexp.MustCompile(`^[ \t]*[-*]?[ \t]*\*{0,2}[A-Za-z][^:]{0,60}:\*{0,2}([ \t]|$)`)
	tablesEmptyField  = regexp.MustCompile(`^[ \t]*[-*]?[ \t]*\*{0,2}[A-Za-z][^:]{0,60}:\*{0,2}[ \t]*$`)
)

// tablesPlaceholderLines counts the lines that hold a placeholder, fenced ones too.
func tablesPlaceholderLines(data []byte) (n int) {
	for _, l := range strings.Split(string(data), "\n") {
		if tablesPlaceholder.MatchString(l) {
			n++
		}
	}
	return n
}

// tablesEmptyFields counts the fields of the Dev Agent Record that have no value: a field whose line ends at its
// colon, with a heading, the end of the file, or a field no deeper than it as the next line that is not blank. A
// field followed by a bullet of its own depth has that bullet as its value, unless it is a bullet itself. A
// heading is one only outside a fence; a carriage return at a line's end is not part of the line. open is as
// tablesText gives it.
func tablesEmptyFields(data []byte) (n, open int) {
	lines, fenced, open := tablesText(data)
	var (
		in, pending, bullet bool
		level, depth        int
	)
	for i, line := range lines {
		line = strings.TrimSuffix(line, "\r")
		hashes := len(line) - len(strings.TrimLeft(line, "#"))
		head := !fenced[i] && tablesRecordHead.MatchString(line)
		if head || in && !fenced[i] && tablesHeading.MatchString(line) {
			if pending {
				n++
			}
			pending = false
			if head {
				in, level = true, hashes
			} else if hashes <= level {
				in = false
			}
			continue
		}
		at := len(line) - len(strings.TrimLeft(line, " \t"))
		if !in || at == len(line) {
			continue
		}
		b := tablesBullet.MatchString(line)
		if pending && tablesField.MatchString(line) && at <= depth && (!b || bullet) {
			n++
		}
		if pending = tablesEmptyField.MatchString(line); pending {
			depth, bullet = at, b
		}
	}
	if pending {
		n++
	}
	return n, open
}

// Table 7.

var (
	tablesRef     = regexp.MustCompile(regexp.QuoteMeta(tablesPlanning) + `/[A-Za-z0-9_./-]+`)
	tablesRefEnd  = regexp.MustCompile(`\.[A-Za-z0-9]+$`)
	tablesArchDoc = regexp.MustCompile(`^architecture[A-Za-z0-9_.-]*\.md$`)
)

// tablesRefs is the planning artifacts a story names outside a code fence, itself left out, sorted, each once.
// open is as tablesText gives it: with a fence nothing closes the list is not to be used.
func tablesRefs(story string, data []byte) (refs []string, open int) {
	lines, fenced, open := tablesText(data)
	for i, l := range lines {
		if fenced[i] {
			continue
		}
		for _, r := range tablesRef.FindAllString(l, -1) {
			if r = strings.TrimRight(r, "./"); r != story && tablesRefEnd.MatchString(r) {
				refs = append(refs, r)
			}
		}
	}
	slices.Sort(refs)
	return slices.Compact(refs), open
}

// tablesArch picks the architecture documents out of a commit's paths. One whose path is not tablesPlainName is
// not taken: the list admits changes, so it names only what a reader of it can name.
func tablesArch(names []string) (arch []string) {
	for _, p := range names {
		name := p[strings.LastIndex(p, "/")+1:]
		if tablesPlainName(p) && (p == tablesArchitect || name == "ARCHITECTURE-SPINE.md" || tablesArchDoc.MatchString(name)) {
			arch = append(arch, p)
		}
	}
	return arch
}

// tablesReadSet is the paths Check 7 may read.
func tablesReadSet(refs, arch []string) []string {
	all := slices.Concat(refs, arch, []string{tablesArchitect, tablesPRD})
	slices.Sort(all)
	return slices.Compact(all)
}

var (
	tablesAC         = regexp.MustCompile(`AC[0-9]+`)
	tablesDeferItem  = regexp.MustCompile(`^[ \t]+-[ \t]*AC[0-9]+`)
	tablesACBullet   = regexp.MustCompile(`^[ \t]*[-*][ \t]+\*\*AC[0-9]+ \(`)
	tablesPathLetter = regexp.MustCompile(`^[A-Za-z0-9_./-]`)
)

// tablesDeferred reads a story's front matter: the acceptance criteria it defers, and every line that can name a
// produced artifact, fenced ones of the body left out. Front matter that is never closed defers nothing.
func tablesDeferred(data []byte) (acs map[string]bool, lines []string) {
	all := tablesLines(data)
	if len(all) == 0 || all[0] != "---" {
		return nil, nil
	}
	end := slices.Index(all[1:], "---") + 1
	if end == 0 {
		return nil, nil
	}
	acs = map[string]bool{}
	in := false
	for _, l := range all[1:end] {
		switch {
		case strings.HasPrefix(l, "deferred_acs:"):
			in = true
			for _, ac := range tablesAC.FindAllString(l, -1) {
				acs[ac] = true
			}
			continue
		case in && tablesDeferItem.MatchString(l):
			acs[tablesAC.FindString(l)] = true
		case l != "" && l[0] != ' ' && l[0] != '\t':
			in = false
		}
		lines = append(lines, l)
	}
	body := []byte(strings.Join(strings.Split(string(data), "\n")[end+1:], "\n"))
	text, fenced, _ := tablesText(body)
	for i, l := range text {
		if !fenced[i] {
			lines = append(lines, l)
		}
	}
	return acs, lines
}

// tablesProduced is those of refs that a deferred acceptance criterion is to produce: under the sprint's planning
// directory, outside its stories directory, and named by its whole path on the bullet of a deferred criterion or
// right before a "(...)" naming one. Where one of them runs on into a byte outside ASCII its name has no sure end, and
// none is produced.
func tablesProduced(data []byte, sprint, stories string, refs []string) (made []string) {
	acs, lines := tablesDeferred(data)
	under := tablesPlanning + "/s" + sprint + "/"
	for _, r := range refs {
		if !strings.HasPrefix(r, under) || strings.HasPrefix(r, stories+"/") {
			continue
		}
		if slices.ContainsFunc(lines, func(l string) bool { return tablesRunsOn(l, r) }) {
			return nil
		}
		if slices.ContainsFunc(lines, func(l string) bool { return tablesProducedOn(l, r, acs) }) {
			made = append(made, r)
		}
	}
	return made
}

// tablesRunsOn says whether a line holds ref with a byte outside ASCII right after it.
func tablesRunsOn(line, ref string) bool {
	for _, after := range strings.Split(line, ref)[1:] {
		if after != "" && after[0] >= 0x80 {
			return true
		}
	}
	return false
}

func tablesProducedOn(line, ref string, acs map[string]bool) bool {
	owned := acs[tablesAC.FindString(tablesACBullet.FindString(line))]
	for at := strings.Index(line, ref); at >= 0; {
		after := line[at+len(ref):]
		if !tablesPathLetter.MatchString(after) {
			if owned {
				return true
			}
			if in, ok := strings.CutPrefix(strings.TrimPrefix(after, "`"), " ("); ok {
				in, _, _ = strings.Cut(in, ")")
				if slices.ContainsFunc(tablesAC.FindAllString(in, -1), func(ac string) bool { return acs[ac] }) {
					return true
				}
			}
		}
		next := strings.Index(line[at+1:], ref)
		if next < 0 {
			break
		}
		at += 1 + next
	}
	return false
}

// tablesWithout is the members of a that are not in b.
func tablesWithout(a, b []string) (rest []string) {
	for _, p := range a {
		if !slices.Contains(b, p) {
			rest = append(rest, p)
		}
	}
	return rest
}

// tablesStoryPlace says whether a path is a story file by its place: below a directory, anywhere, with the last name
// of the declared stories directory, whose slot stands for any sprint. A directory declared as one step stands at the
// root itself.
func tablesStoryPlace(declared, slot, p string) bool {
	leaf := regexp.QuoteMeta(declared[strings.LastIndex(declared, "/")+1:])
	leaf = strings.ReplaceAll(leaf, regexp.QuoteMeta(slot), `[0-9]+`)
	from := `/`
	if !strings.Contains(declared, "/") {
		from = `(?:^|/)`
	}
	return regexp.MustCompile(`(?s)` + from + leaf + `/.*\.md$`).MatchString(p)
}

// Tables 8 and 10.

var (
	tablesDeployed   = regexp.MustCompile(`deployment (is )?complete|deployed (to|and|successfully)|deploy(ment)? (succeeded|done)`)
	tablesUndeployed = regexp.MustCompile(`deploy-pending|not deployed|will be deployed|to be deployed|pending`)
	tablesSmoke      = []string{"first_run_failures", "transient_failures_cleared_on_retry", "persistent_failures", "per_action_attribution"}

	tablesOutOfScope = regexp.MustCompile(`^(docs/|` + record.OutputName + `/|\.claude/)|(^|/)tests?/|\.md$`)
	tablesSchemaFile = regexp.MustCompile(`\.(graphql|gql|proto)$|schema|openapi|swagger|(^|/)queries?/|(^|/)api/`)
	tablesFieldwise  = regexp.MustCompile(`field[- ]by[- ]field`)
)

// tablesAdded is the lines a diff adds, each behind its "+". proof is those of them before the diff's first line
// that is not UTF-8: what follows one is not read alike by every reader, so it can raise a question and answers
// none.
func tablesAdded(diff []byte) (added, proof []string) {
	text := true
	for _, l := range tablesLines(diff) {
		text = text && utf8.ValidString(l)
		if !strings.HasPrefix(l, "+") || strings.HasPrefix(l, "+++") {
			continue
		}
		added = append(added, l)
		if text {
			proof = added
		}
	}
	return added, proof
}

// tablesDeploy judges a delta that claims a deployment: the four smoke fields must be among the proof.
func tablesDeploy(changed, added, proof []string) tablesVerdict {
	if len(changed) == 0 {
		return tablesVerdict{Word: "SKIP", Reason: "not-in-scope", Message: "empty delta"}
	}
	claims := 0
	for _, l := range added {
		if tablesDeployed.MatchString(tablesWide(l)) && !tablesUndeployed.MatchString(carriedLower(l)) {
			claims++
		}
	}
	if claims == 0 {
		return tablesVerdict{Word: "SKIP", Examined: len(changed), Reason: "not-in-scope", Message: "no deployment claim in the added lines"}
	}
	all, missing := strings.Join(proof, "\n"), ""
	for _, k := range tablesSmoke {
		if !strings.Contains(all, k) {
			missing += " " + k
		}
	}
	if missing != "" {
		return tablesVerdict{Word: "FAIL", Examined: claims, Message: "deployment claimed; smoke fields missing:" + missing}
	}
	return tablesVerdict{Word: "PASS", Examined: claims, Message: "deployment claimed with all four smoke fields"}
}

// tablesSchemaFiles picks the query, schema and API files out of a delta. Only a tablesPlainName path can be out
// of scope by its place or its ending.
func tablesSchemaFiles(changed []string) (files []string) {
	for _, p := range changed {
		if tablesPlainName(p) && tablesOutOfScope.MatchString(p) {
			continue
		}
		if tablesSchemaFile.MatchString(tablesWide(p)) {
			files = append(files, p)
		}
	}
	return files
}

// tablesFieldByField judges a delta that touches such files: a line of the proof, or a line of the story that is
// UTF-8, must speak of the field-by-field comparison.
func tablesFieldByField(changed, proof []string, story []byte) tablesVerdict {
	files := tablesSchemaFiles(changed)
	if len(files) == 0 {
		return tablesVerdict{Word: "SKIP", Examined: len(changed), Reason: "not-in-scope", Message: "no query, schema or API file in the delta"}
	}
	v := tablesVerdict{Word: "PASS", Examined: len(files), Message: "schema files touched; field-by-field evidence present"}
	says := func(l string) bool { return utf8.ValidString(l) && tablesFieldwise.MatchString(carriedLower(l)) }
	if slices.ContainsFunc(proof, says) || slices.ContainsFunc(tablesLines(story), says) {
		return v
	}
	v.Word = "FAIL"
	v.Message = "schema or API files touched (" + strings.Join(files[:min(3, len(files))], " ") + ") with no field-by-field verification evidence"
	return v
}
