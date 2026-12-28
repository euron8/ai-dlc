package hooks

import (
	"path"
	"strings"
)

// The one reader of a shell command line for every hook check. Text in, data out: it runs nothing, expands
// nothing and decides nothing. A check asks it which simple commands a command line holds and judges those.
//
// What it leaves unread, by name, for the check that calls it to decide on:
//   - Nothing is expanded: a variable, a brace list, a pattern (a word keeps `$B` as written and says so in
//     Expands, a program word included); an alias; a call of a function (its body is read where it is
//     defined).
//   - A text another program runs is a word: the arguments of eval, trap, xargs, find -exec, source and `.`,
//     watch, ssh, a quoted env -S; and whatever a command substitution prints (in `bash -c "$(make-it)"` the commands
//     inside `$( )` are read, the text they print is not).
//   - A shell fed from a pipe, a file, a heredoc or a here-string (`… | bash`, `bash < f`, `bash script`,
//     `bash <<EOF`, `bash -s <<EOF`, `bash <<< '…'`): the segment says the shell is there (Wrap) and what it
//     reads is not opened.
//   - A heredoc body is data, whoever reads it: it is in Heredocs and never a segment; a `$( )` inside an
//     unquoted one is not opened.
//   - The -c text of a program that is neither a shell nor su is a word: flock's own -c, runuser, script,
//     and su behind another program or with `--command=…`. The advisor gate (its lines 353-357) and the commit
//     guard (158-162) answer today on any quoted text that follows an option cluster ending in c.
//   - Syntax only zsh has.
//
// Read all the same, because a guard reads them today: a shell named behind an expansion (`$D/bash -c '…'`),
// the -c body of a shell that stands among another program's arguments (`flock f bash -c '…'`, `find . -exec
// sh -c '…' \;`, `xargs sh -c '…'`), and su's (`su me -c '…'`). The price: `grep bash -c 'a' f` gives a
// segment `a` that no shell runs.
//
// Five of today's guard tests scan the command text with heredoc bodies in it, four of them with quoted
// arguments too, and so answer on text listed above as unread: the foreground budget (a long or looped
// sleep, a backgrounded waiter), the recover gate and recover (a gate close), the advisor gate's tests for a
// write to the transcript and to the gate log, and continue's tests for a push and a bounded command. The
// check that replaces one of them must not answer less: it scans the raw text as its guard does, or runs
// FrameShell on each Heredocs body and on the text argument of eval, trap and ssh.
//
// Its work is bounded: bodies are opened 8 `-c` or backtick texts deep and 64 expansions deep, and all the
// text read, bodies and every look ahead included, is at most 8 times the command line plus 64 KiB. Past a
// bound the rest is NOT read and Unread is set: the segments are then not all there are.
//
// A redirection written after a group or a loop is given to the group's last command. A command in the list
// of a `for` counts as inside the loop.

// FrameShellCmd is one command line, read.
type FrameShellCmd struct {
	Segs     []FrameShellSeg // every simple command, in source order; the commands of a `-c` body, of `$( )`, backticks and `( )` are segments of their own
	Heredocs []string        // each heredoc body, as data; never parsed into segments
	Fors     []FrameShellFor // the head of each `for` and `select` with a list, in source order; its words are in no segment
	Open     bool            // a quote, heredoc or expansion never closed, or bodies nested past the bound; a stray quote was read as a plain character, so the segments after it are still given
	Unread   bool            // part of the text was NOT read as commands: bodies nested past a bound, or more work than the reader allows itself; the segments given are then not all there are, and a check must not take "no such command" from them
}

// FrameShellFor is the head of one `for` or `select`: the variable and the words it takes its values from.
type FrameShellFor struct {
	Name  string
	Words []FrameShellWord
	At    int // how many segments begin before it
}

// FrameShellSeg is one simple command.
type FrameShellSeg struct {
	Assign   []FrameShellAssign // leading NAME=value words, in order
	Wrap     []string           // wrapper words taken off, in order (nohup, exec, env, timeout, bash, a keyword, ...)
	Words    []FrameShellWord   // what is left: Words[0] is the program, the rest its arguments; redirections are not in it
	Redirs   []FrameShellRedir
	Before   string // what opened it: "" (start), ";", "&&", "||", "|", "&", "\n", "(", "$(", "`", "then", "do", "else", "elif", "if", "while", "until", "!", "{", "-c"
	After    string // what closed it: "" (end), ";", "&&", "||", "|", "|&", "&", "\n", ")"
	Bg       bool   // a lone `&` backgrounds it: it closes the pipeline, the && and || chain or the group the segment stands in
	Depth    int    // how many `( )`, `$( )` and backtick groups are open around it
	Loops    int    // how many until/while/for loops are open around it
	Branches int    // how many branches are open around it within its own shell: an if, a case, a loop, a function's body, and a { } behind &&, || or |
	InC      bool   // it comes from the string argument of bash/sh/zsh -c
	Raw      string // its source text
}

// FrameShellWord is one word of a simple command.
type FrameShellWord struct {
	Text    string // quotes removed, escapes resolved; an expansion is left as written
	Raw     string
	Quoted  bool // any part was inside quotes
	Expands bool // holds `$name`, `${name}`, `$(` or a backtick outside single quotes
}

// FrameShellAssign is one NAME=value at a command position.
type FrameShellAssign struct {
	Name  string
	Value FrameShellWord
}

// FrameShellRedir is one redirection. Op is one of > >> >| < << <<< <> &> &>> >& <&.
type FrameShellRedir struct {
	Fd, Op string
	Target FrameShellWord
}

// Prog is the base name of the segment's program, "" when it has none.
func (s FrameShellSeg) Prog() string {
	if len(s.Words) == 0 || s.Words[0].Text == "" {
		return ""
	}
	return path.Base(s.Words[0].Text)
}

// FrameShell reads one command line.
func FrameShell(command string) FrameShellCmd {
	out := &frameShellOut{}
	out.work, out.limit = len(command), frameShellWorkTimes*len(command)+frameShellWorkBase
	p := &frameShellParser{src: command, out: out}
	p.list(0, "")
	cmd := FrameShellCmd{Heredocs: out.heredocs, Open: out.open || out.unread, Unread: out.unread}
	for _, f := range out.fors {
		if len(f.Words) > 1 && f.Words[1].Text == "in" {
			cmd.Fors = append(cmd.Fors, FrameShellFor{f.Words[0].Text, f.Words[2:], f.At})
		}
	}
	for _, s := range out.segs {
		cmd.Segs = append(cmd.Segs, *s)
	}
	return cmd
}

