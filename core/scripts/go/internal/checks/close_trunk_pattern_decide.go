package checks

import (
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// closeTrunkPattern is one extended regular expression of a project's class file. It is matched against one
// line at a time.
type closeTrunkPattern struct {
	Text     string
	re       *regexp.Regexp
	Groups   int
	Anchored bool // every top-level alternative opens with ^ and ends with $
	Settled  bool // in every line it matches, only one text can be the first group's
	named    bool // it holds a named class, such as [[:alpha:]]
	wide     bool // it holds a . or a bracket expression
}

// closeTrunkTok is one piece of an expression: 'a' an atom, 'u' a letter outside ASCII, 'q' a repeat, or one
// of ( ) | ^ $ itself. in is the group the piece stands in, mate the other end of a parenthesis; -1 for none.
type closeTrunkTok struct {
	kind     byte
	text     string
	in, mate int
}

// closeTrunkCompile takes an expression whose every construct has one meaning in an extended regular
// expression and in this program's matcher. For any other it answers why it is not taken.
func closeTrunkCompile(pattern string) (p closeTrunkPattern, why string) {
	toks, why := closeTrunkScan(pattern)
	if why == "" {
		why = closeTrunkShape(toks)
	}
	if why != "" {
		return p, why
	}
	p = closeTrunkPattern{Text: pattern, Anchored: true}
	text := ""
	for _, t := range toks {
		text += t.text
		switch {
		case t.kind == '(':
			p.Groups++
		case t.kind == 'a' && (t.text == "." || t.text[0] == '['):
			p.wide = true
			p.named = p.named || strings.Contains(t.text, "[:")
		}
	}
	p.Settled = closeTrunkSettled(toks)
	var err error
	if p.re, err = regexp.CompilePOSIX(text); err != nil {
		return closeTrunkPattern{}, "it cannot be compiled: " + err.Error()
	}
	for i, t := range toks {
		if t.in >= 0 {
			continue
		}
		opens := i == 0 || toks[i-1].kind == '|' && toks[i-1].in < 0
		ends := i == len(toks)-1 || toks[i+1].kind == '|' && toks[i+1].in < 0
		if opens && t.kind != '^' || ends && t.kind != '$' {
			p.Anchored = false
		}
	}
	return p, ""
}

// Unread is why this program does not say whether the expression matches line; "" when it does.
func (p closeTrunkPattern) Unread(line string) string {
	ascii := true
	for i := 0; i < len(line); i++ {
		ascii = ascii && line[i] < utf8.RuneSelf
	}
	switch {
	case p.named && !ascii:
		return "it holds a named character class and the text holds a character outside ASCII"
	case p.wide && !utf8.ValidString(line):
		return "it holds a '.' or a bracket expression and the text is not valid UTF-8"
	}
	return ""
}

// Match says whether the expression matches somewhere in a line it can be asked about.
func (p closeTrunkPattern) Match(line string) bool { return p.re.MatchString(line) }

// First is the text of the first group in line; hit is false when line does not match.
func (p closeTrunkPattern) First(line string) (text string, hit bool) {
	m := p.re.FindStringSubmatch(line)
	if len(m) < 2 {
		return "", false
	}
	return m[1], true
}

func closeTrunkScan(s string) (toks []closeTrunkTok, why string) {
	if s == "" {
		return nil, "it is empty"
	}
	if s[0] == '-' {
		return nil, "it starts with a dash"
	}
	var open []int
	add := func(kind byte, text string) {
		in := -1
		if len(open) > 0 {
			in = open[len(open)-1]
		}
		toks = append(toks, closeTrunkTok{kind: kind, text: text, in: in, mate: -1})
	}
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == '\\':
			if i+1 == len(s) {
				return nil, "it ends in a backslash"
			}
			n := s[i+1]
			if !base.IsPunctC(n) || n == '<' || n == '>' || n == '\'' || n == '`' {
				return nil, "a backslash before '" + s[i+1:i+2] + "' has no one meaning"
			}
			add('a', s[i:i+2])
			i += 2
		case c == '[':
			text, n, why := closeTrunkBracket(s[i:])
			if why != "" {
				return nil, why
			}
			add('a', text)
			i += n
		case c == '(':
			add('(', "(")
			open = append(open, len(toks)-1)
			i++
		case c == ')':
			if len(open) == 0 {
				return nil, "a ')' closes no group"
			}
			o := open[len(open)-1]
			open = open[:len(open)-1]
			add(')', ")")
			toks[o].mate, toks[len(toks)-1].mate = len(toks)-1, o
			i++
		case c == '|' || c == '^' || c == '$':
			add(c, s[i:i+1])
			i++
		case c == '*' || c == '+' || c == '?':
			add('q', s[i:i+1])
			i++
		case c == '{':
			n := closeTrunkInterval(s[i:])
			if n == 0 {
				return nil, "a '{' opens no repeat count of the form {n}, {n,} or {n,m} up to 255"
			}
			add('q', s[i:i+n])
			i += n
		case c == '}' || c == ']':
			add('a', "\\"+s[i:i+1])
			i++
		case c >= utf8.RuneSelf:
			r, n := utf8.DecodeRuneInString(s[i:])
			if r == utf8.RuneError {
				return nil, "it holds a byte that is no text"
			}
			add('u', s[i:i+n])
			i += n
		case c < ' ' && c != '\t' || c == 0x7f:
			return nil, "it holds a control character"
		default:
			add('a', s[i:i+1])
			i++
		}
	}
	if len(open) > 0 {
		return nil, "a '(' is never closed"
	}
	return toks, ""
}

