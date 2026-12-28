package update

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
)

// How two versions of a core text are compared for `reread`. A piece is one block of Markdown (a paragraph, a list item,
// a table row, a heading, a line of code) or one sentence of it. Two pieces are the same when their words, the blanks
// between them, their indent, their marker and the blank line in front are the same; only where a paragraph or an item is
// wrapped is no difference. A piece is renamed when it is the same but for names of files of ours that a release deleted,
// each with the command in its place that base.PickReplacement gives for the name and its arguments.

// rereadPiece is one piece of a text. Line is where it begins, counted from 1.
type rereadPiece struct {
	Line  int
	Text  string
	Open  string // how its sentence begins, when the piece begins after a colon or a semicolon of it
	code  bool
	named bool // it names an old file
	words []string
}

func (p rereadPiece) same(q rereadPiece) bool {
	return p.code == q.code && slices.Equal(p.words, q.words)
}

// rereadRename is one old name and the command that stands in its place.
type rereadRename struct{ Old, Form, Command string }

// rereadNames finds the old names, and what replaced each.
type rereadNames struct {
	finder *base.OldFinder
	signs  *oldSigns // for the text of an entry, where a hit is one question more and no hit is a record that nobody reads
}

func rereadNamesOf(rows []base.Replacement, tests []string) rereadNames {
	return rereadNames{base.NewOldFinder(oldNamesList(rows, tests)), oldSignsOf(rows, tests)}
}

func (n rereadNames) old(word string) (string, bool) {
	hits := n.finder.Find(word)
	if len(hits) != 1 {
		return "", false
	}
	return hits[0].Old, true
}

const (
	rereadBreak   = "\x01" // a line end that Markdown keeps
	rereadProgram = "scripts/ai-dlc/go/"
	rereadVerdict = "core/scripts/verdict" + ".sh" // it takes the bare name of a check as its first argument
)

var (
	rereadWord   = regexp.MustCompile(`[A-Za-z0-9_./-]*[A-Za-z0-9_/-]|[ \t]+|[^A-Za-z0-9_/ \t-]`)
	rereadMarker = regexp.MustCompile("^[ \t]*([-*+][ \t]|[0-9]+[.)][ \t]|\\||#|>|<!--)")
	rereadRule   = regexp.MustCompile(`^[ \t]*(([-=*_][ \t]*){2,}|[-=][ \t]*)$`)
	rereadOpens  = regexp.MustCompile("^(?:[ \t]*(?:[-*+][ \t]|[0-9]+[.)][ \t]|>))*[ \t]*(`{3,}|~{3,})(.*)$")
	rereadHard   = regexp.MustCompile("(  +|\\\\)\n")
	rereadWrap   = regexp.MustCompile("[ \t]*\n[ \t]*")
	rereadStop   = regexp.MustCompile("[.!?;:][*`)\"]*[ \t\n]+")
	rereadHead   = regexp.MustCompile(`^#{1,6}[ \t]`)
	rereadInItem = regexp.MustCompile(`^[ \t]*([-*+]|[0-9]+[.)])( {5,}| *\t)`) // an item that begins with code
)

func rereadIndent(line string) string {
	return line[:len(line)-len(strings.TrimLeft(line, base.Blanks))]
}

// rereadWidth is how wide the front of a line is, a tab as four.
func rereadWidth(lead string) int { return len(strings.ReplaceAll(lead, "\t", "    ")) }

// rereadKind is the sort of block a line opens.
func rereadKind(line string) string {
	m := rereadMarker.FindStringSubmatch(line)
	switch {
	case m == nil:
		return "text"
	case m[1][0] >= '0' && m[1][0] <= '9':
		return "number"
	}
	return m[1][:1]
}

// rereadFence follows the fences of a text. code is true for a line of one, the fence lines among them. A fence may begin
// behind the marker of an item or a quote. doubt is set where a second one seems to open inside the first.
type rereadFence struct {
	mark  string
	lead  string // what stands in front of it
	doubt bool
}

