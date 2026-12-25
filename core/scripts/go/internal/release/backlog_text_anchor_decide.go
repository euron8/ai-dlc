package release

import (
	"regexp"
	"strconv"
	"strings"
)

// Rule R10: an open shell receipt asserts its anchor before it tests its defect. A receipt that reads a
// tracked file must first prove the file still holds the text its question is about, and exit 9 when it does
// not: a renamed subject then reads as "cannot measure" and not as an answer. The receipt is read as text;
// nothing it names is run.
//
// A read is a grep, awk, sed or cat of a tracked path, a `git grep` of the working tree, or a `git show` of
// HEAD or the index. An anchor stands at the top level, outside every subshell, and is one of: a quiet grep
// for an identifier followed by `|| exit 9` (alone, ending an && chain, or as `if ! …; then exit 9`); a
// capture of the path proved not empty, or its count proved one or more, the same way; a read piped into
// `grep -q .` the same way; a quiet grep over a captured variable; a rewrite of the path to a copy followed by
// `cmp -s path copy && exit 9`. What the reader could not follow (a command in backticks, a here-document, a
// `case`, a path still holding a variable) is reported as partly read, never as clean.

// backlogTextAnchorAnswer is the reading of one receipt.
type backlogTextAnchorAnswer struct {
	Unanchored string // the first tracked path read with no anchor; "" when there is none
	Tracked    bool   // it reads at least one tracked path
	Partial    bool   // some of it could not be followed
}

// backlogTextTracked is the set of tracked paths and of the directories above them.
type backlogTextTracked struct {
	files, dirs map[string]bool
}

func backlogTextTrack(paths []string) backlogTextTracked {
	t := backlogTextTracked{files: map[string]bool{}, dirs: map[string]bool{}}
	for _, p := range paths {
		t.files[p] = true
		for i := strings.LastIndexByte(p, '/'); i >= 0; i = strings.LastIndexByte(p, '/') {
			if p = p[:i]; t.dirs[p] {
				break
			}
			t.dirs[p] = true
		}
	}
	return t
}

// Marks inside a word template. A receipt that holds one of these bytes itself is not read.
const (
	backlogTextMarkSub  = "\x01" // around the number of a command substitution
	backlogTextMarkVar  = "\x02" // around the name of a variable
	backlogTextMarkOpen = "\x03" // something no reading can resolve
	backlogTextMarkKey  = "\x05" // opens the key of a capture with no variable
	backlogTextMarkCopy = "\x06" // opens the key of a rewritten copy
)

var (
	backlogTextWordIdent   = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_][A-Za-z0-9_][A-Za-z0-9_]`)
	backlogTextWordClass   = regexp.MustCompile(`\[\[:[a-z]+:\]\]`)
	backlogTextWordName    = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	backlogTextWordNameAt  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*`)
	backlogTextWordAssign  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)
	backlogTextWordDigits  = regexp.MustCompile(`^[0-9]+$`)
	backlogTextWordShebang = regexp.MustCompile(`^\^?#!`)
	backlogTextWordQuiet   = regexp.MustCompile(`^-[A-Za-z]*q[A-Za-z]*$`)
	backlogTextWordSedE    = regexp.MustCompile(`^-[A-Za-z]*e$`)
	backlogTextWordLead    = regexp.MustCompile(`^(then|do|else|elif|while|until|time|fi|done|esac)$`)
)

// backlogTextToken is one token: a word template 'w', a redirection 'r' or an operator 'o'.
type backlogTextToken struct {
	kind byte
	text string
}

// backlogTextCommand is one simple command and the operator that ends it.
type backlogTextCommand struct {
	words         []string
	sep           string
	in, out, here string // the targets of <, > and <<<
	level         int    // how many ( ) it stands in
	opens         int    // how many { open at it
	closes        bool   // a } stands at it
	subs          []int  // the command substitutions in its words
}

func (c *backlogTextCommand) word(i int) string {
	if i < 0 || i >= len(c.words) {
		return ""
	}
	return c.words[i]
}

