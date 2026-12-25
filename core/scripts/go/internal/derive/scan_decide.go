package derive

import "strings"

// The scan of a recorded command's text, on bytes, before bash is given any of it. It refuses everything
// bash could ACT on: a chain, a redirect, a substitution, an expanding dollar, a brace form that makes an
// active character. What it lets through, bash can only quote-remove and expand braces, globs and a tilde
// in. Every character the scan tests is ASCII, and the command runs in UTF-8 or in C (run.go), where no
// byte of a longer character is an ASCII one, so bytes and characters agree on where a quote opens.

// What a scan answers.
const (
	scanClean    = 0
	scanQuote    = 3 // an unbalanced quote, or (chain reading) a frame still open at the end
	scanAnsiC    = 4 // $'...'
	scanBacktick = 5
	scanDollar   = 6 // a dollar bash expands
	scanPipeAmp  = 7 // |& (chain reading only)
	scanOpener   = 8 // $( ${ <( >( (chain reading only: the segment's own class)
	scanChain    = 9 // ; & < > || $( ${, or a brace form that makes a dollar, a backtick or a backslash
)

// dollarNames is what makes a dollar expand: a name character, a digit, a special parameter, or [.
const dollarNames = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz_0123456789@*#?$!-["

func isUpper(b byte) bool { return b >= 'A' && b <= 'Z' }
func isLower(b byte) bool { return b >= 'a' && b <= 'z' }

// scanPipes is the safety scan: the command split on its top-level pipes, or the class that refuses it.
func scanPipes(line string) ([]string, int) {
	var segs []string
	var out []byte
	sq, dq := false, false
	prev := byte(' ')
	n := len(line)
	for i := 0; i < n; i++ {
		ch := line[i]
		// A substitution or an or-list, read as a raw pair: `$(` and `${` outside single quotes, `||`
		// outside both. It looks one past a backslash, so an escaped first character does not acquit it.
		if !sq && (ch == '$' || ch == '|' || ch == '\\') {
			j := i
			if ch == '\\' {
				j = i + 1
			}
			if j+1 < n {
				pr := line[j : j+2]
				if pr == "$(" || pr == "${" || (!dq && pr == "||") {
					return nil, scanChain
				}
			}
		}
		// A brace form that makes an active character, outside quotes: a dollar ending an alternative
		// meets whatever follows the brace; a letter range spanning both cases yields a backslash and a
		// backtick.
		if !sq && !dq && ch == '$' && i+1 < n && (line[i+1] == ',' || line[i+1] == '}') {
			return nil, scanChain
		}
		if !sq && !dq && ch == '{' && i+5 < n && line[i+2:i+4] == ".." && (line[i+5] == '}' || line[i+5] == '.') {
			lo, hi := line[i+1], line[i+4]
			if (isUpper(lo) && isLower(hi)) || (isLower(lo) && isUpper(hi)) {
				return nil, scanChain
			}
		}
		// An unquoted # opening a word is a comment: bash reads no further. The raw pairs stay refused in it.
		if ch == '#' && !sq && !dq && (prev == ' ' || prev == '\t') {
			rest := line[i:]
			if strings.Contains(rest, "$(") || strings.Contains(rest, "${") || strings.Contains(rest, "||") {
				return nil, scanChain
			}
			break
		}
		if ch == '$' && !sq && !dq && i+1 < n && line[i+1] == '\'' {
			return nil, scanAnsiC
		}
		if ch == '$' && !sq && i+1 < n && (strings.IndexByte(dollarNames, line[i+1]) >= 0 || (!dq && line[i+1] == '"')) {
			return nil, scanDollar
		}
		// Inside single quotes a backslash is literal; everywhere else it escapes the next character.
		if ch == '\\' && !sq {
			out = append(out, ch)
			i++
			if i < n {
				out = append(out, line[i])
			}
			prev = 'x'
			continue
		}
		if ch == '`' && !sq {
			return nil, scanBacktick
		}
		if ch == '\'' && !dq {
			sq = !sq
			out = append(out, ch)
			prev = ch
			continue
		}
		if ch == '"' && !sq {
			dq = !dq
			out = append(out, ch)
			prev = ch
			continue
		}
		if !sq && !dq && (ch == ';' || ch == '&' || ch == '<' || ch == '>') {
			return nil, scanChain
		}
		if ch == '|' && !sq && !dq {
			segs = append(segs, string(out))
			out = out[:0]
			prev = ' '
			continue
		}
		out = append(out, ch)
		prev = ch
	}
	if sq || dq {
		return nil, scanQuote
	}
	return append(segs, string(out)), scanClean
}