// FrameShellVars is every NAME=value at a command position, standalone ones and the arguments of export,
// readonly, local, declare and typeset included: each name's values in order.
func FrameShellVars(c FrameShellCmd) map[string][]string {
	vars := map[string][]string{}
	for _, s := range c.Segs {
		for _, a := range s.Assign {
			vars[a.Name] = append(vars[a.Name], a.Value.Text)
		}
		switch s.Prog() {
		case "export", "readonly", "local", "declare", "typeset":
			for _, w := range s.Words[1:] {
				if name, value, ok := frameShellAssignText(w); ok {
					vars[name] = append(vars[name], value.Text)
				}
			}
		}
	}
	return vars
}

// frameShellGitValued are git's options before the subcommand that take the next word as their value.
var frameShellGitValued = map[string]bool{"-C": true, "-c": true, "--git-dir": true, "--work-tree": true, "--namespace": true, "--super-prefix": true, "--config-env": true}

// FrameShellGit reads a segment whose program is git, behind any directory: the options before the
// subcommand, the subcommand, and the words after it. ok is false when the program is not git or no
// subcommand follows.
func FrameShellGit(s FrameShellSeg) (sub string, global, args []FrameShellWord, ok bool) {
	if s.Prog() != "git" {
		return "", nil, nil, false
	}
	rest := s.Words[1:]
	for i := 0; i < len(rest); i++ {
		w := rest[i]
		if !strings.HasPrefix(w.Text, "-") || w.Text == "-" {
			return w.Text, global, rest[i+1:], true
		}
		global = append(global, w)
		if frameShellGitValued[w.Text] && i+1 < len(rest) {
			i++
			global = append(global, rest[i])
		}
	}
	return "", global, nil, false
}

// FrameShellRuns says whether the segment's program, behind any directory, is program and its next words
// equal words one for one, as whole words; args are the words after them.
func FrameShellRuns(s FrameShellSeg, program string, words ...string) (args []FrameShellWord, ok bool) {
	if s.Prog() != program || len(s.Words) < 1+len(words) {
		return nil, false
	}
	for i, want := range words {
		if s.Words[1+i].Text != want {
			return nil, false
		}
	}
	return s.Words[1+len(words):], true
}

type frameShellOut struct {
	segs     []*FrameShellSeg
	fors     []*FrameShellFor // Words holds the whole head: the name, `in`, the list
	heredocs []string
	open     bool
	deep     int // how many expansions are being read inside one another
	unread   bool
	work     int // bytes of text handed to a reading so far, the command line included
	limit    int
}

type frameShellHeredoc struct {
	tag   string
	strip bool
}

// frameShellParser walks one source text. A `$( )` is read in place by a nested list on the same parser; a
// backtick body and a `-c` body are texts of their own and get a parser each, writing to the same out.
type frameShellParser struct {
	src     string
	pos     int
	out     *frameShellOut
	depth   int
	loops   int
	inC     bool
	level   int // how many `-c` and backtick bodies deep
	pending []frameShellHeredoc
	failed  map[int]bool   // where a double quote was found never closed
	dq      bool           // the text being read stands inside double quotes
	forHead bool           // a for or select was read and its body has not opened yet
	forIn   *FrameShellFor // that head, as far as it is read
}

const frameShellMaxLevel = 8

// frameShellMaxDeep bounds how many `$( )`, `${ }` and process substitutions are read inside one another.
const frameShellMaxDeep = 64

// The text read in all, the command line and every body opened from it, is bounded at frameShellWorkTimes
// the command line's bytes plus frameShellWorkBase. A body that would pass the bound is left unread.
const (
	frameShellWorkTimes = 8
	frameShellWorkBase  = 1 << 16
)

// frameShellGroup is an open construct: where its segments start.
type frameShellGroup struct {
	kind     string // "(", "loop", "if", "{", "case"
	start    int
	chain    int // where the chain of commands around the group started
	branches int // how many branches are open with it, itself included
}

// The state of the segment being read.
const (
	frameShellAtCommand = iota // no program word yet
	frameShellOptions          // after a plain wrapper: its -x options
	frameShellTimeout          // after timeout: options, then one duration
	frameShellEnv              // after env: options, then assignments
	frameShellShell            // after bash, sh, zsh: options, then -c's body or a script
	frameShellArgs             // the program is known: everything is an argument
	frameShellFor              // after for: the name and the list, no command
	frameShellCaseHead         // after case: the word and `in`
	frameShellTest             // inside [[ ]]: operators are words
	frameShellIgnore           // after -c's body: the words are no command
)

var (
	frameShellKeywords = map[string]bool{"then": true, "do": true, "else": true, "elif": true, "if": true, "while": true, "until": true, "!": true, "{": true}
	frameShellPlain    = map[string]string{"nohup": "", "exec": "a", "command": "", "time": "of", "nice": "n", "stdbuf": "ioe", "ionice": "cnp", "sudo": "ughpCDRTU", "setsid": "", "caffeinate": "tw", "builtin": ""}
	frameShellShells   = map[string]bool{"bash": true, "sh": true, "zsh": true}
)

func (p *frameShellParser) eof() bool { return p.pos >= len(p.src) }

func (p *frameShellParser) at(s string) bool { return strings.HasPrefix(p.src[p.pos:], s) }

