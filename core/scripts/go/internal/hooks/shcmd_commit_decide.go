package hooks

import (
	"math"
	"path"
	"slices"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
)

// Which commits a command line makes, and where. Each command line is read by the shared reader; what that
// reader leaves as a word, a comment or data, and could hold a commit, is cut out here and read by it again.
//
// Read again: the quoted text after any option cluster ending in c, whatever program stands in front (a text
// with no command separator in it is a mention when the program only searches or prints); the words of eval;
// a heredoc or here-string a shell reads; a heredoc that is never closed or whose tag is no plain name; what
// follows a separator that stands unquoted among a command's words (an array, a test, an escaped one); what
// follows a separator in a comment. White space the shell gives no meaning counts as a blank. A text given
// with -c that joins lines with a backslash is read a second time as separate lines; a quoted text among git's
// own options with the word commit behind its first word counts as a commit, once for a segment; what stands
// behind the expansions that head a first word, and behind a whole first word that holds one, is read as a
// command, and so is what stands behind an unquoted `$( )`, `<( )` or `>( )` among its words.

// shcmdCommitPlace is a directory as a command line names it: the names to go through in order, from the
// caller's directory.
type shcmdCommitPlace []string

// shcmdCommitNowhere is a name no directory has. A place with it does not resolve, and is judged as one.
const shcmdCommitNowhere = "/dev/null/nowhere"

// shcmdCommitLost stands for the places a bound left out. A commit with it among its places is one the guard
// could not place.
const shcmdCommitLost = "/dev/null/lost"

// shcmdCommitCall is one commit. Places are all the directories it may write in: where the command line leaves
// more than one reading, each is there, and the commit is refused for any of them.
type shcmdCommitCall struct {
	Places []shcmdCommitPlace
	Unread bool // no commit was read: a part of the text was not read and the text holds the word
}

// shcmdCommitMove is one change of directory.
type shcmdCommitMove struct {
	to     []string // the readings of its directory
	narrow string   // its first argument alone, as written; "" when it has none
	sure   bool     // the commands after it do run there
	depth  int
	closes int // where in its text its group may be closed, as shcmdCommitMap counts the parentheses
	inC    bool
}

const (
	shcmdCommitLevels = 8       // how many texts are read inside one another
	shcmdCommitMost   = 64      // the readings kept of one commit's place
	shcmdCommitSpend  = 1 << 16 // the names gone through to place all the commits of one command line
)

type shcmdCommitReader struct {
	env    func(name string) string
	left   int // bytes of inner text that may still be read
	calls  []shcmdCommitCall
	unread bool
	spent  int // names gone through to place commits, those a change of directory may name included
}