// chainSeg is one segment of the chain reading: the text between two control operators.
type chainSeg struct {
	Status int    // scanClean, or the segment's own class (4, 5, 6, 8)
	Op     string // the operator that ended it: ; && || &, "" for the last
	Glob   bool   // it carries an unquoted, unescaped * ? [ or ~
	Text   string
}

// scanChains is the chain reading, used only to explain a command the safety scan refused as a chain: the
// same quote rules, split on the top-level control operators. A pipe stays inside its segment. Substitutions
// are tracked, not split: a control operator inside one is text. It decides no verdict and nothing it
// returns is run; a wrong split costs a wrong word list. ok is false when the whole command is refused (a
// quote or a frame still open, or |&).
func scanChains(line string) (segs []chainSeg, ok bool) {
	var out []byte
	sq, dq, aq := false, false, false
	prev := byte(' ')
	st := scanClean
	gl := false
	var stk []byte   // one byte per open frame: ( { ` or p for a bare ( inside a frame
	var saved []bool // the double-quote state each frame was opened in
	n := len(line)
	push := func(k byte, was bool) { stk = append(stk, k); saved = append(saved, was) }
	pop := func() bool {
		was := saved[len(saved)-1]
		stk, saved = stk[:len(stk)-1], saved[:len(saved)-1]
		return was
	}
	mark := func(class int) {
		if st == scanClean {
			st = class
		}
	}
	for i := 0; i < n; i++ {
		ch := line[i]
		next := byte(0)
		if i+1 < n {
			next = line[i+1]
		}
		has := i+1 < n
		// Inside $'...': a backslash takes the next character, the first other quote ends it.
		if aq {
			out = append(out, ch)
			if ch == '\\' {
				i++
				if i < n {
					out = append(out, line[i])
				}
			} else if ch == '\'' {
				aq = false
			}
			prev = 'x'
			continue
		}
		if ch == '#' && !sq && !dq && (prev == ' ' || prev == '\t') {
			break
		}
		if ch == '$' && !sq && !dq && has && next == '\'' {
			mark(scanAnsiC)
			aq = true
			out = append(out, '$', '\'')
			i++
			prev = 'x'
			continue
		}
		// A frame opens: $( anywhere outside single quotes, <( and >( outside double quotes, ${.
		if !sq && has && next == '(' && (ch == '$' || (!dq && (ch == '<' || ch == '>'))) {
			mark(scanOpener)
			push('(', dq)
			dq = false
			out = append(out, ch, '(')
			i++
			prev = ' '
			continue
		}
		if !sq && ch == '$' && has && next == '{' {
			mark(scanOpener)
			push('{', dq)
			dq = false
			out = append(out, '$', '{')
			i++
			prev = 'x'
			continue
		}
		if ch == '$' && !sq && has && (strings.IndexByte(dollarNames, next) >= 0 || (!dq && next == '"')) {
			mark(scanDollar)
			out = append(out, ch)
			prev = ch
			continue
		}
		if ch == '\\' && !sq {
			out = append(out, ch)
			i++
			if i < n {
				out = append(out, line[i])
			}
			prev = 'x'
			continue
		}
		// A backtick closes the frame it opened, or opens one.
		if ch == '`' && !sq {
			mark(scanBacktick)
			if len(stk) > 0 && stk[len(stk)-1] == '`' {
				dq = pop()
			} else {
				push('`', dq)
				dq = false
			}
			out = append(out, ch)
			prev = ' '
			continue
		}
		if ch == '\'' && !dq {
			sq = !sq
			out = append(out, ch)
			prev = ch
			continue
		}
		if ch == '"' && !sq {
			dq = !dq
			out = append(out, ch)
			prev = ch
			continue
		}
		// Inside a frame, outside quotes: a bare ( nests, ) or } closes its own kind.
		if !sq && !dq && len(stk) > 0 && (ch == '(' || ch == ')' || ch == '}') {
			top := stk[len(stk)-1]
			if ch == '(' && top != '{' {
				push('p', false)
				out = append(out, ch)
				prev = ' '
				continue
			}
			if (ch == ')' && (top == '(' || top == 'p')) || (ch == '}' && top == '{') {
				dq = pop()
				out = append(out, ch)
				prev = 'x'
				continue
			}
		}
		// The control operators. A | that is not || stays in the segment; & beside a redirect is part of
		// it; inside a frame every operator is text.
		if !sq && !dq && (ch == ';' || ch == '&' || ch == '|') {
			last := byte(0)
			if i > 0 {
				last = line[i-1]
			}
			if ch == '|' && has && next == '&' {
				return nil, false
			}
			if len(stk) > 0 {
				out = append(out, ch)
				prev = ' '
				continue
			}
			if ch == '|' && !(has && next == '|') {
				out = append(out, ch)
				prev = ' '
				continue
			}
			if ch == '&' && (last == '>' || last == '<' || (has && next == '>')) {
				out = append(out, ch)
				prev = ch
				continue
			}
			op := ";"
			switch {
			case ch == '|':
				op = "||"
				i++
			case ch == '&' && has && next == '&':
				op = "&&"
				i++
			case ch == '&':
				op = "&"
			}
			segs = append(segs, chainSeg{Status: st, Op: op, Glob: gl, Text: string(out)})
			out, st, gl, prev = out[:0], scanClean, false, ' '
			continue
		}
		if !sq && !dq && (ch == '*' || ch == '?' || ch == '[' || ch == '~') {
			gl = true
		}
		out = append(out, ch)
		prev = ch
	}
	if sq || dq || aq || len(stk) > 0 {
		return nil, false
	}
	return append(segs, chainSeg{Status: st, Glob: gl, Text: string(out)}), true
}

