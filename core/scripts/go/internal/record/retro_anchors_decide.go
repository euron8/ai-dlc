package record

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// What the retro does with the anchors file: it renders the header again, gives the sprint an entry whose commit
// is not known yet, keeps the newest entries and moves the older ones to the archive, and fills the commit in once
// the retro is merged. The entries are those CloseAnchorsParse finds.

// RetroAnchorsPart is one entry as it stands in a file, with every line up to the next entry.
type RetroAnchorsPart struct{ Sprint, Text string }

// RetroAnchorsPlan is the anchors file as it is to be, and what leaves it.
type RetroAnchorsPlan struct {
	Text    string
	Added   bool               // the sprint got an entry; false when the file or its archive has one
	Entries int                // in Text and Moved together
	Moved   []RetroAnchorsPart // the older entries, oldest first
}

const retroAnchorsPending = "PENDING"

var (
	retroAnchorsShaRe  = regexp.MustCompile(`^(-?[ \t]+)sha:[ \t]*` + retroAnchorsPending + `.*$`)
	retroAnchorsTimeRe = regexp.MustCompile(`^(-?[ \t]+)closed_at:[ \t]*` + retroAnchorsPending + `.*$`)
)

// RetroAnchorsAdd plans the entry of a sprint. live and archived are the two files' texts, "" for one that is not
// there; keep is how many entries stay. A text whose header or lines cannot be told is an error.
func RetroAnchorsAdd(live, archived, label, sprint string, keep int) (RetroAnchorsPlan, error) {
	text, err := retroAnchorsHeader(live, label)
	if err != nil {
		return RetroAnchorsPlan{}, err
	}
	parts, _, err := retroAnchorsParts(text, label)
	if err != nil {
		return RetroAnchorsPlan{}, err
	}
	old, _, err := retroAnchorsParts(archived, label)
	if err != nil {
		return RetroAnchorsPlan{}, fmt.Errorf("the archive: %w", err)
	}
	p := RetroAnchorsPlan{Text: text}
	if !retroAnchorsHas(parts, sprint) && !retroAnchorsHas(old, sprint) {
		p.Text, p.Added = retroAnchorsInsert(text, label, sprint), true
	}
	parts, from, err := retroAnchorsParts(p.Text, label)
	if err != nil {
		return RetroAnchorsPlan{}, err
	}
	p.Entries = len(parts)
	if n := len(parts) - keep; n > 0 {
		p.Moved = parts[:n]
		p.Text = p.Text[:from[0]] + p.Text[from[n]:]
	}
	return p, nil
}

// retroAnchorsHeader is the text with the generated header as it is rendered now, in the place of the one it has
// or, when it has none, before the rest.
func retroAnchorsHeader(text, label string) (string, error) {
	header := CloseAnchorsRender(label)
	if text == "" {
		return header + "\n## Entries\n\n```yaml\n```\n", nil
	}
	doc := CloseAnchorsParse(text, label)
	marks := strings.Count(text, "<!-- BEGIN GENERATED: "+label)
	from, to := doc.RegionStart, doc.RegionEnd
	switch {
	case marks == 0:
		return header + "\n" + text, nil
	case marks == 1 && doc.HasBefore:
		from, to = doc.BeforeStart, doc.BeforeEnd
	case marks == 1 && doc.HasRegion:
	default:
		return "", fmt.Errorf("its generated header is opened %d time(s) and cannot be told from the rest: a marker line was changed, or is not closed", marks)
	}
	return text[:from] + strings.TrimSuffix(header, "\n") + text[to:], nil
}

// retroAnchorsParts cuts a text into its entries; from is where each one starts.
func retroAnchorsParts(text, label string) (parts []RetroAnchorsPart, from []int, err error) {
	entries := CloseAnchorsParse(text, label).Entries
	line, at := 1, 0
	for _, e := range entries {
		for ; line < e.Line; line++ {
			at += strings.IndexByte(text[at:], '\n') + 1
		}
		if n := len(from); text[at] != '-' || n > 0 && from[n-1] == at {
			return nil, nil, fmt.Errorf("line %d holds a line end inside it, so its entry cannot be cut out", e.Line)
		}
		from = append(from, at)
	}
	for i, e := range entries {
		end := len(text)
		if i+1 < len(from) {
			end = from[i+1]
		}
		parts = append(parts, RetroAnchorsPart{Sprint: retroAnchorsNumber(e.Get("sprint")), Text: text[from[i]:end]})
	}
	return parts, from, nil
}

// retroAnchorsNumber is a sprint number with no zero before it.
func retroAnchorsNumber(v string) string {
	if n := strings.TrimLeft(v, "0"); n != "" || v == "" {
		return n
	}
	return "0"
}

func retroAnchorsHas(parts []RetroAnchorsPart, sprint string) bool {
	for _, p := range parts {
		if p.Sprint == sprint {
			return true
		}
	}
	return false
}

