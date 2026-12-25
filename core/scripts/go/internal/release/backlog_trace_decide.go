package release

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// The access-time rule (R13), its decisions: which files a receipt names, what is removed, and what the
// counts mean. Everything here takes text and returns data.

// backlogTraceMaxRemovals is the most named files one receipt may have removed one at a time; a receipt
// over it is refused, never cut short.
const backlogTraceMaxRemovals = 32

// backlogTraceShellSuffix is the ending that makes a named file a script whatever its first line says.
const backlogTraceShellSuffix = "." + "sh"

// backlogTraceGrammar is one reading of where a word ends. The rule reads every text under two, a plain one
// and a wider one. A file either reading names is named.
type backlogTraceGrammar struct {
	sep                                string // the bytes that end a word, for the plain reading
	wide                               bool   // the wider reading
	tok, dn0, dnb, varp, ref, asg, lit *regexp.Regexp
	asgEnd, runA, runB, runC, runD     *regexp.Regexp
}

const backlogTraceNBSP = "\u00a0"

var (
	backlogTracePlain = backlogTraceGrammarOf(`[ \t\n\v\f\r]`, false)
	backlogTraceWide  = backlogTraceGrammarOf(`[ \t\n\v\f\r\x{A0}]`, true)
	backlogTraceBang  = regexp.MustCompilePOSIX(`^#!(.*[^A-Za-z0-9_])?(ba|z|da|k)?sh([^A-Za-z0-9_]|$)`)
)

func backlogTraceGrammarOf(sp string, wide bool) *backlogTraceGrammar {
	c := regexp.MustCompilePOSIX
	return &backlogTraceGrammar{
		sep:  ";&| \t\n\v\f\r",
		wide: wide,
		tok:  c(`([$][{]?[A-Za-z_][A-Za-z0-9_]*[}]?/|[$][(]dirname "?[$]0"?[)]/|[$][(]dirname "?[$][{]BASH_SOURCE\[0\][}]"?[)]/)?([.][.]?/)*([A-Za-z0-9_.-]+/)*[A-Za-z0-9_.-]+[.][A-Za-z0-9]+`),
		dn0:  c(`^[$][(]dirname "?[$]0"?[)]/`),
		dnb:  c(`^[$][(]dirname "?[$][{]BASH_SOURCE\[0\][}]"?[)]/`),
		varp: c(`^[$][{]?[A-Za-z_][A-Za-z0-9_]*[}]?/`),
		ref:  c(`[$][{]?[A-Za-z_][A-Za-z0-9_]*[}]?`),
		asg:  c(`(^|[;&|]|` + sp + `)[A-Za-z_][A-Za-z0-9_]*=`),
		lit:  c(`^["']?[A-Za-z0-9_./-]+["']?([;&|]|` + sp + `|$)`),

		asgEnd: c(`(^|[;&|]|` + sp + `)[A-Za-z_][A-Za-z0-9_]*=$`),
		runA:   c("(^|[;&|(`]|" + sp + `)(bash|sh)(` + sp + `+-[A-Za-z-]+)*` + sp + `+$`),
		runB:   c("(^|[;&|(`]|" + sp + `)([.]|source|exec)` + sp + `+$`),
		runC:   c(`^` + sp + `*$`),
		runD:   c(`(&&|[|][|]|;|[|]|[$][(]|[(])` + sp + `*$`),
	}
}

// backlogTraceNorm resolves the "." and ".." parts of a relative path as text. "" for a path that is
// absolute, empty, or that leaves the tree.
func backlogTraceNorm(p string) string {
	if strings.HasPrefix(p, "/") {
		return ""
	}
	var st []string
	for _, s := range strings.Split(p, "/") {
		if s == "" || s == "." {
			continue
		}
		if s == ".." && len(st) > 0 && st[len(st)-1] != ".." {
			st = st[:len(st)-1]
			continue
		}
		st = append(st, s)
	}
	if len(st) == 0 || st[0] == ".." {
		return ""
	}
	return strings.Join(st, "/")
}

func backlogTraceJoin(dir, p string) string {
	if dir == "" {
		return p
	}
	return dir + "/" + p
}

func backlogTraceDir(p string) string {
	if i := strings.LastIndex(p, "/"); i >= 0 {
		return p[:i]
	}
	return ""
}

