package shard

import (
	"strconv"
	"strings"

	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

// PartRoAnswer is a three-way answer about a story and a range. Its zero value is the one nobody accepts on.
type PartRoAnswer int

const (
	PartRoUnevaluable PartRoAnswer = iota // could not be decided: never a yes and never a no
	PartRoNo
	PartRoYes
)

// PartRo is an answer with the one line a caller prints about it, no line break at its end.
type PartRo struct {
	Answer PartRoAnswer
	Text   string
}

func partRoCannot(why string) PartRo {
	return PartRo{PartRoUnevaluable, "record-only-diff: UNEVALUABLE — " + why}
}

var (
	partRoOtherLabel = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9 _-]*:([ \t]|$)|^\*\*[A-Za-z][A-Za-z0-9 _-]*(:\*\*|\*\*:)`)
	partRoWaivers    = regexp.MustCompile(`^##[ \t]+Canonical-run waivers[ \t]*$`)
	partRoReviewed   = regexp.MustCompile(`^status:[[:space:]]*`)
)

// partRoRawLines is a document's lines, each read to its first NUL.
func partRoRawLines(doc string) []string {
	lines := strings.Split(strings.TrimSuffix(doc, "\n"), "\n")
	for i, line := range lines {
		lines[i] = partRoBefore(line, "\x00")
	}
	return lines
}

// partRoTextLines is those lines with one trailing CR dropped.
func partRoTextLines(doc string) []string {
	lines := partRoRawLines(doc)
	for i, line := range lines {
		lines[i] = strings.TrimSuffix(line, "\r")
	}
	return lines
}

// PartLabel is the value of the first line of a document that begins, at column 0 or after one bullet, with the
// label exactly, outside a fence. An empty value goes on to the next block: the next line, or a fence's lines
// joined by a blank with the first line after it; never a heading or a line opening with another label. found is
// false when no line carries the label, and when a fence that nothing closes holds the label or is its value:
// PartLabelHidden names that fence. An empty label is on no line.
func PartLabel(doc []byte, label string) (value string, found bool) {
	value, found, open := partRoLabel(doc, label)
	if open > 0 {
		return "", false
	}
	return value, found
}

// PartLabelHidden answers for a label that PartLabel does not find because of a fence that nothing closes: the
// line, from 1, that opens the fence, and the value as it would read if that fence hid nothing. Below it a label
// counts in any other fence too. open is 0 when no such fence is the reason.
func PartLabelHidden(doc []byte, label string) (value string, open int) {
	value, _, open = partRoLabel(doc, label)
	return value, open
}

// partRoLabel reads a label's value for both. open is 0 for a value that no unclosed fence touches.
func partRoLabel(doc []byte, label string) (value string, found bool, open int) {
	if label == "" {
		return "", false, 0
	}
	const (
		seeking   = iota
		next      // the label's own line was empty: its value is the next block
		inFence   // that block is a fence
		pastFence // the fence closed; one line of counts may follow
	)
	var (
		at          = seeking
		block       []string
		fence       record.Fence
		_, unclosed = record.FenceLines(doc)
	)
	for i, raw := range partRoRawLines(string(doc)) {
		nr, line := i+1, strings.TrimSuffix(raw, "\r")
		blank := strings.Trim(line, " \t") == ""
		was := fence.In()
		fenced := fence.At(nr, raw)
		if fenced && was != fence.In() {
			switch {
			case at == seeking && nr == unclosed:
				fence = record.Fence{} // what stands below is read as if this fence were not there
			case at == next && !was:
				at = inFence
			case at == inFence && was:
				at = pastFence
			}
			continue
		}
		text := strings.TrimLeft(line, " \t")
		if at == inFence {
			if !blank {
				block = append(block, text)
			}
			continue
		}
		below := at == seeking && unclosed > 0 && nr > unclosed
		if fenced && !below || at != seeking && blank {
			continue
		}
		item := line
		if strings.HasPrefix(line, "- ") || strings.HasPrefix(line, "* ") {
			item = line[2:]
		}
		other := strings.HasPrefix(line, "#") || partRoOtherLabel.MatchString(item)
		switch at {
		case pastFence:
			if len(block) > 0 && !other {
				block = append(block, text)
			}
			return strings.Join(block, " "), true, open
		case next:
			if command, ok := strings.CutPrefix(item, "Invocation:"); ok && command != "" && strings.IndexByte(" \t", command[0]) >= 0 {
				return strings.TrimLeft(command, " \t"), true, open
			}
			if other {
				return "", true, open
			}
			return text, true, open
		}
		if rest, ok := strings.CutPrefix(item, label); ok {
			if below {
				open, fence = unclosed, record.Fence{}
			}
			if rest = strings.TrimLeft(rest, " \t"); rest != "" {
				return rest, true, open
			}
			at = next
		}
	}
	if at == inFence {
		open = unclosed
	}
	return strings.Join(block, " "), at != seeking, open
}

// partRoWaiverID is the AC id a value of the exact form `none, <AC-id> waives it` names, a `; <text>` after it
// allowed.
func partRoWaiverID(value string) (string, bool) {
	rest, ok := strings.CutPrefix(strings.TrimLeft(value, partRoMarkup), "none, ")
	if !ok {
		return "", false
	}
	id := partRoBefore(rest, " ")
	if id == "" || !partRoLetter(id[0]) {
		return "", false
	}
	for i := 0; i < len(id); i++ {
		if !partRoAlnum(id[i]) && strings.IndexByte("._-", id[i]) < 0 {
			return "", false
		}
	}
	tail := rest[len(id):]
	return id, tail == " waives it" || strings.HasPrefix(tail, " waives it; ")
}

