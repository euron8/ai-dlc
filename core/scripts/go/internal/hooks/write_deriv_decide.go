package hooks

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/derive"
)

const (
	writeDerivHead     = "AI/DLC derivation capture: "
	writeDerivFence    = "```"
	writeDerivLaneMark = "-serial-repair-p"
	writeDerivEdges    = " \t\"'`<>()|;&=:,"
)

// writeDerivClean drops the NUL bytes of a value and every newline at its end: a path is acted on as it is
// without them.
func writeDerivClean(s string) string {
	return strings.TrimRight(strings.ReplaceAll(s, "\x00", ""), "\n")
}

// writeDerivLines splits a text into its lines; a last line with no newline counts.
func writeDerivLines(text string) []string {
	if text == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(text, "\n"), "\n")
}

// writeDerivWritten is the text a call wrote: a whole file's content, an edit's replacement, and every
// replacement of a call with several.
func writeDerivWritten(content, replacement string, edits json.RawMessage) []string {
	out := []string{content, replacement}
	var list []json.RawMessage
	if json.Unmarshal(edits, &list) != nil {
		// Edits given by name: each member is one edit.
		var named map[string]json.RawMessage
		if json.Unmarshal(edits, &named) != nil {
			return out
		}
		for _, e := range named {
			list = append(list, e)
		}
	}
	for _, e := range list {
		var m map[string]json.RawMessage
		if json.Unmarshal(e, &m) == nil {
			out = append(out, writeText(m["new_string"]))
		}
	}
	return out
}

// writeDerivSet holds the non-empty lines a call wrote. A line is compared whole, NUL bytes left out.
type writeDerivSet map[string]bool

func writeDerivSetOf(texts []string) writeDerivSet {
	set := writeDerivSet{}
	for _, t := range texts {
		for _, l := range writeDerivLines(strings.ReplaceAll(t, "\x00", "")) {
			if l != "" {
				set[l] = true
			}
		}
	}
	return set
}

// has says whether the call wrote the line; with cr, one carriage return at the end of either is left out.
func (s writeDerivSet) has(line string, cr bool) bool {
	line = strings.ReplaceAll(line, "\x00", "")
	if line == "" {
		return false
	}
	if s[line] {
		return true
	}
	if !cr {
		return false
	}
	bare := strings.TrimSuffix(line, "\r")
	return bare != "" && (s[bare] || s[bare+"\r"])
}

// A writeDerivPair is one command of a block with its recorded output, and what is decided about it.
type writeDerivPair struct {
	derive.Pair
	Touched bool // the call wrote its command line or a line of its output
	Exempt  bool // it cannot reproduce before the document is put together again: not run here
}

// A writeDerivBlock is one block the call touched.
type writeDerivBlock struct {
	derive.Block
	All []writeDerivPair
}

// writeDerivTouched returns the blocks that hold a pair the call wrote. The last command of a block that is
// never closed, and the commands of a block opened with a carriage return, are no pairs of the check's: they
// are found by reading the text once more with that one fault mended, so that such a block is seen as
// touched too.
func writeDerivTouched(text string, set writeDerivSet) []writeDerivBlock {
	lines := writeDerivLines(text)
	var out []writeDerivBlock
	for _, b := range derive.Blocks([]byte(text)) {
		pairs := b.Pairs
		if b.CRLF || b.Close == 0 {
			mended := append([]string(nil), lines...)
			if b.CRLF {
				mended[b.Open-1] = strings.TrimSuffix(strings.TrimRight(mended[b.Open-1], base.Blanks), "\r")
			}
			mended = append(mended, b.Indent+writeDerivFence, "")
			pairs = nil
			for _, m := range derive.Blocks([]byte(strings.Join(mended, "\n"))) {
				if m.Open == b.Open {
					pairs = m.Pairs
				}
			}
		}
		tb, any := writeDerivBlock{Block: b}, false
		for _, p := range pairs {
			dp := writeDerivPair{Pair: p}
			for n := p.Line; n <= max(p.Line, p.OutTo) && n <= len(lines); n++ {
				if set.has(lines[n-1], b.CRLF) {
					dp.Touched, any = true, true
					break
				}
			}
			tb.All = append(tb.All, dp)
		}
		if any {
			out = append(out, tb)
		}
	}
	return out
}