// scanCommand is the whole first judgement of a command's text: its pipeline segments, or the class that
// refuses it. A backslash-newline is refused wherever it stands, because bash joins the two lines and this
// scan reads one; and any newline is refused with it, because bash would run each line as a command of its
// own. A command that carries one of ; & > < $( ${ || and fails the scan for any reason is the chain class.
func scanCommand(c string) ([]string, int) {
	if strings.ContainsAny(c, "\n\x00") {
		return nil, scanChain
	}
	segs, rc := scanPipes(c)
	if rc != scanClean && rc != scanChain {
		for _, tok := range []string{";", "&", ">", "<", "$(", "${", "||"} {
			if strings.Contains(c, tok) {
				return nil, scanChain
			}
		}
	}
	return segs, rc
}

// scanRefusal is the sentence for a class.
func scanRefusal(class int) string {
	switch class {
	case scanAnsiC:
		return "it uses $'...' ANSI-C quoting, which this checker does not model -- bash and this scan disagree about where such a quote ends, and a pipe hidden in that gap would run unchecked"
	case scanBacktick:
		return "it carries a backtick outside single quotes, which bash runs as command substitution"
	case scanDollar:
		return "it carries a $ that bash expands -- a parameter ($NAME, $1, $@, $? ...), $[...] arithmetic or a $\"...\" string -- outside single quotes, so what it runs depends on the shell's state and not on its text; a $ bash leaves literal, such as the end-anchor in \"^x$\", is admitted"
	case scanChain:
		return "it can chain, redirect or substitute (one of ; & > < $( ${ ||)"
	}
	return "it carries an unbalanced quote, so it cannot be run or safely parsed"
}