// list reads commands until the end of the text or, inside a group, the `)` that closes it. first is what
// opened the list. It returns with the position after the closing `)`.
func (p *frameShellParser) list(closer byte, first string) bool {
	var (
		cur      *FrameShellSeg
		curStart int
		state    int
		takes    string // the value options of the plain wrapper being read
		value    bool   // the next word is an option's value
		body     bool   // the next word is -c's body
		before   = first
		groups   []frameShellGroup
		lastOpen = -1              // where the group just closed started, for a redirection after it
		chain    = len(p.out.segs) // where the pipeline or && and || chain being read started: a lone `&` backgrounds all of it
		pattern  bool              // inside case: a pattern is expected
		cases    int
	)
	end := func(after string) bool {
		if cur == nil {
			return false
		}
		cur.After = after
		if len(groups) > 0 {
			cur.Branches = groups[len(groups)-1].branches
		}
		cur.Raw = strings.Trim(p.src[curStart:p.pos], " \t\n")
		empty := len(cur.Words) == 0 && len(cur.Assign) == 0 && len(cur.Redirs) == 0
		for _, w := range cur.Wrap {
			empty = empty && frameShellKeywords[w]
		}
		if empty {
			p.dropLast(cur)
		} else {
			// A shell with -c among a program's arguments: the body is read as the shell's.
			for _, text := range frameShellArgBodies(cur.Words) {
				p.nested(text, "-c", true)
			}
		}
		cur, state, value, body = nil, frameShellAtCommand, false, false
		return !empty
	}
	start := func() {
		if cur != nil {
			return
		}
		cur = &FrameShellSeg{Before: before, Depth: p.depth, Loops: p.loops, InC: p.inC}
		if len(groups) > 0 {
			cur.Branches = groups[len(groups)-1].branches
		}
		curStart, state, lastOpen = p.pos, frameShellAtCommand, -1
		p.out.segs = append(p.out.segs, cur)
	}
	// A group opened by a keyword starts at the segment the keyword stands in; one opened by `(` at the next.
	open := func(kind string) {
		at := len(p.out.segs)
		if cur != nil {
			at--
		}
		n := 0
		if len(groups) > 0 && kind != "(" {
			n = groups[len(groups)-1].branches
		}
		// A { } is a branch behind && or ||, in a pipe, and as the body of a function.
		if kind == "if" || kind == "case" || kind == "loop" || kind == "forbrace" || kind == "{" && (before == "&&" || before == "||" || before == "|" || strings.HasSuffix(strings.TrimRight(p.src[:p.pos-1], " \t\n"), "()")) {
			n++
		}
		groups = append(groups, frameShellGroup{kind, at, chain, n})
		chain = at // what a lone `&` inside the group backgrounds starts here, never before it
	}
	shut := func(kind string) {
		if kind == "}" {
			// A closing brace ends the innermost group a brace opened; when that was a loop's body, the loop.
			kind = "{"
			for i := len(groups) - 1; i >= 0; i-- {
				if groups[i].kind == "{" {
					break
				}
				if groups[i].kind == "forbrace" {
					groups = append(groups[:i], groups[i+1:]...)
					if p.loops > 0 {
						p.loops--
					}
					kind = "loop"
					break
				}
			}
		}
		for i := len(groups) - 1; i >= 0; i-- {
			p.out.work++
			if groups[i].kind == kind {
				lastOpen = groups[i].start
				if groups[i].chain < chain {
					chain = groups[i].chain
				}
				groups = groups[:i]
				return
			}
		}
	}

	for !p.eof() {
		if p.out.work > p.out.limit {
			// The work bound is passed: the rest is not read, and that is said.
			p.out.unread = true
			p.pos = len(p.src)
			break
		}
		c := p.src[p.pos]
		switch {
		case c == ' ' || c == '\t': // a carriage return is no blank: it is part of a word, a heredoc tag included
			p.pos++
		case c == '\\' && p.at("\\\n"):
			p.pos += 2
		case c == '\n':
			only := cur != nil && len(cur.Words) == 0 && len(cur.Assign) == 0 && len(cur.Redirs) == 0 && state == frameShellAtCommand
			if only {
				// A keyword at the end of a line: the command it opens is on the next one.
				p.pos++
			} else {
				ended := end("\n")
				p.pos++
				if ended || before == ")" {
					before = "\n"
					chain = len(p.out.segs)
				}
			}
			p.heredocs(closer)
		case c == '#':
			for !p.eof() && p.src[p.pos] != '\n' {
				p.pos++
			}
		case state == frameShellTest && c != '"' && c != '\'' && (c == '&' || c == '|' || c == '<' || c == '>' || c == '(' || c == ')' || c == ';'):
			// Inside [[ ]] these are operators of the test, not of the shell.
			at := p.pos
			for !p.eof() && strings.IndexByte("&|<>();", p.src[p.pos]) >= 0 {
				p.pos++
			}
			cur.Words = append(cur.Words, FrameShellWord{Text: p.src[at:p.pos], Raw: p.src[at:p.pos]})
		case c == ';':
			end(";")
			p.pos++
			if p.at(";") || (cases > 0 && p.at("&")) {
				// The end of a case clause: a pattern follows.
				p.pos++
				if p.at("&") {
					p.pos++
				}
				pattern = cases > 0
			}
			before = ";"
			chain = len(p.out.segs)
		case pattern && c == '|':
			p.pos++ // between two patterns of one case clause
		case p.at("&&"):
			end("&&")
			p.pos += 2
			before = "&&"
		case p.at("||"):
			end("||")
			p.pos += 2
			before = "||"
		case p.at("|&"):
			end("|&")
			p.pos += 2
			before = "|"
		case c == '|':
			end("|")
			p.pos++
			before = "|"
		case p.at("&>"):
			op := "&>"
			p.pos += 2
			if p.at(">") {
				op, p.pos = "&>>", p.pos+1
			}
			start()
			p.redirect(cur, "", op)
		case c == '&':
			end("&")
			if chain > len(p.out.segs) {
				chain = len(p.out.segs)
			}
			p.out.work += len(p.out.segs) - chain // marking is work: a group closed and backgrounded again and again is marked each time
			for _, s := range p.out.segs[chain:] {
				s.Bg = true
			}
			p.pos++
			before = "&"
			chain = len(p.out.segs)
		case c == '(' && p.at("((") && (cur == nil || state == frameShellAtCommand || state == frameShellFor) && p.arithHere():
			// An arithmetic command, or the head of a for loop: no command inside.
			at := p.pos
			end, _, closed := p.arithEnd(p.pos)
			p.arith(end, closed)
			if state != frameShellFor {
				start()
				cur.Words = append(cur.Words, FrameShellWord{Text: "((", Raw: p.src[at:p.pos]})
				state = frameShellArgs
			}
		case c == '(':
			if n := frameShellWordCount(cur); n > 0 && state != frameShellAtCommand && p.pos > 0 && p.src[p.pos-1] == '=' && strings.HasSuffix(cur.Words[n-1].Raw, "=") {
				// An array given to declare, local, export and the like: its elements are words, on any number of lines.
				at := p.pos
				last := &cur.Words[n-1]
				last.Expands = p.array() || last.Expands
				last.Text, last.Raw = last.Text+p.src[at:p.pos], last.Raw+p.src[at:p.pos]
				continue
			}
			if cur != nil && state != frameShellAtCommand && !(state == frameShellOptions && len(cur.Words) == 0 && len(cur.Assign) == 0) {
				// name() of a function definition: the name is no command. Any other parenthesis among a
				// command's words (`a (b)`) is counted, so that its own `)` closes it and
				// not the list around it.
				p.pos++
				if n := len(cur.Wrap); n > 0 && len(cur.Words) == 0 && !value && (state == frameShellShell || state == frameShellOptions || state == frameShellEnv || state == frameShellTimeout) && !strings.HasPrefix(cur.Wrap[n-1], "-") && p.afterBlanks(")") {
					// A function named like a shell or a wrapper (`bash() { …; }`): the name is no command.
					cur.Wrap = cur.Wrap[:n-1]
					if len(cur.Wrap) == 0 && len(cur.Assign) == 0 && len(cur.Redirs) == 0 {
						p.dropLast(cur)
						cur = nil
					}
					state, body = frameShellAtCommand, false
					continue
				}
				if len(cur.Words) == 1 && state == frameShellArgs && p.afterBlanks(")") {
					if len(cur.Wrap) == 0 && len(cur.Assign) == 0 && len(cur.Redirs) == 0 {
						p.dropLast(cur)
						cur = nil
					} else {
						cur.Words = nil
					}
					state = frameShellAtCommand
					continue
				}
				groups = append(groups, frameShellGroup{"arg", len(p.out.segs), chain, cur.Branches})
				continue
			}
			if pattern {
				p.pos++
				continue
			}
			if cur != nil {
				p.dropLast(cur)
				cur = nil
			}
			p.pos++
			p.depth++
			open("(")
			before = "("
		case c == ')':
			if pattern && cur != nil {
				// The end of a case pattern: what was read is no command.
				p.dropLast(cur)
				cur, state, pattern = nil, frameShellAtCommand, false
				p.pos++
				continue
			}
			// The innermost open parenthesis decides: one among a command's words, or a group's.
			inside, arg := false, -1
			for i := len(groups) - 1; i >= 0 && !inside && arg < 0; i-- {
				p.out.work++
				if groups[i].kind == "(" {
					inside = true
				} else if groups[i].kind == "arg" {
					arg = i
				}
			}
			if arg >= 0 {
				// It closes a parenthesis that stands among a command's words.
				groups = append(groups[:arg], groups[arg+1:]...)
				p.pos++
				continue
			}
			end(")")
			p.pos++
			if !inside {
				if closer == ')' {
					return true
				}
				continue // a stray `)`
			}
			shut("(")
			p.depth--
			before = ")"
		case c == '<' || c == '>' || (c >= '0' && c <= '9' && p.fdAhead()):
			if (c == '<' || c == '>') && p.at(string(c)+"(") {
				// A process substitution is a word.
				start()
				p.word(cur, &state, &takes, &value, &body, &before, &pattern, &cases, open, shut)
				continue
			}
			digits := p.pos
			for p.src[p.pos] >= '0' && p.src[p.pos] <= '9' {
				p.pos++
			}
			fd := p.src[digits:p.pos]
			op := ""
			for _, o := range []string{"<<<", "<<-", "<<", "<>", "<&", ">>", ">|", ">&", "<", ">"} {
				if p.at(o) {
					op = o
					break
				}
			}
			p.pos += len(op)
			if cur == nil && lastOpen >= 0 && lastOpen < len(p.out.segs) {
				// A redirection after a closed group belongs to the group: it is given to its last command.
				p.redirect(p.out.segs[len(p.out.segs)-1], fd, op)
				continue
			}
			start()
			p.redirect(cur, fd, op)
		default:
			wasNil := cur == nil
			start()
			kept := p.word(cur, &state, &takes, &value, &body, &before, &pattern, &cases, open, shut)
			if !kept {
				// A closing keyword, a for or a case head: no command.
				if wasNil || (len(cur.Words) == 0 && len(cur.Assign) == 0 && len(cur.Redirs) == 0 && len(cur.Wrap) == 0) {
					p.dropLast(cur)
					cur = nil
				}
			}
		}
	}
	end("")
	p.heredocs(closer)
	return closer == 0
}