func (f *rereadFence) code(line string) bool {
	if f.mark == "" {
		m := rereadOpens.FindStringSubmatch(line)
		if m != nil && (m[1][0] == '~' || !strings.Contains(m[2], "`")) {
			f.mark, f.lead = m[1], line[:strings.Index(line, m[1])]
		}
		return f.mark != ""
	}
	bare := strings.TrimLeft(line, " \t>")
	rest := strings.TrimLeft(bare, f.mark[:1])
	switch {
	case len(bare)-len(rest) < len(f.mark):
	case base.TrimSpaceC(rest) == "":
		lead := line[:len(line)-len(bare)]
		if strings.Count(lead, ">") != strings.Count(f.lead, ">") || rereadWidth(lead) >= rereadWidth(f.lead)+4 {
			f.doubt = true
		}
		f.mark = ""
	case !strings.Contains(rest, "`"):
		f.doubt = true
	}
	return true
}

// rereadDoubt says whether it cannot be told which lines of a text are code: then every line is taken for code.
func rereadDoubt(lines []string) bool {
	var f rereadFence
	for _, l := range lines {
		f.code(l)
	}
	return f.doubt || f.mark != ""
}

// pieces cuts a text. Frontmatter, fences and lines indented by four that go on with no paragraph are code: each is a piece
// and no blank in it may change, nor how many blank lines stand in front of it.
func (n rereadNames) pieces(text string, sentences bool) (out []rereadPiece) {
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	front := 0
	if rereadDoubt(lines) {
		front = len(lines)
	} else if lines[0] == "---" {
		if i := slices.Index(lines[1:], "---"); i >= 0 {
			front = i + 2
		}
	}
	add := func(raw string, line int, shape, open string, code bool) {
		p := rereadPiece{Line: line, Text: raw, Open: open, code: code, named: len(n.finder.Find(raw)) > 0}
		if !code {
			p.Text = base.TrimBlank(rereadWrap.ReplaceAllString(rereadHard.ReplaceAllString(raw, rereadBreak), " "))
		}
		p.words = append([]string{shape}, rereadWord.FindAllString(p.Text, -1)...)
		p.Text = strings.ReplaceAll(p.Text, rereadBreak, " ")
		out = append(out, p)
	}
	var block []string
	at, blank := 0, 0 // blank: how many blank lines stand in front
	flush := func() {
		if len(block) == 0 {
			return
		}
		shape := rereadIndent(block[0]) + rereadKind(block[0])
		first := shape
		if blank > 0 {
			first += " after a blank line"
		}
		raw := strings.Join(block, "\n")
		block, blank = nil, 0
		if !sentences {
			add(raw, at, first, "", false)
			return
		}
		from, begin := 0, 0 // begin: where the sentence begins
		cut := func(to int) {
			open := rereadOpening(raw[begin:from])
			if base.TrimSpaceC(raw[from:to]) != "" {
				add(strings.TrimRight(raw[from:to], "\n"), at+strings.Count(raw[:from], "\n"), first, open, false)
				first = shape + " further on"
			}
			from = to
		}
		for _, m := range rereadStop.FindAllStringIndex(raw, -1) {
			if from == 0 && len(rereadMarker.FindString(raw)) >= m[1] {
				continue // the number of an item
			}
			cut(m[1])
			if c := raw[m[0]]; c != ':' && c != ';' {
				begin = m[1]
			}
		}
		cut(len(raw))
	}
	var fence rereadFence
	for i, l := range lines {
		code := i < front || fence.code(l)
		empty := base.TrimSpaceC(l) == ""
		if len(block) == 0 && !code && !empty { // it goes on with no paragraph
			code = rereadWidth(rereadIndent(l)) >= 4 || rereadInItem.MatchString(l)
		}
		if code || empty || rereadMarker.MatchString(l) || strings.Contains(l, "|") || rereadRule.MatchString(l) {
			flush()
		}
		switch {
		case code:
			shape := "code"
			if blank > 0 {
				shape += " after blank lines: " + strconv.Itoa(blank)
			}
			if empty {
				blank++
			} else {
				blank = 0
				add(l, i+1, shape, "", true)
			}
			continue
		case empty:
			blank++
			continue
		}
		if len(block) == 0 {
			at = i + 1
		}
		block = append(block, l)
		if kind := rereadKind(l); kind == "#" || kind == "<" || strings.Contains(l, "-->") || strings.Contains(l, "|") || rereadRule.MatchString(l) { // no line goes on with it
			flush()
		}
	}
	flush()
	return out
}