// backlogTextReads is what one read command names.
type backlogTextReads struct {
	files    []string // operands, as templates
	pattern  string
	quiet    bool
	inverted bool
	history  bool // it reads a revision, not the working tree
}

// backlogTextAnchorReader reads one receipt.
type backlogTextAnchorReader struct {
	tracked backlogTextTracked
	first   func(path string) (string, bool) // the first line of a tracked path; false when it cannot be read
	vars    map[string]string
	anchors map[string]bool
	pend    map[string][]string // reads a "not empty" or count test of the capture may settle
	pendX   map[string][]string // reads only a grep over the capture may settle
	order   []string            // capture keys, in order of appearance
	comment int                 // where an unquoted comment opens in the receipt, -1 for none
	ans     backlogTextAnchorAnswer
}

// backlogTextAnchorRead answers for one receipt's one-liner. A receipt with a comment in it is read whole and cut
// at the comment, and the stricter reading stands.
func backlogTextAnchorRead(text string, tracked backlogTextTracked, first func(string) (string, bool)) (backlogTextAnchorAnswer, bool) {
	if strings.ContainsAny(text, "\x01\x02\x03\x04\x05\x06") {
		return backlogTextAnchorAnswer{}, false
	}
	one := func(s string) (backlogTextAnchorAnswer, int) {
		r := &backlogTextAnchorReader{tracked: tracked, first: first, vars: map[string]string{}, anchors: map[string]bool{},
			pend: map[string][]string{}, pendX: map[string][]string{}, comment: -1}
		toks, subs := r.lex(s, 1)
		r.walk(toks, subs, 1, "")
		for _, held := range []map[string][]string{r.pend, r.pendX} {
			for _, k := range r.order {
				if r.ans.Unanchored == "" && len(held[k]) > 0 {
					r.ans.Unanchored = held[k][0]
				}
			}
		}
		return r.ans, r.comment
	}
	a, cut := one(text)
	if a.Unanchored == "" && cut >= 0 {
		b, _ := one(text[:cut])
		a.Unanchored, a.Tracked, a.Partial = b.Unanchored, a.Tracked || b.Tracked, a.Partial || b.Partial
	}
	return a, true
}

// backlogTextParenEnd is the index of the ')' that closes the '(' at i, quotes respected; -1 when none does.
func backlogTextParenEnd(t string, i int) int {
	depth, q := 0, byte(0)
	for ; i < len(t); i++ {
		c := t[i]
		switch {
		case q == '\'':
			if c == '\'' {
				q = 0
			}
		case c == '\\':
			i++
		case q == '"':
			if c == '"' {
				q = 0
			} else if c == '$' && i+1 < len(t) && t[i+1] == '(' {
				if i = backlogTextParenEnd(t, i+1); i < 0 {
					return -1
				}
			}
		case c == '\'' || c == '"':
			q = c
		case c == '(':
			depth++
		case c == ')':
			if depth--; depth == 0 {
				return i
			}
		}
	}
	return -1
}

// dollar reads the expansion at t[i], a '$'. It returns the template, and the index after the expansion.
func (r *backlogTextAnchorReader) dollar(t string, i int, subs *[]string) (string, int) {
	c := byte(0)
	if i+1 < len(t) {
		c = t[i+1]
	}
	switch {
	case c == '(':
		j := backlogTextParenEnd(t, i+1)
		if j < 0 {
			r.ans.Partial = true
			return backlogTextMarkOpen, len(t)
		}
		if i+2 < len(t) && t[i+2] == '(' {
			return backlogTextMarkOpen, j + 1
		}
		*subs = append(*subs, t[i+2:j])
		return backlogTextMarkSub + strconv.Itoa(len(*subs)-1) + backlogTextMarkSub, j + 1
	case c == '{':
		j := strings.IndexByte(t[i+2:], '}')
		if j < 0 {
			r.ans.Partial = true
			return backlogTextMarkOpen, len(t)
		}
		if name := t[i+2 : i+2+j]; backlogTextWordName.MatchString(name) {
			return backlogTextMarkVar + name + backlogTextMarkVar, i + 3 + j
		}
		return backlogTextMarkOpen, i + 3 + j
	case c != 0 && strings.IndexByte("0123456789?#@*$!-", c) >= 0:
		return backlogTextMarkOpen, i + 2
	}
	if name := backlogTextWordNameAt.FindString(t[i+1:]); name != "" {
		return backlogTextMarkVar + name + backlogTextMarkVar, i + 1 + len(name)
	}
	return "$", i + 1
}

