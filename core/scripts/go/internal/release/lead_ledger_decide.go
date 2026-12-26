package release

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
)

// Building a release's changelog and backlog from its base and its members: each file is cut at its
// headings, each member's own change to a part is put on the base's list of parts, and the list is joined
// back. Text in, text out; a three-way merge is asked of the caller.

// leadRefusal is a step refused: the row's name, what is wrong, what was read, and what to do.
type leadRefusal struct {
	Row, What, Read, Fix string
	Detail               []string
}

func (r *leadRefusal) Error() string { return r.Row + ": " + r.What }

func leadRefuse(row, what, read, fix string, detail ...string) *leadRefusal {
	return &leadRefusal{Row: row, What: what, Read: read, Fix: fix, Detail: detail}
}

// leadPart is one part of a file: a heading line and what stands under it, down to its last line that is
// not empty, and the count of empty lines after that. The text before the first heading is the part
// leadPrelude.
type leadPart struct {
	Key    string // the heading's name, with a mark and a number from its second occurrence on
	ID     string // the heading's name
	Text   string // each line with its newline; "" for a part with none
	Blanks int
}

const (
	leadPrelude = "@prelude"
	leadOccMark = "\x00" // no text that is cut holds one
)

// What a file is cut as.
const (
	leadCutChangelog = "changelog" // at `## `, named by `[...]`
	leadCutBacklog   = "backlog"   // at `## `, named by `BL-<n>`
	leadCutBlock     = "block"     // at `### `
)