// writeDerivMaskOf is the text with everything blanked but the touched pairs that are not exempt and the
// fences round them; every line keeps its number. A touched block that is never closed, or that a carriage
// return keeps from opening, keeps its opener whatever its pairs are. "" when nothing is left to judge.
func writeDerivMaskOf(text string, blocks []writeDerivBlock) string {
	lines := writeDerivLines(text)
	out := make([]string, len(lines))
	kept := false
	keep := func(from, to int) {
		for n := from; n <= to && n <= len(lines); n++ {
			out[n-1] = lines[n-1]
		}
	}
	for _, b := range blocks {
		any := b.CRLF || b.Close == 0
		for i, p := range b.All {
			// The last command of an unclosed block is kept in any case, and is never run: without it the
			// one before it would be the last, and would go unjudged.
			if !b.CRLF && ((p.Touched && !p.Exempt) || (b.Close == 0 && i == len(b.All)-1)) {
				keep(p.Line, max(p.Line, p.OutTo))
				any = true
			}
		}
		if any {
			keep(b.Open, b.Open)
			if b.Close > 0 {
				keep(b.Close, b.Close)
			}
			kept = true
		}
	}
	if !kept {
		return ""
	}
	return strings.Join(out, "\n") + "\n"
}

// A writeDerivPlace is where a file stands in a repair split: a copy of one section, or a part.
type writeDerivPlace struct {
	Dir     string // the repair directory
	Ordinal string
	Copy    bool
}

// writeDerivPlaceOf reads a path's names: <..>/shards/<x>-repair-p<..>/sections/<ordinal>.md is a copy and
// <..>/shards/<x>-repair-p<..>/<ordinal>.md a part. Repeated slashes count as one; a "." is a name here.
func writeDerivPlaceOf(path string) (pl writeDerivPlace, ok bool) {
	var names []string
	for _, n := range strings.Split(path, "/") {
		if n != "" {
			names = append(names, n)
		}
	}
	last := len(names) - 1
	if last < 2 || !strings.HasSuffix(names[last], ".md") {
		return pl, false
	}
	pl.Ordinal = strings.TrimSuffix(names[last], ".md")
	dir := last - 1
	if names[dir] == "sections" {
		pl.Copy = true
		dir--
	}
	abs := strings.HasPrefix(path, "/")
	if dir < 1 || (dir == 1 && !abs) || names[dir-1] != "shards" || !strings.Contains(names[dir], "-repair-p") {
		return writeDerivPlace{}, false
	}
	pl.Dir = strings.Join(names[:dir+1], "/")
	if abs {
		pl.Dir = "/" + pl.Dir
	}
	return pl, true
}

// writeDerivLaneUntold says whether a part directory's name has the form of a section lane's with no artifact before it
// or with anything but a number as its pass. round's lane test takes no such name for a lane, and this check does not
// take that for "no lane".
func writeDerivLaneUntold(dir string) bool {
	_, name := writeDerivName(dir)
	i := strings.LastIndex(name, writeDerivLaneMark)
	if i < 0 {
		return false
	}
	pass := name[i+len(writeDerivLaneMark):]
	for j := range len(pass) {
		if !base.IsDigitC(pass[j]) {
			return true
		}
	}
	return i == 0 || pass == ""
}

// writeDerivCommand is a command as an answer prints it: quoted when it holds a character that ends a line.
func writeDerivCommand(command string) string {
	if strings.ContainsAny(command, "\n\r\v\f\u0085\u2028\u2029") {
		return base.ShownName(command)
	}
	return command
}

// writeDerivRows counts a manifest's rows of one key, a row with no value included.
func writeDerivRows(data []byte, key string) int {
	n := 0
	for _, l := range bytes.Split(data, []byte("\n")) {
		k, _, _ := bytes.Cut(l, []byte("\t"))
		if string(k) == key {
			n++
		}
	}
	return n
}

// writeDerivRel is a path below a directory as named from it. ok is false when it is not below it.
func writeDerivRel(dir, path string) (string, bool) {
	rel, ok := strings.CutPrefix(path, strings.TrimRight(dir, "/")+"/")
	return rel, ok && dir != "" && rel != ""
}

// writeDerivName splits a path at its last slash into the directory it names and the name.
func writeDerivName(path string) (dir, name string) {
	switch i := strings.LastIndexByte(path, '/'); {
	case i < 0:
		return ".", path
	case i == 0:
		return "/", path[1:]
	default:
		return path[:i], path[i+1:]
	}
}

