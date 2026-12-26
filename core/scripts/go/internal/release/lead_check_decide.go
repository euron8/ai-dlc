package release

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"ai-dlc/internal/record"
)

// What a stamp's commit is judged by, after it is made: every file read back from git, against the base's
// and the members' own.

// leadSideChange is one path of a raw diff: its mode and object before and after.
type leadSideChange struct{ Old, New string }

var leadRawRe = regexp.MustCompile(`^:([0-7]{6}) ([0-7]{6}) ([0-9a-f]+) ([0-9a-f]+) [A-Z][0-9]*$`)

// leadRaw reads `git diff --raw -z --no-renames --no-abbrev`.
func leadRaw(out []byte) (map[string]leadSideChange, error) {
	m := map[string]leadSideChange{}
	if len(out) == 0 {
		return m, nil
	}
	f := strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
	if len(f)%2 != 0 {
		return nil, fmt.Errorf("git's raw diff ends inside a record")
	}
	for i := 0; i < len(f); i += 2 {
		x := leadRawRe.FindStringSubmatch(f[i])
		if x == nil || f[i+1] == "" {
			return nil, fmt.Errorf("git's raw diff holds a record that cannot be read: %q", f[i])
		}
		m[f[i+1]] = leadSideChange{x[1] + " " + x[3], x[2] + " " + x[4]}
	}
	return m, nil
}

// leadIsLedger says whether a release builds the file itself.
func leadIsLedger(path string) bool {
	return path == leadVersionPath || path == leadChangelogPath || path == leadBacklogPath || path == leadArchivePath
}

// leadMemberPaths is what one member changed, and what the base changed since that member's parent.
type leadMemberPaths struct {
	Short       string
	Its, Behind map[string]leadSideChange
}

// leadCode compares every path outside the ledgers with the one member that changed it (S3). several is the
// paths more than one side changed, each with its sides: their text is git's merge and is read apart.
func leadCode(release map[string]leadSideChange, members []leadMemberPaths) (wrong []string, several map[string]string, judged int) {
	several = map[string]string{}
	touched := map[string][]int{}
	for i, m := range members {
		for p := range m.Its {
			if !leadIsLedger(p) {
				touched[p] = append(touched[p], i)
			}
		}
	}
	for p, by := range touched {
		names := make([]string, len(by))
		for i, x := range by {
			names[i] = members[x].Short
		}
		m := members[by[0]]
		_, moved := m.Behind[p]
		if len(by) > 1 || moved {
			if moved && len(by) == 1 {
				names = append(names, "the base")
			}
			several[p] = strings.Join(names, " ")
			continue
		}
		judged++
		got := m.Its[p].Old
		if r, ok := release[p]; ok {
			got = r.New
		}
		if got != m.Its[p].New {
			wrong = append(wrong, fmt.Sprintf("%s: %s has %s, the release %s", p, m.Short, m.Its[p].New, got))
		}
	}
	for p, r := range release {
		if len(touched[p]) == 0 && !leadIsLedger(p) {
			wrong = append(wrong, fmt.Sprintf("%s: no member touches it, the release has %s", p, r.New))
		}
	}
	sort.Strings(wrong)
	return wrong, several, judged
}

// leadConflicted says whether a text holds both marks of a committed merge conflict at the start of a line.
func leadConflicted(text []byte) bool {
	open, shut := false, false
	for _, l := range strings.Split(string(text), "\n") {
		open = open || strings.HasPrefix(l, strings.Repeat("<", 7)+" ")
		shut = shut || strings.HasPrefix(l, strings.Repeat(">", 7)+" ")
	}
	return open && shut
}

// leadIsShell says whether a file is a shell program, by its name or its first line.
func leadIsShell(path string, text []byte) bool {
	first, _, _ := strings.Cut(string(text), "\n")
	return strings.HasSuffix(path, "."+"sh") || (strings.HasPrefix(first, "#!") && strings.HasSuffix(first, "sh"))
}

// leadWant is what one part of a file must be in the release: its text, or that more than one side changed
// it, or that a member took it out.
type leadWant struct {
	Text, Stamped string // as the member wrote it, and with the release's version set
	State         string // "", leadSeveral or leadGone
	Changed       bool
}