// lex cuts a command text into tokens and returns the texts of its command substitutions.
func (r *backlogTextAnchorReader) lex(t string, depth int) ([]backlogTextToken, []string) {
	var (
		toks []backlogTextToken
		subs []string
		w    strings.Builder
		inw  bool
		q    byte
	)
	flush := func() {
		if inw {
			toks = append(toks, backlogTextToken{'w', w.String()})
		}
		w.Reset()
		inw = false
	}
	at := func(i, n int) string {
		if i+n > len(t) {
			return t[i:]
		}
		return t[i : i+n]
	}
	for i := 0; i < len(t); {
		c := t[i]
		if q == '\'' {
			if c == '\'' {
				q = 0
			} else {
				w.WriteByte(c)
			}
			i++
			continue
		}
		switch c {
		case '\\':
			next := at(i+1, 1)
			if q == '"' && (next == "" || strings.IndexByte("$`\"\\", next[0]) < 0) {
				w.WriteByte(c)
				i++
				continue
			}
			w.WriteString(next)
			inw = true
			i += 2
			continue
		case '$':
			tpl, next := r.dollar(t, i, &subs)
			w.WriteString(tpl)
			inw = true
			i = next
			continue
		case '`':
			r.ans.Partial = true
			w.WriteString(backlogTextMarkOpen)
			inw = true
			if j := strings.IndexByte(t[i+1:], '`'); j >= 0 {
				i += j + 2
			} else {
				i = len(t)
			}
			continue
		}
		if q == '"' {
			if c == '"' {
				q = 0
			} else {
				w.WriteByte(c)
			}
			i++
			continue
		}
		if c == '\'' || c == '"' {
			q, inw = c, true
			i++
			continue
		}
		if c == ' ' || c == '\t' {
			flush()
			i++
			continue
		}
		if c == '#' && !inw && depth == 1 && r.comment < 0 {
			r.comment = i
		}
		two := at(i, 2)
		if c == '<' || c == '>' || two == "&>" {
			if inw && c != '&' && backlogTextWordDigits.MatchString(w.String()) {
				w.Reset()
				inw = false
			}
			flush()
			op := string(c)
			switch {
			case at(i, 3) == "<<<":
				op = "<<<"
			case two == "<<":
				r.ans.Partial = true
				op = two
			case two == ">>" || two == ">&" || two == "<&" || two == "&>" || two == "<>" || two == ">|":
				op = two
			}
			toks = append(toks, backlogTextToken{'r', op})
			i += len(op)
			continue
		}
		if two == "&&" || two == "||" || two == ";;" {
			flush()
			toks = append(toks, backlogTextToken{'o', two})
			i += 2
			continue
		}
		if strings.IndexByte(";|&\n()", c) >= 0 {
			flush()
			toks = append(toks, backlogTextToken{'o', string(c)})
			i++
			continue
		}
		w.WriteByte(c)
		inw = true
		i++
	}
	if q != 0 {
		r.ans.Partial = true
	}
	flush()
	return toks, subs
}

// backlogTextWordSubs returns the numbers of the command substitutions in a word template.
func backlogTextWordSubs(w string) []int {
	var out []int
	parts := strings.Split(w, backlogTextMarkSub)
	for i := 1; i < len(parts); i += 2 {
		if n, err := strconv.Atoi(parts[i]); err == nil {
			out = append(out, n)
		}
	}
	return out
}

