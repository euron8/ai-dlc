package shard

import (
	"bytes"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// The words an invocation is made of: tokens, commands of a chain, which command runs pytest, and the wrappers a
// conventions file declares. Everything is read as bytes. Two kinds of blank are in play and are not the same:
// tokens are cut at space, tab and newline; a "white" byte is any of the six ASCII ones.

const (
	partRoMarkup = "\t *`"
	partRoWhites = " \t\n\v\f\r"
)

func partRoWhite(b byte) bool  { return b == ' ' || b >= '\t' && b <= '\r' }
func partRoDigit(b byte) bool  { return b >= '0' && b <= '9' }
func partRoLetter(b byte) bool { return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' }
func partRoAlnum(b byte) bool  { return partRoDigit(b) || partRoLetter(b) }

// partRoLower lowers ASCII letters only and leaves every other byte alone.
func partRoLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	return string(b)
}

func partRoBefore(s, sep string) string { s, _, _ = strings.Cut(s, sep); return s }

func partRoBaseName(s string) string { return s[strings.LastIndexByte(s, '/')+1:] }

func partRoSet(words string) map[string]bool {
	set := map[string]bool{}
	for _, w := range base.FieldsAwk(words) {
		set[w] = true
	}
	return set
}

func partRoAnyLine(re *regexp.Regexp, s string) bool {
	for _, line := range strings.Split(s, "\n") {
		if re.MatchString(line) {
			return true
		}
	}
	return false
}

// partRoSpans is the text of every backticked span; a span does not cross a line.
func partRoSpans(s string) []string {
	var out []string
	for _, line := range strings.Split(s, "\n") {
		for parts := strings.Split(line, "`"); len(parts) >= 3; parts = parts[2:] {
			out = append(out, parts[1])
		}
	}
	return out
}

// partRunConvLines is the conventions file's lines, for the readings that take none from a file holding a NUL.
func partRunConvLines(conv PartRoConventions) []string {
	if !conv.Readable || bytes.IndexByte(conv.Text, 0) >= 0 {
		return nil
	}
	return strings.Split(string(conv.Text), "\n")
}

// partRunTokens cuts text at blanks and joins a word that opens an unbalanced `"` (or, holding no `"`, an
// unbalanced `'`) with the words up to the one closing it. An escaped quote is text. A quote still open at the end
// joins nothing.
func partRunTokens(text string) []string {
	var out, held []string
	quote := ""
	for _, w := range partRunWords(text) {
		bare := strings.ReplaceAll(strings.ReplaceAll(w, `\"`, ""), `\'`, "")
		if quote != "" {
			held = append(held, w)
			if strings.Count(bare, quote)%2 == 1 {
				out = append(out, strings.Join(held, " "))
				held, quote = nil, ""
			}
			continue
		}
		if n := strings.Count(bare, `"`); n%2 == 1 {
			quote = `"`
		} else if n == 0 && strings.Count(bare, `'`)%2 == 1 {
			quote = `'`
		}
		if quote != "" {
			held = []string{w}
			continue
		}
		out = append(out, w)
	}
	return append(out, held...)
}

func partRunWords(text string) []string {
	return strings.FieldsFunc(text, func(r rune) bool { return r == ' ' || r == '\t' || r == '\n' })
}

func partRunIsQuoted(w string) bool { return w != "" && (w[0] == '"' || w[0] == '\'') }

// partRunUnquoteEnds drops one quote of either kind from each end; partRunUnquoteBoth drops one of each kind.
func partRunUnquoteEnds(s string) string {
	if partRunIsQuoted(s) {
		s = s[1:]
	}
	if n := len(s) - 1; n >= 0 && partRunIsQuoted(s[n:]) {
		s = s[:n]
	}
	return s
}

func partRunUnquoteBoth(s string) string {
	s = strings.TrimPrefix(strings.TrimPrefix(s, `"`), `'`)
	return strings.TrimSuffix(strings.TrimSuffix(s, `"`), `'`)
}

// partRunCommands cuts a span at every unquoted `;`, `&&` and `||` token and after an unquoted token ending in `;`.
// A group's parentheses and braces are dropped, so its commands are commands of the chain. A command is its tokens
// joined by one space, and is cut into tokens again by whoever reads it.
func partRunCommands(span string) []string {
	var out, held []string
	end := func() { out = append(out, strings.Join(held, " ")); held = nil }
	for _, w := range partRunTokens(span) {
		if !partRunIsQuoted(w) {
			if w == "{" || w == "}" {
				continue
			}
			if w = strings.TrimRight(strings.TrimLeft(w, "("), ")"); w == "" {
				continue
			}
		}
		switch {
		case w == ";" || w == "&&" || w == "||":
			end()
			continue
		case !partRunIsQuoted(w) && strings.HasSuffix(w, ";"):
			held = append(held, w[:len(w)-1])
			end()
			continue
		}
		held = append(held, w)
	}
	end()
	return out
}

func partRunAssignment(w string) bool {
	return (partRoLetter(w[0]) || w[0] == '_') && strings.Contains(w, "=")
}

// partRunNumeric is a prefix program's count or duration argument: `9`, `600`, `10m`.
func partRunNumeric(w string) bool {
	last := w[len(w)-1]
	return partRoDigit(w[0]) && (partRoDigit(last) || len(w) > 1 && strings.IndexByte("smhd", last) >= 0)
}

// partRunIsPytest says whether pytest is a command's command word: its first word after assignments, options and
// numbers, through an interpreter's `-m` or a launcher's `run` or `exec`.
func partRunIsPytest(command string) bool {
	const (
		first = iota
		launcher
		launched
		interpreter
		optionValue
		module
	)
	at := first
	for _, w := range partRunTokens(command) {
		name := partRoBaseName(w)
		option := w[0] == '-'
		switch at {
		case first, launched:
			if option || at == first && (partRunAssignment(w) || partRunNumeric(w)) {
				continue
			}
			if name == "pytest" || name == "py.test" {
				return true
			}
			if strings.HasPrefix(name, "python") {
				at = interpreter
			} else if at == first {
				at = launcher
			} else {
				return false
			}
		case launcher:
			if w != "run" && w != "exec" {
				return false
			}
			at = launched
		case interpreter:
			switch {
			case w == "-m":
				at = module
			case w == "-X" || w == "-W":
				at = optionValue
			case !option:
				return false
			}
		case optionValue:
			at = interpreter
		case module:
			return w == "pytest" || w == "py.test"
		}
	}
	return false
}

// partRunBarePytest says whether a command carries a pytest word behind a program the reader does not know
// (`timeout 600 pytest`), unless its pipeline segment opens with a program that is no run (`grep pytest out.txt`).
func partRunBarePytest(command string) bool {
	program, second := "", ""
	for _, w := range partRunTokens(command) {
		if w == "|" || w == "||" {
			program, second = "", ""
			continue
		}
		name := partRoBaseName(w)
		if program == "" {
			if partRunAssignment(w) {
				continue
			}
			program = name
		} else if second == "" {
			second = w
		}
		if name != "pytest" && name != "py.test" {
			continue
		}
		switch program {
		case "pip", "pip3", "pipx", "grep", "egrep", "fgrep", "echo", "printf":
			continue
		case "uv":
			if second == "pip" {
				continue
			}
		case "version":
			if second == "ok:" {
				continue
			}
		}
		return true
	}
	return false
}

func partRunsPytest(span string) bool {
	for _, c := range partRunCommands(span) {
		if partRunIsPytest(c) || partRunBarePytest(c) {
			return true
		}
	}
	return false
}

// partRunUndeclaredWrapper is the program of a command that names pytest and hands arguments after a bare `--`.
func partRunUndeclaredWrapper(command string) string {
	program, dashes := "", false
	for _, w := range partRunTokens(command) {
		if program != "" {
			dashes = dashes || w == "--"
			continue
		}
		if w[0] == '-' || partRunAssignment(w) || partRunInterpreter(w) {
			continue
		}
		program = strings.TrimPrefix(w, "./")
	}
	if name := partRoBaseName(program); dashes && (strings.Contains(name, "pytest") || strings.Contains(name, "py.test")) {
		return program
	}
	return ""
}

func partRunInterpreter(w string) bool {
	name := partRoBaseName(w)
	return strings.HasPrefix(name, "python") || name == "bash" || name == "sh" || name == "env" || name == "node"
}

var partRunGroup = regexp.MustCompile(`<[^<>]+>`)

// partRunOperator says whether a token is a shell operator. A quoted token is not, nor a placeholder: a token whose
// every `>` closes a `<...>` group.
func partRunOperator(w string) bool {
	if partRunIsQuoted(w) {
		return false
	}
	if partRunChainOp(w) || w == "<" {
		return true
	}
	if !strings.Contains(w, ">") {
		return false
	}
	for left := partRunGroup.ReplaceAllString(w, ""); left != w; left = partRunGroup.ReplaceAllString(w, "") {
		w = left
	}
	return strings.ContainsAny(w, "<>")
}

func partRunChainOp(w string) bool { return w == "|" || w == "||" || w == "&&" || w == ";" }

// partRunTargetNext says whether a redirection's target is the next token.
func partRunTargetNext(w string) bool {
	switch w {
	case ">", ">>", "<", "&>", "&>>":
		return true
	}
	return partRoDigit(w[0]) && (w[1:] == ">" || w[1:] == ">>" || w[1:] == "<")
}

type partRunWrapState int

const (
	partRunWrapNone    partRunWrapState = iota // no declared wrapper is run
	partRunWrapOK                              // one is, within a declaration
	partRunWrapOutside                         // one is, outside every declaration of its program
)

type partRunWrapped struct {
	state   partRunWrapState
	payload []string // with partRunWrapOK: what it hands pytest
	reason  string   // with partRunWrapOutside
}

// partRunDeclaration is one wrapper the conventions declare: its program, and for each option whether it takes a
// value. An option written twice can be declared both ways.
type partRunDeclaration struct {
	program string
	options map[string]bool // key: `<option>=1` with a value, `<option>=0` without
}

// partRunMayDeclare: every declaration holds a bare `--`, so a file with none declares nothing. The file is read
// to its first NUL.
func partRunMayDeclare(conv PartRoConventions) bool {
	if !conv.Readable {
		return false
	}
	text, _, _ := bytes.Cut(conv.Text, []byte{0})
	edge := func(i int) bool { return i >= 0 && i < len(text) && (partRoWhite(text[i]) || text[i] == '`') }
	for i := 0; i+1 < len(text); i++ {
		if text[i] == '-' && text[i+1] == '-' && edge(i-1) && edge(i+2) {
			return true
		}
	}
	return false
}

func partRunWhiteWords(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return r < 128 && partRoWhite(byte(r)) })
}

