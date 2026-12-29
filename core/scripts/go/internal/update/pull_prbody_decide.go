package update

import (
	"fmt"
	"slices"
	"strings"
)

// The body of the update's pull request. Every size is in bytes.

// pullNoteFull are the NOTE kinds the body relays whole: those whose detail prescribes an act, or that the
// update skill has the model act on or adjudicate by hand. Each stands between two blanks. Every other kind
// is one line for each kind.
const pullNoteFull = " derivation-unassessable reconcile-log-name override-readopt-subsumed extension-retire extension-contradicts-core finish-unverified finish-classify-unrecorded finish-template-unrecorded finish-template-manifest-unreadable taught-schema-merge-first extension-adjudicated-unrouted derivation-line-shift artifact-derivations-measured "

const (
	pullScopeKind   = "derivation-info-" // the open set of kinds that share one line
	pullCellMax     = 400                // a table cell
	pullPathsMax    = 400                // one kind's paths, and the line of the scoped kinds
	pullKindsMax    = 8000               // the section of kinds
	pullWholeMax    = 40000              // the rows relayed whole, the deliver notes and pullFrameBytes
	pullFrameBytes  = 1500               // the section headings and their prose
	pullBodyAim     = 56000              // what the table is budgeted against
	pullTableMax    = 30000
	pullRegionsFrom = 59000 // above this the regions are each one line
)

// pullBodyIn is what the body is made of. Report is the report's bytes, ReportFound whether there is one.
// Approved is the region first verified for this pull, "" when none is recorded.
type pullBodyIn struct {
	Notes        []string // NOTE row lines, each once, in byte order
	DeliverNotes []string // the lines deliver printed for the body
	Decisions    []byte   // the decisions file; empty when there is none
	Report       []byte
	ReportFound  bool
	Approved     string
}

// pullBodyFull says that the rows the body must carry whole leave it no room.
type pullBodyFull struct{ Bytes int }

func (e *pullBodyFull) Error() string {
	return fmt.Sprintf("the NOTE rows this pull must relay whole (%s) and the deliver notes are %d bytes with their list prefixes, over the %d the body can carry; nothing was dropped and nothing was pushed. A 60000-byte PR body cannot carry them whole: stop and report to the operator the kinds and row counts (apply.out under the consumer git dir holds the rows), and ask which to relay before deliver is re-run.",
		pullNoteFull, e.Bytes, pullWholeMax-pullFrameBytes)
}

// pullCell is a table cell, cut at pullCellMax and never inside a UTF-8 sequence.
func pullCell(s string) string {
	if len(s) <= pullCellMax {
		return s
	}
	s = s[:pullCellMax]
	for s != "" && s[len(s)-1] >= 0x80 && s[len(s)-1] <= 0xBF {
		s = s[:len(s)-1]
	}
	if s != "" && s[len(s)-1] >= 0xC0 {
		s = s[:len(s)-1]
	}
	return s + "…"
}

// pullRank is the place of a decision in the pull request: what was chosen, or is owed, then the files that stay, then the findings
// that no approval had seen, then what the update did by rule. A row of the session's own is a choice, whatever its kind.
func pullRank(d ApplyDecision) int {
	if d.Decider != "script" {
		return 0
	}
	switch d.Kind {
	case "pristine-delete", "setup-site-merge", "override-drift", applyDerivePlaceholder:
		return 3
	case "unseen-row":
		return 2
	}
	if d.Verdict == applyKeptWord {
		return 1
	}
	return 0
}