// A variable that stands for the directory of the script that names it, and one that stands for the tree's top.
func backlogTraceDirVar(v string) bool {
	return v == "HERE" || v == "DIR" || v == "here" || v == "dir" || v == "SCRIPT_DIR" || v == "FX_DIR"
}

func backlogTraceRootVar(v string) bool {
	return v == "ROOT" || v == "root" || v == "REPO" || v == "REPO_ROOT"
}

// backlogTraceUnquote drops one closing quote: the opening quote of the token that follows.
func backlogTraceUnquote(p string) string {
	if n := len(p); n > 0 && (p[n-1] == '"' || p[n-1] == '\'') {
		return p[:n-1]
	}
	return p
}

// backlogTraceInQuote says whether text ends inside an open quote, counted after its last "$(".
func backlogTraceInQuote(p string) bool {
	if k := strings.LastIndex(p, "$("); k >= 0 {
		p = p[k+2:]
	}
	return strings.Count(p, `"`)%2 == 1 || strings.Count(p, "'")%2 == 1
}

// backlogTraceRuns says whether the text before a token puts the token where the shell runs it: the
// operand of bash or sh (options allowed), of ".", source or exec, or the command word.
func (g *backlogTraceGrammar) runs(pre string) bool {
	p := backlogTraceUnquote(pre)
	if backlogTraceInQuote(p) {
		return false
	}
	return g.runA.MatchString(p) || g.runB.MatchString(p) || g.runC.MatchString(p) || g.runD.MatchString(p)
}

// backlogTraceAssigned names the variable the text before a token assigns the token to, "" for none.
func (g *backlogTraceGrammar) assigned(pre string) string {
	p := backlogTraceUnquote(pre)
	if backlogTraceInQuote(p) {
		return ""
	}
	v := g.asgEnd.FindString(p)
	if v == "" {
		return ""
	}
	return g.varName(v)
}

// sepAt says how many bytes of s at i are one character that ends a word, 0 for none.
func (g *backlogTraceGrammar) sepAt(s string, i int, set string) int {
	switch {
	case i < 0 || i >= len(s):
		return 0
	case strings.IndexByte(set, s[i]) >= 0:
		return 1
	case g.wide && strings.HasPrefix(s[i:], backlogTraceNBSP):
		return len(backlogTraceNBSP)
	}
	return 0
}

// trimLeft drops the white space a line opens with.
func (g *backlogTraceGrammar) trimLeft(s string) string {
	for {
		n := g.sepAt(s, 0, " \t\n\v\f\r")
		if n == 0 {
			return s
		}
		s = s[n:]
	}
}

// cutSepEnd drops one word-ending character from the end of s.
func (g *backlogTraceGrammar) cutSepEnd(s string) string {
	if n := len(s); n > 0 && strings.IndexByte(g.sep, s[n-1]) >= 0 {
		return s[:n-1]
	}
	if g.wide && strings.HasSuffix(s, backlogTraceNBSP) {
		return s[:len(s)-len(backlogTraceNBSP)]
	}
	return s
}

// varName takes the one separator before a matched assignment and its "=" off.
func (g *backlogTraceGrammar) varName(m string) string {
	m = m[g.sepAt(m, 0, g.sep):]
	return strings.TrimSuffix(m, "=")
}

func backlogTraceBare(v string) string {
	return strings.NewReplacer("$", "", "{", "", "}", "").Replace(v)
}

// backlogTraceClosure finds the files a receipt names.
type backlogTraceClosure struct {
	g       *backlogTraceGrammar
	tracked map[string]bool
	named   map[string]bool
	order   []string
	queued  map[string]bool
	queue   []string
	asg     map[string][]string
	exv     map[string]bool
	litv    map[string]string
}

func (c *backlogTraceClosure) push(p string) {
	if !c.queued[p] {
		c.queued[p] = true
		c.queue = append(c.queue, p)
	}
}