// partRunWrap reads a command as a run of a declared wrapper.
func partRunWrap(command string, conv PartRoConventions) partRunWrapped {
	var none partRunWrapped
	if !partRunMayDeclare(conv) {
		return none
	}
	var declared []partRunDeclaration
	for _, line := range strings.Split(string(conv.Text), "\n") {
		for _, sp := range partRoSpans(partRoBefore(line, "\x00")) {
			if d, ok := partRunDeclare(sp); ok {
				declared = append(declared, d)
			}
		}
	}
	if len(declared) == 0 {
		return none
	}
	program := ""
	var before, payload []string
	const (
		seeking = iota
		options
		handing
	)
	at := seeking
	words := partRunWhiteWords(command)
	for i := 0; i < len(words); i++ {
		w := words[i]
		if name := partRoBaseName(w); at == seeking && (name == "pytest" || name == "py.test") {
			return none // that run is read as a pytest run
		}
		if partRunWrapOperator(w) {
			if at != handing {
				program, before, at = "", nil, seeking
				continue
			}
			if partRunChainOp(w) {
				break
			}
			if t := strings.TrimLeft(w, "0123456789&"); len(w)-len(t) <= 1 && (t == ">" || t == ">>" || t == "<") {
				i++
			}
			continue
		}
		switch {
		case at == seeking:
			if w[0] != '-' && !partRunInterpreter(w) {
				program, at = partRunProgram(w), options
			}
		case at == options && w == "--":
			at = handing
		case at == options:
			before = append(before, w)
		case w != "--":
			payload = append(payload, w)
		}
	}
	if program == "" {
		return none
	}
	reason, matched := "", false
	for _, d := range declared {
		if program != d.program && !(program[0] == '/' && len(program) > len(d.program)+1 && strings.HasSuffix(program, "/"+d.program)) {
			continue
		}
		matched = true
		why := d.outside(before, at == handing)
		if why == "" {
			return partRunWrapped{state: partRunWrapOK, payload: payload}
		}
		if reason == "" {
			reason = why
		}
	}
	if !matched {
		return none
	}
	return partRunWrapped{state: partRunWrapOutside, reason: reason}
}