// writeDerivPathByte: an ASCII letter or digit, or one of _ . / -
func writeDerivPathByte(c byte) bool {
	return base.IsAlnumC(c) || c == '_' || c == '.' || c == '/' || c == '-'
}

// writeDerivBegins says whether a path may begin at byte i: before it the text ends, or stands a byte that
// edge accepts, or the "./" of a path that itself so begins.
func writeDerivBegins(s string, i int, edge func(c byte) bool) bool {
	at := func(j int) bool { return j < 0 || edge(s[j]) }
	return at(i-1) || (i >= 2 && s[i-1] == '/' && s[i-2] == '.' && at(i-3))
}

// writeDerivNames says whether a command names a path as a whole word of its own. This decides an exemption,
// so a byte beside the path that is not a known separator makes it another path.
func writeDerivNames(command, path string) bool {
	edge := func(c byte) bool { return strings.IndexByte(writeDerivEdges, c) >= 0 }
	for off := 0; path != ""; {
		i := strings.Index(command[off:], path)
		if i < 0 {
			return false
		}
		i += off
		end := i + len(path)
		if writeDerivBegins(command, i, edge) && (end == len(command) || edge(command[end])) {
			return true
		}
		off = i + 1
	}
	return false
}

// writeDerivUnder says whether a command holds a path that begins with a directory's name. This decides a
// refusal, so only a byte that is surely part of a longer path keeps it from beginning there.
func writeDerivUnder(command, dir string) bool {
	edge := func(c byte) bool { return !writeDerivPathByte(c) }
	for off := 0; dir != ""; {
		i := strings.Index(command[off:], dir+"/")
		if i < 0 {
			return false
		}
		if writeDerivBegins(command, off+i, edge) {
			return true
		}
		off += i + 1
	}
	return false
}

func writeDerivSplit(s, at string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return strings.ContainsRune(at, r) })
}

// writeDerivWords is a command's words between spaces and tabs, quotes trimmed from their ends.
func writeDerivWords(command string) []string {
	var out []string
	for _, w := range writeDerivSplit(command, " \t") {
		if w = strings.Trim(w, "\"'`"); w != "" {
			out = append(out, w)
		}
	}
	return out
}

// writeDerivTokens is every piece of a command that may be a path, each once: its words, the same with a
// redirection sign taken off, what stands between quotes, and what stands between any separators.
func writeDerivTokens(command string) []string {
	var out []string
	seen := map[string]bool{"": true}
	add := func(list []string) {
		for _, t := range list {
			if !seen[t] {
				seen[t] = true
				out = append(out, t)
			}
		}
	}
	words := writeDerivWords(command)
	add(words)
	for _, w := range words {
		add([]string{strings.TrimLeft(w, "<>")})
	}
	add(writeDerivSplit(command, "\"'`"))
	add(writeDerivSplit(command, writeDerivEdges+"{}"))
	return out
}

// The commands whose dependence on a file is known. A value is the short options that take a value.
var writeDerivTakes = map[string]string{
	"grep": "ABCDdmef", "egrep": "ABCDdmef", "fgrep": "ABCDdmef", "rg": "ABCEMTdefgjmrt",
	"sed": "ef", "awk": "Fvf", "cat": "", "wc": "", "comm": "",
	"head": "nc", "tail": "ncb", "cut": "bcdf", "sort": "ktoTS", "uniq": "fsw",
	"nl": "bdfhilnpsvw", "diff": "CFILSUWxX", "shasum": "a", "sha256sum": "",
}

// The commands whose first operand is a pattern or a program, unless one of these options gave it.
var writeDerivPattern = map[string]string{
	"grep": "ef", "egrep": "ef", "fgrep": "ef", "rg": "ef", "sed": "ef", "awk": "f",
}

// The commands whose output holds nothing of a file they name.
var writeDerivBlind = map[string]bool{"echo": true, "printf": true, "ls": true, "find": true, "test": true, "basename": true, "dirname": true}

// The long options that take no value.
var writeDerivLong = map[string]bool{
	"--count": true, "--ignore-case": true, "--fixed-strings": true, "--extended-regexp": true, "--word-regexp": true,
	"--line-regexp": true, "--invert-match": true, "--only-matching": true, "--line-number": true, "--no-filename": true,
	"--with-filename": true, "--quiet": true, "--text": true, "--lines": true, "--words": true, "--bytes": true,
	"--unique": true, "--reverse": true,
}