// dropLast takes a segment that turned out to be no command off the list.
func (p *frameShellParser) dropLast(s *FrameShellSeg) {
	for i := len(p.out.segs) - 1; i >= 0; i-- {
		if p.out.segs[i] == s {
			p.out.segs = append(p.out.segs[:i], p.out.segs[i+1:]...)
			return
		}
	}
}

// afterBlanks says whether the next thing after blanks is s.
func (p *frameShellParser) afterBlanks(s string) bool {
	i := p.pos
	for i < len(p.src) && (p.src[i] == ' ' || p.src[i] == '\t') {
		i++
	}
	if strings.HasPrefix(p.src[i:], s) {
		p.pos = i + len(s)
		return true
	}
	return false
}

// fdAhead says whether the digits here are a redirection's descriptor: they stand right before < or >.
func (p *frameShellParser) fdAhead() bool {
	i := p.pos
	if i > 0 && strings.IndexByte(" \t\n;&|()", p.src[i-1]) < 0 {
		return false
	}
	for i < len(p.src) && p.src[i] >= '0' && p.src[i] <= '9' {
		i++
	}
	return i < len(p.src) && (p.src[i] == '<' || p.src[i] == '>')
}

// redirect reads a redirection's target and puts the redirection on the segment.
func (p *frameShellParser) redirect(s *FrameShellSeg, fd, op string) {
	for !p.eof() {
		if p.at("\\\n") {
			p.pos += 2
		} else if p.src[p.pos] == ' ' || p.src[p.pos] == '\t' {
			p.pos++
		} else {
			break
		}
	}
	target, _ := p.readWord()
	strip := op == "<<-"
	if strip {
		op = "<<"
	}
	if op == "<<" {
		p.pending = append(p.pending, frameShellHeredoc{target.Text, strip})
	}
	s.Redirs = append(s.Redirs, FrameShellRedir{Fd: fd, Op: op, Target: target})
}

// frameShellWordCount is how many words the segment has, none for no segment.
func frameShellWordCount(s *FrameShellSeg) int {
	if s == nil {
		return 0
	}
	return len(s.Words)
}

// frameShellPatternOp reports whether the `${` whose inside starts at pos removes or replaces a pattern
// (`#`, `%`, `/` after the name): there single quotes quote even inside double quotes.
func frameShellPatternOp(src string, pos int) bool {
	name := func(c byte) bool {
		return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
	}
	i := pos
	if i+1 < len(src) && (src[i] == '!' || src[i] == '#') && (name(src[i+1]) || strings.IndexByte("@*", src[i+1]) >= 0) {
		i++
	}
	at := i
	for i < len(src) && name(src[i]) {
		i++
	}
	if i == at && i < len(src) && strings.IndexByte("@*?$!-", src[i]) >= 0 {
		i++
	}
	if i < len(src) && src[i] == '[' {
		if j := strings.IndexByte(src[i:], ']'); j >= 0 {
			i += j + 1
		}
	}
	return i < len(src) && strings.IndexByte("#%/", src[i]) >= 0
}