// closeTrunkInterval is the length of the repeat count s opens with, or 0.
func closeTrunkInterval(s string) int {
	i := 1
	num := func() int {
		v, from := 0, i
		for i < len(s) && s[i] >= '0' && s[i] <= '9' && i-from < 4 {
			v = v*10 + int(s[i]-'0')
			i++
		}
		if i == from || v > 255 {
			return -1
		}
		return v
	}
	lo := num()
	if lo < 0 || i == len(s) {
		return 0
	}
	if s[i] == ',' {
		i++
		if i < len(s) && s[i] != '}' {
			if hi := num(); hi < lo {
				return 0
			}
		}
	}
	if i == len(s) || s[i] != '}' {
		return 0
	}
	return i + 1
}

func closeTrunkClassName(name string) bool {
	switch name {
	case "alpha", "digit", "alnum", "upper", "lower", "space", "blank", "punct", "print", "graph", "cntrl", "xdigit":
		return true
	}
	return false
}

// closeTrunkBracket reads the bracket expression s opens with: its spelling for the matcher and its length.
func closeTrunkBracket(s string) (text string, n int, why string) {
	i, out := 1, "["
	if i < len(s) && s[i] == '^' {
		out += "^"
		i++
	}
	put := func(b byte) {
		if base.IsPunctC(b) {
			out += "\\"
		}
		out += string(rune(b))
	}
	for first := true; i < len(s); first = false {
		c := s[i]
		if c == ']' && !first {
			return out + "]", i + 1, ""
		}
		if c == '[' && i+1 < len(s) && s[i+1] == ':' {
			j := i + 2
			for j < len(s) && base.IsAlnumC(s[j]) {
				j++
			}
			if j+1 >= len(s) || s[j:j+2] != ":]" || !closeTrunkClassName(s[i+2:j]) {
				return "", 0, "a bracket expression names no known character class"
			}
			out += s[i : j+2]
			i = j + 2
			if i+1 < len(s) && s[i] == '-' && s[i+1] != ']' {
				return "", 0, "a bracket expression has a range that starts at a character class"
			}
			continue
		}
		if why := closeTrunkBracketByte(s, i); why != "" {
			return "", 0, why
		}
		if i+2 < len(s) && s[i+1] == '-' && s[i+2] != ']' {
			hi := s[i+2]
			if why := closeTrunkBracketByte(s, i+2); why != "" {
				return "", 0, why
			}
			if hi == '[' || hi < c {
				return "", 0, "a bracket expression has a range that does not go up"
			}
			put(c)
			out += "-"
			put(hi)
			i += 3
			if i+1 < len(s) && s[i] == '-' && s[i+1] != ']' {
				return "", 0, "a bracket expression has a range that starts where another ends"
			}
			continue
		}
		put(c)
		i++
	}
	return "", 0, "a '[' is never closed"
}

func closeTrunkBracketByte(s string, i int) string {
	switch c := s[i]; {
	case c >= utf8.RuneSelf || c < ' ' && c != '\t' || c == 0x7f:
		return "a bracket expression holds a character that is not plain ASCII"
	case c == '[' && i+1 < len(s) && (s[i+1] == '.' || s[i+1] == '='):
		return "a bracket expression holds a collating name"
	case c == '\\' && i+1 < len(s) && base.IsAlnumC(s[i+1]):
		return "a bracket expression holds a backslash before a letter or a digit"
	}
	return ""
}

// closeTrunkShape answers why the pieces, each good by itself, do not stand where they have one meaning.
func closeTrunkShape(toks []closeTrunkTok) string {
	for i, t := range toks {
		opens := i == 0 || toks[i-1].kind == '(' || toks[i-1].kind == '|'
		ends := i == len(toks)-1 || toks[i+1].kind == ')' || toks[i+1].kind == '|'
		switch t.kind {
		case '|', ')':
			if opens {
				return "it holds an empty alternative"
			}
		case '^':
			if !closeTrunkLeads(toks, i) {
				return "a '^' stands where the line cannot start"
			}
		case '$':
			if !closeTrunkTrails(toks, i) {
				return "a '$' stands where the line cannot end"
			}
		case 'q':
			if opens {
				return "a repeat has nothing before it"
			}
			switch p := toks[i-1]; p.kind {
			case 'q':
				return "a repeat follows a repeat"
			case 'u':
				return "a repeat follows a letter outside ASCII"
			case '^', '$':
				return "a repeat follows an anchor"
			case ')':
				for _, in := range toks[p.mate:i] {
					if in.kind == '^' || in.kind == '$' {
						return "a repeated group holds an anchor"
					}
				}
			}
		}
		if ends && t.kind == '|' {
			return "it holds an empty alternative"
		}
	}
	return ""
}