// partRunWrapOperator is partRunOperator for a wrapper's words: placeholder groups are dropped once, not until none
// is left.
func partRunWrapOperator(w string) bool {
	if partRunIsQuoted(w) {
		return false
	}
	return partRunChainOp(w) || w == "<" || strings.Contains(w, ">") && strings.ContainsAny(partRunGroup.ReplaceAllString(w, ""), "<>")
}

func partRunProgram(w string) string {
	for strings.HasPrefix(w, "./") {
		w = w[2:]
	}
	return w
}

var (
	partRunPytestWord  = regexp.MustCompile(`[[:space:]/](pytest|py\.test)[[:space:]]`)
	partRunPlaceholder = regexp.MustCompile(`<[^<>]*>`)
)

// partRunDeclare reads one backticked span as a declaration: it names a program and no pytest token, and every word
// after its bare `--` is a placeholder, one of them naming pytest.
func partRunDeclare(span string) (partRunDeclaration, bool) {
	var d partRunDeclaration
	if partRunPytestWord.MatchString(" " + span + " ") {
		return d, false
	}
	// A blank inside a placeholder does not cut it.
	words := partRunWhiteWords(partRunPlaceholder.ReplaceAllStringFunc(span, func(h string) string {
		return strings.Map(func(r rune) rune {
			if r < 128 && partRoWhite(byte(r)) {
				return 1
			}
			return r
		}, h)
	}))
	i := 0
	for ; i < len(words); i++ {
		w := words[i]
		if w == "--" {
			return d, false
		}
		if !partRunInterpreter(w) && w[0] != '-' && w[0] != '<' {
			break
		}
	}
	if i == len(words) {
		return d, false
	}
	if d.program = partRunProgram(words[i]); d.program == "" {
		return d, false
	}
	d.options = map[string]bool{}
	for i++; i < len(words) && words[i] != "--"; i++ {
		w := words[i]
		if w[0] != '-' {
			continue
		}
		name, _, value := strings.Cut(w, "=")
		if !value && i+1 < len(words) && words[i+1][0] != '-' {
			value = true
			i++
		}
		if value {
			d.options[name+"=1"] = true
		} else {
			d.options[name+"=0"] = true
		}
	}
	if i >= len(words) {
		return d, false
	}
	pytest := false
	for _, w := range words[i+1:] {
		if partRunPlaceholder.FindString(w) != w {
			return d, false
		}
		pytest = pytest || strings.Contains(w, "pytest")
	}
	return d, pytest
}

