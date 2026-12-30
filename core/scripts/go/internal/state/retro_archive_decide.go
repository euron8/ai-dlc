package state

import (
	"bytes"
	"errors"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// Moving whole entries of a file to its archive.

// retroArchiveRule says what an entry of one file is. An entry starts at a heading of level min to max that
// carries a listed id as a whole word. It ends at the next heading that is at or above its own level, or at
// level max or above with a first word that opens with head, a leading `[` left out; an empty head is every
// heading. So a plain subheading travels with its entry, and an entry one level down that carries an id of its
// own does not.
type retroArchiveRule struct {
	label, live, archive string // the word it prints, and the two files from the root
	min, max             int
	head                 string
	stays                string // the status of an entry that never leaves the live file; "" is none
}

// retroBlock is the text from one start to the next, with the listed ids its heading carries.
type retroBlock struct {
	text []byte
	ids  []string
}

// retroBlocks cuts a file into blocks. Joined, they are the file.
func retroBlocks(data []byte, r retroArchiveRule, listed map[string]bool) []retroBlock {
	var out []retroBlock
	level, start := r.max, 0
	var ids []string
	for pos := 0; pos < len(data); {
		end := len(data)
		if i := bytes.IndexByte(data[pos:], '\n'); i >= 0 {
			end = pos + i + 1
		}
		if n, words := retroHeading(string(bytes.TrimSuffix(data[pos:end], []byte("\n")))); n > 0 {
			if n <= level || n <= r.max && strings.HasPrefix(strings.TrimPrefix(words, "["), r.head) {
				if pos > start {
					out = append(out, retroBlock{data[start:pos], ids})
				}
				level, start, ids = n, pos, nil
				if n >= r.min && n <= r.max {
					ids = retroListedIn(words, listed)
				}
			}
		}
		pos = end
	}
	if len(data) > start {
		out = append(out, retroBlock{data[start:], ids})
	}
	return out
}

// retroHeading is a heading line's level and what follows its hashes and one space; 0 for another line.
func retroHeading(l string) (level int, words string) {
	n := 0
	for n < len(l) && l[n] == '#' {
		n++
	}
	if n == 0 || n == len(l) || l[n] != ' ' {
		return 0, ""
	}
	return n, l[n+1:]
}

func retroIDByte(c byte) bool { return base.IsAlnumC(c) || c == '_' || c == '.' || c == '-' }

// retroListedIn is the listed ids that stand in a text as whole words, in order.
func retroListedIn(text string, listed map[string]bool) []string {
	var out []string
	for i := 0; i < len(text); {
		j := i
		for j < len(text) && retroIDByte(text[j]) {
			j++
		}
		if j > i && listed[text[i:j]] {
			out = append(out, text[i:j])
		}
		i = j + 1
	}
	return out
}

// retroIDList is the ids of an ids file: one a line, each once, in order.
func retroIDList(data []byte) []string {
	var out []string
	for _, l := range retroLines(string(data)) {
		if l != "" && !retroHas(out, l) {
			out = append(out, l)
		}
	}
	return out
}

// retroBare is an entry less the blank lines that separate it from the next one: they are no part of what is
// compared.
func retroBare(entry []byte) string { return string(bytes.TrimRight(entry, "\n")) }

// retroArchivePlan is what a move does.
type retroArchivePlan struct {
	keep    []byte   // the live file afterwards
	moved   []byte   // what the archive gets
	dropped []byte   // entries the archive already holds, taken out of the live file only
	unknown []string // listed ids no heading of either file carries
	done    []string // listed ids only the archive has
	both    []string // listed ids whose entry stands in both files with different text
	gone    []string // each entry that leaves the live file, in order
}

// retroArchiveDecide plans the move of the listed entries. An entry that stands in both files with the same
// text is left over from a move that was cut short after its first write.
func retroArchiveDecide(live, archive []byte, r retroArchiveRule, ids []string) retroArchivePlan {
	listed := map[string]bool{}
	for _, id := range ids {
		listed[id] = true
	}
	inArchive, archived := map[string]bool{}, map[string]bool{}
	for _, b := range retroBlocks(archive, r, listed) {
		for _, id := range b.ids {
			inArchive[id] = true
			archived[retroBare(b.text)] = true
		}
	}
	var p retroArchivePlan
	inLive := map[string]bool{}
	for _, b := range retroBlocks(live, r, listed) {
		if len(b.ids) == 0 {
			p.keep = append(p.keep, b.text...)
			continue
		}
		both := false
		for _, id := range b.ids {
			inLive[id] = true
			both = both || inArchive[id]
		}
		switch {
		case archived[retroBare(b.text)]:
			p.dropped = append(p.dropped, b.text...)
			p.gone = append(p.gone, retroBare(b.text))
		case both:
			for _, id := range b.ids {
				if inArchive[id] && !retroHas(p.both, id) {
					p.both = append(p.both, id)
				}
			}
		default:
			p.moved = append(p.moved, b.text...)
			p.gone = append(p.gone, retroBare(b.text))
		}
	}
	for _, id := range ids {
		switch {
		case inLive[id]:
		case inArchive[id]:
			p.done = append(p.done, id)
		default:
			p.unknown = append(p.unknown, id)
		}
	}
	return p
}

// retroStaying is each record of the listed live entries whose status keeps it where it is (held), and each other one
// with a status field below a heading of level one (cut), where its entry ends: that field would stay behind and become
// the status of the entry above. Each is given as the ids of its entry and a line. The whole file is read as
// `check suppressions` reads it, and only when it holds a listed entry; an error means its entries cannot be told apart.
func retroStaying(live []byte, r retroArchiveRule, ids []string) (held, cut []string, err error) {
	if r.stays == "" {
		return nil, nil, nil
	}
	listed := map[string]bool{}
	for _, id := range ids {
		listed[id] = true
	}
	var owner []string // per line: the listed ids of the entry it is in
	hit := false
	for _, b := range retroBlocks(live, r, listed) {
		hit = hit || len(b.ids) > 0
		for n := retroLineCount(b.text); n > 0; n-- {
			owner = append(owner, strings.Join(b.ids, " "))
		}
	}
	if !hit {
		return nil, nil, nil
	}
	doc, err := record.SuppressEntriesParse(live)
	if err != nil {
		return nil, nil, err
	}
	at := func(ids string, line int) string { return ids + " (line " + strconv.Itoa(line) + ")" }
	for _, e := range doc.Group(record.SuppressGroupField) {
		ids := owner[e.Line-1]
		if ids == "" {
			continue
		}
		if e.Status == r.stays {
			held = append(held, at(ids, e.Line))
			continue
		}
		for _, s := range e.Statuses {
			if owner[s.Line-1] == "" {
				cut = append(cut, at(ids, s.Line))
			}
		}
	}
	return held, cut, nil
}

// retroAppend is a file with text added at its end, each on lines of its own.
func retroAppend(file, text []byte) []byte {
	out := append([]byte(nil), file...)
	if len(out) > 0 && out[len(out)-1] != '\n' {
		out = append(out, '\n')
	}
	out = append(out, text...)
	if len(text) > 0 && text[len(text)-1] != '\n' {
		out = append(out, '\n')
	}
	return out
}

var errRetroMoved = errors.New("the entries that were archived were edited while they were being moved; the archive holds them as they were; run it again")

// retroArchiveRest takes the entries of a plan out of the live file as it stands now. Every one must still read
// as it did: what the archive was given must be what the live file loses.
func retroArchiveRest(now []byte, r retroArchiveRule, ids, gone []string) ([]byte, error) {
	listed := map[string]bool{}
	for _, id := range ids {
		listed[id] = true
	}
	var keep []byte
	for _, b := range retroBlocks(now, r, listed) {
		switch {
		case len(b.ids) == 0:
			keep = append(keep, b.text...)
		case len(gone) == 0 || retroBare(b.text) != gone[0]:
			return nil, errRetroMoved
		default:
			gone = gone[1:]
		}
	}
	if len(gone) > 0 {
		return nil, errRetroMoved
	}
	return keep, nil
}