// pullTable is the decisions table's rows within budget bytes, each decision once, and one line that counts
// the rest. The rows stand by pullRank, so that a decision with a choice in it is not the one left out. A file whose first line is
// not the header, or with a line that is no decision, is an error.
func pullTable(text []byte, budget int) (string, error) {
	if len(text) == 0 {
		return "", nil
	}
	lines := strings.Split(strings.TrimSuffix(string(text), "\n"), "\n")
	if lines[0] != ApplyDecisionHead {
		return "", fmt.Errorf("line 1 is not the header")
	}
	var ranked [4][]string
	seen := map[string]bool{}
	for i, l := range lines[1:] {
		if l == "" || seen[l] {
			continue
		}
		seen[l] = true
		d, ok := ApplyDecisionParse(l)
		if !ok {
			return "", fmt.Errorf("line %d is not a decision", i+2)
		}
		ranked[pullRank(d)] = append(ranked[pullRank(d)], l)
	}
	var b strings.Builder
	used, left, over := 0, 0, false
	for _, l := range slices.Concat(ranked[:]...) {
		f := strings.Split(strings.ReplaceAll(l, "|", `\|`), "\t")
		row := fmt.Sprintf("| %s | `%s` | %s | %s | %s |", pullCell(f[0]), pullCell(f[1]), pullCell(f[3]), pullCell(f[4]), pullCell(f[5]))
		if over || used+len(row)+1 > budget {
			over, left = true, left+1
			continue
		}
		used += len(row) + 1
		b.WriteString(row + "\n")
	}
	if left > 0 {
		fmt.Fprintf(&b, "… %d more decision rows omitted — see `%s` in this PR's diff\n", left, KeyDecisionsRel)
	}
	return b.String(), nil
}

// pullNoteSplit cuts the NOTE lines into the rows relayed whole, their tabs blanks, and the other kinds' lines.
func pullNoteSplit(lines []string) (full, kinds string) {
	type kind struct {
		rows, shown, size, distinct int
		paths                       string
		seen                        map[string]bool
	}
	var whole, order, scopes []string
	of, scoped, scopedRows := map[string]*kind{}, map[string]int{}, 0
	for _, l := range lines {
		f := append(strings.Split(l, "\t"), "", "")
		name, path := f[1], f[2]
		switch {
		case strings.Contains(pullNoteFull, " "+name+" "):
			whole = append(whole, strings.ReplaceAll(l, "\t", " ")+"\n")
		case strings.HasPrefix(name, pullScopeKind):
			if scopedRows == 0 {
				order = append(order, pullScopeKind+"*")
			}
			if scoped[name] == 0 {
				scopes = append(scopes, name)
			}
			scoped[name]++
			scopedRows++
		default:
			k := of[name]
			if k == nil {
				k = &kind{seen: map[string]bool{}}
				of[name] = k
				order = append(order, name)
			}
			k.rows++
			if k.seen[path] {
				continue
			}
			k.seen[path] = true
			k.distinct++
			if k.size+len(path)+2 <= pullPathsMax {
				if k.paths != "" {
					k.paths += ", "
				}
				k.paths += path
				k.size += len(path) + 2
				k.shown++
			}
		}
	}
	var b strings.Builder
	used, left, leftRows, over := 0, 0, 0, false
	for _, name := range order {
		var line string
		var rows int
		if k := of[name]; k != nil {
			rows = k.rows
			line = fmt.Sprintf("- `%s`: %d row(s); paths: %s", name, rows, k.paths)
			if k.distinct > k.shown {
				line += fmt.Sprintf(" +%d more", k.distinct-k.shown)
			}
		} else {
			rows = scopedRows
			line = fmt.Sprintf("- `%s`: %d row(s) in %d scopes: ", name, rows, len(scopes))
			j := 0
			for ; j < len(scopes); j++ {
				item := fmt.Sprintf("%s (%d)", scopes[j], scoped[scopes[j]])
				if j > 0 {
					item = ", " + item
				}
				if len(line)+len(item) > pullPathsMax {
					break
				}
				line += item
			}
			if j < len(scopes) {
				line += fmt.Sprintf(" +%d more scopes", len(scopes)-j)
			}
		}
		if over || used+len(line)+1 > pullKindsMax {
			over, left, leftRows = true, left+1, leftRows+rows
			continue
		}
		used += len(line) + 1
		b.WriteString(line + "\n")
	}
	if left > 0 {
		fmt.Fprintf(&b, "… %d more NOTE kinds (%d rows) — see the commit message and the apply.out files under the consumer git dir\n", left, leftRows)
	}
	return strings.Join(whole, ""), b.String()
}