// outside says what in a run leaves the declaration, or "" when nothing does.
func (d partRunDeclaration) outside(words []string, dashes bool) string {
	hands := "hands the declared wrapper " + d.program
	for i := 0; i < len(words); i++ {
		w := words[i]
		if w[0] != '-' {
			return hands + " an argument before its bare -- (" + w + "), which narrows what it runs"
		}
		name, _, value := strings.Cut(w, "=")
		switch {
		case d.carries(name, "1"):
			if !value && i+1 < len(words) && words[i+1][0] != '-' {
				i++
			}
		case d.carries(name, "0"):
			if value {
				return hands + " a value for an option its conventions declaration gives none (" + w + ")"
			}
		default:
			return hands + " an option its conventions declaration does not carry (" + w + ")"
		}
	}
	if !dashes {
		return "runs the declared wrapper " + d.program + " with no bare -- before its pytest arguments"
	}
	return ""
}

func (d partRunDeclaration) carries(name, value string) bool { return d.options[name+"="+value] }

// partRunJoinVars is the directory a `cd` leads to from another.
func partRunJoinVars(from, to string) string {
	d, ok := partRunVar(from)
	p, _ := partRunVar(to)
	if !ok {
		return ""
	}
	return strings.TrimRight(partRunJoin(d, p), "\n")
}