const (
	leadSeveral = "several"
	leadGone    = "gone"
)

// leadExpect moves the base's parts by each member's own change, in order. version "" stamps nothing.
func leadExpect(from []leadPart, deltas [][]leadChange, version string) (want map[string]*leadWant, order []string) {
	want = map[string]*leadWant{}
	for _, p := range from {
		want[p.Key] = &leadWant{Text: p.Text, Stamped: p.Text}
		order = append(order, p.Key)
	}
	stamped := func(text string) string {
		if version == "" {
			return text
		}
		return leadStampText(text, version)
	}
	for _, delta := range deltas {
		for _, c := range delta {
			w, ok := want[c.Key]
			if !ok {
				w = &leadWant{State: leadGone}
				want[c.Key] = w
				order = append(order, c.Key)
			}
			w.Changed = true
			switch {
			case c.Op == "A" && w.State == leadGone:
				w.State, w.Text, w.Stamped = "", c.Now.Text, stamped(c.Now.Text)
			case c.Op == "A" || w.State != "" || w.Text != c.Was.Text:
				w.State = leadSeveral
			case c.Op == "D":
				w.State = leadGone
			default:
				w.Text, w.Stamped = c.Now.Text, stamped(c.Now.Text)
			}
		}
	}
	return want, order
}

// leadJudgeChangelog compares the release's changelog, part by part, with the base's and the members' (S4).
// The release's own new section is left to the claim.
func leadJudgeChangelog(from, release []leadPart, deltas [][]leadChange, version string) (wrong, several []string, n int) {
	var others [][]leadChange
	for _, d := range deltas {
		var keep []leadChange
		for _, c := range d {
			if !strings.HasPrefix(c.Key, leadPlaceName) {
				keep = append(keep, c)
			}
		}
		others = append(others, keep)
	}
	want, order := leadExpect(from, others, "")
	place, blanks := map[string]int{}, map[string]int{}
	for i, p := range from {
		place[p.Key], blanks[p.Key] = i, p.Blanks
	}
	got := map[string]bool{}
	last := 0
	mine := "[" + version + "]"
	seen := false
	for i, p := range release {
		if version != "" && p.Key == mine && !seen {
			seen = true
			continue
		}
		n++
		got[p.Key] = true
		name := leadKeyName(p.Key)
		w := want[p.Key]
		if w == nil || w.State == leadGone {
			wrong = append(wrong, name+": in the release, and neither the base nor a member holds it")
			continue
		}
		end := i == len(release)-1 || (len(from) > 0 && p.Key == from[len(from)-1].Key) // an end of file is a separator now, or was one
		switch {
		case w.State == leadSeveral:
			several = append(several, name)
		case w.Text != p.Text && w.Changed:
			wrong = append(wrong, name+": a member changed it, and the release does not hold that text")
		case w.Text != p.Text:
			wrong = append(wrong, name+": no member changed it, and the release differs from the base")
		case !w.Changed && blanks[p.Key] != p.Blanks && !end:
			wrong = append(wrong, name+": the empty lines after it differ from the base's")
		}
		if at, ok := place[p.Key]; ok {
			if at < last {
				wrong = append(wrong, name+": out of the base's order")
			}
			last = at
		}
	}
	for _, k := range order {
		if want[k].State != leadGone && !got[k] {
			wrong = append(wrong, leadKeyName(k)+": missing from the release")
		}
	}
	return wrong, several, n
}