// pullListed is text of whole lines with "- " before each.
func pullListed(text string) string {
	var b strings.Builder
	for _, l := range reportLines(text) {
		b.WriteString("- " + l + "\n")
	}
	return b.String()
}

// pullBodyRender is the body. An error is a *pullBodyFull, or says what of the input could not be read.
func pullBodyRender(in pullBodyIn) ([]byte, error) {
	full, kinds := pullNoteSplit(in.Notes)
	notes := ""
	for _, l := range in.DeliverNotes {
		notes += l + "\n"
	}
	// Every byte the body adds for the rows relayed whole and the deliver notes: two more for each "- ".
	whole := len(full) + 2*strings.Count(full, "\n") + len(notes) + 2*strings.Count(notes, "\n")
	if whole+pullFrameBytes > pullWholeMax {
		return nil, &pullBodyFull{Bytes: whole}
	}
	// The budget is never below 0: whole and the kinds are both bounded above.
	table, err := pullTable(in.Decisions, min(pullTableMax, pullBodyAim-(whole+len(kinds)+pullFrameBytes)))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", KeyDecisionsRel, err)
	}
	var h strings.Builder
	h.WriteString("### Decisions this pull took without asking\n\nEach row is a decision of the MODEL or of a SCRIPT. The update took the recommended option at once; a row says how to see or take the other one. Merging this PR approves them.\n\n")
	if table == "" {
		h.WriteString("none\n")
	} else {
		h.WriteString("| kind | path | decider | verdict | evidence |\n|---|---|---|---|---|\n" + table)
	}
	if kinds != "" {
		h.WriteString("\n### NOTE kinds of this pull's apply runs\n\nEach kind once, with its row count and paths; the rows themselves are in the pull's `apply.out` files under the consumer's git dir.\n\n" + kinds)
	}
	if full != "" {
		h.WriteString("\n### NOTE rows relayed whole\n\nEach row below is one the update skill has the model act on or adjudicate by hand (for example a `derivation-unassessable` row, a derivation the validator refused); none is cut.\n\n" + pullListed(full))
	}
	if notes != "" {
		h.WriteString("\n### Deliver notes\n\n" + pullListed(notes))
	}

	region := ""
	if in.ReportFound {
		region, _ = ReportRegionOf(in.Report)
	}
	approved := ""
	if in.Approved != "" && !ReportSame(in.Approved, region) {
		approved = strings.TrimRight(in.Approved, "\n") + "\n"
	}
	if slices.Contains([]byte(region), 0) || strings.IndexByte(approved, 0) >= 0 {
		return nil, fmt.Errorf("a reconcile region holds a NUL byte (%s or the region's record)", ReportRel)
	}
	large := h.Len()+len(region)+len(approved) > pullRegionsFrom
	omitted := func(r string) string {
		return fmt.Sprintf("omitted (%d bytes): see `%s` in this PR's diff\n", len(r), ReportRel)
	}
	h.WriteString("\n### Reconcile region\n\n")
	switch {
	case !in.ReportFound:
		fmt.Fprintf(&h, "none (no report at `%s`)\n", ReportRel)
	case region == "":
		h.WriteString("none (the report carries no region)\n")
	case large:
		h.WriteString(omitted(region))
	default:
		h.WriteString(region)
	}
	if approved != "" {
		h.WriteString("\n### Dry-run region (first verified for this pull)\n\n")
		if large {
			h.WriteString(omitted(approved))
		} else {
			h.WriteString(approved)
		}
	}
	return []byte(h.String()), nil
}