// partRoWaived looks for the id's entry under the story's one waivers heading, by its fixed text. What stands below a
// fence that nothing closes grants nothing; a second heading there still refuses.
func partRoWaived(story, id, path, ref string) PartRo {
	entry := "- **" + id + "** waives the canonical run"
	lines := partRoTextLines(story)
	fenced, open := record.FenceLines([]byte(story))
	read := func(hidden func(i int) bool) (headings int, listed bool) {
		under := false
		for i, line := range lines {
			switch {
			case hidden(i):
			case partRoWaivers.MatchString(line):
				headings++
				under = true
			case strings.HasPrefix(line, "## "):
				under = false
			case under && strings.HasPrefix(line, entry):
				listed = true
			}
		}
		return headings, listed
	}
	inFence := func(i int) bool { return i < len(fenced) && fenced[i] }
	headings, listed := read(inFence)
	all, below := read(func(i int) bool { return inFence(i) && (open == 0 || i+1 <= open) })
	at, fence := " in "+path+" at "+ref, ""
	if open > 0 {
		fence = "; the fence opened at line " + strconv.Itoa(open) + " is never closed, and what stands below it grants no waiver: close it"
	}
	switch {
	case headings == 0:
		if all == 0 {
			fence = ""
		}
		return PartRo{PartRoNo, "NOT-WAIVED: no ## Canonical-run waivers section" + at + fence}
	case all > 1:
		if all == headings {
			fence = ""
		}
		return PartRo{PartRoNo, "NOT-WAIVED: " + strconv.Itoa(all) + " ## Canonical-run waivers headings" + at + ", want exactly one" + fence}
	case !listed:
		if !below {
			fence = ""
		}
		return PartRo{PartRoNo, "NOT-WAIVED: no '" + entry + "' entry under ## Canonical-run waivers" + at + fence}
	}
	return PartRo{PartRoYes, "WAIVED: " + id}
}

// partRoBaseText judges the story's own text at a base: a gate-1 base carries no full-collection label and no
// status of a story in or past review. A label that a fence nothing closes hides refuses too. ok false comes with the
// refusal.
func partRoBaseText(story, base string) (refusal string, ok bool) {
	const label = "Full-collection run:"
	if _, found := PartLabel([]byte(story), label); found {
		return "the story at " + base + " already carries a " + label + " line", false
	}
	if _, open := PartLabelHidden([]byte(story), label); open > 0 {
		return "the story at " + base + " already carries a " + label + " line, and the fence opened at line " + strconv.Itoa(open) + " is never closed", false
	}
	for i, line := range strings.Split(story, "\n") {
		if i == 0 {
			if !strings.HasPrefix(line, "---") {
				break
			}
			continue
		}
		if strings.HasPrefix(line, "---") {
			break
		}
		if !strings.HasPrefix(line, "status:") {
			continue
		}
		if words := partRunWords(partRoReviewed.ReplaceAllString(line, "")); len(words) > 0 && (words[0] == "review" || words[0] == "done") {
			return "the story at " + base + " is already status: " + words[0], false
		}
		break
	}
	return "", true
}

// partRoChanged classes every row of `git diff --raw --no-renames`: record-only when each path is a record.
func partRoChanged(raw, story string) PartRo {
	n, first := 0, ""
	for _, row := range strings.Split(raw, "\n") {
		if row == "" {
			continue
		}
		n++
		if first != "" {
			continue
		}
		modes, path, ok := strings.Cut(row, "\t")
		if !ok {
			path = row
		}
		mode := ""
		if words := strings.SplitN(modes, " ", 3); len(words) > 1 {
			mode = words[1]
		}
		first = partRoNotRecord(path, mode, story)
	}
	if first != "" {
		return PartRo{PartRoNo, "NOT-RECORD-ONLY: " + strconv.Itoa(n) + " changed path(s), first non-record path " + first}
	}
	return PartRo{PartRoYes, "RECORD-ONLY: " + strconv.Itoa(n) + " changed path(s)"}
}

// partRoNotRecord is how a refusal names a path that is no record, or "". The records are the story, the two
// sprint-status views, and what lies in the three record directories, except a file a test run can load and
// an entry whose new mode is a symlink or a gitlink.
func partRoNotRecord(path, mode, story string) string {
	switch path {
	case story, "_bmad-output/implementation-artifacts/sprint-status.yaml", "_bmad-output/planning-artifacts/sprint-status.yaml":
		return ""
	}
	under := false
	for _, dir := range []string{"docs/reviews/", "test-results/", "docs/escalations/"} {
		under = under || strings.HasPrefix(path, dir)
	}
	if !under {
		return path
	}
	if mode == "120000" || mode == "160000" {
		return path + " (mode " + mode + ", a symlink or gitlink, not a record file)"
	}
	name := partRoBaseName(path)
	for _, end := range []string{"py", "sh", "toml", "cfg"} {
		if strings.HasSuffix(name, "."+end) {
			return path
		}
	}
	if name == "pytest.ini" {
		return path
	}
	return ""
}

// partRoPlainPath drops every leading `./` of a story path. ok says a relative one is plain: not empty, with no
// empty, `.` or `..` component.
func partRoPlainPath(story string) (path string, ok bool) {
	for strings.HasPrefix(story, "./") {
		story = strings.TrimLeft(story[2:], "/")
	}
	for _, part := range strings.Split(story, "/") {
		if part == "" || part == "." || part == ".." {
			return story, false
		}
	}
	return story, true
}