// writeDerivBare is a path with every "./" taken off its front.
func writeDerivBare(p string) string {
	for strings.HasPrefix(p, "./") {
		p = p[2:]
	}
	return p
}

// writeDerivReads says whether a command's output depends on the document as a file it reads; names are the
// document's spellings. Words are split as the shell splits them, and an unquoted # at the start of a word
// ends the command. What this scan cannot decide is no: another operator, an expansion, an open quote, a
// command or a long option it does not know.
func writeDerivReads(command string, names []string) bool {
	docs := map[string]bool{}
	for _, n := range names {
		docs[writeDerivBare(n)] = true
	}
	delete(docs, "")
	var words []string
	var word []byte
	on, quote, dep := false, byte(0), 0
	end := func() {
		if on {
			words = append(words, string(word))
			word, on = nil, false
		}
	}
scan:
	for i := 0; i < len(command); i++ {
		c, next := command[i], byte(0)
		if i+1 < len(command) {
			next = command[i+1]
		}
		switch {
		case quote == '\'':
			if c == quote {
				quote = 0
			} else {
				word = append(word, c)
			}
		case c == '`', c == '$' && writeDerivExpands(next):
			return false
		case c == '\\':
			if next == 0 {
				return false
			}
			if quote == 0 || strings.IndexByte("$`\"\\", next) >= 0 {
				word, on = append(word, next), true
				i++
			} else {
				word = append(word, c)
			}
		case quote != 0:
			if c == quote {
				quote = 0
			} else {
				word = append(word, c)
			}
		case c == '\'' || c == '"':
			quote, on = c, true
		case c == '$' && (next == '\'' || next == '"'):
			return false
		case strings.IndexByte(";&<>()", c) >= 0:
			return false
		case c == '#' && !on:
			break scan
		case c == ' ' || c == '\t' || c == '|':
			end()
			if c == '|' {
				if dep = writeDerivStage(words, dep, docs); dep < 0 {
					return false
				}
				words = nil
			}
		default:
			word, on = append(word, c), true
		}
	}
	if quote != 0 {
		return false
	}
	end()
	return writeDerivStage(words, dep, docs) > 0
}

// writeDerivExpands: a byte that makes a dollar sign before it an expansion.
func writeDerivExpands(c byte) bool {
	return base.IsAlnumC(c) || c != 0 && strings.IndexByte("_({@*#?!$-", c) >= 0
}

// writeDerivStage judges one command of a pipeline, dep 1 when what it is piped depends on the document: 1
// when its output does, 0 when it does not, -1 when that cannot be decided.
func writeDerivStage(words []string, dep int, docs map[string]bool) int {
	if len(words) == 0 {
		return -1
	}
	cmd := words[0]
	if writeDerivBlind[cmd] {
		return 0
	}
	takes, known := writeDerivTakes[cmd]
	if !known {
		return -1
	}
	gives, wants := writeDerivPattern[cmd]
	have, files, doc, stdin, operands := !wants, 0, false, false, false
	for k := 1; k < len(words); k++ {
		w := words[k]
		if !operands && w == "--" {
			operands = true
			continue
		}
		if !operands && strings.HasPrefix(w, "--") {
			name, _, valued := strings.Cut(w, "=")
			switch {
			case wants && (name == "--regexp" || name == "--file" || name == "--expression"):
				have = true
				if !valued {
					if k++; k >= len(words) {
						return -1
					}
				}
			case valued && len(name) > 2 && strings.Trim(name, "abcdefghijklmnopqrstuvwxyz-") == "":
			case writeDerivLong[w]:
			default:
				return -1
			}
			continue
		}
		if !operands && len(w) > 1 && w[0] == '-' {
			for m := 1; m < len(w); m++ {
				if strings.IndexByte(takes, w[m]) < 0 {
					continue
				}
				value := w[m+1:]
				if value == "" {
					if k++; k >= len(words) {
						return -1
					}
					value = words[k]
				}
				if wants && strings.IndexByte(gives, w[m]) >= 0 {
					have = true
					if w[m] == 'f' && cmd != "sed" && cmd != "awk" && docs[writeDerivBare(value)] {
						doc = true
					}
				}
				break
			}
			continue
		}
		if !have {
			have = true
			continue
		}
		if w == "-" {
			stdin = true
			continue
		}
		files++
		if docs[writeDerivBare(w)] {
			doc = true
		}
	}
	switch {
	case !have:
		return -1
	case doc, dep > 0 && (stdin || files == 0):
		return 1
	}
	return 0
}