// leadJudgeStamped says what keeps a versioned release from being one (S5): its changelog's top section is
// not headed with the version and a day, or a placeholder is left in a heading or on a status line.
func leadJudgeStamped(version string, l leadLedgers) *leadRefusal {
	top, headings := "", 0
	for _, line := range strings.Split(string(l.Changelog.Data), "\n") {
		if !strings.HasPrefix(line, "## [") {
			continue
		}
		if top == "" {
			top = line
		}
		if strings.Contains(line, backlogPlaceholder) {
			headings++
		}
	}
	if day, ok := strings.CutPrefix(top, "## ["+version+"] - "); !ok || !leadDateRe.MatchString(day) {
		return leadRefuse("S5", fmt.Sprintf("the top heading of %s is not `## [%s] - <date>`", leadChangelogPath, version), "it reads: "+backlogFirst(top, 120), "stamp again; a repeat goes to the owner of this program")
	}
	lines := leadPlaceholders(l.Changelog.Data) + leadPlaceholders(l.Backlog.Data) + leadPlaceholders(l.Archive.Data)
	if headings+lines > 0 {
		return leadRefuse("S5", fmt.Sprintf("a version placeholder is left in %d heading(s) of %s and on %d status line(s)", headings, leadChangelogPath, lines), "the top heading reads: "+top,
			fmt.Sprintf("the owner of that line writes it as `**LANDED (v%s).**` at the start of a line, in an entry the member changes", backlogPlaceholder))
	}
	return nil
}

// leadBacklogFile is one of the two backlog files, cut, in the base, the release and each member that
// changed it.
type leadBacklogFile struct {
	Name          string // "B" the live file, "A" the archive
	Base, Release []leadPart
	Members       []leadMemberParts
}

type leadMemberParts struct{ Was, Its []leadPart }

func leadHasLanded(text string) bool {
	for _, l := range strings.Split(text, "\n") {
		if backlogLandedRe.MatchString(l) {
			return true
		}
	}
	return false
}

