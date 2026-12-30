package checks

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

const (
	closeRouteNamed = 6 // how many of an entry's core paths are listed
	closeRouteGone  = "   [NO SUCH FILE HERE]"
)

var (
	closeRoutePathForm = regexp.MustCompile(`[A-Za-z0-9_.-]+(?:/[A-Za-z0-9_.*-]+)+\.(?:sh|md|py|json|yaml|yml)`)
	// A push candidate's id, with no letter, digit, underscore or hyphen of any script touching it. The id
	// may give up its tail from a dot on, so that a full stop and a word after it leave the id standing.
	closeRouteCandidate = regexp.MustCompile(closeDebtNameOpen + `PC-[A-Z0-9][A-Z0-9_.-]*` + closeDebtNameClose)
)

// closeRouteGlobs is the core patterns without the separators around them; an empty one is no pattern.
func closeRouteGlobs(all []string) []string {
	var out []string
	for _, g := range all {
		if g = record.CloseTextStrip(g); g != "" {
			out = append(out, g)
		}
	}
	return out
}

// closeRouteEntries is the backlog's entries with every line ending of a text file ending a line: a heading
// after a lone carriage return opens an entry of its own.
func closeRouteEntries(b record.CloseBacklog) []record.CloseBacklogEntry {
	text := strings.Join(b.Lines, "\n")
	if !strings.Contains(text, "\r") {
		return b.Entries
	}
	return record.CloseBacklogParse([]byte(record.CloseTextUniversal(text))).Entries
}

// closeRouteMatch matches a whole path against a pattern: * is any run of characters, / included; ? is one
// character; [seq] is one of a set, with ranges, and [!seq] one outside it; a [ that is never closed and
// every other character, a backslash included, stand for themselves. Case counts.
func closeRouteMatch(pattern, path string) bool {
	pat, s := []rune(pattern), []rune(path)
	p, i := 0, 0
	star, mark := -1, 0 // after the last * seen, and how much of s it has taken
	for i < len(s) {
		if p < len(pat) && pat[p] == '*' {
			p++
			star, mark = p, i
			continue
		}
		if p < len(pat) {
			if next, ok := closeRouteOne(pat, p, s[i]); ok {
				p, i = next, i+1
				continue
			}
		}
		if star < 0 {
			return false
		}
		mark++
		p, i = star, mark
	}
	for p < len(pat) && pat[p] == '*' {
		p++
	}
	return p == len(pat)
}

// closeRouteOne matches the one-character element at pat[p] with r, and says where the next one starts.
func closeRouteOne(pat []rune, p int, r rune) (next int, ok bool) {
	switch pat[p] {
	case '?':
		return p + 1, true
	case '[':
		end := p + 1
		if end < len(pat) && pat[end] == '!' {
			end++
		}
		if end < len(pat) && pat[end] == ']' {
			end++
		}
		for end < len(pat) && pat[end] != ']' {
			end++
		}
		if end < len(pat) {
			return end + 1, closeRouteSet(pat[p+1:end], r)
		}
	}
	return p + 1, pat[p] == r
}

// closeRouteSet reports whether r is in the set written between the brackets. A range that runs backwards
// holds nothing; a hyphen at either end is itself.
func closeRouteSet(set []rune, r rune) bool {
	negated := len(set) > 0 && set[0] == '!'
	if negated {
		set = set[1:]
	}
	in := false
	for i := 0; i < len(set); i++ {
		if i+2 < len(set) && set[i+1] == '-' {
			in = in || set[i] <= r && r <= set[i+2]
			i += 2
			continue
		}
		in = in || set[i] == r
	}
	return in != negated
}

// closeRouteName is the names a path part with a * in it takes. A name that starts with a dot is taken only
// by a part that starts with one.
func closeRouteName(part string, names []string) []string {
	var out []string
	for _, n := range names {
		if (!strings.HasPrefix(n, ".") || strings.HasPrefix(part, ".")) && closeRouteMatch(part, n) {
			out = append(out, n)
		}
	}
	return out
}

// closeRouteUp is the directory above an absolute path, "" for the file system's root. A path that ends in ..
// cannot be shortened to its parent: it gets one more, and climbs says so.
func closeRouteUp(p string) (parent string, climbs bool) {
	for strings.HasSuffix(p, "/") || strings.HasSuffix(p, "/.") {
		p = p[:strings.LastIndex(p, "/")]
	}
	if strings.HasSuffix(p, "/..") {
		return p + "/..", true
	}
	if i := strings.LastIndex(p, "/"); i > 0 {
		return p[:i], false
	}
	return "", false
}

// The report as data, and as the JSON document it prints.
type closeRouteReport struct {
	Backlog     string             `json:"backlog"`
	Entries     int                `json:"entries"`
	Globs       int                `json:"globs"`
	Paired      int                `json:"paired"`
	Absent      int                `json:"absent_named"`
	Unplaceable []closeRouteLost   `json:"paired_unplaceable"`
	Findings    []closeRouteFinder `json:"findings"`
}