var (
	leadLogNameRe   = regexp.MustCompile(`^## (\[[^\]]*\])`)
	leadEntryNameRe = regexp.MustCompile(`^## (BL-[0-9]+)`)
	leadOccRe       = regexp.MustCompile(leadOccMark + `[0-9]+$`)
	leadStatusRe    = regexp.MustCompile(`^\*\*(LANDED|PARTIAL)`)
	leadTrailerRe   = regexp.MustCompile(`^(co-authored-by|signed-off-by):`)
	leadDateRe      = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`)
	// leadStatusPlaceRe is a status line whose version is still the placeholder, a leading `<br>` or not.
	leadStatusPlaceRe = regexp.MustCompile(`(?m)^(<br>)?\*\*(LANDED|PARTIAL).*v` + backlogPlaceholder)
	leadPlaceName     = "[" + backlogPlaceholder + "]"
)

// leadKeyName is a key as a reader is shown it.
func leadKeyName(key string) string { return strings.Replace(key, leadOccMark, " no. ", 1) }

// leadCut cuts a text into its parts. A text whose parts do not join back to its bytes (no newline at its
// end), or that holds a NUL byte or is not UTF-8, is refused.
func leadCut(kind string, text []byte, name string) ([]leadPart, *leadRefusal) {
	if !backlogText(text) {
		return nil, leadRefuse("S10", name+" holds a NUL byte or is not UTF-8", fmt.Sprintf("%d bytes", len(text)), "its owner repairs the file")
	}
	parts := []leadPart{{Key: leadPrelude, ID: leadPrelude}}
	seen := map[string]int{leadPrelude: 1}
	rest := string(text)
	for rest != "" {
		line, after, _ := strings.Cut(rest, "\n")
		rest = after
		id := ""
		switch {
		case kind == leadCutBlock:
			if strings.HasPrefix(line, "### ") {
				id = line
			}
		case strings.HasPrefix(line, "## "):
			id = line
			re := leadEntryNameRe
			if kind == leadCutChangelog {
				re = leadLogNameRe
			}
			if m := re.FindStringSubmatch(line); m != nil {
				id = m[1]
			}
		}
		if id != "" {
			seen[id]++
			key := id
			if seen[id] > 1 {
				key += leadOccMark + strconv.Itoa(seen[id])
			}
			parts = append(parts, leadPart{Key: key, ID: id})
		}
		p := &parts[len(parts)-1]
		if line == "" {
			p.Blanks++
			continue
		}
		p.Text += strings.Repeat("\n", p.Blanks) + line + "\n"
		p.Blanks = 0
	}
	if j := leadJoin(parts); j != string(text) {
		return nil, leadRefuse("S10", "the parts of "+name+" do not join back to its bytes", fmt.Sprintf("%d bytes in the file, %d joined", len(text), len(j)),
			"a file with no newline at its end reads so; its owner repairs it")
	}
	return parts, nil
}

func leadJoin(parts []leadPart) string {
	var b strings.Builder
	for _, p := range parts {
		b.WriteString(p.Text)
		b.WriteString(strings.Repeat("\n", p.Blanks))
	}
	return b.String()
}

// leadChange is one part a member adds ("A"), changes ("C") or takes out ("D"), against its own parent.
type leadChange struct {
	Op   string
	Key  string
	Now  leadPart // the member's part; empty for "D"
	Was  leadPart // its parent's; empty for "A"
	Prev string   // the key before it in the member's file
}

// leadDelta is a member's own change: the parts of its file that are new or have another text than its
// parent's, in the file's order, then the parts that are gone.
func leadDelta(parent, member []leadPart) []leadChange {
	was := map[string]leadPart{}
	for _, p := range parent {
		was[p.Key] = p
	}
	var out []leadChange
	in := map[string]bool{}
	prev := ""
	for _, p := range member {
		in[p.Key] = true
		if old, ok := was[p.Key]; !ok {
			out = append(out, leadChange{Op: "A", Key: p.Key, Now: p, Prev: prev})
		} else if old.Text != p.Text {
			out = append(out, leadChange{Op: "C", Key: p.Key, Now: p, Was: old, Prev: prev})
		}
		prev = p.Key
	}
	for _, p := range parent {
		if !in[p.Key] {
			out = append(out, leadChange{Op: "D", Key: p.Key, Was: p})
		}
	}
	return out
}

// leadRow is one part of a file being built, and who wrote it: "base", or the members in order.
type leadRow struct {
	leadPart
	Who string
}

const leadFromBase = "base"

type leadList []leadRow

func leadListOf(parts []leadPart) leadList {
	l := make(leadList, len(parts))
	for i, p := range parts {
		l[i] = leadRow{p, leadFromBase}
	}
	return l
}

func (l leadList) find(key string) int {
	for i := range l {
		if l[i].Key == key {
			return i
		}
	}
	return -1
}

// insert puts a row after position at, with at least one empty line on each side of the join.
func (l leadList) insert(at int, row leadRow) leadList {
	if row.Blanks < 1 {
		row.Blanks = 1
	}
	out := append(leadList{}, l[:at+1]...)
	if at >= 0 && out[at].Blanks < 1 && out[at].Text != "" {
		out[at].Blanks = 1
	}
	out = append(out, row)
	return append(out, l[at+1:]...)
}

// placeAfter is where a part that followed key goes: after that key, else before the first released
// section, else last.
func (l leadList) placeAfter(key string) int {
	for i := len(l) - 1; i >= 0; i-- {
		if l[i].Key == key {
			return i
		}
	}
	for i := range l {
		if strings.HasPrefix(l[i].Key, "[") {
			return i - 1
		}
	}
	return len(l) - 1
}

// text joins the list, with tail empty lines at its end.
func (l leadList) text(tail int) string {
	parts := make([]leadPart, len(l))
	for i, r := range l {
		parts[i] = r.leadPart
	}
	if len(parts) > 0 {
		parts[len(parts)-1].Blanks = tail
	}
	return leadJoin(parts)
}

// leadMerge is a three-way merge of one part's text; clean is false when it is not.
type leadMerge func(ours, base, theirs string) (merged string, clean bool, err error)

// leadApply puts one member's changes on a list. row names the refusals; the changelog's new parts go where
// the member put them, the backlog's go last.
func leadApply(l leadList, delta []leadChange, member, row, path string, merge leadMerge, note func(string)) (leadList, error) {
	for _, c := range delta {
		if strings.HasPrefix(c.Key, leadPlaceName) {
			continue // the member's own release text, which goes into the release's section
		}
		name := leadKeyName(c.Key)
		at := l.find(c.Key)
		if c.Op == "A" {
			if at >= 0 {
				return nil, leadRefuse(row, fmt.Sprintf("%s: %s is added by member %s and is already there from %s", path, name, member, l[at].Who), "",
					fmt.Sprintf("the owner of %s takes another id, or builds on the other's commit", member))
			}
			to := len(l) - 1
			if path == leadChangelogPath {
				to = l.placeAfter(c.Prev)
			}
			l = l.insert(to, leadRow{c.Now, member})
			continue
		}
		if at < 0 {
			return nil, leadRefuse(row, fmt.Sprintf("%s: %s is changed by member %s and is no longer there: the base or an earlier member took it out", path, name, member), "",
				fmt.Sprintf("the owner of %s rebases it", member))
		}
		who := member
		if l[at].Who != leadFromBase {
			who = l[at].Who + "," + member
		}
		switch {
		case l[at].Text == c.Was.Text && c.Op == "D":
			l = append(append(leadList{}, l[:at]...), l[at+1:]...)
		case l[at].Text == c.Was.Text:
			l[at].Text, l[at].Who = c.Now.Text, who
		case c.Op == "D":
			return nil, leadRefuse(row, fmt.Sprintf("%s: %s is taken out by member %s and changed by %s", path, name, member, l[at].Who), "", "the two owners settle it in one commit")
		default:
			merged, clean, err := merge(l[at].Text, c.Was.Text, c.Now.Text)
			if err != nil {
				return nil, err
			}
			if !clean {
				return nil, leadRefuse(row, fmt.Sprintf("%s: %s is changed by both %s and %s, and the three-way merge is not clean", path, name, l[at].Who, member), "",
					"one of the two owners builds on the other's commit")
			}
			note(fmt.Sprintf("%s: %s is changed by %s and %s; the three-way merge is clean", path, name, l[at].Who, member))
			l[at].Text, l[at].Who = merged, who
		}
	}
	return l, nil
}

// leadBlockBody is a section's text without its heading line and the empty lines under it.
func leadBlockBody(text string) string {
	_, body, _ := strings.Cut(text, "\n")
	return strings.TrimLeft(body, "\n")
}

// leadOwnBlock finds a member's own release text: has is false when it wrote none; inherited is the text of
// the block it was made on and edits, "" when it adds one.
func leadOwnBlock(parent, member []leadPart, name string) (own, inherited string, has bool, bad *leadRefusal) {
	held := map[string]bool{}
	np, nm, no := 0, 0, 0
	was, is := "", ""
	for _, p := range parent {
		if p.ID == leadPlaceName {
			np++
			held[p.Text] = true
			was = p.Text
		}
	}
	for _, p := range member {
		if p.ID == leadPlaceName {
			nm++
			if !held[p.Text] {
				no++
				is = p.Text
			}
		}
	}
	read := fmt.Sprintf("%d in the member, %d in its parent", nm, np)
	if nm-np > 1 || no > 1 || (no == 1 && np > 1 && nm <= np) {
		return "", "", false, leadRefuse("S6", fmt.Sprintf("member %s holds %d release sections of its own in %s", name, no, leadChangelogPath), read,
			fmt.Sprintf("its owner puts the member's sections under one `## %s` heading", leadPlaceName))
	}
	if nm < np {
		return "", "", false, leadRefuse("S6", fmt.Sprintf("member %s takes out a release section it inherits", name), read, "its owner puts the section back")
	}
	if no == 0 {
		return "", "", false, nil
	}
	if nm == np {
		inherited = leadBlockBody(was)
	}
	return leadBlockBody(is), inherited, true, nil
}