// heredocs reads the bodies owed at the start of a line.
func (p *frameShellParser) heredocs(closer byte) {
	for _, h := range p.pending {
		var body []string
		closed := false
		for !p.eof() {
			lineAt := p.pos
			nl := strings.IndexByte(p.src[p.pos:], '\n')
			line := p.src[p.pos:]
			if nl >= 0 {
				line = p.src[p.pos : p.pos+nl]
				p.pos += nl + 1
			} else {
				p.pos = len(p.src)
			}
			probe := line
			if h.strip {
				probe = strings.TrimLeft(line, "\t")
			}
			if probe == h.tag || line == h.tag { // a tag led by a tab ends at the line that is the tag as written
				closed = true
				break
			}
			if closer == ')' && h.tag != "" && strings.HasPrefix(probe, h.tag+")") {
				// Inside `$( )` the shell takes the tag right before the closing parenthesis as the body's end.
				closed = true
				p.pos = lineAt + len(line) - len(probe) + len(h.tag)
				break
			}
			body = append(body, line)
		}
		if !closed {
			p.out.open = true
		}
		p.out.heredocs = append(p.out.heredocs, strings.Join(body, "\n"))
	}
	p.pending = nil
}

// word reads one word at a command or argument position and files it on the segment. It reports false
// when the word is no part of a command (a closing keyword, a loop or case head).
func (p *frameShellParser) word(cur *FrameShellSeg, state *int, takes *string, value, body *bool, before *string, pattern *bool, cases *int, open func(string), shut func(string)) bool {
	w, ok := p.readWord()
	if !ok {
		p.pos++ // a character no rule takes: step over it
		return true
	}
	plain := !w.Quoted && !w.Expands
	switch *state {
	case frameShellArgs:
		cur.Words = append(cur.Words, w)
		return true
	case frameShellIgnore:
		return true
	case frameShellTest:
		cur.Words = append(cur.Words, w)
		if plain && w.Text == "]]" {
			*state = frameShellArgs
		}
		return true
	case frameShellFor:
		// The body opens at `do`, or at a `{` right after the `(( ))` of a C-style head.
		brace := plain && w.Text == "{" && strings.HasSuffix(strings.TrimRight(p.src[:p.pos-len(w.Raw)], " \t\n"), "))")
		if (plain && w.Text == "do") || brace {
			cur.Before, *state = w.Text, frameShellAtCommand
			cur.Wrap = append(cur.Wrap, w.Text)
			cur.Loops = p.loops
			p.forHead = false
			if brace {
				open("forbrace")
			}
		} else if p.forIn != nil {
			p.forIn.Words = append(p.forIn.Words, w)
		}
		return true
	case frameShellCaseHead:
		if plain && w.Text == "in" {
			*pattern, *state = true, frameShellAtCommand
			return false
		}
		return true
	}
	if *pattern {
		if plain && w.Text == "esac" {
			*cases, *pattern = *cases-1, false
			shut("case")
			*before = ")"
			*state = frameShellAtCommand
			return false
		}
		cur.Words = append(cur.Words, w) // dropped at the pattern's `)`
		return true
	}
	if *value {
		*value = false
		cur.Wrap = append(cur.Wrap, w.Text)
		return true
	}
	option := strings.HasPrefix(w.Text, "-") && len(w.Text) > 1
	switch *state {
	case frameShellOptions:
		if option {
			cur.Wrap = append(cur.Wrap, w.Text)
			*value = *takes != "" && (frameShellLongValued[w.Text] || (!strings.HasPrefix(w.Text, "--") && strings.Contains(*takes, w.Text[len(w.Text)-1:])))
			return true
		}
	case frameShellTimeout:
		if option {
			cur.Wrap = append(cur.Wrap, w.Text)
			*value = w.Text == "-s" || w.Text == "-k" || w.Text == "--signal" || w.Text == "--kill-after"
			return true
		}
		// The first word that is no option is the duration, however it is written (`$T`, `"${T:-60}"`).
		*state = frameShellAtCommand
		cur.Wrap = append(cur.Wrap, w.Text)
		return true
	case frameShellEnv:
		if option || w.Text == "-" || w.Text == "--" {
			cur.Wrap = append(cur.Wrap, w.Text)
			*value = w.Text == "-u" || w.Text == "--unset" || w.Text == "-C" || w.Text == "--chdir"
			return true
		}
		// env takes NAME=value as an argument, so a quoted one counts too ("PATH=$PATH").
		if name, val, isAssign := frameShellAssignText(w); isAssign && len(cur.Words) == 0 {
			cur.Assign = append(cur.Assign, FrameShellAssign{Name: name, Value: val})
			return true
		}
	case frameShellShell:
		// The shell's own options, in any order: a cluster of letters that holds `c` asks for a body, each
		// `o` or `O` in a cluster takes the next word, and `--` or a lone `-` ends the options. The body is
		// the first word that is no option, wherever `-c` stood.
		if *takes != "--" && (option || (strings.HasPrefix(w.Text, "+") && len(w.Text) > 1)) {
			cur.Wrap = append(cur.Wrap, w.Text)
			switch {
			case w.Text == "--":
				*takes = "--"
			case w.Text == "--rcfile" || w.Text == "--init-file":
				*value = true
			case strings.HasPrefix(w.Text, "--"):
			default:
				letters := w.Text[1:]
				*body = *body || (w.Text[0] == '-' && strings.Contains(letters, "c"))
				*value = strings.ContainsAny(letters, "oO")
			}
			return true
		}
		if *takes != "--" && w.Text == "-" && !w.Quoted {
			cur.Wrap = append(cur.Wrap, w.Text)
			*takes = "--"
			return true
		}
		if *body {
			*body = false
			p.nested(w.Text, "-c", true)
			*state = frameShellIgnore // $0 and the arguments after the body are not commands
			return true
		}
		// The script the shell runs is the program.
		cur.Words = append(cur.Words, w)
		*state = frameShellArgs
		return true
	}
	// A command position.
	if name, val, isAssign := frameShellAssignOf(w); isAssign && (*state == frameShellAtCommand || *state == frameShellEnv || *state == frameShellOptions) && len(cur.Words) == 0 {
		if strings.HasSuffix(w.Raw, "=") && p.at("(") {
			at := p.pos
			val.Expands = p.array() || val.Expands
			val.Raw, val.Text = p.src[at:p.pos], p.src[at:p.pos]
		}
		cur.Assign = append(cur.Assign, FrameShellAssign{Name: name, Value: val})
		return true
	}
	*state = frameShellAtCommand
	if plain {
		switch w.Text {
		case "then", "do", "else", "elif", "if", "while", "until", "!", "{":
			cur.Wrap = append(cur.Wrap, w.Text)
			cur.Before = w.Text
			switch w.Text {
			case "while", "until":
				p.loops++
				cur.Loops = p.loops
				open("loop")
			case "do":
				p.forHead = false
			case "if":
				open("if")
			case "{":
				if p.forHead {
					// The body of a `for` written with braces in place of do and done.
					p.forHead = false
					open("forbrace")
				} else {
					open("{")
				}
			}
			return true
		case "for", "select":
			p.loops++
			open("loop")
			p.forHead = true
			p.forIn = &FrameShellFor{At: len(p.out.segs) - 1}
			p.out.fors = append(p.out.fors, p.forIn)
			*state = frameShellFor
			return true
		case "done":
			if p.loops > 0 {
				p.loops--
			}
			shut("loop")
			*before = ")"
			return false
		case "fi":
			shut("if")
			*before = ")"
			return false
		case "}":
			shut("}")
			*before = ")"
			return false
		case "esac":
			if *cases > 0 {
				*cases--
			}
			shut("case")
			*before = ")"
			return false
		case "case":
			*cases++
			open("case")
			*state = frameShellCaseHead
			return true
		case "function":
			// `function name { … }` and `function name() { … }`: the name is no command.
			for !p.eof() && (p.src[p.pos] == ' ' || p.src[p.pos] == '\t') {
				p.pos++
			}
			p.readWord()
			p.afterBlanks("()")
			return false
		case "[[":
			cur.Words = append(cur.Words, w)
			*state = frameShellTest
			return true
		}
	}
	if base, named := frameShellProgBase(w); named {
		if opts, isPlain := frameShellPlain[base]; isPlain {
			cur.Wrap = append(cur.Wrap, base)
			*state, *takes = frameShellOptions, opts
			return true
		}
		switch {
		case base == "timeout" || base == "gtimeout":
			cur.Wrap = append(cur.Wrap, base)
			*state = frameShellTimeout
			return true
		case base == "env":
			cur.Wrap = append(cur.Wrap, base)
			*state = frameShellEnv
			return true
		case frameShellShells[base]:
			cur.Wrap = append(cur.Wrap, base)
			*state, *takes, *body = frameShellShell, "", false
			return true
		}
	}
	cur.Words = append(cur.Words, w)
	*state = frameShellArgs
	return true
}

