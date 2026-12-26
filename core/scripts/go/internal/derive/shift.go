package derive

import (
	"strings"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// The line-shift witness's reads and starts; shift_decide.go holds its rules.

// What a stale derivation's shift came to.
const (
	shiftNo    = iota // no witnessed shift: the derivation is stale
	shiftYes          // a recorded pure line shift
	shiftUnrun        // the text its line numbers point at could not be measured
)

// digest is git's object name for the lines, each ended by a newline; "" when git gave none.
func (s *starter) digest(lines []string) string {
	var b strings.Builder
	for _, l := range lines {
		b.WriteString(l)
		b.WriteByte('\n')
	}
	out, ok := s.start(base.Cmd{Argv: []string{"git", "-C", s.root, "hash-object", "--stdin"}, Stdin: []byte(b.String())})
	if !ok || out.Err != nil || out.Exit != 0 {
		return ""
	}
	return strings.TrimRight(string(out.Stdout), "\n")
}

// stripDigest is the digest of the lines with their numbers removed, "" when a line carries none.
func (s *starter) stripDigest(form string, lines []string) string {
	text, ok := shiftStrip(form, lines)
	if !ok {
		return ""
	}
	return s.digest(text)
}

// physDir is a directory's physical path, "" when it is none, and when it was asked for by another name than
// the stored one: no recorded shift is read for a file by a name it was not asked for by.
func (s *starter) physDir(p string) string {
	d, held, err := base.PhysicalPathHeld(s.w.FS, s.w.Cwd, p)
	if err != nil || !held || !s.isDir(d) {
		return ""
	}
	return d
}

// fileLines is a file of the root's tree as the comparison reads it; ok is false when it cannot be read.
func (s *starter) fileLines(root, file string) ([]string, bool) {
	p := file
	if !strings.HasPrefix(p, "/") {
		p = root + "/" + file
	}
	b, err := s.w.FS.ReadFile(p)
	if err != nil {
		return nil, false
	}
	ls := textLines(string(b))
	if !readable(ls, s.chars) {
		return nil, false
	}
	return normLines(ls, s.chars), true
}

// The inputs of the witness that the pull's two-tree run sets, and a plain run leaves empty.
type shiftInputs struct {
	Record string // the record to read; "" is the root's own
	Root   string // the tree the record's file names are relative to; "" is the root
}

// shiftAccepts judges a stale derivation: file is the artifact that holds it (the real file when a masked
// copy is being checked), nexp and nout its two normalised sides.
func (s *starter) shiftAccepts(in shiftInputs, file, command string, walks []segWalk, nexp, nout []string) (int, shiftShape) {
	var none shiftShape
	rec := in.Record
	if rec == "" {
		w := s.w
		w.Root = s.root
		rec = record.OwedPath(w)
	}
	text, err := record.OwedText(s.w, rec)
	if err != nil {
		return shiftNo, none
	}
	shape, ok := shiftForm(walks)
	if !ok {
		return shiftNo, none
	}
	root := in.Root
	if root == "" {
		root = s.root
	}
	if root = s.physDir(root); root == "" {
		return shiftNo, shape
	}
	dir, name := ".", file
	if i := strings.LastIndexByte(file, '/'); i >= 0 {
		dir, name = file[:i], file[i+1:]
		if dir == "" {
			dir = "/"
		}
	}
	if dir = s.physDir(dir); dir == "" {
		return shiftNo, shape
	}
	rel, under := strings.CutPrefix(strings.TrimSuffix(dir, "/")+"/"+name, root+"/")
	if !under {
		return shiftNo, shape
	}
	rd := s.digest(nexp)
	if rd == "" {
		return s.shiftEnd(shiftNo), shape
	}
	// The writer turns a tab in a command or an output into a space, so both are compared that way.
	flat := func(t string) string { return strings.ReplaceAll(t, "\t", " ") }
	joined := ""
	if shape.Form != shiftLines {
		joined = flat(strings.Join(nexp, "/"))
	}
	shifted, owed := shiftRows(record.OwedParseLoose(text), rel, flat(command), rd, joined)
	if shifted == "" && !owed {
		return shiftNo, shape
	}
	if shape.Form == shiftLines {
		if shifted != rd {
			return shiftNo, shape
		}
		have, ok := s.fileLines(s.root, shape.File)
		if !ok || !standsOnce(nexp, have) {
			return shiftNo, shape
		}
		return shiftYes, shape
	}
	uncut := nout
	if shape.Form == shiftCut {
		r, why := s.run(shape.Seg)
		if why != "" {
			return shiftUnrun, shape
		}
		if !r.Whole {
			return shiftNo, shape
		}
		printed := textLines(string(r.Stdout))
		if !readable(printed, s.chars) {
			return shiftUnrun, shape
		}
		uncut = normLines(printed, s.chars)
	}
	got := s.stripDigest(shape.Form, uncut)
	if got == "" {
		return s.shiftEnd(shiftNo), shape
	}
	if shifted == got {
		return shiftYes, shape
	}
	if !owed || shape.Form != shiftPlain {
		return shiftNo, shape
	}
	if d := s.stripDigest(shiftPlain, nexp); d != "" && d == got {
		return shiftYes, shape
	}
	return s.shiftEnd(shiftNo), shape
}

// shiftEnd is the answer where a digest was missing: unrun when the deadline is why, else the answer given.
func (s *starter) shiftEnd(answer int) int {
	if s.late {
		return shiftUnrun
	}
	return answer
}

// A ShiftDigest is what ShiftText says of one command.
type ShiftDigest struct {
	Eligible bool   // its output is one a line shift can be read from, and it ran
	Whole    string // the digest of its whole normalised output
	Text     string // the digest of the matched text, line numbers removed; for a line range, Whole again
}

// ShiftOptions are ShiftText's inputs.
type ShiftOptions struct {
	Root     string    // the tree to judge in; "" is the World's
	Base     string    // the tree a line range's recorded text came from; "" is Root
	Deadline time.Time // zero: none
}

// ShiftText measures each command for the pull's record of line shifts: the digest of its whole output
// and of the text it matches. It compares nothing. A line range is run in the base tree and its lines are
// followed into this one: they must be every line asked for, stand once in this tree's file, and be
// carried over by the diff of the two files.
func ShiftText(w base.World, o ShiftOptions, commands []string) []ShiftDigest {
	s := newStarter(w, o.Root, o.Deadline)
	out := make([]ShiftDigest, len(commands))
	for i, c := range commands {
		out[i] = s.shiftOne(o, c)
	}
	return out
}

func (s *starter) shiftOne(o ShiftOptions, c string) ShiftDigest {
	var no ShiftDigest
	a := s.admit(c, false)
	if a.Refused != "" || a.Unrun != "" {
		return no
	}
	shape, ok := shiftForm(a.Walks)
	if !ok {
		return no
	}
	// measure runs a command at a root: its normalised output, and how many lines it printed.
	measure := func(at *starter, c string) (lines []string, printed int, ok bool) {
		r, why := at.run(c)
		if why != "" || !r.Whole {
			return nil, 0, false
		}
		raw := textLines(string(r.Stdout))
		if !readable(raw, at.chars) {
			return nil, 0, false
		}
		return normLines(raw, at.chars), len(raw), true
	}
	if shape.Form == shiftLines {
		at := s
		if o.Base != "" {
			at = newStarter(s.w, o.Base, s.deadline)
			at.chars = s.chars
		}
		lines, printed, ok := measure(at, c)
		s.late = s.late || at.late
		if !ok || printed != shape.Want {
			return no
		}
		whole := s.digest(lines)
		if whole == "" {
			return no
		}
		have, ok := s.fileLines(s.root, shape.File)
		if !ok || !standsOnce(lines, have) || !s.carried(at.root, shape) {
			return no
		}
		return ShiftDigest{Eligible: true, Whole: whole, Text: whole}
	}
	lines, _, ok := measure(s, c)
	if !ok {
		return no
	}
	whole := s.digest(lines)
	if whole == "" {
		return no
	}
	if shape.Form == shiftCut {
		if lines, _, ok = measure(s, shape.Seg); !ok {
			return no
		}
	}
	text := s.stripDigest(shape.Form, lines)
	if text == "" {
		return no
	}
	return ShiftDigest{Eligible: true, Whole: whole, Text: text}
}

// carried says whether the cited lines of the base tree's file reach this tree's file untouched. The base
// tree against itself has nothing to follow.
func (s *starter) carried(baseRoot string, shape shiftShape) bool {
	if same, err := s.w.FS.SameFile(baseRoot, s.root); err == nil && same {
		return true
	}
	out, ok := s.start(base.Cmd{
		Argv: []string{"diff", baseRoot + "/" + shape.File, s.root + "/" + shape.File},
		Env:  []string{"LC_ALL=C"},
	})
	if !ok || out.Err != nil || out.Exit != 1 {
		return false
	}
	return shiftCarried(string(out.Stdout), shape.From, shape.From+shape.Want-1)
}