// leadAddBlock puts a member's own release text on the release's. under names the members it was made on.
// gave says whether it adds or changes anything.
func leadAddBlock(l leadList, own, inherited, member string, under map[string]bool, members int, merge leadMerge, note func(string)) (out leadList, gave bool, err error) {
	was, bad := leadCut(leadCutBlock, []byte(inherited), "the inherited release section of "+member)
	if bad != nil {
		return nil, false, bad
	}
	is, bad := leadCut(leadCutBlock, []byte(own), "the release section of "+member)
	if bad != nil {
		return nil, false, bad
	}
	delta := leadDelta(was, is)
	for _, c := range delta {
		name := leadKeyName(c.Key)
		if c.Key == leadPrelude && c.Op != "D" && c.Now.Text != "" && members > 1 {
			return nil, false, leadRefuse("S6", fmt.Sprintf("member %s writes release text above its first `### ` heading, and the release has %d members", member, members),
				fmt.Sprintf("%d such line(s)", strings.Count(c.Now.Text, "\n")), "its owner puts that text under a `### ` heading")
		}
		if c.Op == "A" || (c.Op == "C" && c.Was.Text == "") {
			l = append(l, leadRow{leadPart{Key: c.Key, ID: c.Now.ID, Text: c.Now.Text, Blanks: 1}, member})
			continue
		}
		at := -1
		for i := range l {
			if !under[l[i].Who] {
				continue
			}
			if l[i].Text == c.Was.Text {
				at = i
				break
			}
			if l[i].Key == c.Key && at < 0 {
				at = i
			}
		}
		if at < 0 {
			return nil, false, leadRefuse("S4", fmt.Sprintf("member %s edits the section '%s' it inherits, and the release's text no longer holds it", member, name), "", "its owner rebuilds the member")
		}
		switch {
		case l[at].Text == c.Was.Text && c.Op == "D":
			note(fmt.Sprintf("member %s takes out the section '%s' that %s wrote", member, name, l[at].Who))
			l = append(append(leadList{}, l[:at]...), l[at+1:]...)
			continue
		case l[at].Text == c.Was.Text:
			note(fmt.Sprintf("member %s edits the section '%s' that %s wrote; the release takes the edit", member, name, l[at].Who))
			l[at].Text = c.Now.Text
			continue
		case c.Op == "C":
			merged, clean, err := merge(l[at].Text, c.Was.Text, c.Now.Text)
			if err != nil {
				return nil, false, err
			}
			if clean {
				l[at].Text = merged
				continue
			}
		}
		return nil, false, leadRefuse("S4", fmt.Sprintf("the section '%s' of %s is changed by %s and by another member, and the three-way merge is not clean", name, l[at].Who, member), "",
			"one of the owners builds on the other's commit")
	}
	return l, len(delta) > 0, nil
}