type closeRouteLost struct {
	ID    string   `json:"id"`
	Line  int      `json:"line"`
	Paths []string `json:"paths"`
}

type closeRouteFinder struct {
	ID    string           `json:"id"`
	Line  int              `json:"line"`
	Paths []string         `json:"paths"`
	Named []closeRoutePath `json:"named"`
}

type closeRoutePath struct {
	Path   string `json:"path"`
	Exists bool   `json:"exists"`
}

// closeRouteCore is the first core paths a text names, each once, in the order it names them.
func closeRouteCore(text string, globs []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, p := range closeRoutePathForm.FindAllString(text, -1) {
		if seen[p] {
			continue
		}
		seen[p] = true
		for _, g := range globs {
			if closeRouteMatch(g, p) {
				out = append(out, p)
				break
			}
		}
		if len(out) == closeRouteNamed {
			break
		}
	}
	return out
}

// closeRouteCompute sorts the entries that name a core path into those that cite a push candidate, which are
// counted and listed only when a path they name is not there, and those that cite none.
func closeRouteCompute(entries []record.CloseBacklogEntry, globs []string, present func(string) bool) closeRouteReport {
	rep := closeRouteReport{Entries: len(entries), Globs: len(globs), Unplaceable: []closeRouteLost{}, Findings: []closeRouteFinder{}}
	for _, e := range entries {
		text := strings.ToValidUTF8(e.Heading+"\n"+e.Body, "\uFFFD")
		core := closeRouteCore(text, globs)
		if len(core) == 0 {
			continue
		}
		var gone []string
		named := make([]closeRoutePath, len(core))
		for i, p := range core {
			named[i] = closeRoutePath{p, present(p)}
			if !named[i].Exists {
				gone = append(gone, p)
			}
		}
		if closeRouteCandidate.MatchString(text) {
			rep.Paired++
			if len(gone) > 0 {
				rep.Unplaceable = append(rep.Unplaceable, closeRouteLost{e.ID, e.Line, gone})
			}
			continue
		}
		rep.Absent += len(gone)
		rep.Findings = append(rep.Findings, closeRouteFinder{e.ID, e.Line, core, named})
	}
	return rep
}

// closeRouteText is the report as a person reads it.
func closeRouteText(rep closeRouteReport) string {
	var b strings.Builder
	say := func(format string, a ...any) { fmt.Fprintf(&b, format+"\n", a...) }
	say("AI/DLC UPSTREAM ROUTING  —  %s", base.ShownName(rep.Backlog))
	say("  entries examined: %d    machinery globs: %d", rep.Entries, rep.Globs)
	say("  already paired with a PC- id: %d\n", rep.Paired)
	if len(rep.Findings) == 0 {
		say("MISROUTED (0) — every entry naming AI/DLC machinery already cites a push candidate.")
	} else {
		say("MISROUTED (%d) — these name AI/DLC's own machinery and cite no push candidate.", len(rep.Findings))
		say("A defect in machinery belongs in %s as a", record.OutputName+"/ai-dlc-update/"+"push-candidate-ledger.md")
		say("PC- entry. Keep a CO- item too ONLY if local work remains — a workaround to remove later.\n")
		for _, f := range rep.Findings {
			say("  %s  [line %d]", f.ID, f.Line)
			for _, n := range f.Named {
				mark := closeRouteGone
				if n.Exists {
					mark = ""
				}
				say("      names: %s%s", base.ShownName(n.Path), mark)
			}
		}
		say("\nREPORT-ONLY: this exits 0. Routing is a judgement and some of these may be consumer work")
		say("that merely USES a core tool — read each before refiling.")
	}
	if len(rep.Unplaceable) > 0 {
		say("\nPAIRED BUT UNPLACEABLE (%d) — already routed upstream, and naming one or more AI/DLC", len(rep.Unplaceable))
		say("paths that resolve to no file here. Routed is not the same as actionable: a candidate")
		say("against a subject nobody can locate cannot be worked and cannot be closed. Check the")
		say("push candidate names a path that exists, or says plainly that it proposes a new one.\n")
		for _, u := range rep.Unplaceable {
			say("  %s  [line %d]", u.ID, u.Line)
			for _, p := range u.Paths {
				say("      names: %s%s", base.ShownName(p), closeRouteGone)
			}
		}
	}
	if rep.Absent > 0 {
		say("\n%d named path(s) marked [NO SUCH FILE HERE] match a core DESTINATION but name no file in", rep.Absent)
		say("this tree. That is not a verdict either way: a file an item PROPOSES at a core destination")
		say("is still upstream's, while a renamed, fictional or wildcard path would arrive upstream as a")
		say("candidate against a subject no tree contains. Read the item; do not route on the match alone.")
	}
	return b.String()
}
