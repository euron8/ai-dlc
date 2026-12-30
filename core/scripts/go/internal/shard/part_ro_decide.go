package shard

import (
	"strconv"
	"strings"

	regexp "ai-dlc/internal/base/lazyre"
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
	partRoFence      = regexp.MustCompile("^[ \t]*(```|~~~)")
	partRoOtherLabel = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9 _-]*:([ \t]|$)|^\*\*[A-Za-z][A-Za-z0-9 _-]*(:\*\*|\*\*:)`)
	partRoWaivers    = regexp.MustCompile(`^##[ \t]+Canonical-run waivers[ \t]*$`)
	partRoReviewed   = regexp.MustCompile(`^status:[[:space:]]*`)
)

// partRoTextLines is a document's lines with one trailing CR dropped, each read to its first NUL.
func partRoTextLines(doc string) []string {
	lines := strings.Split(strings.TrimSuffix(doc, "\n"), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimSuffix(partRoBefore(line, "\x00"), "\r")
	}
	return lines
}

// PartLabel is the value of the first line of a document that begins, at column 0 or after one bullet, with the
// label exactly, outside a fence. An empty value goes on to the next block: the next line, or a fence's lines
// joined by a blank with the first line after it; never a heading or a line opening with another label. found is
// false when no line carries the label. An empty label is on no line.
func PartLabel(doc []byte, label string) (value string, found bool) {
	if label == "" {
		return "", false
	}
	const (
		seeking   = iota
		next      // the label's own line was empty: its value is the next block
		inFence   // that block is a fence
		pastFence // the fence closed; one line of counts may follow
	)
	at, fenced := seeking, false
	var block []string
	for _, line := range partRoTextLines(string(doc)) {
		blank := strings.Trim(line, " \t") == ""
		if partRoFence.MatchString(line) {
			fenced = !fenced
			if at == next && fenced {
				at = inFence
			} else if at == inFence && !fenced {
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
		if fenced || at != seeking && blank {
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
			return strings.Join(block, " "), true
		case next:
			if command, ok := strings.CutPrefix(item, "Invocation:"); ok && command != "" && strings.IndexByte(" \t", command[0]) >= 0 {
				return strings.TrimLeft(command, " \t"), true
			}
			if other {
				return "", true
			}
			return text, true
		}
		if rest, ok := strings.CutPrefix(item, label); ok {
			if rest = strings.TrimLeft(rest, " \t"); rest != "" {
				return rest, true
			}
			at = next
		}
	}
	return strings.Join(block, " "), at != seeking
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

// partRoWaived looks for the id's entry under the story's one waivers heading, by its fixed text.
func partRoWaived(story, id, path, ref string) PartRo {
	entry := "- **" + id + "** waives the canonical run"
	headings, under, listed, fenced := 0, false, false, false
	for _, line := range partRoTextLines(story) {
		switch {
		case partRoFence.MatchString(line):
			fenced = !fenced
		case fenced:
		case partRoWaivers.MatchString(line):
			headings++
			under = true
		case strings.HasPrefix(line, "## "):
			under = false
		case under && strings.HasPrefix(line, entry):
			listed = true
		}
	}
	at := " in " + path + " at " + ref
	switch {
	case headings == 0:
		return PartRo{PartRoNo, "NOT-WAIVED: no ## Canonical-run waivers section" + at}
	case headings > 1:
		return PartRo{PartRoNo, "NOT-WAIVED: " + strconv.Itoa(headings) + " ## Canonical-run waivers headings" + at + ", want exactly one"}
	case !listed:
		return PartRo{PartRoNo, "NOT-WAIVED: no '" + entry + "' entry under ## Canonical-run waivers" + at}
	}
	return PartRo{PartRoYes, "WAIVED: " + id}
}

// partRoBaseText judges the story's own text at a base: a gate-1 base carries no full-collection label and no
// status of a story in or past review. ok false comes with the refusal.
func partRoBaseText(story, base string) (refusal string, ok bool) {
	if _, found := PartLabel([]byte(story), "Full-collection run:"); found {
		return "the story at " + base + " already carries a Full-collection run: line", false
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
