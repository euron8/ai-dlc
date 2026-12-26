package hooks

import (
	"sort"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// Which Bash commands write the pipeline snapshot. A write is one of: an in-place sed or perl; a redirection
// onto it; tee naming it; cp, mv, install or ln with it as the last operand; git checkout or restore of it;
// an interpreter's open for writing, write_text, write_bytes, writeFile or appendFile on it. The file is
// named by its path, in any letter case, or through a variable the same command bound to it earlier.
//
// Two forms name the file and leave it alone, and are no write: tee reading it on standard input
// (`tee -a log < …`), and git restore with --staged and nothing that touches the working tree.

// shcmdSnapName is the snapshot's file name, in small letters.
const shcmdSnapName = "pipeline-snapshot" + ".md"

// shcmdSnapAt is the end of the snapshot's name when it stands at i, in any letter case, and the name ends
// there; 0 otherwise. The long s counts as an s: a file system that ignores case takes it for one.
func shcmdSnapAt(s string, i int) int {
	for k := 0; k < len(shcmdSnapName); k++ {
		want := shcmdSnapName[k]
		switch {
		case i < len(s) && (s[i] == want || (base.IsAlphaC(want) && s[i] == want-('a'-'A'))):
			i++
		case want == 's' && strings.HasPrefix(s[min(i, len(s)):], "\xc5\xbf"):
			i += 2
		default:
			return 0
		}
	}
	if i < len(s) && (shcmdIdent(s[i]) || s[i] == '.' || s[i] == '-') {
		return 0
	}
	return i
}

// shcmdSnapNames lists where the snapshot's name stands in a text.
func shcmdSnapNames(s string) []int {
	var out []int
	for i := 0; i < len(s); i++ {
		if (s[i] == 'p' || s[i] == 'P') && shcmdSnapAt(s, i) > 0 {
			out = append(out, i)
		}
	}
	return out
}

// shcmdSnapshotWrite says whether the command writes the snapshot, by its segments or by its raw text.
func shcmdSnapshotWrite(scan *shcmdScan, segs []FrameShellSeg) bool {
	return shcmdSnapSegs(segs) || shcmdSnapRaw(scan)
}

// shcmdSnapSegs judges the segments, in order, with the variables bound so far.
func shcmdSnapSegs(segs []FrameShellSeg) bool {
	bound := map[string]bool{}
	names := func(w FrameShellWord) bool {
		t := w.Text
		for back := len(shcmdSnapName); back <= len(shcmdSnapName)+2 && back <= len(t); back++ {
			if shcmdSnapAt(t, len(t)-back) == len(t) {
				return true
			}
		}
		if !w.Expands || t == "" {
			return false
		}
		end := len(t)
		if t[end-1] == '}' {
			end--
		}
		at := end
		for at > 0 && shcmdIdent(t[at-1]) {
			at--
		}
		return bound[t[at:end]] && (strings.HasSuffix(t[:at], "$") && end == len(t) || strings.HasSuffix(t[:at], "${") && end < len(t))
	}
	for _, s := range segs {
		for _, a := range s.Assign {
			if names(a.Value) {
				bound[a.Name] = true
			}
		}
		for _, r := range s.Redirs {
			switch r.Op {
			case ">", ">>", ">|", "&>", "&>>", ">&", "<>":
				if names(r.Target) {
					return true
				}
			}
		}
		if len(s.Words) == 0 {
			continue
		}
		args := s.Words[1:]
		any := false
		last := FrameShellWord{}
		for _, w := range args {
			any = any || names(w)
			if !strings.HasPrefix(w.Text, "-") {
				last = w
			}
		}
		switch s.Prog() {
		case "export", "readonly", "local", "declare", "typeset":
			for _, w := range args {
				if name, value, ok := frameShellAssignText(w); ok && names(value) {
					bound[name] = true
				}
			}
		case "sed", "gsed", "perl":
			if any && shcmdInPlace(args) {
				return true
			}
		case "tee":
			if any {
				return true
			}
		case "cp", "mv", "install", "ln":
			if names(last) {
				return true
			}
		case "git":
			sub, _, rest, _ := FrameShellGit(s)
			if any && (sub == "checkout" || sub == "restore" && !shcmdStagedOnly(rest)) {
				return true
			}
		}
	}
	return false
}

// shcmdInPlace says whether an option asks for an edit in place: a cluster of letters that holds an i, or the
// long form.
func shcmdInPlace(args []FrameShellWord) bool {
	for _, a := range args {
		if strings.HasPrefix(a.Text, "--i") {
			return true
		}
		if !strings.HasPrefix(a.Text, "-") {
			continue
		}
		for i := 1; i < len(a.Text) && base.IsAlphaC(a.Text[i]); i++ {
			if a.Text[i] == 'i' {
				return true
			}
		}
	}
	return false
}

// shcmdStagedOnly says whether git restore's arguments touch the index alone: --staged or -S is there, every
// other option is one known to leave the working tree alone, and no word can turn into an option.
func shcmdStagedOnly(args []FrameShellWord) bool {
	staged := false
	for i := 0; i < len(args); i++ {
		t := args[i].Text
		if args[i].Expands || strings.IndexAny(t, "{*?[") >= 0 {
			return false
		}
		switch {
		case t == "--staged" || t == "-S":
			staged = true
		case t == "--":
			for _, a := range args[i+1:] {
				if a.Expands {
					return false
				}
			}
			return staged
		case t == "-q" || t == "--quiet" || strings.HasPrefix(t, "--source="):
		case t == "-s" || t == "--source":
			i++
			if i < len(args) && args[i].Expands {
				return false
			}
		case strings.HasPrefix(t, "-"):
			return false
		}
	}
	return staged
}

// shcmdSnapRawScan is the raw text with the places the snapshot is named and the variables bound to it.
type shcmdSnapRawScan struct {
	*shcmdScan
	names []int          // where the name stands
	runAt map[int]int    // where the path that holds each name starts
	bound map[string]int // each variable bound to it, and the end of its first binding
	spent int            // bytes handed to the shared reader for git restore
}

// shcmdSnapRaw judges the raw text: every write shape wherever it stands, a heredoc body and a quoted
// argument included, on one line and across the quoted words of its segment.
func shcmdSnapRaw(scan *shcmdScan) bool {
	s := &shcmdSnapRawScan{shcmdScan: scan, names: shcmdSnapNames(scan.src), runAt: map[int]int{}, bound: map[string]int{}}
	s.steps += len(s.src)
	if len(s.names) == 0 {
		return false
	}
	s.bind()
	return s.interpreter() || s.redirected() ||
		s.verbs("inplace", "gsed", "sed", "perl") || s.verbs("tee", "tee") ||
		s.verbs("copy", "cp", "mv", "install", "ln") || s.verbs("git", "git")
}

// bind finds the runs the names stand in and the variables bound to them: NAME=path, NAME = "path",
// NAME = Path("path"), and a for loop whose list holds the path.
func (s *shcmdSnapRawScan) bind() {
	run, seen := 0, 0 // the start of the run, and up to where its `=` have been read
	at := 0
	for _, o := range s.names {
		for ; at < o; at++ {
			s.steps++
			if s.in(at, " \t\n;&|()<>\"'") {
				run = at + 1
			}
		}
		s.runAt[o] = run
		end := shcmdSnapAt(s.src, o)
		if seen <= run {
			seen = run
			k := run
			if s.in(k-1, `"'`) {
				k--
			}
			k = s.back(k)
			if strings.HasSuffix(s.src[:k], "Path(") {
				k = s.back(k - len("Path("))
			}
			if s.in(k-1, "=") {
				s.bindName(k-1, end)
			}
		}
		for ; seen < o; seen++ {
			s.steps++
			if s.src[seen] == '=' {
				s.bindName(seen, end)
			}
		}
	}
	var stops []int // where a for loop's list may end
	for i := 0; i < len(s.src); i++ {
		s.steps++
		if s.in(i, ";\n") {
			stops = append(stops, i)
		}
	}
	for _, a := range s.at {
		s.steps++
		if s.word(a.word, "for") == 0 || !s.in(a.word+3, " \t") {
			continue
		}
		k := s.blank[a.word+3]
		e := k
		for e < len(s.src) && shcmdIdent(s.src[e]) {
			s.steps++
			e++
		}
		if e == k || !s.in(e, " \t") || s.word(s.blank[e], "in ", "in\t") == 0 {
			continue
		}
		if f := sort.SearchInts(s.names, e); f < len(s.names) && sort.SearchInts(stops, e) == sort.SearchInts(stops, s.names[f]) {
			s.keep(s.src[k:e], shcmdSnapAt(s.src, s.names[f]))
		}
	}
}

// back is the place after the last byte before k that is no blank.
func (s *shcmdSnapRawScan) back(k int) int {
	for k > 0 && base.IsBlank(s.src[k-1]) {
		s.steps++
		k--
	}
	return k
}

// bindName binds the name that stands before the `=` at eq.
func (s *shcmdSnapRawScan) bindName(eq, end int) {
	e := s.back(eq)
	k := e
	for k > 0 && shcmdIdent(s.src[k-1]) {
		s.steps++
		k--
	}
	if k < e && !base.IsDigitC(s.src[k]) {
		s.keep(s.src[k:e], end)
	}
}

func (s *shcmdSnapRawScan) keep(name string, end int) {
	if was, has := s.bound[name]; !has || end < was {
		s.bound[name] = end
	}
}

// variable reads a bound variable's use whose name starts at o. since is where its binding ended and end the
// place after the use, its closing brace included; end is -1 when the use only counts as named.
func (s *shcmdSnapRawScan) variable(o int) (since, end int, ok bool) {
	if o >= len(s.src) || !shcmdIdent(s.src[o]) || (o > 0 && (shcmdIdent(s.src[o-1]) || s.src[o-1] == '.')) {
		return 0, 0, false
	}
	e := o
	for e < len(s.src) && shcmdIdent(s.src[e]) {
		s.steps++
		e++
	}
	since, bound := s.bound[s.src[o:e]]
	if !bound {
		return 0, 0, false
	}
	free := func(k int) bool {
		return !s.in(k, "/-") && (!s.in(k, ".") || s.word(k, ".write_", ".open(") > 0)
	}
	if s.in(e, "}") {
		if k := e + 1; free(k) && (k == len(s.src) || !shcmdIdent(s.src[k])) {
			return since, k, true
		}
		return since, -1, true
	}
	return since, e, free(e)
}

// lead is the length of the `$` or `${` that may stand before a variable's name.
func (s *shcmdSnapRawScan) lead(i int) int { return s.word(i, "${", "$", "{") }

// quoted is the snapshot named right after the quote at q: the path up to the name, or the variable.
func (s *shcmdSnapRawScan) quoted(q int) (since, end int, ok bool) {
	i := q + 1
	if f := sort.SearchInts(s.names, i); f < len(s.names) && s.names[f] < s.plain[i] {
		return 0, shcmdSnapAt(s.src, s.names[f]), true
	}
	return s.variable(i + s.lead(i))
}

// redirected says whether a `>` or `>>`, not an arrow, a comparison or the end of `&>`, writes the snapshot.
func (s *shcmdSnapRawScan) redirected() bool {
	for i := 0; i < len(s.src); i++ {
		s.steps++
		if s.src[i] != '>' {
			continue
		}
		d := i
		for d > 0 && base.IsDigitC(s.src[d-1]) {
			s.steps++
			d--
		}
		if s.in(d-1, "&>=-") {
			continue
		}
		j := i + 1
		if s.in(j, ">") {
			j++
		}
		if s.in(j, "|") {
			j++
		}
		j = s.blank[j]
		since, ok := 0, false
		if s.in(j, `"'`) {
			since, _, ok = s.quoted(j)
		} else if f := sort.SearchInts(s.names, j); f < len(s.names) && s.names[f] < s.plain[j] {
			ok = true
		} else {
			since, _, ok = s.variable(j + s.lead(j))
		}
		if ok && max(d-1, 0) >= since {
			return true
		}
	}
	return false
}

// verbs walks the segment after each of the programs, looking for the snapshot. The programs are taken from
// the last to the first: a place two of them reach is judged for the later one, whose bindings include the
// earlier one's, so no place is walked twice.
func (s *shcmdSnapRawScan) verbs(kind string, programs ...string) bool {
	w := &shcmdSnapWalk{shcmdSnapRawScan: s, kind: kind}
	for i := range w.seen {
		w.seen[i] = make([]bool, len(s.src)+1)
	}
	w.tails = make([]bool, len(s.src)+1)
	for i := len(s.src) - 1; i >= 0; i-- {
		s.steps++
		n := s.word(i, programs...)
		if n == 0 || !s.in(i+n, " \t") || (i > 0 && (shcmdIdent(s.src[i-1]) || s.in(i-1, "./-"))) {
			continue
		}
		stage := 1
		if kind == "inplace" || kind == "git" {
			stage = 0
		}
		if kind == "git" && s.indexOnly(i) {
			continue
		}
		if w.walk(max(i-1, 0), i+n+1, stage) {
			return true
		}
	}
	return false
}

// indexOnly says whether the git command at i, read by the shared reader up to the end of its raw segment,
// is a restore of the index alone.
func (s *shcmdSnapRawScan) indexOnly(i int) bool {
	end, staged, restore := i, false, false
	for end < len(s.src) && !s.in(end, ";&|\n") {
		s.steps++
		s.spent++
		if s.spent > 8*len(s.src)+1<<16 {
			return false
		}
		staged = staged || s.word(end, "--staged", "-S") > 0
		restore = restore || s.word(end, "restore") > 0
		next := end + 1
		if s.in(end, `"'`) {
			k := s.closing(end)
			if k < 0 {
				break
			}
			s.spent += k - end
			next = k + 1
		}
		end = next
	}
	if !staged || !restore {
		return false
	}
	cmd := FrameShell(s.src[i:end])
	if len(cmd.Segs) != 1 || cmd.Open || cmd.Unread {
		return false
	}
	sub, _, args, ok := FrameShellGit(cmd.Segs[0])
	return ok && sub == "restore" && shcmdStagedOnly(args)
}

type shcmdSnapWalk struct {
	*shcmdSnapRawScan
	kind  string
	seen  [2][]bool
	tails []bool
}

// walk goes over a segment from j, quoted words whole. Stage 0 looks for what makes the program a writer (the
// in-place option, checkout or restore), stage 1 for the snapshot. begin is where the program stands: a
// variable counts when it was bound before.
func (w *shcmdSnapWalk) walk(begin, j, stage int) bool {
	for j < len(w.src) && !w.seen[stage][j] {
		w.steps++
		w.seen[stage][j] = true
		if stage == 0 {
			if on := w.arms(j); on > 0 && w.walk(begin, on, 1) {
				return true
			}
		} else if w.hit(begin, j) {
			return true
		}
		switch {
		case w.in(j, ";&|\n"):
			return false
		case w.in(j, `"'`):
			k := w.closing(j)
			if k < 0 {
				return false
			}
			j = k + 1
		default:
			j++
		}
	}
	return false
}

// arms is the place after the word at j that makes the program a writer, 0 for none.
func (w *shcmdSnapWalk) arms(j int) int {
	if w.kind == "git" {
		if n := w.word(j, "checkout", "restore"); n > 0 && w.in(j+n, " \t") {
			return j + n + 1
		}
		return 0
	}
	if !w.in(j, "-") || !w.in(j-1, " \t") {
		return 0
	}
	if n := w.word(j, "--in-place"); n > 0 {
		return j + n
	}
	for k := j + 1; k < len(w.src) && base.IsAlphaC(w.src[k]); k++ {
		w.steps++
		if w.src[k] == 'i' {
			return k + 1
		}
	}
	return 0
}

// hit says whether the snapshot is named at j as the program's file.
func (w *shcmdSnapWalk) hit(begin, j int) bool {
	var since, end int
	ok, start := false, j
	if w.in(j, `"'`) {
		since, end, ok = w.quoted(j)
	} else if run, named := w.runAt[j]; named {
		end, ok, start = shcmdSnapAt(w.src, j), true, run
	} else if since, end, ok = w.variable(j); ok {
		if w.in(start-1, "{") {
			start--
		}
		if w.in(start-1, "$") {
			start--
		}
	}
	if !ok || begin < since {
		return false
	}
	switch w.kind {
	case "copy":
		return end >= 0 && (w.tail(end) || (w.in(end, `"'`) && w.tail(end+1)))
	case "tee":
		k := w.back(start)
		return !(w.in(k-1, "<") && !w.in(k-2, `<>\`))
	}
	return true
}

// tail says whether nothing but redirections stands between k and the end of the segment or a comment.
func (w *shcmdSnapWalk) tail(k int) bool {
	for !w.tails[k] {
		w.steps++
		w.tails[k] = true
		m := w.blank[k]
		p := m
		for w.in(p, "0123456789") {
			w.steps++
			p++
		}
		op := w.word(p, ">>", "<>", "<<<", "<<", ">", "<")
		if op > 0 {
			p += op
			if w.in(p, "&") {
				p++
			}
			if w.in(p, "|") {
				p++
			}
		} else if op = w.word(m, "&>>", "&>"); op > 0 {
			p = m + op
		}
		if op > 0 {
			q := w.blank[p]
			if w.in(q, `"'`) {
				if c := w.closing(q); c > 0 {
					k = c + 1
					continue
				}
			} else if w.plain[q] > q {
				k = w.plain[q]
				continue
			}
		}
		return m == len(w.src) || w.in(m, ";&|\n)") || (m > k && w.in(m, "#"))
	}
	return false
}

// interpreter says whether a program text writes the snapshot: open(it, 'w'), it.open('w'), it.write_text(,
// it.write_bytes(, writeFile(it and its kin, on the path or on a variable bound to it.
func (s *shcmdSnapRawScan) interpreter() bool {
	for _, o := range s.names {
		if s.called(s.runAt[o], shcmdSnapAt(s.src, o), 0, o) {
			return true
		}
	}
	for i := 0; i < len(s.src); i++ {
		s.steps++
		if !shcmdIdent(s.src[i]) || (i > 0 && shcmdIdent(s.src[i-1])) {
			continue
		}
		since, end, ok := s.variable(i)
		if !ok || end < 0 {
			continue
		}
		start := i
		if s.in(start-1, "{") {
			start--
		}
		if s.in(start-1, "$") {
			start--
		}
		if s.called(start, end, since, i) {
			return true
		}
	}
	return false
}

// called judges one naming of the snapshot from start to end in a program text; own is where the name itself
// stands and since where its binding ended.
func (s *shcmdSnapRawScan) called(start, end, since, own int) bool {
	s.steps++
	open, wrote := false, false
	for _, k := range []int{start, start - 1} {
		if k != start && !s.in(k, `"'`) {
			break
		}
		b := s.back(k)
		for _, name := range []string{"writeFileSync(", "appendFileSync(", "writeFile(", "appendFile("} {
			wrote = wrote || (strings.HasSuffix(s.src[:b], name) && b-len(name) >= since)
		}
		opens := func(b int) bool {
			return strings.HasSuffix(s.src[:b], "open(") && b-len("open(") >= since
		}
		open = open || opens(b)
		if strings.HasSuffix(s.src[:b], "Path(") {
			open = open || opens(s.back(b-len("Path(")))
		}
	}
	if wrote {
		return true
	}
	for _, e := range []int{end, end + 1} {
		if e != end && !s.in(end, `"'`) {
			break
		}
		k := s.blank[e]
		if s.in(k, ")") {
			k++
		}
		if own >= since && (s.word(k, ".write_text(", ".write_bytes(") > 0 || s.word(k, ".open(") > 0 && s.writeMode(k+len(".open("))) {
			return true
		}
		k = s.blank[k]
		if open && s.in(k, ",") && s.writeMode(k+1) {
			return true
		}
	}
	return false
}

// writeMode says whether a mode for writing stands at k: 'w', 'a', 'x' or a '+', behind any r, b or t.
func (s *shcmdSnapRawScan) writeMode(k int) bool {
	k = s.blank[k]
	if n := s.word(k, "mode"); n > 0 {
		k = s.blank[k+n]
		if !s.in(k, "=") {
			return false
		}
		k = s.blank[k+1]
	}
	if !s.in(k, `"'`) {
		return false
	}
	for k++; s.in(k, "rbt"); k++ {
		s.steps++
	}
	return s.in(k, "wax+")
}

// shcmdSanctioned says whether the whole command is one call of the snapshot's own writer, or of the
// archive's rotator, whose arguments run nothing: then a word of an argument that reads as a write is text.
func shcmdSanctioned(command string, cmd FrameShellCmd, segs []FrameShellSeg, unread bool) bool {
	if unread || cmd.Open || len(cmd.Heredocs) > 0 || len(segs) != 1 || len(segs[0].Redirs) > 0 {
		return false
	}
	for _, w := range segs[0].Wrap { // behind any program but a shell, the call is that program's
		if w != "bash" && w != "sh" {
			return false
		}
	}
	if strings.IndexByte(command, '\r') >= 0 {
		return false
	}
	ours := false
	for _, verb := range []string{record.SnapshotUpdateVerb, record.SnapshotRotateVerb} {
		if _, ok := shcmdVerb(segs[0], verb); ok {
			ours = true
		}
	}
	for _, old := range []string{shcmdOldSnapUpdate, shcmdOldSnapRotate} {
		if _, ok := shcmdOld(segs[0], old); ok && strings.Contains(segs[0].Words[0].Text, "/") {
			ours = true
		}
	}
	for _, a := range segs[0].Assign {
		if a.Name == "BASH_ENV" || a.Name == "ENV" {
			return false // it names a file the shell runs first
		}
	}
	return ours && shcmdInert(command)
}

// shcmdInert says whether a command is assignments, one program and arguments written so plainly that no
// reading of their quotes can make them run anything: single-quoted strings, double-quoted ones with no
// backslash, backtick or `$(`, and plain characters. A program word in quotes is quoted as a whole.
func shcmdInert(c string) bool {
	const special = " \t\n;&|()<>{}\"'`$\\"
	n := len(c)
	blanks := func(i int) int {
		for i < n && base.IsBlank(c[i]) {
			i++
		}
		return i
	}
	run := func(i int) int {
		for i < n && strings.IndexByte(special, c[i]) < 0 {
			i++
		}
		return i
	}
	ended := func(i int) bool { return i == n || base.IsBlank(c[i]) }
	i := blanks(0)
	for {
		k := i
		for k < n && shcmdIdent(c[k]) {
			k++
		}
		if k == i || base.IsDigitC(c[i]) || k == n || c[k] != '=' {
			break
		}
		e := run(k + 1)
		if e == n || !base.IsBlank(c[e]) {
			return false
		}
		i = blanks(e)
	}
	for _, shell := range []string{"bash", "sh"} {
		if strings.HasPrefix(c[i:], shell) && i+len(shell) < n && base.IsBlank(c[i+len(shell)]) {
			i = blanks(i + len(shell))
			break
		}
	}
	if i < n && (c[i] == '"' || c[i] == '\'') {
		e := run(i + 1)
		if e == n || c[e] != c[i] {
			return false
		}
		i = e + 1
	} else {
		i = run(i)
	}
	if !ended(i) {
		return false
	}
	for i < n {
		switch b := c[i]; {
		case b == '\'':
			for i++; i < n && c[i] != '\''; i++ {
				if c[i] == '\n' {
					return false
				}
			}
			if i == n {
				return false
			}
		case b == '"':
			for i++; i < n && c[i] != '"'; i++ {
				if c[i] == '\n' || c[i] == '`' || c[i] == '\\' || (c[i] == '$' && i+1 < n && c[i+1] == '(') {
					return false
				}
			}
			if i == n {
				return false
			}
		case b == '$':
			if i+1 < n && (c[i+1] == '(' || c[i+1] == '\'') {
				return false
			}
		case base.IsBlank(b):
		case strings.IndexByte(special, b) >= 0:
			return false
		}
		i++
	}
	return true
}