// retroAnchorsInsert puts the sprint's entry before the last code fence under the header, as the newest: when
// another entry stands below that fence, or there is none, it goes in a block of its own at the end.
func retroAnchorsInsert(text, label, sprint string) string {
	entry := "- sprint: " + sprint + "\n  sha: " + retroAnchorsPending + "\n  closed_at: " + retroAnchorsPending + "\n"
	doc := CloseAnchorsParse(text, label)
	fence, last := -1, 0
	for at, line := 0, 1; at < len(text); line++ {
		if strings.HasPrefix(text[at:], "```") {
			fence = at
		}
		if n := len(doc.Entries); n > 0 && doc.Entries[n-1].Line == line {
			last = at
		}
		n := strings.IndexByte(text[at:], '\n')
		if n < 0 {
			break
		}
		at += n + 1
	}
	if fence > last {
		return text[:fence] + entry + text[fence:]
	}
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	return text + "```yaml\n" + entry + "```\n"
}

// RetroAnchorsArchive is the archive with the moved entries at its end. An entry it holds already, as an earlier
// call that did not end left it, is not added again; one it holds with other text is an error.
func RetroAnchorsArchive(archived, label string, moved []RetroAnchorsPart) (string, error) {
	have, _, err := retroAnchorsParts(archived, label)
	if err != nil {
		return "", err
	}
	out := archived
	if out == "" {
		out = "# Audit Anchors — Archive\n"
	}
	for _, m := range moved {
		held := false
		for _, h := range have {
			if h.Sprint != m.Sprint {
				continue
			}
			if strings.TrimRight(h.Text, "\n") != strings.TrimRight(m.Text, "\n") {
				return "", fmt.Errorf("the entry of sprint %s stands there with other text", m.Sprint)
			}
			held = true
		}
		if held {
			continue
		}
		if !strings.HasSuffix(out, "\n") {
			out += "\n"
		}
		out += m.Text
	}
	return out, nil
}

// RetroAnchorsHeld is what a sprint's newest entry says.
type RetroAnchorsHeld struct {
	Found         bool
	Sha, ClosedAt string
}

// RetroAnchorsFill writes the commit and the time into a sprint's entry where each still stands as pending. A value
// that is filled, and every other line, stays, and so does all that stands below the entry's code fence. held is the entry as it then is.
func RetroAnchorsFill(text, label, sprint, sha, when string) (out string, held RetroAnchorsHeld, err error) {
	parts, from, err := retroAnchorsParts(text, label)
	if err != nil {
		return "", held, err
	}
	var b strings.Builder
	at := 0
	for i, p := range parts {
		if p.Sprint != sprint {
			continue
		}
		b.WriteString(text[at:from[i]])
		at = from[i] + len(p.Text)
		ended := false
		for _, l := range strings.SplitAfter(p.Text, "\n") {
			body, end := strings.TrimSuffix(l, "\n"), l[len(strings.TrimSuffix(l, "\n")):]
			ended = ended || strings.HasPrefix(base.TrimSpaceC(body), "```")
			if !ended {
				if m := retroAnchorsShaRe.FindStringSubmatch(body); m != nil {
					body = m[1] + "sha: " + sha
				} else if m := retroAnchorsTimeRe.FindStringSubmatch(body); m != nil {
					body = m[1] + "closed_at: " + when
				}
			}
			b.WriteString(body + end)
		}
	}
	out = b.String() + text[at:]
	for _, e := range CloseAnchorsParse(out, label).Entries {
		if retroAnchorsNumber(e.Get("sprint")) == sprint {
			held = RetroAnchorsHeld{true, e.Get("sha"), e.Get("closed_at")}
		}
	}
	return out, held, nil
}

// RetroAnchorsDrop takes a sprint's entry out of an anchors file when it carries that close reason: its opening line and the
// field lines under it. Every other byte stays. dropped is false, and out the text as it was, when the sprint has no
// entry or one with another reason or none. An error is an entry that cannot be told from the rest.
func RetroAnchorsDrop(text, label, sprint, reason string) (out string, dropped bool, err error) {
	parts, from, err := retroAnchorsParts(text, label)
	if err != nil {
		return "", false, err
	}
	at := -1
	for i, p := range parts {
		if p.Sprint != sprint {
			continue
		}
		if at >= 0 {
			return "", false, fmt.Errorf("sprint %s has more than one entry", sprint)
		}
		at = i
	}
	entries := CloseAnchorsParse(text, label).Entries
	if at < 0 || entries[at].Get("close_reason") != reason {
		return text, false, nil
	}
	end := from[at]
	for i, l := range strings.SplitAfter(parts[at].Text, "\n") {
		if i > 0 && !closeAnchorsFieldRE.MatchString(strings.TrimRight(l, "\r\n")) {
			break
		}
		end += len(l)
	}
	out = text[:from[at]] + text[end:]
	// A field that stands apart from its entry would now be read as one of the entry before it.
	same := func(a, b CloseAnchorsEntry) bool { return maps.Equal(a.Fields, b.Fields) }
	if !slices.EqualFunc(CloseAnchorsParse(out, label).Entries, slices.Delete(slices.Clone(entries), at, at+1), same) {
		return "", false, fmt.Errorf("the entry of sprint %s does not stand in one piece", sprint)
	}
	return out, true, nil
}