// rereadOpening is the first eight words of a sentence.
func rereadOpening(raw string) string {
	words := base.FieldsAwk(raw)
	if len(words) > 8 {
		return strings.Join(words[:8], " ") + " ..."
	}
	return strings.Join(words, " ")
}

// rereadOther says whether the words after an old name hold a mode of it that another command than verb stands for: which
// one was meant is not told then. Past its arguments only a flag counts: no file with a command for its bare name has one for a
// mode that is a plain word.
func rereadOther(old, verb string, args, tail []string) bool {
	words := func(tokens []string) (out []string) {
		for _, w := range base.FieldsAwk(strings.Join(tokens, "")) {
			if w = strings.Trim(w, "`\"'.,;:()"); w != "" {
				out = append(out, w)
			}
		}
		return out
	}
	parts := func(tokens []string) []string { return strings.Split(strings.Join(tokens, "/"), "/") }
	near := append(words(args), parts(args)...) // the tokens too: a flag may stand in brackets, beside a bar or a slash
	for _, w := range append(words(tail), parts(tail)...) {
		if strings.HasPrefix(w, "-") {
			near = append(near, w)
		}
	}
	return slices.ContainsFunc(base.Replaced(old), func(r base.Replacement) bool {
		mode, _, _ := strings.Cut(r.Form, " ")
		return mode != "" && r.Verb != verb && slices.Contains(near, mode)
	})
}

// swap is what stands in the place of an old name with these arguments: the command, and the arguments that are left.
func (n rereadNames) swap(old string, args []string) (r rereadRename, rest []string, ok bool) {
	row, whole, ok := base.PickReplacement(base.Replaced(old), strings.Join(args, ""))
	if !ok {
		return r, nil, false
	}
	if rereadOther(old, row.Verb, args, nil) {
		return r, nil, false
	}
	r = rereadRename{old, row.Form, row.Verb}
	shared := 0 // forms with this command: a mode that several share is no part of the command, and has to stand there still
	for _, other := range base.Replaced(old) {
		if other.Verb == row.Verb {
			shared++
		}
	}
	rest = slices.Clone(args)
	switch i := slices.Index(rest, row.Form); {
	case row.Form == "" || shared > 1:
	case whole:
		rest = nil
	case i < 1: // a mode of more than one word: which words it took is not told
		return r, nil, false
	default:
		rest = slices.Delete(rest, i-1, i+1) // with the blank in front
	}
	if old != rereadVerdict || len(rest) < 2 || strings.ContainsAny(rest[1], "./") {
		return r, rest, true
	}
	check, ok := n.old(rest[1] + ".sh")
	if !ok {
		return r, rest, true
	}
	inner, left, ok := n.swap(check, rest[2:])
	words, ours := strings.CutPrefix(inner.Command, "ai-dlc ")
	if !ok || !ours {
		return r, nil, false
	}
	return r, append(append([]string{" "}, rereadWord.FindAllString(words, -1)...), left...), true
}