// backlogTextCommands groups tokens into simple commands.
func backlogTextCommands(toks []backlogTextToken) []*backlogTextCommand {
	var (
		out    []*backlogTextCommand
		cur    *backlogTextCommand
		open   bool
		level  int
		target string
	)
	start := func() {
		if !open {
			cur = &backlogTextCommand{level: level}
			out = append(out, cur)
			open = true
		}
	}
	for _, t := range toks {
		switch t.kind {
		case 'w':
			if target != "" {
				switch target {
				case "<":
					cur.in = t.text
				case ">":
					cur.out = t.text
				case "<<<":
					cur.here = t.text
				}
				cur.subs = append(cur.subs, backlogTextWordSubs(t.text)...)
				target = ""
				continue
			}
			start()
			if len(cur.words) == 0 && t.text == "{" {
				cur.opens++
				continue
			}
			if len(cur.words) == 0 && t.text == "}" {
				cur.closes = true
				continue
			}
			cur.words = append(cur.words, t.text)
			cur.subs = append(cur.subs, backlogTextWordSubs(t.text)...)
		case 'r':
			start()
			target = t.text
		default:
			switch {
			case t.text == "(" || t.text == ")":
				if open {
					cur.sep = t.text
				}
				open = false
				if t.text == "(" {
					level++
				} else if level > 0 {
					level--
				}
			case open:
				cur.sep = t.text
				open = false
			case cur != nil && (cur.sep == ")" || cur.sep == ""):
				cur.sep = t.text
			}
		}
	}
	return out
}

// expand puts every known variable into a word template. ok is false when something in it is unresolved.
func (r *backlogTextAnchorReader) expand(w string) (string, bool) {
	ok := true
	var b strings.Builder
	parts := strings.Split(w, backlogTextMarkVar)
	for i, p := range parts {
		if i%2 == 0 {
			b.WriteString(p)
			continue
		}
		if v, known := r.vars[p]; known {
			b.WriteString(v)
		} else {
			ok = false
			b.WriteString("$" + p)
		}
	}
	out := b.String()
	return out, ok && !strings.Contains(out, backlogTextMarkSub) && !strings.Contains(out, backlogTextMarkOpen)
}

// path is the tracked path a word names, "" for none.
func (r *backlogTextAnchorReader) path(w string) string {
	v, ok := r.expand(w)
	if !ok {
		r.ans.Partial = true
		return ""
	}
	v = strings.TrimSuffix(strings.TrimPrefix(v, "./"), "/")
	if r.tracked.files[v] {
		return v
	}
	if r.tracked.dirs[v] {
		r.ans.Partial = true
	}
	return ""
}

// readPath is the tracked path a read names: path's answer, or the one the word gives once its empty and "."
// parts are dropped. An anchor is never taken from the second.
func (r *backlogTextAnchorReader) readPath(w string) string {
	if p := r.path(w); p != "" {
		return p
	}
	v, ok := r.expand(w)
	if !ok || strings.HasPrefix(v, "/") {
		return ""
	}
	var parts []string
	for _, p := range strings.Split(v, "/") {
		if p != "" && p != "." {
			parts = append(parts, p)
		}
	}
	if v = strings.Join(parts, "/"); r.tracked.files[v] {
		return v
	}
	return ""
}

// anchorPattern says whether a pattern proves something about a path: it holds an identifier of four
// characters or more, is not a script's first-line mark, and its text is not on the path's first line.
func (r *backlogTextAnchorReader) anchorPattern(pattern, path string) bool {
	v, ok := r.expand(pattern)
	if !ok || !backlogTextWordIdent.MatchString(backlogTextWordClass.ReplaceAllString(v, "")) || backlogTextWordShebang.MatchString(v) {
		return false
	}
	first, ok := r.first(path)
	return ok && !strings.Contains(first, strings.TrimSuffix(strings.TrimPrefix(v, "^"), "$"))
}