// frameShellProgBase is the name a program word runs under: its last path part. An expansion before the last
// slash does not hide it (`$D/bash`, `"$D/sudo"`, `$D/"sh"`); one in the last part does.
func frameShellProgBase(w FrameShellWord) (string, bool) {
	if !w.Expands {
		return path.Base(w.Text), w.Text != ""
	}
	slash := strings.LastIndexByte(w.Raw, '/')
	tail := strings.NewReplacer(`"`, "", `'`, "").Replace(w.Raw[slash+1:])
	return tail, slash >= 0 && tail != ""
}

// frameShellArgBodies are the bodies given with -c to a shell that stands among another program's arguments
// (`flock f bash -c '…'`, `find . -exec sh -c '…' \;`) and the one given to su (`su me -c '…'`). The words
// are passed over once: the search for the next shell goes on from the word the last one stopped at.
func frameShellArgBodies(words []FrameShellWord) []string {
	var bodies []string
	for i := 0; i < len(words); i++ {
		base, named := frameShellProgBase(words[i])
		su := i == 0 && named && base == "su"
		if !su && (i == 0 || !named || !frameShellShells[base]) {
			continue
		}
		asked := false
		j := i + 1
	options:
		for ; j < len(words); j++ {
			w := words[j]
			option := !w.Quoted && len(w.Text) > 1 && (w.Text[0] == '-' || w.Text[0] == '+')
			switch {
			case option && strings.HasPrefix(w.Text, "--"):
				asked = asked || (su && w.Text == "--command")
				if w.Text == "--rcfile" || w.Text == "--init-file" {
					j++
				}
			case option:
				asked = asked || (w.Text[0] == '-' && strings.Contains(w.Text, "c"))
				if !su && strings.ContainsAny(w.Text, "oO") {
					j++
				}
			case asked:
				bodies = append(bodies, w.Text)
				break options
			case su: // the user's name, or a lone `-`
			default:
				break options // a script: nothing to open
			}
		}
		i = j - 1
	}
	return bodies
}

// frameShellAssignOf splits a word of the form NAME=value or NAME+=value, the name written plainly.
func frameShellAssignOf(w FrameShellWord) (name string, value FrameShellWord, ok bool) {
	eq := strings.IndexByte(w.Raw, '=')
	if eq <= 0 {
		return "", FrameShellWord{}, false
	}
	name = strings.TrimSuffix(w.Raw[:eq], "+")
	if open := strings.IndexByte(name, '['); open > 0 && strings.HasSuffix(name, "]") {
		name = name[:open] // an array element, NAME[i]=value
	}
	for i, r := range name {
		letter := r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
		if !letter && (i == 0 || r < '0' || r > '9') {
			return "", FrameShellWord{}, false
		}
	}
	if name == "" || !strings.HasPrefix(w.Text, w.Raw[:eq+1]) {
		return "", FrameShellWord{}, false
	}
	return name, FrameShellWord{Text: w.Text[eq+1:], Raw: w.Raw[eq+1:], Quoted: w.Quoted, Expands: w.Expands}, true
}

// frameShellLongValued are the long options of sudo that take the next word.
var frameShellLongValued = map[string]bool{"--user": true, "--group": true, "--host": true, "--prompt": true, "--chdir": true, "--role": true, "--type": true, "--other-user": true, "--close-from": true, "--command-timeout": true, "--login-class": true, "--chroot": true}

// frameShellAssignText splits a word whose text, quotes removed, is NAME=value: the form a program such as
// env or export takes as an argument, where a quoted "NAME=a b" counts as well.
func frameShellAssignText(w FrameShellWord) (name string, value FrameShellWord, ok bool) {
	eq := strings.IndexByte(w.Text, '=')
	if eq <= 0 {
		return "", FrameShellWord{}, false
	}
	name = strings.TrimSuffix(w.Text[:eq], "+")
	for i, r := range name {
		letter := r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
		if !letter && (i == 0 || r < '0' || r > '9') {
			return "", FrameShellWord{}, false
		}
	}
	if name == "" {
		return "", FrameShellWord{}, false
	}
	return name, FrameShellWord{Text: w.Text[eq+1:], Raw: w.Raw, Quoted: w.Quoted, Expands: w.Expands}, true
}