// resolve reads one line of text that sits in refdir. Every token that resolves to a tracked file is
// named; one the text runs is queued to be read itself; one assigned to a variable is remembered, and so
// is a variable the text runs.
func (c *backlogTraceClosure) resolve(text, refdir string) {
	// Assignments first, in order: `V=<plain path>` outside an open quote is remembered for this file, so a
	// later `$V/<plain>` resolves; any other assignment to V forgets it.
	rest, off := text, 0
	for {
		loc := c.g.asg.FindStringIndex(rest)
		if loc == nil {
			break
		}
		m := rest[loc[0]:loc[1]]
		pre := text[:off+loc[0]]
		rest, off = rest[loc[1]:], off+loc[1]
		if backlogTraceInQuote(pre) {
			continue
		}
		v := c.g.varName(m)
		if backlogTraceDirVar(v) || backlogTraceRootVar(v) {
			continue
		}
		if lit := c.g.lit.FindString(rest); lit != "" {
			c.litv[v] = strings.NewReplacer(`"`, "", "'", "").Replace(c.g.cutSepEnd(lit))
		} else {
			delete(c.litv, v)
		}
	}
	rest, off = text, 0
	for {
		loc := c.g.tok.FindStringIndex(rest)
		if loc == nil {
			break
		}
		m := rest[loc[0]:loc[1]]
		pre := text[:off+loc[0]]
		rest, off = rest[loc[1]:], off+loc[1]
		path, v, kind := m, "", ""
		if m[0] == '$' {
			if d := c.g.dn0.FindString(m); d != "" {
				kind, path = "dirname", m[len(d):]
			} else if d := c.g.dnb.FindString(m); d != "" {
				kind, path = "dirname", m[len(d):]
			} else if d := c.g.varp.FindString(m); d != "" {
				v, kind, path = backlogTraceBare(d[:len(d)-1]), "var", m[len(d):]
			}
		}
		if kind == "var" && !backlogTraceDirVar(v) && !backlogTraceRootVar(v) {
			lit, ok := c.litv[v]
			if !ok {
				continue
			}
			path, kind = backlogTraceJoin(lit, path), ""
		}
		var cands []string
		switch {
		case kind == "dirname" || (kind == "var" && backlogTraceDirVar(v)):
			cands = []string{backlogTraceNorm(backlogTraceJoin(refdir, path))}
		case kind == "var":
			cands = []string{backlogTraceNorm(path)}
		case strings.HasPrefix(path, "./") || strings.HasPrefix(path, "../"):
			cands = []string{backlogTraceNorm(backlogTraceJoin(refdir, path)), backlogTraceNorm(path)}
		default:
			cands = []string{backlogTraceNorm(path), backlogTraceNorm(backlogTraceJoin(refdir, path))}
		}
		for _, cand := range cands {
			if cand == "" || !c.tracked[cand] {
				continue
			}
			if !c.named[cand] {
				c.named[cand] = true
				c.order = append(c.order, cand)
			}
			if c.g.runs(pre) {
				c.push(cand)
			}
			if av := c.g.assigned(pre); av != "" {
				c.asg[av] = append(c.asg[av], cand)
			}
			break
		}
	}
	rest, off = text, 0
	for {
		loc := c.g.ref.FindStringIndex(rest)
		if loc == nil {
			break
		}
		m := rest[loc[0]:loc[1]]
		pre := text[:off+loc[0]]
		rest, off = rest[loc[1]:], off+loc[1]
		if strings.HasPrefix(rest, "/") {
			continue
		}
		if c.g.runs(pre) {
			c.exv[backlogTraceBare(m)] = true
		}
	}
}

// endScope queues every path a variable was assigned when the same text runs that variable, and forgets
// the text's variables.
func (c *backlogTraceClosure) endScope() {
	var vs []string
	for v := range c.exv {
		vs = append(vs, v)
	}
	sort.Strings(vs)
	for _, v := range vs {
		for _, p := range c.asg[v] {
			c.push(p)
		}
	}
	c.asg, c.exv, c.litv = map[string][]string{}, map[string]bool{}, map[string]string{}
}