// backlogTextExit9 says whether command m, standing at a level, is `exit 9` and leaves the receipt.
func backlogTextExit9(cs []*backlogTextCommand, m, level int) bool {
	return m < len(cs) && len(cs[m].words) == 2 && cs[m].words[0] == "exit" && cs[m].words[1] == "9" &&
		cs[m].level == level && cs[m].sep != "|" && cs[m].sep != "&"
}

// backlogTextExit9After says whether what follows command c is `exit 9`, or a { } group that always reaches one.
func backlogTextExit9After(cs []*backlogTextCommand, c int) bool {
	m, level := c+1, cs[c].level
	if m >= len(cs) {
		return false
	}
	if cs[m].opens == 0 {
		return backlogTextExit9(cs, m, level)
	}
	depth, found := 0, false
	for ; m < len(cs); m++ {
		depth += cs[m].opens
		conditional := cs[m].opens == 0 && (cs[m-1].sep == "&&" || cs[m-1].sep == "||")
		if backlogTextExit9(cs, m, level) && !conditional {
			found = true
		}
		if cs[m].closes {
			depth--
		}
		if depth <= 0 {
			return found && cs[m].sep != "|" && cs[m].sep != "&"
		}
	}
	return found
}

// backlogTextGates says whether command c failing leaves the receipt with exit 9: c is in an && chain at one
// level whose end is joined by || to exit 9, and the chain is not itself the right side of an ||.
func backlogTextGates(cs []*backlogTextCommand, c int) bool {
	m := c
	for m > 0 && cs[m-1].sep == "&&" {
		m--
	}
	if m > 0 && cs[m-1].sep == "||" {
		return false
	}
	for m = c; cs[m].sep == "&&"; {
		if m++; m >= len(cs) || cs[m].level != cs[c].level {
			return false
		}
	}
	return cs[m].sep == "||" && backlogTextExit9After(cs, m)
}

// backlogTextCountHolds says whether a comparison that holds means a count of one or more.
func backlogTextCountHolds(op, k string) bool {
	if !backlogTextWordDigits.MatchString(k) {
		return false
	}
	zero := strings.Trim(k, "0") == ""
	switch op {
	case "-gt":
		return true
	case "-ge", "-eq", "=", "==":
		return !zero
	case "-ne":
		return zero
	}
	return false
}

// backlogTextGrepDot says whether a command is a quiet grep for any character, of its standard input.
func backlogTextGrepDot(c *backlogTextCommand) bool {
	return len(c.words) == 3 && c.words[0] == "grep" && backlogTextWordQuiet.MatchString(c.words[1]) &&
		!strings.ContainsAny(c.words[1], "vL") && c.words[2] == "."
}

// hold keeps a read waiting under a capture's key.
func (r *backlogTextAnchorReader) hold(m map[string][]string, key, path string) {
	known := false
	for _, k := range r.order {
		known = known || k == key
	}
	if !known {
		r.order = append(r.order, key)
	}
	m[key] = append(m[key], path)
}

// grepArgs reads a grep's arguments from words[s:]; git says it is git's own grep.
func (r *backlogTextAnchorReader) grepArgs(c *backlogTextCommand, s int, git bool) backlogTextReads {
	var out backlogTextReads
	have, ended := false, false
	set := func(p string) {
		if !have {
			out.pattern = p
		}
		have = true
	}
	for j := s; j < len(c.words); j++ {
		a := c.words[j]
		if !ended && a == "--" {
			ended = true
			continue
		}
		if !ended && strings.HasPrefix(a, "--") {
			switch {
			case a == "--quiet" || a == "--silent":
				out.quiet = true
			case a == "--invert-match" || a == "--files-without-match":
				out.inverted = true
			case strings.HasPrefix(a, "--regexp="):
				set(a[len("--regexp="):])
			case a == "--regexp":
				j++
				set(c.word(j))
			case a == "--file" || strings.HasPrefix(a, "--file="):
				if a == "--file" {
					j++
				}
				out.pattern, have = backlogTextMarkOpen, true
			}
			continue
		}
		if !ended && len(a) > 1 && a[0] == '-' {
			for k := 1; k < len(a); k++ {
				switch a[k] {
				case 'q':
					out.quiet = true
				case 'v', 'L':
					out.inverted = true
				}
				if strings.IndexByte("efmABCdD", a[k]) < 0 {
					continue
				}
				rest := a[k+1:]
				if rest == "" {
					j++
					rest = c.word(j)
				}
				if a[k] == 'e' {
					set(rest)
				} else if a[k] == 'f' {
					out.pattern, have = backlogTextMarkOpen, true
				}
				break
			}
			continue
		}
		if !have {
			set(a)
			continue
		}
		if git && !ended {
			v, ok := r.expand(a)
			switch {
			case !ok:
				r.ans.Partial = true
			case r.tracked.files[v] || r.tracked.dirs[v]:
				out.files = append(out.files, a)
			case v != "HEAD" && v != "@":
				out.history = true
			}
			continue
		}
		out.files = append(out.files, a)
	}
	return out
}