// array moves past the `( … )` of an array assignment that starts here. Its elements are words: a quoted
// parenthesis is no boundary, and the commands of a `$( )` among them are read. It reports whether any
// element expands.
func (p *frameShellParser) array() bool {
	expands := false
	p.pos++
	for !p.eof() {
		switch c := p.src[p.pos]; {
		case c == ')':
			p.pos++
			return expands
		case c == '#' && p.pos > 0 && strings.IndexByte(" \t\n(", p.src[p.pos-1]) >= 0:
			for !p.eof() && p.src[p.pos] != '\n' {
				p.pos++
			}
		default:
			at := p.pos
			w, _ := p.readWord()
			if p.pos == at {
				p.pos++ // a blank, a newline or a character no word starts with
			}
			expands = expands || w.Expands
		}
	}
	p.out.open = true
	return expands
}

// arithEnd finds the end of the `(( … ))` that starts at from, quotes honoured. ok is false when the text is
// no arithmetic: the first parenthesis to close the inner level is not followed at once by another, which
// is how the shell tells `((a) && b)`, two groups, from `(( a ))`. A `((` never closed counts as arithmetic
// to the end of the text.
func (p *frameShellParser) arithEnd(from int) (end int, ok, closed bool) {
	// What is looked at here counts as work; the list stops reading once the bound is passed.
	depth, i := 0, from
	defer func() { p.out.work += i - from }()
	for ; i < len(p.src); i++ {
		switch c := p.src[i]; c {
		case '\\':
			i++
		case '\'':
			j := strings.IndexByte(p.src[i+1:], '\'')
			if j < 0 {
				return len(p.src), true, false
			}
			i += j + 1
		case '"':
			for i++; i < len(p.src) && p.src[i] != '"'; i++ {
				if p.src[i] == '\\' {
					i++
				}
			}
		case '(':
			depth++
		case ')':
			depth--
			if depth == 1 {
				if i+1 < len(p.src) && p.src[i+1] == ')' {
					return i + 2, true, true
				}
				return 0, false, false
			}
		}
	}
	return len(p.src), true, false
}

// arithAt says whether the `((` at from opens an arithmetic.
func (p *frameShellParser) arithAt(from int) bool {
	_, ok, _ := p.arithEnd(from)
	return ok
}

// arithHere says the same of the `((` at the position.
func (p *frameShellParser) arithHere() bool { return p.arithAt(p.pos) }

// arith moves past an arithmetic `(( … ))` that starts here and ends at end; the commands of the `$( )` and
// backticks inside it are read.
func (p *frameShellParser) arith(end int, closed bool) {
	var scratch strings.Builder
	var w FrameShellWord
	if !closed {
		p.out.open = true
	}
	for p.pos < end && !p.eof() {
		switch c := p.src[p.pos]; {
		case c == '\\':
			p.pos += 2
		case c == '\'':
			j := strings.IndexByte(p.src[p.pos+1:], '\'')
			if j < 0 {
				p.pos = end
			} else {
				p.pos += j + 2
			}
		case c == '$':
			p.dollar(&scratch, &w)
		case c == '`':
			p.backtick(&scratch, &w)
		default:
			p.pos++
		}
	}
	// A quote inside may run past the end found: the arithmetic still ends there.
	p.pos = end
	if p.pos > len(p.src) {
		p.pos = len(p.src)
	}
}

// nested reads a text of its own (a backtick body, a -c body) as commands, one group deeper for backticks.
func (p *frameShellParser) nested(text, first string, inC bool) {
	if p.level >= frameShellMaxLevel || p.out.work+len(text) > p.out.limit {
		p.out.unread = true
		return
	}
	p.out.work += len(text)
	sub := &frameShellParser{src: text, out: p.out, depth: p.depth, loops: p.loops, inC: p.inC || inC, level: p.level + 1}
	if first == "`" {
		sub.depth++
	}
	sub.list(0, first)
}

// readWord reads one word starting here. ok is false when no word starts here.
func (p *frameShellParser) readWord() (FrameShellWord, bool) {
	var (
		text strings.Builder
		w    FrameShellWord
		at   = p.pos
		any  bool
	)
loop:
	for !p.eof() {
		c := p.src[p.pos]
		switch {
		case c == '\\':
			if p.pos+1 >= len(p.src) {
				text.WriteByte(c)
				p.pos++
				any = true
				break loop
			}
			if p.src[p.pos+1] != '\n' {
				text.WriteByte(p.src[p.pos+1])
				any = true
			}
			p.pos += 2
		case c == '\'':
			end := strings.IndexByte(p.src[p.pos+1:], '\'')
			if end < 0 {
				// Never closed: the quote is a plain character and the rest is read on.
				p.out.open = true
				text.WriteByte(c)
				p.pos++
				any = true
				continue
			}
			text.WriteString(p.src[p.pos+1 : p.pos+1+end])
			p.pos += end + 2
			w.Quoted, any = true, true
		case c == '"':
			if !p.double(&text, &w) {
				p.out.open = true
				text.WriteByte(c)
				p.pos++
			} else {
				w.Quoted = true
			}
			any = true
		case c == '$' && p.at("$\""):
			p.pos++ // a translated string is a double-quoted one
		case c == '$' && p.at("$'"):
			if !p.ansi(&text) {
				p.out.open = true
				text.WriteString("$'")
				p.pos += 2
			} else {
				w.Quoted = true
			}
			any = true
		case c == '$':
			p.dollar(&text, &w)
			any = true
		case c == '`':
			p.backtick(&text, &w)
			any = true
		case (c == '<' || c == '>') && p.at(string(c)+"(") && p.pos == at:
			if p.out.deep >= frameShellMaxDeep {
				p.out.unread = true
				text.WriteByte(c)
				p.pos++
				any = true
				continue
			}
			start := p.pos
			p.pos += 2
			p.depth++
			p.out.deep++
			if !p.list(')', "(") {
				p.out.open = true
			}
			p.out.deep--
			p.depth--
			text.WriteString(p.src[start:p.pos])
			w.Expands, any = true, true
		case c == ' ' || c == '\t' || c == '\n':
			break loop
		case c == ';' || c == '&' || c == '|' || c == '(' || c == ')' || c == '<' || c == '>':
			break loop
		default:
			text.WriteByte(c)
			p.pos++
			any = true
		}
	}
	w.Text, w.Raw = text.String(), p.src[at:p.pos]
	return w, any
}