// backlogTraceNamed returns, sorted, the tracked files a receipt names: every path token of the receipt
// and of each script the receipt (or such a script) runs, read from lines that are not comments. read
// gives a tracked file's bytes, ok false when it cannot be read. unread counts scripts that had to be read
// and could not be: the caller refuses the receipt when it is not 0. each holds, sorted, what either reading
// names alone: a receipt is judged only when it can be judged under both.
func backlogTraceNamed(receipt string, tracked []string, read func(path string) (data []byte, ok bool)) (named []string, each [2][]string, unread int) {
	set := map[string]bool{}
	for _, t := range tracked {
		set[t] = true
	}
	seen := map[string]bool{}
	for i, g := range []*backlogTraceGrammar{backlogTracePlain, backlogTraceWide} {
		got, u := backlogTraceNamedBy(g, receipt, set, read)
		each[i] = append([]string(nil), got...)
		sort.Strings(each[i])
		for _, n := range got {
			if !seen[n] {
				seen[n] = true
				named = append(named, n)
			}
		}
		if u > unread {
			unread = u
		}
	}
	sort.Strings(named)
	return named, each, unread
}

// backlogTraceNamedBy is backlogTraceNamed under one reading.
func backlogTraceNamedBy(g *backlogTraceGrammar, receipt string, tracked map[string]bool, read func(path string) (data []byte, ok bool)) (named []string, unread int) {
	c := &backlogTraceClosure{g: g, tracked: tracked, named: map[string]bool{}, queued: map[string]bool{}}
	c.endScope()
	for _, l := range backlogTraceLines([]byte(receipt)) {
		c.resolve(l, "")
	}
	c.endScope()
	for q := 0; q < len(c.queue); q++ {
		p := c.queue[q]
		data, ok := read(p)
		if !strings.HasSuffix(p, backlogTraceShellSuffix) {
			if !ok || len(data) == 0 || !backlogTraceBang.MatchString(backlogTraceLines(data)[0]) {
				continue
			}
		}
		if !ok {
			unread++
			continue
		}
		for _, l := range backlogTraceLines(data) {
			if strings.HasPrefix(g.trimLeft(l), "#") {
				continue
			}
			c.resolve(l, backlogTraceDir(p))
		}
		c.endScope()
	}
	return c.order, unread
}