// leadStampText sets the version on a part's status lines.
func leadStampText(text, version string) string {
	if !strings.Contains(text, backlogPlaceholder) {
		return text
	}
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		if leadStatusRe.MatchString(l) {
			lines[i] = strings.ReplaceAll(l, "v"+backlogPlaceholder, "v"+version)
		}
	}
	return strings.Join(lines, "\n")
}

// leadPlaceholders counts the status lines of a text whose version is still the placeholder.
func leadPlaceholders(text []byte) int { return len(leadStatusPlaceRe.FindAllIndex(text, -1)) }

// leadFile is one file of one commit.
type leadFile struct {
	Data []byte
	Has  bool
}

// leadLedgers are the three files a release rebuilds.
type leadLedgers struct{ Changelog, Backlog, Archive leadFile }

// leadMemberText is one member: its files and its parent's.
type leadMemberText struct {
	SHA, Short, Parent string
	Its, Was           leadLedgers
}

func leadSame(a, b leadFile) bool { return a.Has == b.Has && string(a.Data) == string(b.Data) }

func leadTail(parts []leadPart) int { return parts[len(parts)-1].Blanks }

// leadBuild makes the release's three files. date is the release's day; a "" version releases none.
func leadBuild(from leadLedgers, members []leadMemberText, version, date string, merge leadMerge, note func(string)) (leadLedgers, error) {
	type file struct {
		path, kind, row string
		of              func(l *leadLedgers) *leadFile
		list            leadList
		tail            int
	}
	files := []*file{
		{path: leadChangelogPath, kind: leadCutChangelog, row: "S4", of: func(l *leadLedgers) *leadFile { return &l.Changelog }},
		{path: leadBacklogPath, kind: leadCutBacklog, row: "S9", of: func(l *leadLedgers) *leadFile { return &l.Backlog }},
		{path: leadArchivePath, kind: leadCutBacklog, row: "S9", of: func(l *leadLedgers) *leadFile { return &l.Archive }},
	}
	for _, f := range files {
		parts, bad := leadCut(f.kind, f.of(&from).Data, f.path+" of the base")
		if bad != nil {
			return leadLedgers{}, bad
		}
		f.list, f.tail = leadListOf(parts), leadTail(parts)
	}
	var block leadList
	var none []string
	under := map[string]map[string]bool{} // by commit: the members at and below it, by short name
	for i := range members {
		m := &members[i]
		below := map[string]bool{}
		for s := range under[m.Parent] {
			below[s] = true
		}
		gave := false
		for _, f := range files {
			is, was := f.of(&m.Its), f.of(&m.Was)
			if leadSame(*is, *was) {
				continue
			}
			wp, bad := leadCut(f.kind, was.Data, f.path+" of the parent of "+m.Short)
			if bad != nil {
				return leadLedgers{}, bad
			}
			mp, bad := leadCut(f.kind, is.Data, f.path+" of "+m.Short)
			if bad != nil {
				return leadLedgers{}, bad
			}
			if f.kind == leadCutChangelog {
				own, inherited, has, bad := leadOwnBlock(wp, mp, m.Short)
				if bad != nil {
					return leadLedgers{}, bad
				}
				if has {
					if version == "" {
						return leadLedgers{}, leadRefuse("S6", fmt.Sprintf("member %s holds release text in %s and the release has no version", m.Short, f.path),
							fmt.Sprintf("%d line(s)", strings.Count(own, "\n")), "give --version, or its owner takes the section out")
					}
					var err error
					if block, gave, err = leadAddBlock(block, own, inherited, m.Short, below, len(members), merge, note); err != nil {
						return leadLedgers{}, err
					}
				}
			} else if version == "" {
				if n, p := leadPlaceholders(is.Data), leadPlaceholders(was.Data); n > p {
					return leadLedgers{}, leadRefuse("S6", fmt.Sprintf("member %s writes a v%s status line in %s and the release has no version", m.Short, backlogPlaceholder, f.path),
						fmt.Sprintf("%d such line(s) in the member, %d in its parent", n, p), "give --version, or its owner writes no close")
				}
			}
			var err error
			if f.list, err = leadApply(f.list, leadDelta(wp, mp), m.Short, f.row, f.path, merge, note); err != nil {
				return leadLedgers{}, err
			}
		}
		below[m.Short] = true
		under[m.SHA] = below
		if !gave {
			none = append(none, m.Short)
		}
	}
	if version != "" {
		if len(block) == 0 {
			return leadLedgers{}, leadRefuse("S6", fmt.Sprintf("no member holds release text in %s, so the section of %s would be empty", leadChangelogPath, version),
				fmt.Sprintf("%d member(s) read: %s", len(members), strings.Join(none, " ")), fmt.Sprintf("a member's owner adds a `## %s` section, or stamp without --version", leadPlaceName))
		}
		if len(none) > 0 {
			note("no release text from " + strings.Join(none, " "))
		}
		log := files[0]
		key := "[" + version + "]"
		if log.list.find(key) >= 0 {
			return leadLedgers{}, leadRefuse("S5", fmt.Sprintf("%s already has a section `## %s`", leadChangelogPath, key), "", "stamp with the next version")
		}
		text := "## " + key + " - " + date + "\n"
		for _, r := range block {
			if r.Text != "" {
				text += "\n" + r.Text
			}
		}
		before := leadPrelude
		for _, r := range log.list {
			if strings.HasPrefix(r.Key, "[") {
				break
			}
			before = r.Key
		}
		log.list = log.list.insert(log.list.placeAfter(before), leadRow{leadPart{Key: key, ID: key, Text: text, Blanks: 1}, "release"})
		for _, f := range files[1:] {
			for i := range f.list {
				if f.list[i].Who != leadFromBase {
					f.list[i].Text = leadStampText(f.list[i].Text, version)
				}
			}
		}
	}
	out := leadLedgers{}
	for _, f := range files {
		tail := f.tail
		if !f.of(&from).Has {
			if len(f.list) < 2 {
				continue
			}
			tail = 0
		}
		*f.of(&out) = leadFile{Data: []byte(f.list.text(tail)), Has: true}
	}
	return out, nil
}