// A writeDerivHit is one line a feedback text shows.
type writeDerivHit struct {
	Line    int
	Command string
}

// writeDerivDoomed is the feedback for a part whose derivation reads the split's section copies: refused
// whether or not it reproduces now. doc is "" when the split does not say which document it cut.
func writeDerivDoomed(rel, sections, doc string, lane bool, hits []writeDerivHit) string {
	var b strings.Builder
	b.WriteString(writeDerivHead + "a " + writeDerivFence + "derived block this edit wrote in a section repair part\n" +
		"reads the section copies under " + base.ShownName(sections+"/") + ". They are removed when the document is put\n" +
		"together again, so the gate would re-run the command against a file that no longer exists.\n\n")
	for _, h := range hits {
		fmt.Fprintf(&b, "  %s:%d  $ %s\n", base.ShownName(rel), h.Line, writeDerivCommand(h.Command))
	}
	b.WriteString("\nName the DOCUMENT by its project-relative path")
	if doc != "" {
		b.WriteString(", " + base.ShownName(doc) + ",")
	}
	b.WriteString(" in the command instead.\n")
	if lane {
		b.WriteString("Record the output expected after the lane join puts the document together again, and state\n" +
			"`- derivations: deferred to the join (section/subject shard)` in this part. The lane join\n" +
			"re-runs the pair against that document and writes no record while it does not reproduce.\n")
	} else {
		b.WriteString("The document does not hold your edit yet, so that pair is not re-run here; the gate re-runs it\n" +
			"after the join.\n")
	}
	return b.String()
}

// writeDerivUnchecked is the feedback for an edit whose pairs were not checked, and why.
func writeDerivUnchecked(rel, why string) string {
	return writeDerivHead + "the " + writeDerivFence + "derived pairs this edit wrote in " + base.ShownName(rel) + "\n" +
		"were NOT checked (" + writeWhy(why) + ").\n" +
		"There is no verdict on any of them. Run each command yourself and compare its output with the block.\n"
}

// writeDerivAnswer turns the check's report on the mask into the row's feedback. rel names the real file, mask
// the masked copy.
func writeDerivAnswer(rep derive.Report, mask, rel string) string {
	shown := base.ShownName(rel)
	real := strings.NewReplacer(base.ShownName(mask), shown, mask, shown).Replace
	path := func(p string) string { return strings.ReplaceAll(p, mask, rel) }
	if rep.Refused != "" {
		return writeDerivUnchecked(rel, "the check refused to run: "+real(rep.Refused))
	}
	if rep.Unrun == 0 && rep.Failed == 0 {
		return ""
	}
	var b strings.Builder
	if rep.Unrun > 0 {
		b.WriteString(writeDerivHead + "a " + writeDerivFence + "derived block this edit wrote did not run to\n" +
			"completion, so there is no verdict on any block this edit touched. What was reached follows.\n\n")
		for _, d := range rep.Derivations {
			if d.Kind == derive.KindUnrun {
				fmt.Fprintf(&b, "UNRUN: %s:%d did not run to completion (%s), so it has no verdict: $ %s\n", base.ShownName(path(d.Path)), d.Line, base.ShownName(real(d.Why)), writeDerivCommand(real(d.Command)))
			}
		}
	} else {
		b.WriteString(writeDerivHead + "a " + writeDerivFence + "derived block this edit wrote is not backed by\n" +
			"its own command. The check's verdict follows.\n\n")
	}
	for _, f := range rep.Findings() {
		f.Path, f.Text = path(f.Path), real(f.Text)
		b.WriteString(base.FindingLine(f) + "\n")
	}
	b.WriteString("\nOnly the block(s) this edit touched were re-run; the rest of the file was masked out.\n" +
		"Run the command yourself, record its output verbatim, and rewrite the sentence it\n" +
		"supports if the real number is not the one you expected. Do NOT adjust the output to\n" +
		"match the prose -- the block is the evidence, the prose is the claim.\n")
	return b.String()
}