// rereadSpellings is how a text may write a command that stands for word. In code, and where word was a path, only the
// installed program's whole path says which program is meant; a bare name may become the command without its program.
func rereadSpellings(old, word, command string, code bool) (out [][]string) {
	dir := word[:strings.LastIndex(word, "/")+1]
	home := old[:strings.LastIndex(old, "/")+1]
	if !slices.Contains([]string{"", "/", home, "scripts/ai-dlc/", ".claude/" + strings.TrimPrefix(home, "core/")}, dir) {
		return nil // a program of another tree
	}
	say := []string{rereadProgram + command}
	switch {
	case dir == "/": // <another directory>/name
		say = []string{"/go/" + command}
	case !code && dir == "":
		_, words, _ := strings.Cut(command, " ")
		say = append(say, command, words)
	}
	for _, s := range say {
		out = append(out, rereadWord.FindAllString(s, -1))
	}
	return out
}

// renamed says whether q is p with nothing changed but old names, and which. Pieces that are the same are not renamed.
func (n rereadNames) renamed(p, q rereadPiece) (used []rereadRename, ok bool) {
	if !p.named || p.code != q.code || p.words[0] != q.words[0] || p.same(q) {
		return nil, false
	}
	return n.match(p.words[1:], q.words[1:], p.code, false)
}

// match walks both sides. span is true between two backticks.
func (n rereadNames) match(p, q []string, code, span bool) (used []rereadRename, ok bool) {
	runs := false // a shell was named in this command: it cannot run the program
	for len(p) > 0 {
		name := 0
		if (p[0] == "bash" || p[0] == "sh") && len(p) > 2 && p[1] == " " {
			name = 2
		}
		old, is := n.old(p[name])
		if !is && name > 0 {
			name = 0
			old, is = n.old(p[0])
		}
		if is {
			if runs && name == 0 {
				return nil, false
			}
			if k := name + 1; len(q) >= k && slices.Equal(p[:k], q[:k]) { // it may stand there still
				if used, ok := n.match(p[k:], q[k:], code, span); ok {
					return used, true
				}
			}
			return n.replaced(old, p[name], p[name+1:], q, code, span)
		}
		if len(q) == 0 || p[0] != q[0] {
			return nil, false
		}
		span = span != (p[0] == "`")
		if shell := p[0][strings.LastIndex(p[0], "/")+1:]; slices.Contains([]string{"bash", "sh", "zsh", "source"}, shell) {
			runs = true
		} else if len(p[0]) == 1 && strings.Contains("`;|&(", p[0]) {
			runs = false
		}
		p, q = p[1:], q[1:]
	}
	return nil, len(q) == 0
}

func (n rereadNames) replaced(old, word string, after, q []string, code, span bool) (used []rereadRename, ok bool) {
	end := 0
	switch {
	case code:
		end = len(after)
	case span:
		if end = slices.Index(after, "`"); end < 0 {
			end = len(after) // the sentence ends inside the command
		}
	}
	args, tail := after[:end], after[end:]
	if len(args) > 0 && args[0] != " " { // the name is followed by something that is no argument
		args, tail = nil, after
	}
	r, rest, ok := n.swap(old, args)
	if !ok || rereadOther(old, r.Command, args, tail) {
		return nil, false
	}
	for _, s := range rereadSpellings(old, word, r.Command, code) {
		if len(q) < len(s) || !slices.Equal(q[:len(s)], s) {
			continue
		}
		left := append(slices.Clone(rest), tail...)
		if more, ok := n.match(left, q[len(s):], code, span); ok {
			return append([]rereadRename{r}, more...), true
		}
	}
	return nil, false
}

// proven says whether nothing but old names differs between two texts, cut into blocks. Every block has its partner.
func (n rereadNames) proven(from, to []rereadPiece) (used []rereadRename, ok bool) {
	if len(from) != len(to) {
		return nil, false
	}
	for i := range from {
		if from[i].same(to[i]) {
			continue
		}
		u, ok := n.renamed(from[i], to[i])
		if !ok {
			return nil, false
		}
		used = append(used, u...)
	}
	return used, len(used) > 0
}