// leadPlainSubject is a subject without the placeholder or the version it opens with.
func leadPlainSubject(subject, version string) string {
	for _, sep := range []string{": ", " \u2014 ", " "} {
		if s, ok := strings.CutPrefix(subject, backlogPlaceholder+sep); ok {
			subject = s
			break
		}
	}
	if version != "" {
		subject = strings.TrimPrefix(subject, version+": ")
	}
	return subject
}

// leadMemberMessage is one member as the release's message tells it.
type leadMemberMessage struct{ SHA, Subject, Body string }

// leadMessage writes the release's subject and body. subject "" takes the first member's; sections is how
// many `### ` lines the release adds to the changelog. An empty subject is an error.
func leadMessage(version, subject string, members []leadMemberMessage, candidates []string, sections int) (subj, body string, err error) {
	if subject == "" && len(members) > 0 {
		subject = members[0].Subject
	}
	if subject = leadPlainSubject(subject, version); subject == "" {
		return "", "", fmt.Errorf("the release's subject is empty")
	}
	if subj = subject; version != "" {
		subj = version + ": " + subject
	}
	var lines, trailers []string
	for _, m := range members {
		lines = append(lines, "== "+leadPlainSubject(m.Subject, version)+" ==", "")
		var own []string
		for _, l := range strings.Split(m.Body, "\n") {
			if leadTrailerRe.MatchString(base.LowerASCII(l)) {
				trailers = append(trailers, l)
			} else {
				own = append(own, l)
			}
		}
		if text := strings.Trim(strings.Join(own, "\n"), "\n"); text != "" {
			lines = append(lines, text, "")
		}
	}
	if len(candidates) > 0 {
		lines = append(append(lines, candidates...), "")
	}
	if len(members) >= 2 || sections >= 2 {
		lines = append(lines, "Members (commit, subject):")
		for _, m := range members {
			lines = append(lines, "- "+m.SHA+" "+leadPlainSubject(m.Subject, version))
		}
		lines = append(lines, "")
	}
	seen := map[string]bool{}
	for _, t := range trailers {
		if !seen[t] {
			seen[t] = true
			lines = append(lines, t)
		}
	}
	return subj, strings.TrimRight(strings.Join(lines, "\n"), "\n") + "\n", nil
}
