package steer

import (
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// SessionEnv is the variable the harness gives every command it starts: the session's id.
const SessionEnv = "CLAUDE_CODE_SESSION_ID"

const transcriptSuffix = ".jsonl"

// Corpus names what is read: one transcript file, or every transcript file of one directory.
type Corpus struct {
	Transcript string
	Dir        string
}

// HoldsTranscript says whether a directory is a corpus: whether it holds a name ending in .jsonl that can be read
// and does not open with a dot. A directory of that name counts, though nothing is read from it, so a caller with a
// second place does not go on to it. A dot-named file is read as a member of a directory that counts by another.
func HoldsTranscript(w base.World, dir string) bool {
	if dir == "" {
		return false
	}
	if st, err := w.FS.Stat(dir); err != nil || !st.IsDir {
		return false
	}
	names, err := w.FS.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, n := range names {
		if strings.HasPrefix(n, ".") || !strings.HasSuffix(n, transcriptSuffix) {
			continue
		}
		p := under(dir, n)
		st, err := w.FS.Stat(p)
		if err != nil || !st.IsDir && !st.IsRegular {
			continue
		}
		if st.IsDir {
			_, err = w.FS.ReadDir(p)
		} else {
			_, err = w.FS.ReadTail(p, 0)
		}
		if err == nil {
			return true
		}
	}
	return false
}

// DeriveCorpus is this session's corpus when no flag names one: the session's transcript file, or with
// dir its directory. It answers only for a session of this project.
func DeriveCorpus(w base.World, dir bool) (Corpus, error) {
	file, err := record.TranscriptLocate(w, w.Env(SessionEnv))
	if err != nil {
		return Corpus{}, err
	}
	if dir {
		return Corpus{Dir: filepath.Dir(file)}, nil
	}
	return Corpus{Transcript: file}, nil
}

// opened is a corpus as it is read: its members, and what a lower bound left out.
type opened struct {
	id       string   // the corpus as an absolute path
	beside   string   // the directory a session's transcript would stand in
	single   bool     // one named file
	files    []string // the members read, in name order
	mtimes   map[string]int64
	excluded int // members last written before the lower bound
}

func (c Corpus) check() error {
	if (c.Transcript == "") == (c.Dir == "") {
		return errors.New("name the corpus once: a transcript file or a transcript directory")
	}
	return nil
}

// absolute is the path as the caller named it, from the working directory when it is relative. Nothing in
// it is cleaned: a ".." after a link means what the system says it means, and only the system is asked.
func absolute(w base.World, p string) string {
	if strings.HasPrefix(p, "/") {
		return p
	}
	return w.Cwd + "/" + p
}

// under is a name in a directory, the directory as the caller named it. filepath.Join would drop a ".."
// from it as text and name a file in another directory.
func under(dir, name string) string {
	return strings.TrimRight(dir, "/") + "/" + name
}

// besideOf is the directory a named file stands in, as the caller named it: the path up to its last name.
func besideOf(file string) string {
	cut := strings.LastIndex(file, "/")
	switch {
	case cut < 0:
		return "."
	case strings.TrimRight(file[:cut], "/") == "":
		return "/"
	}
	return file[:cut]
}

// open lists the corpus's members. With a lower bound over a directory, a member last written before it is
// left out and counted: it cannot hold a record at or after the bound.
func (c Corpus) open(w base.World, since bound) (opened, error) {
	if err := c.check(); err != nil {
		return opened{}, err
	}
	if c.Transcript != "" {
		st, err := w.FS.Stat(c.Transcript)
		if err != nil || st.IsDir {
			return opened{}, fmt.Errorf("the transcript %s cannot be read", base.ShownName(c.Transcript))
		}
		return opened{id: absolute(w, c.Transcript), beside: besideOf(c.Transcript), single: true,
			files: []string{c.Transcript}, mtimes: map[string]int64{c.Transcript: st.ModTime.UnixMilli()}}, nil
	}
	if st, err := w.FS.Stat(c.Dir); err != nil || !st.IsDir {
		return opened{}, fmt.Errorf("the transcript directory %s cannot be read", base.ShownName(c.Dir))
	}
	names, err := w.FS.ReadDir(c.Dir)
	if err != nil {
		return opened{}, fmt.Errorf("the transcript directory %s cannot be read: %w", base.ShownName(c.Dir), err)
	}
	o := opened{id: absolute(w, c.Dir), beside: c.Dir, mtimes: map[string]int64{}}
	sort.Strings(names)
	for _, n := range names {
		if !strings.HasSuffix(n, transcriptSuffix) {
			continue
		}
		p := under(c.Dir, n)
		st, err := w.FS.Stat(p)
		if err == nil && st.IsDir {
			continue
		}
		if err == nil {
			o.mtimes[p] = st.ModTime.UnixMilli()
			if since.set && o.mtimes[p] < since.ms {
				o.excluded++
				continue
			}
		}
		o.files = append(o.files, p)
	}
	return o, nil
}

// onDisk: the session's transcript stands beside the corpus.
func (o opened) onDisk(w base.World) func(session string) bool {
	return func(session string) bool {
		_, err := w.FS.Stat(under(o.beside, session+transcriptSuffix))
		return err == nil
	}
}

// member is what one transcript gives the citation: how many of the lead's records it holds, the ids of its
// questions to the operator, and its tuples.
type member struct {
	count        int
	asked        []string
	tuples       []tuple
	recs         []rec         // kept only for the audit
	damaged      int           // lines left out because they hold no whole JSON object, less one still being written
	firstDamaged int           // the number of the first of them
	lost         []damagedLine // every such line, one still being written too
	foreign      bool          // the file has records, and every one is a subagent's
}

// reader reads each member whole, once, one at a time.
type reader struct {
	w      base.World
	origin Origin
	zone   *time.Location
	keep   bool // keep the records, for the audit
	typed  bool // the corpus is the one file the caller named, which is opened whatever it is
	// see gets every record of the lead, in corpus order, as it is read: the record's file, and the answers it carries.
	see    func(file string, r rec, answers []answerBlock)
	mtimes map[string]int64 // when each member was last written, for the span of a damaged line; nil for none known
	cache  map[string]*member
	failed map[string]error
}

func newReader(w base.World, o Origin, typed bool) *reader {
	return &reader{w: w, origin: o, zone: LocalZone(w), typed: typed, cache: map[string]*member{}, failed: map[string]error{}}
}

// read gives a member. One that cannot be read is an error, at every later use too: an answer is never
// taken over a corpus with a hole in it. A member that a listing gave and that is no plain file is never opened.
func (rd *reader) read(path string) (*member, error) {
	if m, ok := rd.cache[path]; ok {
		return m, nil
	}
	if err, ok := rd.failed[path]; ok {
		return nil, err
	}
	from := func(p string) ([]byte, error) { return base.ReadPlain(rd.w.FS, p) }
	if rd.typed {
		from = rd.w.FS.ReadFile
	}
	data, err := from(path)
	if err != nil {
		err = fmt.Errorf("the transcript %s cannot be read: %w", base.ShownName(path), err)
		rd.failed[path] = err
		return nil, err
	}
	// The session marker in force before each line, from the raw lines: a damaged line counts.
	before := map[int]Marker{}
	mark := MarkerNone
	if rd.keep {
		record.TranscriptEachLine(data, func(n int, line []byte) {
			before[n] = mark
			if m := SessionLineMarker(line); m != MarkerNone {
				mark = m
			}
		})
	}
	lines, _ := record.TranscriptParse(data, record.TranscriptOptions{})
	var written bound
	written.ms, written.set = rd.mtimes[path]
	m := &member{lost: damagedLines(data, lines, written, rd.zone)}
	for _, d := range m.lost {
		if d.cut {
			continue
		}
		if m.damaged++; m.damaged == 1 {
			m.firstDamaged = d.n
		}
	}
	for _, l := range lines {
		if sidechain(l) {
			continue
		}
		r := newRec(l, rd.zone)
		r.before = before[l.N]
		m.count++
		t, citable := tupleOf(r, rd.origin)
		if rd.see != nil {
			rd.see(path, r, t.blocks)
		}
		for _, b := range r.blocks {
			if b.kind == "tool_use" && b.name == "AskUserQuestion" {
				m.asked = append(m.asked, b.id)
			}
		}
		if citable {
			m.tuples = append(m.tuples, t)
		}
		if rd.keep {
			m.recs = append(m.recs, r)
		}
	}
	m.foreign = m.count == 0 && len(lines) > 0
	rd.cache[path] = m
	return m, nil
}

// candidates resolves a set of members against that set's own questions.
func (rd *reader) candidates(files []string, partial bool) (count int, cands []candidate, err error) {
	asked := map[string]bool{}
	var tuples []tuple
	for _, f := range files {
		m, err := rd.read(f)
		if err != nil {
			return 0, nil, err
		}
		count += m.count
		for _, id := range m.asked {
			asked[id] = true
		}
		tuples = append(tuples, m.tuples...)
	}
	return count, resolve(tuples, asked, partial), nil
}