// backlogTextAwkArgs reads an awk's arguments from words[s:].
func backlogTextAwkArgs(c *backlogTextCommand, s int) backlogTextReads {
	var out backlogTextReads
	have := false
	for j := s; j < len(c.words); j++ {
		a := c.words[j]
		switch {
		case !have && len(a) > 1 && a[0] == '-':
			if a == "-f" {
				out.pattern, have = backlogTextMarkOpen, true
			}
			if a == "-f" || a == "-F" || a == "-v" {
				j++
			}
		case !have:
			out.pattern, have = a, true
		case backlogTextWordAssign.MatchString(a):
		default:
			out.files = append(out.files, a)
		}
	}
	return out
}

// backlogTextSedArgs reads a sed's arguments from words[s:].
func backlogTextSedArgs(c *backlogTextCommand, s int) backlogTextReads {
	var out backlogTextReads
	have, ended := false, false
	for j := s; j < len(c.words); j++ {
		a := c.words[j]
		switch {
		case !ended && a == "--":
			ended = true
		case !ended && len(a) > 1 && a[0] == '-':
			if a == "--expression" || backlogTextWordSedE.MatchString(a) {
				j++
				if !have {
					out.pattern = c.word(j)
				}
				have = true
			} else if a == "-f" {
				j++
				out.pattern, have = backlogTextMarkOpen, true
			}
		case !have:
			out.pattern, have = a, true
		default:
			out.files = append(out.files, a)
		}
	}
	return out
}

// showArgs reads the operands of a `git show` from words[s:]: a path at HEAD or in the index is a read.
func (r *backlogTextAnchorReader) showArgs(c *backlogTextCommand, s int) backlogTextReads {
	var out backlogTextReads
	for _, a := range c.words[s:] {
		if strings.HasPrefix(a, "-") {
			continue
		}
		v, ok := r.expand(a)
		if !ok {
			r.ans.Partial = true
			continue
		}
		if i := strings.IndexByte(v, ':'); i >= 0 && (v[:i] == "HEAD" || v[:i] == "@" || i == 0) {
			out.files = append(out.files, v[i+1:])
		}
	}
	return out
}

// settle anchors every read held under the capture a test's word names.
func (r *backlogTextAnchorReader) settle(cs []*backlogTextCommand, c, j, depth int, neg bool) {
	w := cs[c].word(j)
	if len(w) < 3 || depth > 1 || cs[c].level > 0 || neg || !backlogTextGates(cs, c) {
		return
	}
	var key string
	switch inner := w[1 : len(w)-1]; {
	case w[:1] == backlogTextMarkSub && w[len(w)-1:] == backlogTextMarkSub:
		key = backlogTextMarkKey + strconv.Itoa(depth) + backlogTextMarkKey + inner
	case w[:1] == backlogTextMarkVar && w[len(w)-1:] == backlogTextMarkVar:
		key = inner
	default:
		return
	}
	for _, p := range r.pend[key] {
		r.anchors[p] = true
	}
	r.pend[key] = nil
}

