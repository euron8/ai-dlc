package checks

import (
	"slices"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// What the rules and the entries refer to: steps, checks, scripts and artifact paths.

var (
	layerStepRef  = regexp.MustCompile(`Step[ -]([0-9]+[a-z-]*)`)
	layerStepHead = regexp.MustCompile(`^#{2,4}` + layerWS + `+Step[ -]([0-9]+[a-z-]*)`)
	layerCheckRef = regexp.MustCompile(`Check[ -]([0-9]+[a-z-]*)`)
	layerHookName = regexp.MustCompile(`ai-dlc-[a-z0-9-]+\.` + `sh`)
	layerHookID   = regexp.MustCompile(`^# Check ([0-9]+[a-z-]*):`)
	layerScript   = layerLongest(`[A-Za-z0-9_./-]*scripts/[A-Za-z0-9_./-]+\.(?:sh|py)`)
	layerCore     = regexp.MustCompile("(?:^|[^a-z0-9])(?:core'?s?|upstream'?s?|gate-validation\\.md)[`'\" \\t\\v\\f\\r]*$")
	layerSegment  = regexp.MustCompile(`\[[^]]*\]|\([^)]*\)`)
	layerWord     = regexp.MustCompile(`[A-Za-z0-9]+(?:-[A-Za-z0-9]+)*`)
	layerSaid     = regexp.MustCompile("(?:^|[^a-z0-9])(?:core'?s?|upstream'?s?)[`'\" \t\v\f\r]+$")
	layerSubHead  = regexp.MustCompile(`^#{2,4}[ \t]`)
	layerIn       = regexp.MustCompile(`^#{2,4}[ \t]+(?:[Cc]heck[ \t]+)?([0-9]+[a-z-]*)[ \t]*(?:\.|—)`)
)

func layerLongest(p string) *regexp.Regexp {
	re := regexp.MustCompile(p)
	re.Longest()
	return re
}

// layerFound is the first group of every match, sorted, each once.
func layerFound(re *regexp.Regexp, text string) []string {
	var out []string
	for _, m := range re.FindAllStringSubmatch(text, -1) {
		out = append(out, m[1])
	}
	return layerSet(out)
}

// layerScripts is the scripts a text names from the project's root, outside fenced blocks.
func layerScripts(text string) []string {
	var out []string
	for _, l := range layerUnfenced(text, false) {
		for _, p := range layerScript.FindAllString(l, -1) {
			if p = strings.TrimPrefix(p, "./"); strings.HasPrefix(p, "scripts/") {
				out = append(out, p)
			}
		}
	}
	return layerSet(out)
}

func (a *layerAnswer) references(in layerInput, rows []layerRow) {
	layers := slices.Concat(in.Extensions, in.Overrides)
	all := slices.Concat(in.Core, in.Roles, layers)

	var steps, checks []string
	for _, f := range all {
		ids := layerAnchors(f.Text, true)
		checks = append(checks, ids...)
		if strings.Contains(f.Path, "gate-validation") {
			continue // its numbers are checks
		}
		steps = append(steps, ids...)
		for _, l := range strings.Split(f.Text, "\n") {
			if m := layerStepHead.FindStringSubmatch(l); m != nil {
				steps = append(steps, m[1])
			}
		}
	}
	steps, checks = layerSet(steps), layerSet(checks)

	for _, f := range all {
		for _, id := range layerFound(layerStepRef, f.Text) {
			if !slices.Contains(steps, id) {
				a.warn("W3", f.Path, "it names \"Step %s\", which no file of the rules defines.", id)
			}
		}
		for _, id := range layerFound(layerCheckRef, f.Text) {
			if !slices.Contains(checks, id) && !layerHasRow(rows, id, "Check "+id) && !layerHookHas(in.Hooks, f.Text, id) {
				a.warn("W7", f.Path, "it names \"Check %s\", which no file of the rules defines, no hook named on the same line declares and no crosswalk row (%s) resolves. Name the id the check has today, or add a row with '%s', the id it became and its title.", id, layerOr(in.Crosswalk.Path, "not declared"), id)
			}
		}
	}
	for _, f := range layers {
		for _, p := range layerScripts(f.Text) {
			if !in.Exists[p] {
				a.warn("W9", f.Path, "it names %s, and there is no such file. A session told to run it fails there. Correct the path or take it out; where the text only says that the script was retired, name it without its path.", p)
			}
		}
	}
	a.artifacts(in, layers)
	a.band9(in, layers, rows)
}

// layerHookHas says whether a line that cites a check names a hook that declares it.
func layerHookHas(hooks map[string]string, text, id string) bool {
	cites := regexp.MustCompile(`Check[ -]` + id + `(?:[^0-9a-z-]|$)`)
	for _, l := range strings.Split(text, "\n") {
		if !cites.MatchString(l) {
			continue
		}
		for _, name := range layerHookName.FindAllString(l, -1) {
			for _, h := range strings.Split(hooks[name], "\n") {
				if m := layerHookID.FindStringSubmatch(h); m != nil && m[1] == id {
					return true
				}
			}
		}
	}
	return false
}

// artifacts holds the artifact paths an entry writes to the grammar: the only place for a sprint is its own
// directory, and the stories are where the schema says.
func (a *layerAnswer) artifacts(in layerInput, layers []layerDoc) {
	var roots []string
	for _, r := range in.Roots {
		roots = append(roots, regexp.QuoteMeta(strings.TrimRight(r, "/")))
	}
	paths := layerLongest(`(?:` + strings.Join(roots, "|") + `)/[A-Za-z0-9_./<>{}*-]*`)
	area, tail, slot := layerStories(in.Stories, in.Slot)
	seen, bad := 0, 0
	for _, f := range layers {
		var named []string
		for _, l := range layerUnfenced(f.Text, false) {
			for _, p := range paths.FindAllString(l, -1) {
				named = append(named, strings.TrimRight(p, ".,)"))
			}
		}
		for _, p := range layerSet(named) {
			seen++
			parts := strings.Split(strings.TrimSuffix(p, "/"), "/")
			i := slices.IndexFunc(parts, func(c string) bool { return base.SprintTokenPrescribed(c) && !base.SprintSlotPrescribed(c) })
			if i >= 0 {
				bad++
				a.warn("W11", f.Path, "it writes %s, and '%s' names a sprint outside the s<N>/ directory, the only place for one. Write it as <area>/s<N>/<kind>.md.", p, parts[i])
				continue
			}
			rest, ok := strings.CutPrefix(strings.TrimSuffix(p, "/")+"/", area+"/")
			if at := strings.LastIndex("/"+rest, "/"+tail+"/"); ok && at >= 0 {
				above := area
				if at > 0 {
					above = rest[:at-1]
				}
				if !slot.MatchString(above[strings.LastIndex(above, "/")+1:]) {
					bad++
					a.warn("W11", f.Path, "it writes %s, and the stories are at %s. The old directory may still be there, and a session that follows this entry reads the stories of earlier sprints.", p, in.Stories)
				}
			}
		}
	}
	a.note("%d artifact paths in the entries read against %d roots, %d of them wrong", seen, len(in.Roots), bad)
}

// layerStories cuts the declared stories directory at the part that stands for the sprint: what is above that
// directory, what is below it, and how the directory itself may be written.
func layerStories(declared, slot string) (area, tail string, dir *regexp.Regexp) {
	pre, post, _ := strings.Cut(declared, slot)
	cut := strings.LastIndex(pre, "/")
	after, tail, _ := strings.Cut(post, "/")
	return pre[:max(cut, 0)], tail, regexp.MustCompile(`^` + regexp.QuoteMeta(pre[cut+1:]) + `(?:<N>|\*|[0-9]+)` + regexp.QuoteMeta(after) + `$`)
}

// layerTokens is the words of a text that can name where a rule came from: a capital, a digit, three characters.
func layerTokens(text string) []string {
	return slices.DeleteFunc(layerWord.FindAllString(text, -1), func(w string) bool {
		return len(w) < 3 || !strings.ContainsAny(w, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") || !strings.ContainsAny(w, "0123456789")
	})
}

// layerBody is the text below the headings of an id, from the first one up to the next heading of anything else, on
// one line. The text is one of layerReadings.
func layerBody(text, id string) string {
	var out []string
	in := false
	for _, l := range strings.Split(text, "\n") {
		if is, _ := ManifestCheckHeadID(l); is == id {
			in = true
			continue
		}
		if in && layerSubHead.MatchString(l) {
			break
		}
		if in {
			out = append(out, l)
		}
	}
	return strings.Join(out, " ")
}

// layerSections is the id of the section each line of a reading is in; a heading is in its own.
func layerSections(text string) []string {
	var out []string
	in := ""
	for _, l := range strings.Split(text, "\n") {
		if layerSubHead.MatchString(l) {
			in = ""
			if m := layerIn.FindStringSubmatch(l); m != nil {
				in = m[1]
			}
		}
		out = append(out, in)
	}
	return out
}

// layerTitle is the title of the first heading of an id in the first file where it has one. The heads are a file each.
func layerTitle(files [][]LayerHead, id string) string {
	for _, heads := range files {
		if h, _ := layerHeadFor(heads, id); h.Title != "" {
			return h.Title
		}
	}
	return ""
}

// layerRaw is the first line that is a heading of an id by its number signs.
func layerRaw(files [][]LayerHead, id string) string {
	for _, heads := range files {
		for _, h := range heads {
			if h.ID == id && strings.HasPrefix(h.Raw, "#") {
				return h.Raw
			}
		}
	}
	return ""
}

// band9 judges a citation of a check core defines, in a project that has a check of its own at the same number in
// its own range: moving the heading there does not move what cites it.
func (a *layerAnswer) band9(in layerInput, layers []layerDoc, rows []layerRow) {
	read := func(docs []layerDoc) (out [2][][]LayerHead) {
		for _, f := range docs {
			for i, t := range layerReadings(f.Text) {
				out[i] = append(out[i], layerHeads(t))
			}
		}
		return out
	}
	cores, owns := read(in.Core), read(layers)
	// A row excuses a citation when its blanks are plain; that it names the project's own check is read with every blank before it.
	named := slices.Concat(layerRows(in.Crosswalk.Text, false), layerRows(in.OldRows.Text, false))
	var ours []string
	for _, f := range layers {
		ours = append(ours, LayerDefinedAnchors(layerWiden(f.Text))...)
	}
	for _, f := range layers {
		shadow := ""
		if p := LayerShadowParts(LayerUnquote(layerField(f.Text, "shadows"))); len(p) > 0 && p[0].fileNamed() {
			shadow = p[0].Anchor
		}
		texts := layerReadings(f.Text)
		sections := [2][]string{layerSections(texts[0]), layerSections(texts[1])}
		above := ""
		for i, l := range strings.Split(f.Text, "\n") {
			// What follows a tab on the line above a citation is read with it: a table's row can be broken there.
			line, before := l, above
			if head, rest, ok := strings.Cut(above, "\t"); ok && layerCheckRef.MatchString(l) {
				line, before = rest+"\t"+l, head
			}
			for _, id := range layerFound(layerCheckRef, line) {
				digits := id[:len(id)-len(strings.TrimLeft(id, "0123456789"))]
				band := layerBand(digits) + id[len(digits):]
				if !slices.Contains(ours, band) {
					continue // it can only be core's
				}
				found, open := "", false
				for k, text := range texts {
					c := layerCite{ID: id, Band: band, Line: line, Above: before, Section: sections[k][i], Shadow: shadow, Body: layerBody(text, band),
						Core: layerTitle(cores[k], id), Own: layerTitle(owns[k], band), Head: layerRaw(owns[k], band)}
					if c.Core == "" {
						continue // W7's
					}
					if layerHasRow(rows, id, "Check "+id) && !layerRowSays(named, id, c.Own, c.Core) {
						continue
					}
					why, sure := c.judge()
					found, open = layerOr(found, why), open || !sure
				}
				switch {
				case found != "":
					a.Warns = append(a.Warns, layerWarn{"W12", f.Path, "it cites \"Check " + id + "\" " + found + ". Core's " + id + " is another check. Name " + band + " if that is meant.", i + 1})
				case open:
					a.Undecided++
					if in.Refs {
						a.note("undecided  %s:%d: \"Check %s\", and the project has %s too; nothing on the line says which is meant", f.Path, i+1, id, band)
					}
				}
			}
			above = l
		}
	}
	if a.Undecided > 0 && !in.Refs {
		a.note("%d citations of a core check whose number the project also uses in its own range cannot be told apart from the line. Each has to be read once; --check-refs lists them.", a.Undecided)
	}
}

// layerRowSays says whether a crosswalk row for an id carries the title of the project's own check: then the row
// does not excuse a bare citation, it says whose it is.
func layerRowSays(rows []layerRow, id, own, core string) bool {
	for _, r := range rows {
		if strings.TrimLeft(strings.TrimPrefix(strings.TrimPrefix(r.ID, "Check"), "check"), " \t") != id {
			continue
		}
		for _, c := range r.Cells {
			if c = LayerNorm(c); c != "" && strings.HasPrefix(own, c) && !strings.HasPrefix(core, c) {
				return true
			}
		}
	}
	return false
}

// layerCite is one citation and what is around it.
type layerCite struct {
	ID, Band        string
	Line, Above     string // the line, and the one before it
	Section         string // the id of the section it is in
	Body            string // the text of the section of Band in the same file
	Shadow          string // the anchor the entry replaces
	Core, Own, Head string // the titles of both checks; the whole heading of the project's
}

// judge says why a citation means the project's own check. "" and sure: it means core's; "" and not sure: the
// line does not say.
func (c layerCite) judge() (why string, sure bool) {
	title := ""
	if m := regexp.MustCompile(`.*Check ` + c.ID + ` *\(([^)]*)\)`).FindStringSubmatch(c.Line); m != nil {
		title = LayerNorm(m[1])
	}
	if title != "" && strings.HasPrefix(c.Own, title) && !strings.HasPrefix(c.Core, title) {
		return "with the title of the project's own " + c.Band, true
	}
	here := layerTokens(c.Line)
	for _, s := range layerSegment.FindAllString(c.Head, -1) {
		for _, t := range layerTokens(s) {
			if slices.Contains(here, t) {
				return "beside " + t + ", which the heading of the project's own " + c.Band + " carries", true
			}
		}
	}
	before, _, cited := strings.Cut(c.Above+" "+c.Line, "Check "+c.ID)
	if cited && layerCore.MatchString(base.LowerASCII(before)) || title != "" && strings.HasPrefix(c.Core, title) {
		return "", true
	}
	if after, ok := strings.CutPrefix(c.Shadow, c.ID); ok && (after == "" || strings.Trim(after[:1], "0123456789abcdefghijklmnopqrstuvwxyz") != "") {
		return "", true
	}
	if c.Section != c.Band {
		return "", false
	}
	body := base.LowerASCII(c.Body)
	for _, at := range regexp.MustCompile(`check[ -]`+c.ID+`(?:[^0-9a-z]|$)`).FindAllStringIndex(body, -1) {
		if layerSaid.MatchString(body[:at[0]]) {
			return "", true
		}
	}
	return "in the section that defines the project's own " + c.Band, true
}