// rereadPassage is what stands between two places where both texts agree.
type rereadPassage struct{ From, To []rereadPiece }

// rereadLeft is one renamed piece that is left out of what is shown.
type rereadLeft struct {
	From, To int
	Used     []rereadRename
}

// compare aligns two texts by their longest common run of pieces that are the same or renamed.
func (n rereadNames) compare(from, to []rereadPiece) (passages []rereadPassage, left []rereadLeft) {
	pair := func(p, q rereadPiece) bool {
		if p.same(q) {
			return true
		}
		_, ok := n.renamed(p, q)
		return ok
	}
	longest := make([][]int, len(from)+1)
	fits := make([][]bool, len(from))
	longest[len(from)] = make([]int, len(to)+1)
	for i := len(from) - 1; i >= 0; i-- {
		longest[i], fits[i] = make([]int, len(to)+1), make([]bool, len(to))
		for k := len(to) - 1; k >= 0; k-- {
			longest[i][k] = max(longest[i+1][k], longest[i][k+1])
			if fits[i][k] = pair(from[i], to[k]); fits[i][k] {
				longest[i][k] = max(longest[i][k], 1+longest[i+1][k+1])
			}
		}
	}
	var now rereadPassage
	end := func() {
		if len(now.From)+len(now.To) > 0 {
			passages = append(passages, now)
		}
		now = rereadPassage{}
	}
	for i, k := 0, 0; i < len(from) || k < len(to); {
		switch {
		case i < len(from) && k < len(to) && fits[i][k] && longest[i][k] == 1+longest[i+1][k+1]:
			end()
			if used, ok := n.renamed(from[i], to[k]); ok {
				left = append(left, rereadLeft{from[i].Line, to[k].Line, used})
			}
			i, k = i+1, k+1
		case k == len(to) || i < len(from) && longest[i+1][k] >= longest[i][k+1]:
			now.From = append(now.From, from[i])
			i++
		default:
			now.To = append(now.To, to[k])
			k++
		}
	}
	end()
	return passages, left
}

// rereadWhere is the heading a line stands under.
func rereadWhere(text string, line int) string {
	at := "before the first heading"
	var fence rereadFence
	for i, l := range strings.Split(text, "\n") {
		if i >= line {
			break
		}
		if !fence.code(l) && rereadHead.MatchString(l) {
			at = l
		}
	}
	return at
}

// rereadParents are the headings a line stands under, the nearest one last.
func rereadParents(text string, line int) (out []string) {
	lines := strings.Split(text, "\n")
	doubt := rereadDoubt(lines) // every line that looks like a heading counts then
	var fence rereadFence
	for i, l := range lines {
		if i+1 >= line {
			break
		}
		if fence.code(l) && !doubt || !rereadHead.MatchString(l) {
			continue
		}
		out = append(slices.DeleteFunc(out, func(h string) bool { return rereadDepth(h) >= rereadDepth(l) }), l)
	}
	own := lines[line-1]
	return slices.DeleteFunc(out, func(h string) bool { return rereadHead.MatchString(own) && rereadDepth(h) >= rereadDepth(own) })
}

func rereadDepth(heading string) int { return len(heading) - len(strings.TrimLeft(heading, "#")) }

// lined says whether each line of a text is the old text's line of the same number, but for old names. proven lets a
// paragraph be wrapped anew, which is told from two lines of code made one only as far as Markdown is read right here.
func (n rereadNames) lined(from, to []string) bool {
	return slices.EqualFunc(from, to, func(p, q string) bool {
		if p == q {
			return true
		}
		x, y := rereadWord.FindAllString(p, -1), rereadWord.FindAllString(q, -1)
		_, text := n.match(x, y, false, false)
		_, span := n.match(x, y, false, true) // a line of code, or one that begins in a command of the line before
		return text || span                   // which of them it is, proven knows
	})
}