// partRunJoin is path p read under directory d, with `.` and `x/..` folded. A line break parts
// components as a slash does.
func partRunJoin(d, p string) string {
	s := p
	if !strings.HasPrefix(p, "/") {
		if s = d; p != "." {
			s = d + "/" + p
		}
	}
	var kept []string
	for _, part := range strings.FieldsFunc(s, func(r rune) bool { return r == '/' || r == '\n' }) {
		n := len(kept)
		switch {
		case part == ".":
		case part == ".." && n > 0 && kept[n-1] != "..":
			kept = kept[:n-1]
		default:
			kept = append(kept, part)
		}
	}
	joined := strings.Join(kept, "/")
	if strings.HasPrefix(s, "/") {
		return "/" + joined
	}
	if joined == "" {
		return "."
	}
	return joined
}

// partRunVar reads the backslash escapes of a directory, a path or a marker before it is compared: `\t`, an octal
// byte, or the character itself. A value holding a line break compares with nothing (ok false).
func partRunVar(s string) (v string, ok bool) {
	if strings.Contains(s, "\n") {
		return "", false
	}
	if !strings.Contains(s, `\`) {
		return s, true
	}
	var b []byte
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 == len(s) {
			b = append(b, s[i])
			continue
		}
		i++
		c := s[i]
		if at := strings.IndexByte("abfnrtv", c); at >= 0 {
			c = "\a\b\f\n\r\t\v"[at]
		} else if partRoDigit(c) {
			c -= '0'
			for more := 0; more < 2 && i+1 < len(s) && partRoDigit(s[i+1]); more++ {
				i++
				c = c*8 + s[i] - '0'
			}
		}
		if c == 0 {
			break // the value ends at a zero byte
		}
		b = append(b, c)
	}
	return string(b), true
}

var partRunNumber = regexp.MustCompile(`^[ \t\n\v\f\r]*([+-]?(?:0[xX](?:[0-9a-fA-F]+\.?[0-9a-fA-F]*|\.[0-9a-fA-F]+)(?:[pP][+-]?[0-9]+)?` +
	`|(?:[0-9]+\.?[0-9]*|\.[0-9]+)(?:[eE][+-]?[0-9]+)?|[nN][aA][nN](?:\([A-Za-z0-9_]*\))?|[iI][nN][fF](?:[iI][nN][iI][tT][yY])?))[ \t\r\n]*$`)

// partRunSameValue compares two values as text, or as numbers when both are written as one (`-m 1` is `-m 1.0`).
func partRunSameValue(a, b string) bool {
	if a == b {
		return true
	}
	x, xok := partRunNumberOf(a)
	y, yok := partRunNumberOf(b)
	return xok && yok && !(x < y) && !(x > y)
}

func partRunNumberOf(s string) (float64, bool) {
	m := partRunNumber.FindStringSubmatch(s)
	if m == nil {
		return 0, false
	}
	n := partRoLower(m[1])
	if i := strings.IndexByte(n, '('); i >= 0 {
		n = n[:i]
	}
	if strings.HasSuffix(n, "nan") {
		n = "nan"
	} else if strings.Contains(n, "x") && !strings.Contains(n, "p") {
		n += "p0"
	}
	f, err := strconv.ParseFloat(n, 64)
	plusInf := err == nil && strings.Contains(n, "inf") && f > 0
	return f, err == nil && !plusInf
}