// settleHere anchors, of the reads held under a capture, those the pattern proves something about.
func (r *backlogTextAnchorReader) settleHere(name, pattern string) {
	for _, held := range []map[string][]string{r.pend, r.pendX} {
		var keep []string
		for _, p := range held[name] {
			if r.anchorPattern(pattern, p) {
				r.anchors[p] = true
			} else {
				keep = append(keep, p)
			}
		}
		held[name] = keep
	}
}

// compare reads `cmp -s path copy && exit 9`, where copy was written by a rewrite of path.
func (r *backlogTextAnchorReader) compare(cs []*backlogTextCommand, c int) {
	if cs[c].level > 0 || cs[c].sep != "&&" || !backlogTextExit9(cs, c+1, 0) || (c > 0 && cs[c-1].sep == "||") {
		return
	}
	var ops []string
	for _, a := range cs[c].words[1:] {
		if !strings.HasPrefix(a, "-") {
			ops = append(ops, a)
		}
	}
	if len(ops) != 2 {
		return
	}
	for k := range ops {
		p := r.path(ops[k])
		copied, _ := r.expand(ops[1-k])
		key := backlogTextMarkCopy + copied
		if p == "" {
			continue
		}
		for _, held := range r.pend[key] {
			if held == p {
				r.anchors[p] = true
				r.pend[key] = nil
				return
			}
		}
	}
}

// walk judges every command of one command text, the substitutions in a command before the command itself.
// depth is 1 for the receipt and more inside a substitution, where no exit leaves the receipt. capture is
// the key the reads of this text wait under, "" for none.
func (r *backlogTextAnchorReader) walk(toks []backlogTextToken, subs []string, depth int, capture string) {
	cs := backlogTextCommands(toks)
	for c, cmd := range cs {
		names := map[int]string{}
		for _, w := range cmd.words {
			if !backlogTextWordAssign.MatchString(w) {
				break
			}
			eq := strings.IndexByte(w, '=')
			for _, k := range backlogTextWordSubs(w[eq+1:]) {
				if _, taken := names[k]; !taken {
					names[k] = w[:eq]
				}
			}
		}
		for _, k := range cmd.subs {
			if k >= len(subs) {
				continue
			}
			key := names[k]
			num := strconv.Itoa(k)
			if key == "" && cmd.word(0) == "[" && cmd.word(1) == backlogTextMarkSub+num+backlogTextMarkSub {
				key = backlogTextMarkKey + strconv.Itoa(depth) + backlogTextMarkKey + num
			}
			if key == "" {
				key = capture
			}
			t, s := r.lex(subs[k], depth+1)
			r.walk(t, s, depth+1, key)
		}
		r.command(cs, c, depth, capture)
	}
}