// shcmdCommitCalls is every commit of a command line that is no dry run. env answers a variable the line
// itself does not set.
func shcmdCommitCalls(command string, env func(name string) string) []shcmdCommitCall {
	r := &shcmdCommitReader{env: env, left: 8*len(command) + 1<<16}
	r.read(command, nil, nil, 0)
	// A NUL is no part of the text a shell is given, and some white space is part of a word to it: the text is
	// read once more without the one and with a blank for the other.
	if plain := shcmdCommitBlanks(strings.ReplaceAll(command, "\x00", "")); plain != command {
		r.read(plain, nil, nil, 0)
	}
	if r.unread && strings.Contains(strings.NewReplacer("\x00", "", `"`, "", `'`, "", `\`, "", "\n", "").Replace(command), "commit") {
		r.calls = append(r.calls, shcmdCommitCall{Places: []shcmdCommitPlace{{}}, Unread: true})
	}
	return r.calls
}

var shcmdCommitVerbRe = shcmdAdvRe(shcmdAdvGitHead + "commit(%s|$)")

// shcmdCommitPlain is the commits of the line as the classifier of the advisor guard cuts it, each in the one
// directory the last cd in front of it names whose group is still open there. A commit is refused for either
// reading, so this one can only add to what is refused.
func shcmdCommitPlain(command, home string) []shcmdCommitCall {
	type move struct {
		to    string
		depth int
	}
	named := func(p string) string {
		switch {
		case p == "~" && home == "", strings.Contains(p, "\x1f"):
			return shcmdCommitLost // no directory: an empty name, or one the script cuts in two
		case p == "~" || strings.HasPrefix(p, "~/"):
			return home + p[1:]
		}
		return p
	}
	var calls []shcmdCommitCall
	var open []move
	pieces, cuts := shcmdAdvCommandCuts(command)
	depth := 0
	for i, piece := range pieces {
		switch cuts[i] {
		case '(':
			depth++
		case ')':
			depth--
		}
		for len(open) > 0 && open[len(open)-1].depth > depth {
			open = open[:len(open)-1]
		}
		words := shcmdAdvWords(piece)
		if len(words) >= 2 && words[0] == "cd" {
			open = append(open, move{named(words[1]), depth})
		}
		if !shcmdCommitVerbRe.MatchString(piece) || slices.Contains(words, "--dry-run") {
			continue
		}
		var place shcmdCommitPlace
		in := func(dir string) {
			if strings.HasPrefix(dir, "/") {
				place = nil // an absolute name starts over, whatever stands before it
			}
			place = append(place, dir)
		}
		if len(open) > 0 {
			in(open[len(open)-1].to)
		}
		for k := 0; k < len(words) && words[k] != "commit"; k++ {
			if words[k] == "-C" && words[k+1] != "commit" {
				in(named(words[k+1]))
			}
		}
		calls = append(calls, shcmdCommitCall{Places: []shcmdCommitPlace{place}})
	}
	return calls
}

// shcmdCommitBlanks puts a blank for white space the shell takes as part of a word.
func shcmdCommitBlanks(s string) string {
	return strings.Map(func(c rune) rune {
		switch {
		case c == '\v', c == '\f', c == '\r', c == 0x85, c == 0xa0, c == 0x1680, c >= 0x2000 && c <= 0x200a, c == 0x2028,
			c == 0x2029, c == 0x202f, c == 0x205f, c == 0x3000:
			return ' '
		}
		return c
	}, s)
}

// inner reads a text that stands inside another, from the directories in force where it stands, and gives the
// changes of directory it makes.
func (r *shcmdCommitReader) inner(text string, moves []shcmdCommitMove, vars map[string][]string, level int) []shcmdCommitMove {
	if strings.IndexByte(text, 'c') < 0 { // no commit is spelled without it
		return nil
	}
	// Each reading is charged with its text and with the values handed down to it.
	r.left -= len(text)
	for _, values := range vars {
		r.left -= len(values)
	}
	if r.left < 0 || level >= shcmdCommitLevels {
		r.unread = true
		return nil
	}
	from := make([]shcmdCommitMove, len(moves))
	for i, m := range moves {
		m.depth, m.inC = 0, false
		from[i] = m
	}
	after, lost := r.read(text, from, vars, level+1)
	if lost { // those handed in are no longer told from its own
		return after
	}
	if len(after) > len(from) {
		return after[len(from):]
	}
	return nil
}

// read finds the commits of a text and gives the changes of directory in force at its end. lost says that there
// were more than are kept, and that one which is not placed stands for them.
func (r *shcmdCommitReader) read(text string, moves []shcmdCommitMove, outer map[string][]string, level int) (after []shcmdCommitMove, lost bool) {
	cmd := FrameShell(text)
	r.unread = r.unread || cmd.Unread
	vars := FrameShellVars(cmd)
	for name, values := range outer {
		vars[name] = append(vars[name], values...)
	}
	docs := cmd.Open       // a heredoc never closed is no data
	last, closing := -1, 0 // the last segment of a text read behind the end of its group, and that group's depth
	opened := 0            // heredocs begun on this line: with a second one the bodies are not told apart
	m := shcmdCommitMapOf(text, cmd.Heredocs)
	r.unread = r.unread || m.over
	for i := range moves {
		moves[i].closes = m.closes(0) // those handed in were made in front of the whole text
	}
	var spots []shcmdCommitSpot
	if slices.ContainsFunc(cmd.Segs, shcmdCommitIsMove) { // only a change of directory asks for a place
		spots = shcmdCommitSpots(text, cmd.Segs)
	}
	for k, s := range cmd.Segs {
		var prev FrameShellSeg
		if k > 0 {
			prev = cmd.Segs[k-1]
		}
		moves = shcmdCommitScope(prev, s, moves)
		spot := shcmdCommitUnknown
		if spots != nil {
			spot = spots[k]
		}
		until := spot.at
		if until < 0 {
			until = len(text) // not known: every group closed in the text may be
		}
		front, own := s.Before, false // the operator in front, also of a keyword
		if front == "&" || frameShellKeywords[front] {
			front, own = shcmdCommitFront(text, spot.start)
		}
		end := spot.end
		if end < 0 {
			end = len(text)
		}

		// A value of a global option that reads "commit" is taken for the verb.
		if sub, global, args, _ := FrameShellGit(s); sub == "commit" && !shcmdCommitDry(s, args) || sub != "commit" && shcmdHas(global, "commit") {
			here := shcmdCommitUntil(moves, until)
			if n := len(moves); n > 0 && front == "||" && shcmdCommitIsMove(prev) {
				here[n-1].sure = false // the commit runs when the change of directory failed
			}
			var places []shcmdCommitPlace
			if r.spent <= shcmdCommitSpend {
				places = r.places(s, global, here, vars)
			}
			if r.spent > shcmdCommitSpend {
				r.unread = true // too much to place: one the guard could not place
				r.calls = append(r.calls, shcmdCommitCall{Places: []shcmdCommitPlace{{}}, Unread: true})
			} else {
				r.calls = append(r.calls, shcmdCommitCall{Places: places})
			}
		}
		texts, fed, over := shcmdCommitTexts(s)
		r.unread = r.unread || over
		for _, rest := range shcmdCommitBehindFirst(s) {
			if t := (shcmdCommitText{text: rest, leaves: true, same: true}); !slices.Contains(texts, t) {
				texts = append(texts, t) // the first word may come out empty, or run the rest
			}
		}
		for _, d := range s.Redirs {
			if d.Op == "<<" {
				opened++
			}
		}
		docs = docs || fed || opened > 1
		if s.After == "\n" {
			opened = 0
		}
		for _, t := range texts {
			in := level
			if t.same {
				in-- // the rest of this segment stands no deeper than it does
			}
			made := r.inner(t.text, shcmdCommitUntil(moves, end), vars, in) // it may stand anywhere in the segment
			for _, m := range made {
				if t.leaves {
					m.sure, m.depth, m.inC = false, s.Depth, false
					moves = append(moves, m)
				}
			}
		}
		if shcmdCommitIsMove(s) {
			to := r.move(s, vars)
			to.closes = m.closes(spot.at)
			to.sure = to.sure && spot.at >= 0 && !m.loose(spot.at)
			// Behind a command left running on the same line the change is not taken as sure; on a line of its
			// own it is the shell's.
			switch front {
			case "&":
				to.sure = to.sure && own
			case "|", "|&", "||":
				to.sure = false
			}
			moves = append(moves, to)
		}
		if len(moves) > shcmdCommitMost { // more than are kept: what stands behind them is not placed
			moves = []shcmdCommitMove{{to: []string{shcmdCommitLost}, narrow: moves[len(moves)-1].narrow}}
			lost = true
		}
		switch {
		case s.After == ")" && s.Depth > 0:
			if to := shcmdCommitBodyEnd(cmd.Segs, k); to > k {
				last, closing = to, s.Depth
			} else {
				moves = shcmdCommitLeave(moves, s.Depth)
			}
		case s.After == "" && s.InC:
			shcmdCommitDoubt(moves, func(m shcmdCommitMove) bool { return m.inC })
		}
		if k == last {
			moves = shcmdCommitLeave(moves, closing)
		}
	}
	if docs {
		for _, h := range cmd.Heredocs {
			r.inner(h, shcmdCommitUntil(moves, len(text)), vars, level)
		}
	}
	for _, t := range m.comments {
		shcmdCommitDoubt(moves, func(shcmdCommitMove) bool { return true })
		r.inner(t, moves, vars, level)
	}
	return moves, lost
}

// shcmdCommitMark stands on both sides of the number put behind a word to find it again.
const shcmdCommitMark = "\x02"

// shcmdCommitSpot is where a segment stands in its text. at is a byte of it, -1 when that is not known; start is
// its first byte and end the one behind its last, -1 when the text there is written in another way than the
// segment gives it.
type shcmdCommitSpot struct{ at, start, end int }

var shcmdCommitUnknown = shcmdCommitSpot{-1, -1, -1}

// shcmdCommitSpots is where each segment of a text stands, by its program. The text is read a second time with a
// number put behind every cd and git that ends a word in it: the number in a segment's program says which of them
// it is, whatever copies the text has. Where the second reading differs from the first in more than the numbers,
// nothing is known; nor is it of a segment whose program has none.
func shcmdCommitSpots(text string, segs []FrameShellSeg) []shcmdCommitSpot {
	spots := make([]shcmdCommitSpot, len(segs))
	for i := range spots {
		spots[i] = shcmdCommitUnknown
	}
	if strings.Contains(text, shcmdCommitMark) {
		return spots
	}
	var marked strings.Builder
	var words []int // where each word with a number ends in text
	from := 0
	for i := range text {
		for _, word := range []string{"cd", "git"} {
			if end := i + len(word); i >= from && strings.HasPrefix(text[i:], word) && (end == len(text) || !shcmdCommitNameByte(text[end])) {
				marked.WriteString(text[from:end] + shcmdCommitMark + strconv.Itoa(len(words)) + shcmdCommitMark)
				words, from = append(words, end), end
			}
		}
	}
	marked.WriteString(text[from:])
	again := FrameShell(marked.String()).Segs
	if len(again) != len(segs) {
		return spots
	}
	found := make([]shcmdCommitSpot, len(segs))
	for i, s := range again {
		found[i] = shcmdCommitUnknown
		if o := segs[i]; shcmdCommitUnmarked(s.Raw) != o.Raw || s.Before != o.Before || s.After != o.After || s.Depth != o.Depth || s.InC != o.InC {
			return spots
		}
		if raw := strings.Split(s.Raw, shcmdCommitMark); len(raw) >= 3 { // text, number, text, ...
			n, err := strconv.Atoi(raw[len(raw)-2])
			if err != nil || n >= len(words) {
				return spots
			}
			if rest := raw[len(raw)-1]; strings.HasPrefix(text[words[n]:], rest) {
				found[i].end = words[n] + len(rest)
			}
		}
		if len(s.Words) == 0 {
			continue
		}
		program := strings.Split(s.Words[0].Raw, shcmdCommitMark)
		if len(program) < 3 {
			continue
		}
		number := program[len(program)-2] // the last: one before it stands in a command inside the word
		n, err := strconv.Atoi(number)
		if err != nil || n >= len(words) {
			return spots
		}
		found[i].at = words[n] - 1
		front, _, _ := strings.Cut(s.Raw, shcmdCommitMark+number+shcmdCommitMark)
		front = shcmdCommitUnmarked(front)
		if start := words[n] - len(front); start >= 0 && text[start:words[n]] == front {
			found[i].start = start
		}
	}
	return found
}

// shcmdCommitUnmarked is a text without the numbers put into it.
func shcmdCommitUnmarked(marked string) string {
	var out strings.Builder
	for k, part := range strings.Split(marked, shcmdCommitMark) {
		if k%2 == 0 {
			out.WriteString(part)
		}
	}
	return out.String()
}

// shcmdCommitNameByte says whether a byte goes on a name: a word that is only the front of a longer one, a
// heredoc's tag among them, gets no number.
func shcmdCommitNameByte(c byte) bool {
	return base.IsAlphaC(c) || base.IsDigitC(c) || c == '_' || c == '-' || c == '.' || c == '/' || c == '='
}

// shcmdCommitBodyEnd is the last segment of the text a program is given for a shell with -c, which is read behind
// the segment that names it, or k when none is told apart.
func shcmdCommitBodyEnd(segs []FrameShellSeg, k int) int {
	s := segs[k]
	if s.InC || k+1 == len(segs) {
		return k
	}
	bodies := frameShellArgBodies(s.Words)
	next := segs[k+1]
	if len(bodies) != 1 || !next.InC || next.Depth < s.Depth || !strings.HasPrefix(strings.TrimLeft(bodies[0], " \t\n"), next.Raw) {
		return k
	}
	last := k + 1
	for last+1 < len(segs) && segs[last+1].InC && segs[last+1].Depth >= s.Depth && segs[last+1].Before != "-c" {
		last++
	}
	return last
}

// shcmdCommitFront is the operator in front of a segment that starts at start, read past the keywords between
// them, and whether a line ends between them. A start that is not known reads as behind an or.
func shcmdCommitFront(text string, start int) (operator string, own bool) {
	if start < 0 {
		return "||", false
	}
	before := text[:start]
	for {
		before = strings.TrimRight(before, " \t")
		if strings.HasSuffix(before, "\\\n") {
			before = before[:len(before)-2]
			continue
		}
		if strings.HasSuffix(before, "\n") {
			before, own = before[:len(before)-1], true
			continue
		}
		cut := strings.LastIndexAny(before, " \t\n;&|()") + 1
		if !frameShellKeywords[before[cut:]] {
			break
		}
		before = before[:cut]
	}
	for _, operator := range []string{"&&", "||", "|&", "|", "&"} {
		if strings.HasSuffix(before, operator) {
			return operator, own
		}
	}
	return "", own
}

// shcmdCommitScope drops the changes of directory whose group is closed when s starts, and doubts those of a
// text given with -c that has ended.
func shcmdCommitScope(prev, s FrameShellSeg, moves []shcmdCommitMove) []shcmdCommitMove {
	if len(moves) == 0 {
		return moves
	}
	kept := moves[:0:0]
	for _, m := range moves {
		if m.depth <= s.Depth {
			kept = append(kept, m)
		}
	}
	if s.Before == "(" || s.Before == "$(" || s.Before == "`" {
		kept = shcmdCommitLeave(kept, s.Depth)
	}
	// The text a shell is given with -c is a process of its own: a change of directory in it ends with it.
	if !s.InC || s.Before == "-c" || (len(prev.Words) == 0 && shcmdCommitShell(prev) && prev.InC) {
		shcmdCommitDoubt(kept, func(m shcmdCommitMove) bool { return m.inC })
	}
	return kept
}

// shcmdCommitUntil is the changes of directory as they stand at a place of their text: one whose group may be
// closed before it is doubted.
func shcmdCommitUntil(moves []shcmdCommitMove, at int) []shcmdCommitMove {
	here := append([]shcmdCommitMove(nil), moves...)
	shcmdCommitDoubt(here, func(m shcmdCommitMove) bool { return m.closes < at })
	return here
}

// shcmdCommitLeave is the moves without those of a group at depth or deeper.
func shcmdCommitLeave(moves []shcmdCommitMove, depth int) []shcmdCommitMove {
	kept := moves[:0:0]
	for _, m := range moves {
		if m.depth == 0 || m.depth < depth {
			kept = append(kept, m)
		}
	}
	return kept
}

func shcmdCommitDoubt(moves []shcmdCommitMove, which func(shcmdCommitMove) bool) {
	for i := range moves {
		if which(moves[i]) {
			moves[i].sure = false
		}
	}
}

func shcmdCommitIsMove(s FrameShellSeg) bool { return s.Prog() == "cd" || s.Prog() == "pushd" }

// shcmdCommitShell says whether a shell stands in front of the segment.
func shcmdCommitShell(s FrameShellSeg) bool {
	for _, w := range s.Wrap {
		if frameShellShells[path.Base(w)] {
			return true
		}
	}
	return false
}

func (r *shcmdCommitReader) move(s FrameShellSeg, vars map[string][]string) shcmdCommitMove {
	m := shcmdCommitMove{sure: true, depth: s.Depth, inC: s.InC}
	switch s.Before {
	case "|", "||", "then", "else", "elif", "do":
		m.sure = false
	}
	if s.Bg || s.After == "|" || s.After == "|&" {
		m.sure = false
	}
	// Run by another program the change is that program's own: only the shell's own word in front leaves it sure.
	if s.Words[0].Text != "cd" || shcmdCommitRunElsewhere(s) {
		m.sure = false
	}
	args := s.Words[1:]
	if len(args) > 0 {
		m.narrow = r.atHome(shcmdCommitWritten(args[0]))
		if d := s.Redirs; len(d) > 0 && strings.Index(s.Raw, d[0].Op) < strings.Index(s.Raw, args[0].Raw) || !shcmdCommitLineHas(shcmdCommitPastKeywords(s.Raw), args[0].Raw) {
			m.sure = false
		}
	}
	for len(args) > 0 && len(args[0].Text) > 1 && args[0].Text[0] == '-' {
		done := args[0].Text == "--"
		args = args[1:]
		if done {
			break
		}
	}
	switch {
	case len(args) > 0 && args[0].Text != "-":
		m.to = r.named(args[0], vars)
	case len(args) == 0 && s.Prog() == "cd":
		m.to = r.readings(FrameShellWord{Text: "~"}, vars)
	default:
		m.to = []string{shcmdCommitNowhere} // back to a directory left before
	}
	return m
}

// shcmdCommitPastKeywords is a segment's text behind the keywords it starts with, and behind the comments and line ends there.
func shcmdCommitPastKeywords(raw string) string {
	for {
		raw = strings.TrimLeft(raw, " \t\n")
		if strings.HasPrefix(raw, "#") {
			_, raw, _ = strings.Cut(raw, "\n")
			continue
		}
		end := strings.IndexAny(raw, " \t\n")
		if end < 0 || !frameShellKeywords[raw[:end]] {
			return raw
		}
		raw = raw[end:]
	}
}

// shcmdCommitWritten is a word as it stands in the line, less one quote at either end.
func shcmdCommitWritten(w FrameShellWord) string {
	s := w.Raw
	if s != "" && (s[0] == '"' || s[0] == '\'') {
		s = s[1:]
	}
	if n := len(s); n > 0 && (s[n-1] == '"' || s[n-1] == '\'') {
		s = s[:n-1]
	}
	return s
}

// named is every directory a word given to cd or -C may name: its readings, and the word as it stands in the line.
func (r *shcmdCommitReader) named(w FrameShellWord, vars map[string][]string) []string {
	out := r.readings(w, vars)
	if s := shcmdCommitWritten(w); s != out[0] && s != w.Text {
		out = append(out, s)
	}
	return out
}

// readings is every directory a text may name: as it is, and with the variables in it put in. They are charged as
// names gone through; past the bound one that is not placed stands for them.
func (r *shcmdCommitReader) readings(w FrameShellWord, vars map[string][]string) []string {
	if r.spent > shcmdCommitSpend {
		return []string{shcmdCommitLost}
	}
	out := []string{w.Text}
	defer func() { r.spent = min(r.spent+shcmdCommitNames(out), shcmdCommitSpend+1) }()
	if w.Expands {
		for round, from := 0, 0; round < 4 && from < len(out); round++ {
			to := len(out)
			for ; from < to; from++ {
				out = shcmdCommitFill(out, out[from], func(name string) []string {
					if v := vars[name]; len(v) > 0 {
						return v
					}
					if v := r.env(name); v != "" {
						return []string{v}
					}
					return nil
				})
			}
		}
	}
	for i, d := range out {
		out[i] = r.atHome(d)
	}
	for _, d := range out {
		if len(base.FieldsBlank(d)) > 1 { // a name with a blank in it is also taken as one that does not resolve
			return append(out, shcmdCommitNowhere)
		}
	}
	return out
}

// atHome is a name with the home directory in front in place of its tilde.
func (r *shcmdCommitReader) atHome(name string) string {
	if name == "~" || strings.HasPrefix(name, "~/") {
		return r.env("HOME") + name[1:]
	}
	return name
}

// shcmdCommitFill adds to out the text with its first variable put in, once for each value.
func shcmdCommitFill(out []string, text string, values func(string) []string) []string {
	for i := 0; i+1 < len(text); i++ {
		if text[i] != '$' {
			continue
		}
		at, end := i+1, 0
		braced := text[at] == '{'
		if braced {
			at++
		}
		for end = at; end < len(text) && (text[end] == '_' || base.IsAlphaC(text[end]) || end > at && base.IsDigitC(text[end])); end++ {
		}
		name, rest := text[at:end], end
		if braced {
			close := strings.IndexByte(text[end:], '}') // ${NAME:-x} is read as the name's value
			if close < 0 {
				continue
			}
			rest = end + close + 1
		}
		if name == "" {
			continue
		}
		vals := values(name)
		for _, v := range vals {
			if len(out) >= shcmdCommitMost {
				return append(out, shcmdCommitLost)
			}
			out = append(out, text[:i]+v+text[rest:])
		}
		if len(vals) > 0 {
			return out
		}
	}
	return out
}

// places is every directory a commit may write in.
func (r *shcmdCommitReader) places(s FrameShellSeg, global []FrameShellWord, moves []shcmdCommitMove, vars map[string][]string) []shcmdCommitPlace {
	all := []shcmdCommitPlace{{}}
	for _, m := range moves {
		if with := shcmdCommitGo(all, m.to, &r.spent); m.sure {
			all = with
		} else {
			all = shcmdCommitJoin(all, with)
		}
	}
	// The last change of directory taken alone, from the caller's directory.
	if n := len(moves); n > 0 && moves[n-1].narrow != "" {
		all = shcmdCommitJoin(all, []shcmdCommitPlace{{moves[n-1].narrow}})
	}
	for i, w := range s.Wrap { // env -C <dir>, sudo -D <dir>
		if d, ok := strings.CutPrefix(w, "--chdir="); ok {
			all = shcmdCommitJoin(all, shcmdCommitGo(all, []string{d}, &r.spent))
		} else if i > 0 && (s.Wrap[i-1] == "--chdir" || s.Wrap[i-1] == "-C" && shcmdCommitWrapped(s, "env") || s.Wrap[i-1] == "-D") {
			all = shcmdCommitGo(all, []string{w}, &r.spent)
		}
	}
	var trees, dirs []string
	for i := 0; i < len(global); i++ {
		w := global[i]
		value := func(name string) ([]string, bool) {
			if w.Text == name && i+1 < len(global) {
				i++
				return r.readings(global[i], vars), true
			}
			if v, ok := strings.CutPrefix(w.Text, name+"="); ok {
				return r.readings(FrameShellWord{Text: v, Expands: w.Expands}, vars), true
			}
			return nil, false
		}
		if w.Text == "-C" && i+1 < len(global) {
			i++
			all = shcmdCommitGo(all, r.named(global[i], vars), &r.spent)
		} else if v, ok := value("--work-tree"); ok {
			trees = append(trees, v...)
		} else if v, ok := value("--git-dir"); ok {
			dirs = append(dirs, v...)
		} else if w.Text == "-c" {
			i++
		}
	}
	assigned := func(name string) (out []string) {
		for _, a := range s.Assign {
			if a.Name == name {
				out = append(out, r.readings(a.Value, vars)...)
			}
		}
		for _, v := range vars[name] {
			out = append(out, r.readings(FrameShellWord{Text: v, Expands: true}, vars)...)
		}
		return out
	}
	trees = append(trees, assigned("GIT_WORK_TREE")...)
	for _, d := range append(dirs, assigned("GIT_DIR")...) {
		// The tree a repository's directory stands in. In a second worktree that is a file: its name is taken off,
		// never climbed out of.
		if d = strings.TrimRight(d, "/"); d == ".git" || strings.HasSuffix(d, "/.git") {
			trees = append(trees, strings.TrimSuffix(d, ".git"))
		} else {
			trees = append(trees, d+"/..")
		}
	}
	if len(trees) > 0 {
		all = shcmdCommitJoin(all, shcmdCommitGo(all, trees, &r.spent))
	}
	return all
}

// shcmdCommitBehindFirst is what stands behind a first word the shell expands: behind the expansions that head
// it, each of which may come out empty, and behind the whole of the word, which may be a program that runs
// the rest.
func shcmdCommitBehindFirst(s FrameShellSeg) (rests []string) {
	if len(s.Words) == 0 || !s.Words[0].Expands || s.Words[0].Raw == "" {
		return nil
	}
	raw, first := s.Raw, s.Words[0].Raw
	sc := newShcmdCommitScan(raw)
	at := shcmdCommitFirstAt(raw, first, sc)
	if at < 0 {
		return nil
	}
	i := at
	for i < len(raw) {
		quoted := raw[i] == '"' && i+1 < len(raw) && (raw[i+1] == '$' || raw[i+1] == 0x60)
		k := i
		if quoted {
			k++
		}
		end := shcmdCommitExpansion(raw, k, sc)
		for quoted && end > k { // every expansion between the quotes
			next := shcmdCommitExpansion(raw, end, sc)
			if next <= end {
				break
			}
			end = next
		}
		if end <= k {
			break
		}
		if quoted {
			if end >= len(raw) || raw[end] != '"' {
				break // the quotes hold more than expansions: the word stays
			}
			end++
		}
		i = end
	}
	if i > at {
		rests = append(rests, raw[i:])
	}
	if whole := at + len(first); whole != i {
		rests = append(rests, raw[whole:])
	}
	return rests
}

// shcmdCommitFirstAt is where the segment's first word stands in its text: at the start of a word of the text and
// up to a blank or a redirection, not between the quotes of an assignment before it, which may hold the same
// characters; else wherever it is first found. An unquoted part of an assignment that holds the word is found
// first: what is read behind it holds the word's own place too. -1 for a word the text does not hold as written.
func shcmdCommitFirstAt(raw, first string, sc *shcmdCommitScan) int {
	for i := 0; i < len(raw); {
		for i < len(raw) && base.IsSpaceC(raw[i]) {
			i++
		}
		if strings.HasPrefix(raw[i:], first) {
			if end := i + len(first); end == len(raw) || base.IsSpaceC(raw[end]) || strings.IndexByte("<>&", raw[end]) >= 0 {
				return i
			}
		}
		for i < len(raw) && !base.IsSpaceC(raw[i]) {
			switch c := raw[i]; {
			case c == '\'' || c == '"':
				if end := sc.quote(i); end > i {
					i = end
				} else {
					i++
				}
			case c == '\\':
				i += 2
			default:
				i++
			}
		}
	}
	return strings.Index(raw, first)
}

// shcmdCommitExpansion is where the expansion that starts at i ends; i when none starts there.
func shcmdCommitExpansion(raw string, i int, sc *shcmdCommitScan) int {
	switch {
	case i >= len(raw):
		return i
	case raw[i] == 0x60 || strings.HasPrefix(raw[i:], "$("):
		return max(min(sc.skip(i), len(raw)), i)
	case strings.HasPrefix(raw[i:], "${"):
		if end := strings.IndexByte(raw[i:], '}'); end > 0 {
			return i + end + 1
		}
		return i
	case raw[i] == '$' && i+1 < len(raw):
		k := i + 1
		if base.IsDigitC(raw[k]) || strings.IndexByte("@*#?$!-", raw[k]) >= 0 {
			return k + 1
		}
		for k < len(raw) && (raw[k] == '_' || base.IsAlphaC(raw[k]) || base.IsDigitC(raw[k])) {
			k++
		}
		if k > i+1 {
			return k
		}
	}
	return i
}

// shcmdCommitRunElsewhere says whether a word in front of the segment is a program that runs it: any word that
// is neither a keyword of the shell nor its `command`.
func shcmdCommitRunElsewhere(s FrameShellSeg) bool {
	for _, w := range s.Wrap {
		if !frameShellKeywords[w] && w != "command" {
			return true
		}
	}
	return false
}

func shcmdCommitWrapped(s FrameShellSeg, program string) bool {
	for _, w := range s.Wrap {
		if w == program {
			return true
		}
	}
	return false
}

// shcmdCommitGo is every place, gone on from to each directory.
// The names it goes through are added to spent, a long one counted as several; past the bound, and past the
// places kept, a place that is not placed stands for the rest.
func shcmdCommitGo(all []shcmdCommitPlace, dirs []string, spent *int) []shcmdCommitPlace {
	cost := 0
	for _, p := range all {
		cost += (1 + shcmdCommitNames(p)) * len(dirs)
	}
	cost += shcmdCommitNames(dirs) * len(all)
	if *spent = min(*spent+cost, shcmdCommitSpend+1); *spent > shcmdCommitSpend {
		return []shcmdCommitPlace{{shcmdCommitLost}}
	}
	seen := map[string]bool{}
	var out []shcmdCommitPlace
	for _, p := range all {
		for _, d := range dirs {
			q := shcmdCommitPlace{d}
			if !strings.HasPrefix(d, "/") {
				q = append(p[:len(p):len(p)], d)
			}
			key := q.key()
			if seen[key] {
				continue
			}
			if len(out) >= shcmdCommitMost {
				return append(out[:shcmdCommitMost-1], shcmdCommitPlace{shcmdCommitLost})
			}
			seen[key] = true
			out = append(out, q)
		}
	}
	return out
}

// shcmdCommitNames is how many names a list holds, 64 bytes to a name.
func shcmdCommitNames(list []string) (n int) {
	for _, name := range list {
		n += 1 + len(name)/64
	}
	return n
}

// shcmdCommitJoin is both lists, each place once. Past the bound a place that does not resolve stands for
// the rest.
func shcmdCommitJoin(a, b []shcmdCommitPlace) []shcmdCommitPlace {
	seen := map[string]bool{}
	var out []shcmdCommitPlace
	for _, p := range append(a[:len(a):len(a)], b...) {
		key := p.key()
		if seen[key] {
			continue
		}
		if len(out) >= shcmdCommitMost {
			return append(out[:shcmdCommitMost-1], shcmdCommitPlace{shcmdCommitLost})
		}
		seen[key] = true
		out = append(out, p)
	}
	return out
}

func (p shcmdCommitPlace) key() string { return strings.Join(p, "\x00") }

// shcmdCommitValued are the options of git commit whose value is the next word.
var shcmdCommitValued = map[string]bool{"--message": true, "--file": true, "--reuse-message": true, "--reedit-message": true,
	"--author": true, "--date": true, "--template": true, "--cleanup": true, "--fixup": true, "--squash": true,
	"--trailer": true, "--pathspec-from-file": true}

// shcmdCommitDry says whether an option of git commit asks for a dry run, which writes nothing. The same words
// as another option's value, or after --, ask for none; so do words behind a line end or written in parts.
func shcmdCommitDry(s FrameShellSeg, args []FrameShellWord) bool {
	line, whole := shcmdCommitLine(s.Raw)
	if !whole {
		return false // a text not scanned whole asks for no dry run
	}
	dry := false
	for i := 0; i < len(args); i++ {
		w := args[i].Text
		switch {
		case w == "--":
			return dry
		case w == "--dry-run":
			dry = dry || shcmdCommitWritten(args[i]) == w && strings.Contains(line, w)
		case w == "--no-dry-run":
			dry = false
		case shcmdCommitValued[w]:
			i++
		case len(w) > 1 && w[0] == '-' && w[1] != '-':
			for j := 1; j < len(w); j++ {
				if strings.IndexByte("mFCct", w[j]) >= 0 {
					if j == len(w)-1 {
						i++
					}
					break
				}
				if w[j] == 'u' || w[j] == 'S' {
					break
				}
			}
		}
	}
	return dry
}

// shcmdCommitMentions are the programs whose quoted argument is text to look for or to print.
// The programs that look for it are the shared list's.
var shcmdCommitMentions = map[string]bool{"echo": true, "printf": true, "git": true}

// shcmdCommitText is a text inside a segment. leaves: a change of directory in it may hold after the segment.
// same: it is the rest of the segment, and no text inside it.
type shcmdCommitText struct {
	text   string
	leaves bool
	same   bool
}

// shcmdCommitTexts is the texts inside a segment that are read as commands of their own. fed says that the
// command line's heredocs are to be read too.
func shcmdCommitTexts(s FrameShellSeg) (texts []shcmdCommitText, fed, over bool) {
	shell := shcmdCommitShell(s) && len(s.Words) == 0
	for _, d := range s.Redirs {
		switch {
		case d.Op == "<<<" && shell:
			texts = append(texts, shcmdCommitText{text: d.Target.Text})
		case d.Op == "<<":
			fed = fed || shell || !shcmdCommitPlainTag(d.Target.Raw)
		}
	}
	if s.Prog() == "eval" {
		var words []string
		for _, w := range s.Words[1:] {
			words = append(words, w.Text)
		}
		texts = append(texts, shcmdCommitText{text: strings.Join(words, " "), leaves: true})
	}
	opened := shell // the shared reader has read the text this shell is given with -c
	raw := s.Raw
	sc := newShcmdCommitScan(raw)
	behind, options := 0, -1 // where git's own options stand; worked out once for a segment, and only when asked
	if s.Prog() != "git" {
		options = 0
	}
	behindPart := false // what stands behind the first part is read, and the later ones with it
	for i := 0; i < len(raw); {
		c := raw[i]
		switch {
		case c == '\'' || c == '"':
			end := sc.quote(i)
			if end < 0 {
				i++ // never closed: a plain character
				continue
			}
			if options != 0 && shcmdCommitWordBehind(raw[i+1:end-1]) {
				if options < 0 {
					behind, options = shcmdCommitGitOptions(raw, s.Words[0].Raw, sc)
				}
				if behind < i && i < options {
					texts = append(texts, shcmdCommitText{text: "git commit"}) // the value may end at its first blank
					options = 0                                                // once for a segment
				}
			}
			if shcmdCommitAfterC(raw[:i]) {
				text := raw[i+1 : end-1]
				if c == '"' {
					// A line joined by a backslash is also read as two lines, the backslash left on the first.
					if parts := strings.Split(text, "\\\n"); len(parts) > 1 {
						for k := range parts {
							parts[k] = shcmdCommitUnescape(parts[k])
						}
						texts = append(texts, shcmdCommitText{text: strings.Join(parts, "\\\\\n")})
					}
					text = shcmdCommitUnescape(text)
				}
				bare := shcmdCommitSeparator(text) < 0
				if !opened && !(bare && (shcmdCommitMentions[s.Prog()] || shcmdPatternTakers[s.Prog()])) {
					texts = append(texts, shcmdCommitText{text: text})
					if at := shcmdCommitSeparator(text); at >= 0 {
						texts = append(texts, shcmdCommitText{text: text[at+1:], leaves: true}) // its first command may be words of the program in front
					}
				}
				opened = false
			}
			i = end
		case c == '`' || c == '$' && strings.HasPrefix(raw[i:], "$(") || (c == '<' || c == '>') && i+1 < len(raw) && raw[i+1] == '(':
			i = sc.skip(i) // its commands are segments of their own
			if c != '`' && !behindPart && i < len(raw) {
				behindPart = true
				texts = append(texts, shcmdCommitText{text: raw[i:], leaves: true, same: true})
			}
		case c == '\\' && i+1 < len(raw) && strings.IndexByte(";|&()\n", raw[i+1]) < 0:
			i += 2
		case shcmdCommitSeparator(raw[i:min(i+2, len(raw))]) == 0:
			return append(texts, shcmdCommitText{text: raw[i+1:], leaves: true}), fed, sc.over
		default:
			if opened && !base.IsSpaceC(c) && shcmdCommitAfterC(raw[:i]) {
				texts, opened = append(texts, shcmdCommitText{text: raw[i:]}), false // bash -c git commit: every word, not the first alone
			}
			i++
		}
	}
	return texts, fed, sc.over
}

// shcmdCommitGitOptions is where git's own options stand in the segment's text: from the end of the program's
// word to the start of the first word behind it that neither opens with a dash nor is the value of an option
// that takes one (the text's length when every word is an option). 0, 0 when the program is not found.
func shcmdCommitGitOptions(raw, prog string, sc *shcmdCommitScan) (from, to int) {
	found, value := false, false
	for i := 0; i < len(raw); {
		for i < len(raw) && base.IsSpaceC(raw[i]) {
			i++
		}
		start := i
		for i < len(raw) && !base.IsSpaceC(raw[i]) {
			switch c := raw[i]; {
			case c == '\'' || c == '"':
				if end := sc.quote(i); end > i {
					i = end
				} else {
					i++
				}
			case c == '\\':
				i += 2
			default:
				i++
			}
		}
		i = min(i, len(raw))
		switch word := raw[start:i]; {
		case start == i:
		case !found:
			if word == prog {
				found, from = true, i
			}
		case value:
			value = false
		case slices.Contains([]string{"-C", "-c", "--git-dir", "--work-tree", "--namespace"}, word):
			value = true
		case !strings.HasPrefix(word, "-"):
			return from, start
		}
	}
	if !found {
		return 0, 0
	}
	return from, len(raw)
}

// shcmdCommitWordBehind says whether the word commit stands in the quoted text behind its first word and any
// words that open with a dash.
func shcmdCommitWordBehind(text string) bool {
	i := 0
	for i < len(text) && !base.IsSpaceC(text[i]) { // the first word, which may be empty
		i++
	}
	for i < len(text) {
		for i < len(text) && base.IsSpaceC(text[i]) {
			i++
		}
		start := i
		for i < len(text) && !base.IsSpaceC(text[i]) {
			i++
		}
		if word := text[start:i]; word == "commit" {
			return true
		} else if !strings.HasPrefix(word, "-") {
			return false
		}
	}
	return false
}

// shcmdCommitSeparator is where the first command separator is, quotes not looked at; -1 for none.
func shcmdCommitSeparator(s string) int {
	for i := 0; i < len(s); i++ {
		if strings.IndexByte(";|()\n", s[i]) >= 0 || s[i] == '&' && i+1 < len(s) && s[i+1] == '&' {
			return i
		}
	}
	return -1
}

// shcmdCommitAfterC says whether the text ends in an option cluster ending in c and white space.
func shcmdCommitAfterC(s string) bool {
	i := len(s)
	for i > 0 && (base.IsSpaceC(s[i-1]) || s[i-1] == '\\' && i < len(s) && s[i] == '\n') {
		i--
	}
	return i < len(s) && shcmdCFlag(s[:i])
}

// shcmdCommitPlainTag says whether a heredoc's tag is a plain name, bare or in quotes.
func shcmdCommitPlainTag(raw string) bool {
	if n := len(raw); n > 1 && (raw[0] == '"' || raw[0] == '\'') && raw[n-1] == raw[0] {
		raw = raw[1 : n-1]
	}
	for i := 0; i < len(raw); i++ {
		if c := raw[i]; c != '_' && !base.IsAlphaC(c) && (i == 0 || !base.IsDigitC(c)) {
			return false
		}
	}
	return raw != ""
}

// shcmdCommitUnescape is what stands between double quotes, with the escapes the shell takes there resolved.
func shcmdCommitUnescape(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) && strings.IndexByte("$`\"\\\n", s[i+1]) >= 0 {
			if i++; s[i] == '\n' {
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// shcmdCommitScan finds where quoted parts and `$( )` parts of one text end. Each start is answered once, and
// the whole text has a bound of steps: past it, over is set, a quote reads as never closed and a part as
// running to the end of the text.
type shcmdCommitScan struct {
	s           string
	quotes      map[int]int
	skips       map[int]int
	steps, most int
	over        bool
}

func newShcmdCommitScan(s string) *shcmdCommitScan {
	return &shcmdCommitScan{s: s, quotes: map[int]int{}, skips: map[int]int{}, most: 32*len(s) + 1024}
}

// step counts one byte looked at and says whether the bound still holds.
func (c *shcmdCommitScan) step() bool {
	if c.over {
		return false
	}
	c.steps++
	c.over = c.steps > c.most
	return !c.over
}

// quote is the end of the quoted part that starts at i, just behind its closing quote; -1 when it is never
// closed.
func (c *shcmdCommitScan) quote(i int) int {
	s := c.s
	if s[i] == '\'' {
		if end := strings.IndexByte(s[i+1:], '\''); end >= 0 {
			return i + end + 2
		}
		return -1
	}
	if end, ok := c.quotes[i]; ok {
		return end
	}
	start, end := i, -1
	for i++; i < len(s) && c.step(); {
		if s[i] == '"' {
			end = i + 1
			break
		}
		switch {
		case s[i] == '\\':
			i += 2
		case s[i] == '`' || strings.HasPrefix(s[i:], "$("):
			i = c.skip(i)
		default:
			i++
		}
	}
	if c.over {
		end = -1
	}
	c.quotes[start] = end
	return end
}

// skip is the end of the `$( )`, `<( )`, `>( )` or backtick part that starts at i.
func (c *shcmdCommitScan) skip(i int) int {
	s := c.s
	if s[i] == '`' {
		for i++; i < len(s) && s[i] != '`'; i++ {
			if s[i] == '\\' {
				i++
			}
		}
		return min(i+1, len(s))
	}
	if end, ok := c.skips[i]; ok {
		return end
	}
	start, end, depth := i, len(s), 0
	for i++; i < len(s) && c.step(); {
		closed := false
		switch s[i] {
		case '\\':
			i++
		case '\'', '"':
			if to := c.quote(i); to > 0 {
				i = to
				continue
			}
		case '(':
			depth++
		case ')':
			depth--
			closed = depth == 0
		}
		if closed {
			end = i + 1
			break
		}
		i++
	}
	if c.over {
		end = len(s)
	}
	c.skips[start] = end
	return end
}

// shcmdCommitMap is what the segments of a text do not say: its comments' commands, how its parentheses stand
// with quotes left out, and where a change of directory in it is not certain.
type shcmdCommitMap struct {
	comments []string // of each comment, what stands behind the first separator in it
	parens   []shcmdCommitParen
	// unsure is where a function is defined, up to the brace that closes it, and all that stands behind a comment
	// with a quote that another quote of the text could be paired with. A change of directory there may not be one.
	unsure []shcmdCommitSpan
	over   bool  // the text was not scanned whole
	lower  []int // for each parenthesis the next one that leaves fewer open, -1 for none
	under  int   // the first that leaves fewer than none open, -1 for none
}

type shcmdCommitSpan struct{ from, to int }

// loose says whether a byte of the text stands where a change of directory is not certain.
func (m shcmdCommitMap) loose(at int) bool {
	k, found := slices.BinarySearchFunc(m.unsure, at, func(s shcmdCommitSpan, at int) int { return s.from - at })
	return found || k > 0 && at < m.unsure[k-1].to
}

// shcmdCommitParen is a parenthesis, one in a comment, in a case pattern or behind a backslash included: where
// it is, and how many are open after it, below zero when more were closed.
type shcmdCommitParen struct{ at, depth int }

// closes is where the group a byte of the text stands in may be closed: the first parenthesis behind it that
// leaves fewer open. The largest number when there is none, or the byte is not known.
func (m shcmdCommitMap) closes(at int) int {
	k, _ := slices.BinarySearchFunc(m.parens, at, func(p shcmdCommitParen, at int) int { return p.at - at })
	if at < 0 {
		return math.MaxInt
	}
	next := m.under
	if k > 0 {
		next = m.lower[k-1]
	}
	if next < 0 {
		return math.MaxInt
	}
	return m.parens[next].at
}

func shcmdCommitMapOf(text string, heredocs []string) shcmdCommitMap {
	m := shcmdCommitMap{}
	sc := newShcmdCommitScan(text)
	// The last of unsure is open while its end is the text's: braces counts what is open in it, and it stays open
	// when it is for good.
	braces, open, forGood := 0, false, false
	loosen := func(at int, ever bool) {
		if !open {
			m.unsure = append(m.unsure, shcmdCommitSpan{at, len(text) + 1})
			braces, open = 0, true
		}
		forGood = forGood || ever
	}
	var data []shcmdCommitSpan
	from := 0
	for _, h := range heredocs {
		if at := strings.Index(text[from:], "\n"+h); h != "" && at >= 0 {
			data = append(data, shcmdCommitSpan{from + at + 1, from + at + 1 + len(h)})
			from = data[len(data)-1].to
		}
	}
	depth := 0
	paren := func(at int, c byte) {
		switch c {
		case '(':
			depth++
		case ')':
			depth--
		default:
			return
		}
		m.parens = append(m.parens, shcmdCommitParen{at, depth})
	}
	var scan func(i, end int)
	scan = func(i, end int) {
		for i < end {
			for len(data) > 0 && data[0].from <= i {
				i = max(i, data[0].to)
				data = data[1:]
			}
			if i >= end {
				return
			}
			c := text[i]
			first := i == 0 || base.IsSpaceC(text[i-1]) || strings.IndexByte(";|&()", text[i-1]) >= 0
			switch {
			case c == '\\' && i+1 < end && text[i+1] != '(' && text[i+1] != ')':
				i += 2
				continue
			case c == '\'' || c == '"':
				if to := sc.quote(i); to > 0 && to <= end {
					if shcmdCommitAfterC(text[:i]) {
						scan(i+1, to-1)
					}
					i = to
					continue
				}
			case c == '#' && first:
				line := text[i:end]
				if nl := strings.IndexByte(line, '\n'); nl >= 0 {
					line = line[:nl]
				}
				if at := shcmdCommitSeparator(line); at >= 0 {
					m.comments = append(m.comments, line[at+1:])
				}
				for j := 0; j < len(line); j++ {
					paren(i+j, line[j])
				}
				for _, q := range []string{"'", `"`} {
					if at := strings.Index(line, q); at >= 0 && strings.Count(text, q) > 1 {
						loosen(i+at, true)
					}
				}
				i += len(line)
				continue
			case open && !forGood && c == '{' && first && i+1 < end && base.IsSpaceC(text[i+1]):
				braces++
			case open && !forGood && c == '}' && shcmdCommitCloses(text[:i]):
				if braces--; braces == 0 {
					m.unsure[len(m.unsure)-1].to, open = i, false
				}
			case c == 'f' && first && strings.HasPrefix(text[i:end], "function") && i+8 < end && base.IsSpaceC(text[i+8]),
				c == '(' && i > 0 && !first && text[i-1] != '$' && i+1 < end && strings.HasPrefix(strings.TrimLeft(text[i+1:end], " \t"), ")"):
				loosen(i, shcmdCommitNamesShell(text, i))
			}
			paren(i, c)
			i++
		}
	}
	scan(0, len(text))
	m.over = sc.over
	m.under = slices.IndexFunc(m.parens, func(p shcmdCommitParen) bool { return p.depth < 0 })
	m.lower = make([]int, len(m.parens))
	for i := len(m.parens) - 1; i >= 0; i-- {
		next := i + 1
		for next >= 0 && next < len(m.parens) && m.parens[next].depth >= m.parens[i].depth {
			next = m.lower[next]
		}
		if next >= len(m.parens) {
			next = -1
		}
		m.lower[i] = next
	}
	return m
}

// shcmdCommitCloses says whether a brace behind text stands where a command starts, as the one that closes a
// function's body does.
func shcmdCommitCloses(text string) bool {
	text = strings.TrimRight(text, " \t")
	return text != "" && strings.IndexByte(";&\n{})", text[len(text)-1]) >= 0 && !strings.HasSuffix(text, "\\\n")
}

// shcmdCommitNamesShell says whether the function defined at at takes the name of a command this guard reads:
// behind its body that command is another one.
func shcmdCommitNamesShell(text string, at int) bool {
	name := text[:at]
	if text[at] == 'f' {
		name = strings.TrimLeft(text[at+len("function"):], " \t")
		if end := strings.IndexAny(name, " \t\n(){"); end >= 0 {
			name = name[:end]
		}
	} else {
		name = strings.TrimRight(name, " \t")
		name = name[strings.LastIndexAny(name, " \t\n;&|(){}")+1:]
	}
	switch name {
	case "cd", "pushd", "popd", "command", "builtin", "git":
		return true
	}
	return strings.ContainsAny(name, "\\\"'$`")
}

// shcmdCommitLine is a segment's text up to the first separator outside quotes, the end of its first line
// included.
func shcmdCommitLine(raw string) (line string, whole bool) {
	sc := newShcmdCommitScan(raw)
	for i := 0; i < len(raw); {
		if c := raw[i]; c == '\'' || c == '"' {
			if end := sc.quote(i); end > 0 {
				i = end
				continue
			}
		}
		if shcmdCommitSeparator(raw[i:min(i+2, len(raw))]) == 0 {
			return raw[:i], !sc.over
		}
		i++
	}
	return raw, !sc.over
}

// shcmdCommitLineHas says whether the segment's first line, scanned whole, holds the text.
func shcmdCommitLineHas(raw, text string) bool {
	line, whole := shcmdCommitLine(raw)
	return whole && strings.Contains(line, text)
}