// leadJudgeBacklog counts the two files together: each entry holds the base's lines plus what its members
// add under it (S8), and stands once, in the file it belongs to, with its member's or the base's text; one
// that moved to the archive has a landed line and a versioned release (S7).
func leadJudgeBacklog(files []leadBacklogFile, version string) (lost, misplaced []string, summary string) {
	type tally struct {
		baseLines, want, got int
		copies               map[string][2]int // by file: expected, in the release
		landed               bool
	}
	all := map[string]*tally{}
	of := func(file, id string) *tally {
		if !claimEntryKey.MatchString(id) {
			id = file + " " + id
		}
		t := all[id]
		if t == nil {
			t = &tally{copies: map[string][2]int{}}
			all[id] = t
		}
		return t
	}
	verifyWant, verifyGot := 0, 0
	entriesWant, entriesGot := 0, 0
	add := func(file string, parts []leadPart, sign int) {
		for _, p := range parts {
			t := of(file, p.ID)
			t.want += sign * leadFilled(p.Text)
			verifyWant += sign * leadVerifyLines(p.Text)
			c := t.copies[file]
			c[0] += sign
			t.copies[file] = c
			if claimEntryKey.MatchString(p.ID) {
				entriesWant += sign
			}
		}
	}
	have := map[[2]string]bool{}
	type text struct {
		id   string
		want *leadWant
	}
	var texts []text
	several := map[string]bool{}
	for _, f := range files {
		add(f.Name, f.Base, 1)
		for _, p := range f.Base {
			of(f.Name, p.ID).baseLines += leadFilled(p.Text)
		}
		var deltas [][]leadChange
		for _, m := range f.Members {
			add(f.Name, m.Its, 1)
			add(f.Name, m.Was, -1)
			deltas = append(deltas, leadDelta(m.Was, m.Its))
		}
		for _, p := range f.Release {
			t := of(f.Name, p.ID)
			t.got += leadFilled(p.Text)
			verifyGot += leadVerifyLines(p.Text)
			c := t.copies[f.Name]
			c[1]++
			t.copies[f.Name] = c
			id := p.ID
			if claimEntryKey.MatchString(id) {
				entriesGot++
			} else {
				id = f.Name + " " + id
			}
			have[[2]string{id, p.Text}] = true
			if f.Name == "A" && leadHasLanded(p.Text) {
				t.landed = true
			}
		}
		want, order := leadExpect(f.Base, deltas, version)
		for _, k := range order {
			id := leadOccRe.ReplaceAllString(k, "")
			if !claimEntryKey.MatchString(id) {
				id = f.Name + " " + id
			}
			switch want[k].State {
			case leadSeveral:
				several[id] = true
			case "":
				texts = append(texts, text{id, want[k]})
			}
		}
	}
	ids := make([]string, 0, len(all))
	for id := range all {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	var moved []string
	for _, id := range ids {
		t := all[id]
		if t.got != t.want {
			lost = append(lost, fmt.Sprintf("%s: %d line(s) more than the base, the members add %d", id, t.got-t.baseLines, t.want-t.baseLines))
		}
		arch, live := t.copies["A"], t.copies["B"]
		went := arch[1] - arch[0]
		if went < 0 {
			misplaced = append(misplaced, id+": missing from "+leadArchivePath)
		}
		if live[1] != live[0]-went {
			misplaced = append(misplaced, fmt.Sprintf("%s: %d time(s) in %s, %d expected", id, live[1], leadBacklogPath, live[0]-went))
		}
		if went > 0 {
			moved = append(moved, id)
			if !t.landed {
				misplaced = append(misplaced, id+": moved to the archive with no landed line")
			}
			if version == "" {
				misplaced = append(misplaced, id+": moved to the archive by a release with no version")
			}
		}
	}
	for _, x := range texts {
		if several[x.id] || have[[2]string{x.id, x.want.Stamped}] {
			continue
		}
		whose := "the base's"
		if x.want.Changed {
			whose = "its member's"
		}
		misplaced = append(misplaced, x.id+": its text is not "+whose)
	}
	if verifyGot != verifyWant {
		misplaced = append(misplaced, fmt.Sprintf("verify lines: %d, expected %d", verifyGot, verifyWant))
	}
	summary = fmt.Sprintf("%d entries and %d verify lines over both files, %d and %d expected; moved to the archive: %d", entriesGot, verifyGot, entriesWant, verifyWant, len(moved))
	if len(moved) > 0 {
		summary += " " + strings.Join(moved, " ")
	}
	return lost, misplaced, summary
}

// leadFilled counts a part's lines that are not empty.
func leadFilled(text string) int {
	n := 0
	for _, l := range strings.Split(text, "\n") {
		if l != "" {
			n++
		}
	}
	return n
}

func leadVerifyLines(text string) int {
	n := 0
	for _, l := range strings.Split(text, "\n") {
		if strings.HasPrefix(l, "verify:") {
			n++
		}
	}
	return n
}

// leadWithoutMarker is a live backlog without the line a rotation writes when it leaves no entry, and
// whether it held one the base's had not. That line is no entry's.
func leadWithoutMarker(release, base []byte) ([]byte, bool) {
	holds := func(b []byte) bool {
		for _, l := range record.LedgerSplit(b) {
			if l == BacklogEmptyMarker {
				return true
			}
		}
		return false
	}
	if leadHasEntry(release) || !holds(release) || holds(base) {
		return release, false
	}
	var b strings.Builder
	for _, l := range record.LedgerSplit(release) {
		if l != BacklogEmptyMarker {
			b.WriteString(l + "\n")
		}
	}
	return []byte(b.String()), true
}

func leadHasEntry(doc []byte) bool {
	for _, l := range record.LedgerSplit(doc) {
		if leadEntryNameRe.MatchString(l) {
			return true
		}
	}
	return false
}

// leadUnnamed is the candidate ids on the lines a diff adds that the message does not name, and how many
// the diff adds.
func leadUnnamed(diff, message string) (missing []string, all int) {
	var added strings.Builder
	hunk := false
	for _, l := range strings.Split(diff, "\n") {
		switch {
		case strings.HasPrefix(l, "diff --git "):
			hunk = false
		case strings.HasPrefix(l, "@@ "):
			hunk = true
		case hunk && strings.HasPrefix(l, "+"):
			added.WriteString(l[1:] + "\n")
		}
	}
	named := map[string]bool{}
	for _, id := range record.ClaimCandidateIDs(message) {
		named[id] = true
	}
	ids := record.ClaimCandidateIDs(added.String())
	for _, id := range ids {
		if !named[id] {
			missing = append(missing, id)
		}
	}
	return missing, len(ids)
}

// leadSorted is a map's keys, in order.
func leadSorted(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