// backlogTraceLines splits text into lines; a last line with no newline counts, an empty text has none.
func backlogTraceLines(data []byte) []string {
	if len(data) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

// backlogTracePlan is what the first run of one receipt decided.
type backlogTracePlan struct {
	Verdict string   // judge, refused, overflow
	Detail  string   // why it was refused; the count for overflow
	Remove  []string // named files the run read: each is removed alone
	Unread  int      // named files the run did not read
	Enum    []string // files the run read that the receipt does not name: removed together, once
}

// backlogTraceDecide plans the removals of one receipt from what it names and what its first run read
// (both sorted). driver is the file the receipt hands to bash, "" for none: a run that did not read it saw
// nothing.
func backlogTraceDecide(named, reads []string, driver string) backlogTracePlan {
	in := func(set []string, p string) bool {
		i := sort.SearchStrings(set, p)
		return i < len(set) && set[i] == p
	}
	if driver != "" && in(named, driver) && !in(reads, driver) {
		return backlogTracePlan{Verdict: "refused", Detail: "must-hit:" + driver}
	}
	var p backlogTracePlan
	for _, n := range named {
		if in(reads, n) {
			p.Remove = append(p.Remove, n)
		}
	}
	p.Unread = len(named) - len(p.Remove)
	for _, r := range reads {
		if !in(named, r) {
			p.Enum = append(p.Enum, r)
		}
	}
	switch {
	case len(named) > 0 && len(p.Remove) == 0:
		return backlogTracePlan{Verdict: "refused", Detail: "no-named-read"}
	case len(p.Remove) > backlogTraceMaxRemovals:
		return backlogTracePlan{Verdict: "overflow", Detail: strconv.Itoa(len(p.Remove))}
	}
	p.Verdict = "judge"
	return p
}

// backlogTraceDecideAll plans the removals from everything either reading names, and only
// when the receipt can be judged under each reading alone: a file one reading adds never makes a receipt
// judged that the other refuses.
func backlogTraceDecideAll(named []string, each [2][]string, reads []string, driver string) backlogTracePlan {
	for _, set := range each {
		if p := backlogTraceDecide(set, reads, driver); p.Verdict != "judge" {
			return backlogTracePlan{Verdict: p.Verdict, Detail: p.Detail}
		}
	}
	return backlogTraceDecide(named, reads, driver)
}

// backlogTraceRow is the answer of one removal: the receipt run again with a file (or the whole set of
// files it does not name) gone.
type backlogTraceRow struct {
	Guarded bool   // the receipt said it could not measure
	Label   string // the entry
	Path    string // the file removed, or ENUMERATED(<n>)
	Exit    int
	Why     string // the cannot-measure answer, "-" for none
}

func (r backlogTraceRow) String() string {
	word := "UNGUARDED-READ"
	if r.Guarded {
		word = "R13-PASS"
	}
	return word + "\t" + r.Label + "\t" + r.Path + "\texit=" + strconv.Itoa(r.Exit) + "\t" + r.Why
}

// backlogTraceRowRead reads a row back from a record. ok false: the line is no row.
func backlogTraceRowRead(line string) (backlogTraceRow, bool) {
	f := strings.Split(line, "\t")
	if len(f) != 5 || (f[0] != "R13-PASS" && f[0] != "UNGUARDED-READ") || !strings.HasPrefix(f[3], "exit=") {
		return backlogTraceRow{}, false
	}
	n, ok := backlogCount(f[3][len("exit="):])
	if !ok {
		return backlogTraceRow{}, false
	}
	return backlogTraceRow{Guarded: f[0] == "R13-PASS", Label: f[1], Path: f[2], Exit: n, Why: f[4]}, true
}

const (
	backlogTraceRowsMark = "#r13-rows"
	backlogTracePopMark  = "#r13-pop "
)

// backlogTraceRecord is the text of one receipt's record: its manifest, the marks, and its rows.
func backlogTraceRecord(manifest string, removed, unread, enum int, rows []backlogTraceRow) string {
	var b strings.Builder
	b.WriteString(manifest)
	b.WriteString(backlogTraceRowsMark + "\n")
	b.WriteString(backlogTracePopMark + strconv.Itoa(removed) + " " + strconv.Itoa(unread) + " " + strconv.Itoa(enum) + "\n")
	for _, r := range rows {
		b.WriteString(r.String() + "\n")
	}
	return b.String()
}

// backlogTraceReplay reads a record written for exactly this manifest. ok false: the record is for another
// manifest or is not whole, and the receipt is measured again.
func backlogTraceReplay(record, manifest string) (rows []backlogTraceRow, removed, unread, enum int, ok bool) {
	head := manifest + backlogTraceRowsMark + "\n"
	if !strings.HasPrefix(record, head) || !strings.HasSuffix(record, "\n") {
		return nil, 0, 0, 0, false
	}
	lines := strings.Split(strings.TrimSuffix(record[len(head):], "\n"), "\n")
	if len(lines) == 0 || !strings.HasPrefix(lines[0], backlogTracePopMark) {
		return nil, 0, 0, 0, false
	}
	pop := strings.Split(lines[0][len(backlogTracePopMark):], " ")
	if len(pop) != 3 {
		return nil, 0, 0, 0, false
	}
	var n [3]int
	for i, s := range pop {
		v, good := backlogCount(s)
		if !good {
			return nil, 0, 0, 0, false
		}
		n[i] = v
	}
	for _, l := range lines[1:] {
		r, good := backlogTraceRowRead(l)
		if !good {
			return nil, 0, 0, 0, false
		}
		rows = append(rows, r)
	}
	return rows, n[0], n[1], n[2], true
}

// backlogTraceCeiling judges the count of unguarded reads against its ceiling, which binds from both
// sides. judged is how many receipts were judged or replayed. "" is a pass.
func backlogTraceCeiling(unguarded, judged, ceiling int) string {
	switch {
	case judged == 0 && ceiling > 0:
		return "no open receipt was judged, so the count of 0 unguarded reads measures nothing and the ceiling of " + strconv.Itoa(ceiling) + " cannot be checked; repair the receipts that cannot measure, or set the ceiling to match"
	case unguarded < ceiling:
		return "the count of unguarded reads is " + strconv.Itoa(unguarded) + ", below the ceiling of " + strconv.Itoa(ceiling) + ": a ceiling left high lets new unguarded reads through unseen; lower it to " + strconv.Itoa(unguarded)
	case unguarded > ceiling:
		return strconv.Itoa(unguarded) + " read(s) of a file by an open receipt left the receipt answering as a measurement once the file was gone, against a ceiling of " + strconv.Itoa(ceiling) + "; guard each read so that the file's absence exits 9"
	}
	return ""
}