// command judges one command.
func (r *backlogTextAnchorReader) command(cs []*backlogTextCommand, c, depth int, capture string) {
	cmd := cs[c]
	j, neg, isIf := 0, false, false
lead:
	for ; j < len(cmd.words); j++ {
		switch w := cmd.words[j]; {
		case w == "!":
			neg = true
		case w == "if":
			isIf = true
		case w == "case":
			r.ans.Partial = true
			return
		case !backlogTextWordLead.MatchString(w):
			break lead
		}
	}
	for ; j < len(cmd.words) && backlogTextWordAssign.MatchString(cmd.words[j]); j++ {
		eq := strings.IndexByte(cmd.words[j], '=')
		v, ok := r.expand(cmd.words[j][eq+1:])
		if !ok {
			v = backlogTextMarkOpen
		}
		r.vars[cmd.words[j][:eq]] = v
	}
	if j >= len(cmd.words) {
		return
	}
	name, ok := r.expand(cmd.words[j])
	if ok && (name == "env" || name == "command") {
		for j++; j < len(cmd.words) && backlogTextWordAssign.MatchString(cmd.words[j]); j++ {
		}
		name, ok = r.expand(cmd.word(j))
	}
	if !ok {
		r.ans.Partial = true
		return
	}
	name = name[strings.LastIndexByte(name, '/')+1:]

	var rd backlogTextReads
	isGrep := false
	switch name {
	case "[", "test":
		n := len(cmd.words)
		closed := name == "test" && n == j+4 || name == "[" && n == j+5 && cmd.word(j+4) == "]"
		if cmd.word(j+1) == "-n" {
			r.settle(cs, c, j+2, depth, neg)
		} else if closed && backlogTextCountHolds(cmd.word(j+2), cmd.word(j+3)) {
			r.settle(cs, c, j+1, depth, neg)
		}
		return
	case "cmp":
		if depth == 1 && !neg && j == 0 {
			r.compare(cs, c)
		}
		return
	case "grep", "egrep", "fgrep":
		isGrep = true
		rd = r.grepArgs(cmd, j+1, false)
	case "awk", "gawk", "nawk":
		rd = backlogTextAwkArgs(cmd, j+1)
	case "sed":
		rd = backlogTextSedArgs(cmd, j+1)
	case "cat":
		for _, a := range cmd.words[j+1:] {
			if a == "-" || !strings.HasPrefix(a, "-") {
				rd.files = append(rd.files, a)
			}
		}
	case "git":
		switch sub := cmd.word(j + 1); {
		case sub == "grep":
			isGrep = true
			rd = r.grepArgs(cmd, j+2, true)
		case sub == "show":
			rd = r.showArgs(cmd, j+2)
		default:
			if strings.HasPrefix(sub, "-") {
				r.ans.Partial = true
			}
			return
		}
	default:
		return
	}
	if rd.history {
		return
	}
	if cmd.in != "" {
		rd.files = append(rd.files, cmd.in)
	}
	top := depth == 1 && cmd.level == 0
	single := len(rd.files) == 1 && !rd.inverted && top

	anchor := ""
	if single && isGrep && rd.quiet {
		if p := r.path(rd.files[0]); p != "" && r.anchorPattern(rd.pattern, p) {
			switch {
			case !neg && backlogTextGates(cs, c):
				anchor = p
			case neg && isIf && (cmd.sep == ";" || cmd.sep == "\n") && c+1 < len(cs) && len(cs[c+1].words) == 3 &&
				cs[c+1].words[0] == "then" && cs[c+1].words[1] == "exit" && cs[c+1].words[2] == "9" &&
				cs[c+1].level == 0 && cs[c+1].sep != "|" && cs[c+1].sep != "&":
				anchor = p
			}
		}
	}
	if anchor == "" && single && !neg && cmd.sep == "|" && c+1 < len(cs) && backlogTextGrepDot(cs[c+1]) && backlogTextGates(cs, c+1) {
		if p := r.path(rd.files[0]); p != "" && r.anchorPattern(rd.pattern, p) {
			anchor = p
		}
	}
	if isGrep && rd.quiet && !rd.inverted && len(rd.files) == 0 && top && !neg && backlogTextGates(cs, c) {
		if h := cmd.here; len(h) > 2 && h[:1] == backlogTextMarkVar && h[len(h)-1:] == backlogTextMarkVar {
			r.settleHere(h[1:len(h)-1], rd.pattern)
		}
	}
	copyKey := ""
	if single && !isGrep && cmd.out != "" {
		out, _ := r.expand(cmd.out)
		copyKey = backlogTextMarkCopy + out
	}
	for _, f := range rd.files {
		p := r.readPath(f)
		if p == "" {
			continue
		}
		r.ans.Tracked = true
		switch {
		case r.anchors[p]:
		case p == anchor:
			r.anchors[p] = true
		case capture != "" && !rd.inverted && r.anchorPattern(rd.pattern, p):
			r.hold(r.pend, capture, p)
		case capture != "":
			r.hold(r.pendX, capture, p)
		case copyKey != "" && r.anchorPattern(rd.pattern, p):
			r.hold(r.pend, copyKey, p)
		case r.ans.Unanchored == "":
			r.ans.Unanchored = p
		}
	}
}