// double reads a double-quoted part that starts here. It reports false, and reads nothing, when the quote
// is never closed.
func (p *frameShellParser) double(text *strings.Builder, w *FrameShellWord) bool {
	// The close is found by reading, never by looking ahead: what a `$( )` inside holds is shell text of its
	// own, quotes included. When the text ends first, everything read is taken back, and the place is
	// remembered so that it is not read to the end a second time.
	if p.failed[p.pos] {
		return false
	}
	at, segs, docs, expands := p.pos, len(p.out.segs), len(p.out.heredocs), w.Expands
	fors := len(p.out.fors)
	owed := append([]frameShellHeredoc(nil), p.pending...) // a body read inside is owed again when the reading is taken back
	p.out.work += len(owed)
	was := p.dq
	p.dq = true
	defer func() { p.dq = was }()
	var got strings.Builder
	p.pos++
	for !p.eof() {
		c := p.src[p.pos]
		switch {
		case c == '"':
			p.pos++
			text.WriteString(got.String())
			return true
		case c == '\\' && p.pos+1 < len(p.src) && strings.IndexByte("$`\"\\\n", p.src[p.pos+1]) >= 0:
			if p.src[p.pos+1] != '\n' {
				got.WriteByte(p.src[p.pos+1])
			}
			p.pos += 2
		case c == '$':
			p.dollar(&got, w)
		case c == '`':
			p.backtick(&got, w)
		default:
			got.WriteByte(c)
			p.pos++
		}
	}
	p.pos, p.pending, w.Expands = at, owed, expands
	if len(p.out.segs) > segs {
		p.out.segs = p.out.segs[:segs]
	}
	if len(p.out.heredocs) > docs {
		p.out.heredocs = p.out.heredocs[:docs]
	}
	if len(p.out.fors) > fors {
		p.out.fors = p.out.fors[:fors]
	}
	if p.failed == nil {
		p.failed = map[int]bool{}
	}
	p.failed[at] = true
	return false
}

// ansi reads a $'...' part; a backslash escapes the next character.
func (p *frameShellParser) ansi(text *strings.Builder) bool {
	var got strings.Builder
	for i := p.pos + 2; i < len(p.src); i++ {
		c := p.src[i]
		if c == '\'' {
			text.WriteString(got.String())
			p.pos = i + 1
			return true
		}
		if c != '\\' || i+1 >= len(p.src) {
			got.WriteByte(c)
			continue
		}
		i++
		switch e := p.src[i]; e {
		case 'n':
			got.WriteByte('\n')
		case 't':
			got.WriteByte('\t')
		case 'r':
			got.WriteByte('\r')
		case 'a':
			got.WriteByte(7)
		case 'b':
			got.WriteByte(8)
		case 'e':
			got.WriteByte(27)
		case 'f':
			got.WriteByte(12)
		case 'v':
			got.WriteByte(11)
		case 'x', '0', '1', '2', '3', '4', '5', '6', '7':
			// A byte written by its number: \xHH, or up to three octal digits.
			digits, most, base := "0123456789abcdefABCDEF", 2, 16
			j := i + 1
			if e != 'x' {
				digits, most, base, j = "01234567", 3, 8, i
			}
			v, k := 0, j
			for ; k < len(p.src) && k < j+most && strings.IndexByte(digits, p.src[k]) >= 0; k++ {
				d := strings.IndexByte("0123456789abcdef", p.src[k]|0x20)
				if p.src[k] <= '9' {
					d = int(p.src[k] - '0')
				}
				v = v*base + d
			}
			if k == j {
				got.WriteByte(e)
			} else {
				got.WriteByte(byte(v))
				i = k - 1
			}
		default:
			got.WriteByte(e)
		}
	}
	return false
}

// dollar reads what starts with `$`: a command substitution (its commands are read as segments), an
// arithmetic expansion, a ${ } or a name. The text keeps it as written.
func (p *frameShellParser) dollar(text *strings.Builder, w *FrameShellWord) {
	start := p.pos
	if p.out.deep >= frameShellMaxDeep {
		// Too many expansions inside one another: the sign is a plain character and nothing in it is opened.
		p.out.unread = true
		text.WriteByte('$')
		p.pos++
		return
	}
	p.out.deep++
	defer func() { p.out.deep-- }()
	switch {
	case p.at("$((") && p.arithAt(p.pos+1):
		p.pos++
		end, _, closed := p.arithEnd(p.pos)
		p.arith(end, closed)
	case p.at("$("):
		p.pos += 2
		loops := p.loops
		dq := p.dq
		p.dq = false // inside `$( )` the text is shell text of its own, whatever quotes stand around it
		head, in := p.forHead, p.forIn
		p.forHead = false
		defer func() { p.forHead, p.forIn = head, in }()
		p.depth++
		if !p.list(')', "$(") {
			p.out.open = true
		}
		p.depth--
		p.dq = dq
		p.loops = loops
	case p.at("${"):
		// It ends at the first `}` that is not quoted; only a `${` inside it nests, a bare `{` does not.
		p.pos += 2
		quotes := !p.dq || frameShellPatternOp(p.src, p.pos)
		var inner strings.Builder
	brace:
		for {
			if p.eof() {
				p.out.open = true
				break
			}
			switch c := p.src[p.pos]; {
			case c == '\\' && p.pos+1 < len(p.src):
				p.pos += 2
			case c == '$':
				p.dollar(&inner, w) // a default value may itself run a command
			case c == '`':
				p.backtick(&inner, w)
			case c == '\'' && quotes:
				end := strings.IndexByte(p.src[p.pos+1:], '\'')
				if end < 0 {
					p.out.open = true
					p.pos++
				} else {
					p.pos += end + 2
				}
			case c == '"':
				if !p.double(&inner, w) {
					p.out.open = true
					p.pos++
				}
			case c == '}':
				p.pos++
				break brace
			default:
				p.pos++
			}
		}
	default:
		p.pos++
		if p.eof() {
			text.WriteByte('$')
			return
		}
		c := p.src[p.pos]
		switch {
		case c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z'):
			for !p.eof() {
				c = p.src[p.pos]
				if c != '_' && (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') {
					break
				}
				p.pos++
			}
		case strings.IndexByte("0123456789?!#@*$-", c) >= 0:
			p.pos++
		default:
			text.WriteByte('$') // a lone dollar sign is a plain character
			return
		}
	}
	text.WriteString(p.src[start:p.pos])
	w.Expands = true
}

// backtick reads a `...` part; its body is read as commands.
func (p *frameShellParser) backtick(text *strings.Builder, w *FrameShellWord) {
	start := p.pos
	var body strings.Builder
	for i := p.pos + 1; i < len(p.src); i++ {
		c := p.src[i]
		if c == '\\' && i+1 < len(p.src) && (strings.IndexByte("`\\$", p.src[i+1]) >= 0 || (p.dq && p.src[i+1] == '"')) {
			body.WriteByte(p.src[i+1])
			i++
			continue
		}
		if c == '`' {
			p.pos = i + 1
			p.nested(body.String(), "`", false)
			text.WriteString(p.src[start:p.pos])
			w.Expands = true
			return
		}
		body.WriteByte(c)
	}
	// Never closed: a plain character.
	p.out.open = true
	text.WriteByte('`')
	p.pos++
}