func closeTrunkLeads(toks []closeTrunkTok, i int) bool {
	for ; ; i = toks[i].in {
		if i > 0 && toks[i-1].kind != '(' && toks[i-1].kind != '|' {
			return false
		}
		if toks[i].in < 0 {
			return true
		}
	}
}

func closeTrunkTrails(toks []closeTrunkTok, i int) bool {
	for {
		if i < len(toks)-1 && toks[i+1].kind != ')' && toks[i+1].kind != '|' {
			return false
		}
		if toks[i].in < 0 {
			return true
		}
		i = toks[toks[i].in].mate
	}
}

// closeTrunkItem is one atom with its repeat, or (opaque) a group whose text is not followed further.
type closeTrunkItem struct {
	has    [utf8.RuneSelf]bool // the ASCII characters the atom takes
	other  bool                // it can take a character outside ASCII
	some   bool                // it takes at least one character
	varies bool                // it can take more or fewer
	opaque bool
}

func (a closeTrunkItem) apart(b closeTrunkItem) bool {
	for i := range a.has {
		if a.has[i] && b.has[i] {
			return false
		}
	}
	return !a.opaque && !b.opaque && !(a.other && b.other)
}

// closeTrunkSettled says whether the first group's two ends each stand at one place in any line matched. An
// end is settled from the line's start or from its end: every piece on the way takes a set number of
// characters, or repeats one atom up to a character that atom does not take.
func closeTrunkSettled(toks []closeTrunkTok) bool {
	n, open := len(toks), -1
	for i, t := range toks {
		if t.kind == '|' && t.in < 0 {
			return false
		}
		if t.kind == '(' && open < 0 {
			open = i
		}
	}
	if open < 0 || toks[0].kind != '^' || toks[n-1].kind != '$' || toks[toks[open].mate+1].kind == 'q' {
		return false
	}
	end := toks[open].mate
	before := closeTrunkItems(toks, 1, open)
	group := closeTrunkItems(toks, open+1, end)
	after := closeTrunkItems(toks, end+1, n-1)
	all := append(append(append([]closeTrunkItem{}, before...), group...), after...)
	back := make([]closeTrunkItem, len(all))
	for i, it := range all {
		back[len(all)-1-i] = it
	}
	starts := closeTrunkSteady(all, len(before)) || closeTrunkSteady(back, len(after)+len(group))
	ends := closeTrunkSteady(back, len(after)) || closeTrunkSteady(all, len(before)+len(group))
	return starts && ends
}

// closeTrunkSteady says whether each of the first n items ends at one place, the first starting at the
// line's edge.
func closeTrunkSteady(items []closeTrunkItem, n int) bool {
	for i, it := range items[:n] {
		if it.opaque {
			return false
		}
		if !it.varies {
			continue
		}
		for _, next := range items[i+1:] {
			if !it.apart(next) {
				return false
			}
			if next.some {
				break
			}
		}
	}
	return true
}

// closeTrunkItems is the pieces lo to hi as items. A plain group is its own pieces; one that is repeated or
// holds alternatives is opaque.
func closeTrunkItems(toks []closeTrunkTok, lo, hi int) []closeTrunkItem {
	var out []closeTrunkItem
	for i := lo; i < hi; i++ {
		t := toks[i]
		switch t.kind {
		case '|':
			return []closeTrunkItem{{opaque: true}}
		case '(':
			if toks[t.mate+1].kind == 'q' {
				out = append(out, closeTrunkItem{opaque: true})
				i = t.mate + 1
				continue
			}
			out = append(out, closeTrunkItems(toks, i+1, t.mate)...)
			i = t.mate
		case 'q':
			it := &out[len(out)-1]
			least, most := t.text, ""
			switch t.text {
			case "*", "?":
				least = "0"
			case "+":
				least = "1"
			default:
				var comma bool
				least, most, comma = strings.Cut(t.text[1:len(t.text)-1], ",")
				if !comma {
					most = least
				}
			}
			it.some = strings.Trim(least, "0") != ""
			it.varies = least != most
		default:
			out = append(out, closeTrunkAtom(t))
		}
	}
	return out
}

func closeTrunkAtom(t closeTrunkTok) closeTrunkItem {
	it := closeTrunkItem{some: true}
	re, err := regexp.CompilePOSIX("^" + t.text + "$")
	if err != nil {
		return closeTrunkItem{opaque: true}
	}
	for i := range it.has {
		it.has[i] = re.MatchString(string(rune(i)))
	}
	it.other = t.kind == 'u' || t.text == "." || strings.HasPrefix(t.text, "[^")
	return it
}
