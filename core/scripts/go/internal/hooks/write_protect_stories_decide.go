package hooks

import (
	"slices"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

// The second look at a batch's command: a path that the command writes, read from the directory the command is in by then
// and with its quotes, brace lists and variables read. A story counts however its path is spelled, any other protected
// file when the command names it. writeProtectScan finds a path only as
// it stands in the text.

const (
	writeProtectUnknown   = "\x02" // what a command's output, or a variable that the command never sets, stands for
	writeProtectAnyName   = "\x03" // a member of a list that is not read to its end: a name, and no directory of its own
	writeProtectSomewhere = "$DIR" // the directory that a path begins in when that is not known
	writeProtectLongest   = 1024   // the bytes of a word, or a directory, that can be a path
	writeProtectDirs      = 64     // the directories a command may be in at one place that are kept
	writeProtectWays      = 64     // the readings of one word that are kept; past them a brace list is any name
	writeProtectUsual     = 128    // the bytes of a path up to which it counts as one, a longer one as more
	writeProtectJudged    = 50000  // the paths judged for one command; with more it counts as not read
	writeProtectHanded    = 64     // what a text that a shell runs counts as, in paths judged
	writeProtectDeep      = 3      // how many quoted texts are read inside one another
)

// writeProtectInDir are the programs whose -C names the directory that they work in.
var writeProtectInDir = []string{"git", "make", "gmake", "tar", "gtar", "bsdtar"}

// writeProtectWalk follows one command through the directories it goes to.
type writeProtectWalk struct {
	set  record.ProtectedSet
	vars map[string][]string
	hits []string
	// unread says that a part of the text was left out, or more was in it than is judged.
	unread bool
	judged int
	named  int // the paths judged for a name alone; past the bound no more are, and the text still counts as read
}

// writeProtectFrame is one shell of the command: what it does to its directory ends with it.
type writeProtectFrame struct {
	level     int
	dirs, was []string
	pushed    [][]string // what popd goes back to, the last one last
	inner     bool       // a `-c` text inside this one was read, and where it ends is not known
	tested    bool       // the chain being read has a test in it, so what follows its `&&` may not run
	owed      []string   // the directories left behind such a test, for when the chain ends
}

// writeProtectStories are the stories that a command's text reaches from the project root, and the other protected files
// that it names. unread says that a part of
// the text could not be read.
func writeProtectStories(set record.ProtectedSet, text string) (hits []string, unread bool) {
	w := &writeProtectWalk{set: set, vars: map[string][]string{}}
	for _, t := range writeProtectNul(text) {
		w.text(t, []string{""}, 0, true)
	}
	return w.hits, w.unread
}

// writeProtectAppend finds the name of a variable that a text adds to.
var writeProtectAppend = regexp.MustCompile(`([A-Za-z_][A-Za-z0-9_]*)\+=`)

// writeProtectShells are the shells that run what they are given as a heredoc.
var writeProtectShells = []string{"bash", "dash", "ksh", "sh", "zsh"}

// writeProtectReads says whether a command is a shell that runs its input: with a script or `-c` it runs that, but for `-s`.
func writeProtectReads(s FrameShellSeg) bool {
	at := -1
	for i, one := range s.Wrap {
		if slices.Contains(writeProtectShells, one) {
			at = i
		}
	}
	var args []string
	if at >= 0 {
		args = slices.Clone(s.Wrap[at+1:])
	}
	for i, word := range s.Words {
		if i > 0 || at >= 0 {
			args = append(args, word.Text)
		}
	}
	if at < 0 && !slices.Contains(writeProtectShells, s.Prog()) {
		return false
	}
	for i := 0; i < len(args); i++ {
		switch arg := args[i]; {
		case arg == "--rcfile" || arg == "--init-file":
			i++ // its value
		case strings.HasPrefix(arg, "--") || arg == "-":
		case !strings.HasPrefix(arg, "-") && !strings.HasPrefix(arg, "+") || strings.Contains(arg, "c"):
			return false
		case strings.Contains(arg, "s"):
			return true
		case strings.ContainsAny(arg, "oO"):
			i++
		}
	}
	return true
}

// writeProtectPiped is the command that reads what command i prints, or what the group prints that i ends; -1 is none.
func writeProtectPiped(segs []FrameShellSeg, i int) int {
	for j := i + 1; j < len(segs); j++ {
		if segs[j].Depth <= segs[i].Depth {
			if pipe := []string{"|", "|&"}; slices.Contains(pipe, segs[j].Before) || slices.Contains(pipe, segs[i].After) { // `| while read`
				return j
			}
			break
		}
	}
	return -1
}

// writeProtectFeeds says whether what command i prints goes to a shell that runs it.
func writeProtectFeeds(segs []FrameShellSeg, i int) bool {
	j := writeProtectPiped(segs, i)
	return j >= 0 && writeProtectReads(segs[j])
}

// writeProtectGrepCount finds the option by which grep prints a count.
var writeProtectGrepCount = regexp.MustCompile(`^(?:-[A-Za-z]*c[A-Za-z]*|--count)$`)

// writeProtectShows are the programs that only print or compare their words.
var writeProtectShows = []string{"[", "[[", "echo", "printf", "test"}

// writeProtectTakes are the programs that take names from their input for another command.
var writeProtectTakes = []string{"mapfile", "read", "readarray", "xargs"}

// writeProtectLists says whether command i is an `ls` that only shows the names a pattern finds: it reads none of the
// files, unless the names are handed on, by xargs, by read or in place of a `$( )` that is not just printed or compared.
func writeProtectLists(c FrameShellCmd, i int) bool {
	segs := c.Segs
	if len(segs[i].Words) == 0 || segs[i].Words[0].Text != "ls" {
		return false
	}
	for j, n := writeProtectPiped(segs, i), 0; j >= 0; j = writeProtectPiped(segs, j) {
		if n++; n > writeProtectWays {
			return false
		}
		switch prog := segs[j].Prog(); {
		case prog == "wc" || strings.HasSuffix(prog, "grep") && slices.ContainsFunc(segs[j].Words, func(w FrameShellWord) bool { return writeProtectGrepCount.MatchString(w.Text) }):
			return true
		case slices.Contains(writeProtectTakes, prog) || slices.Contains(segs[j].Wrap, "xargs"):
			return false
		}
	}
	depth, k := segs[i].Depth, i
	for k > 0 && (segs[k].Depth > depth || !slices.Contains([]string{"(", "$(", "`"}, segs[k].Before)) && segs[k-1].Depth >= depth {
		k--
	}
	if segs[k].Before != "$(" && segs[k].Before != "`" { // `< <(ls)` for a loop, or for a program that takes names
		return k == 0 || segs[k-1].Loops == 0 && !slices.Contains(writeProtectTakes, segs[k-1].Prog()) || !slices.ContainsFunc(segs[k-1].Redirs, func(r FrameShellRedir) bool {
			return strings.HasPrefix(r.Target.Text, "<(")
		})
	}
	if slices.ContainsFunc(c.Fors, func(f FrameShellFor) bool { return f.At == k }) {
		return false // the head of a `for`, whatever command stands before it
	}
	return k > 0 && slices.Contains(writeProtectShows, segs[k-1].Prog()) && !writeProtectFeeds(segs, k-1) &&
		slices.ContainsFunc(segs[k-1].Words, func(w FrameShellWord) bool { return strings.ContainsAny(w.Text, "$`") })
}

// writeProtectRun says of each heredoc whether a shell runs it, itself or behind a pipe. When they are not all told, none is.
func writeProtectRun(c FrameShellCmd) []bool {
	var runs []bool
	for i, s := range c.Segs {
		for _, r := range s.Redirs {
			if r.Op == "<<" || r.Op == "<<-" {
				runs = append(runs, writeProtectReads(s) || writeProtectFeeds(c.Segs, i))
			}
		}
	}
	if len(runs) != len(c.Heredocs) {
		return make([]bool, len(c.Heredocs))
	}
	return runs
}

// text reads one text from the directories it starts in. deep is how many quoted texts it lies in, and run says that a
// shell runs it: what another program gets as a word is not known to be a command.
func (w *writeProtectWalk) text(text string, dirs []string, deep int, run bool) {
	c := FrameShell(text)
	w.unread = w.unread || c.Unread
	adds := map[string]bool{}
	if strings.Contains(text, "+=") {
		for _, m := range writeProtectAppend.FindAllStringSubmatch(text, -1) {
			adds[m[1]] = true
		}
	}
	for name, values := range FrameShellVars(c) {
		// `name+=v`: the reader gives v alone, so each run of values that ends in v counts as one too.
		var runs []string
		for _, v := range values {
			w.value(name, v)
			if len(w.vars[name]) > writeProtectWays {
				continue // more than are read: no runs
			}
			for i := range runs {
				if runs[i] += v; len(runs[i]) > writeProtectLongest {
					runs[i] = ""
				}
				w.value(name, runs[i])
			}
			if adds[name] && len(runs) < writeProtectWays {
				runs = append(runs, v)
			}
		}
	}
	for _, f := range c.Fors {
		for _, v := range f.Words {
			w.value(f.Name, v.Text)
		}
	}
	for _, s := range c.Segs {
		w.given(s)
	}
	stack := []writeProtectFrame{{dirs: dirs, was: dirs}}
	seen, whole := dirs, c
	var docs [][]string // the directories in which the command of each heredoc stands
	for i, s := range c.Segs {
		level := 2 * s.Depth
		if s.InC {
			level++
		}
		// A `-c` text right inside another one stands at the same level and ends unseen: it stays in the frame.
		inner := s.Before == "-c" && i > 0 && c.Segs[i-1].InC && c.Segs[i-1].Depth == s.Depth
		opened := slices.Contains([]string{"(", "$(", "`", "-c"}, s.Before) && !inner
		for top := stack[len(stack)-1]; len(stack) > 1 && (top.level > level || top.level == level && opened); top = stack[len(stack)-1] {
			stack = stack[:len(stack)-1]
		}
		if top := &stack[len(stack)-1]; top.level < level {
			top.dirs, top.owed = w.also(top.dirs, top.owed), nil // what comes before a shell inside is not known here
			stack = append(stack, writeProtectFrame{level: level, dirs: top.dirs, was: top.was, pushed: top.pushed})
		}
		at := &stack[len(stack)-1]
		at.inner = at.inner || inner
		if s.Before != "&&" {
			at.dirs, at.owed, at.tested = w.also(at.dirs, at.owed), nil, false
		}
		for len(c.Fors) > 0 && c.Fors[0].At <= i {
			w.words(c.Fors[0].Words, at.dirs, deep, writeProtectAs{run, run, false})
			c.Fors = c.Fors[1:]
		}
		here := w.option(s, at.dirs)
		covers := run && !slices.Contains([]string{"[", "[[", "test"}, s.Prog()) &&
			(slices.ContainsFunc(s.Words, func(word FrameShellWord) bool { return strings.ContainsAny(word.Text, "*?[$`") }) ||
				slices.ContainsFunc(here, func(dir string) bool { return strings.ContainsAny(dir, "*?[") })) && !writeProtectLists(whole, i)
		given := run && slices.Contains([]string{"echo", "printf"}, s.Prog()) && writeProtectFeeds(c.Segs, i)
		w.words(s.Words, here, deep, writeProtectAs{run, covers, given})
		if run && s.Prog() == "eval" { // its words are one text
			var texts []string
			for _, word := range s.Words[1:] {
				texts = append(texts, word.Text)
			}
			w.handed(strings.Join(texts, " "), here, deep)
		}
		for _, a := range s.Assign {
			w.words([]FrameShellWord{a.Value}, here, deep, writeProtectAs{run, false, false})
		}
		for _, r := range s.Redirs {
			if r.Op == "<<" || r.Op == "<<-" {
				docs = append(docs, at.dirs)
			} else {
				w.words([]FrameShellWord{r.Target}, at.dirs, deep, writeProtectAs{run, run, run && r.Op == "<<<" && writeProtectReads(s)})
			}
		}
		if shcmdCommitIsMove(s) || s.Prog() == "popd" {
			w.move(s, at)
			if len(c.Heredocs) > 0 {
				seen = w.also(seen, at.dirs)
			}
		}
		at.tested = at.tested || slices.Contains([]string{"test", "[", "[["}, s.Prog())
	}
	runs := writeProtectRun(c)
	for i, body := range c.Heredocs {
		if deep < writeProtectDeep {
			w.text(body, seen, deep+1, false)
			if run && runs[i] {
				w.text(body, docs[i], deep+1, true)
			}
		}
	}
}

// value takes a value of a variable, or each word of an array. keep leaves out one too long for a path, and keeps one more
// than are read, which says that some are left out.
func (w *writeProtectWalk) value(name, v string) {
	if list, ok := strings.CutPrefix(v, "("); ok && strings.HasSuffix(list, ")") { // an array: each of its words
		for _, one := range base.FieldsAwk(list[:len(list)-1]) {
			w.keep(name, strings.Trim(one, "\"'"))
		}
		return
	}
	w.keep(name, v)
}

func (w *writeProtectWalk) keep(name, v string) {
	if len(v) > writeProtectLongest || slices.Contains(w.vars[name], v) {
		return
	}
	if len(w.vars[name]) >= writeProtectWays-2 { // the word that holds the variable is a reading too, and so is its default
		w.left(v)
	}
	if len(w.vars[name]) <= writeProtectWays {
		w.vars[name] = append(w.vars[name], v)
	}
}

// left takes a value, or a member of a list, that is not read because there are too many. It stands for one name, so one
// that is a whole path in the stories, or a directory of them, makes the text count as not read. One whose last step has
// a dot in it is a file.
func (w *writeProtectWalk) left(v string) {
	if w.unread {
		return
	}
	w.judged += 2 * (1 + len(v)/writeProtectUsual) // it is judged twice
	steps := record.PathSteps(v)
	file := len(steps) > 0 && strings.Contains(steps[len(steps)-1], ".")
	w.unread = w.judged > writeProtectJudged || w.set.Reaches(v, false) || !file && w.set.Reaches(v+"/x.md", false)
}

// given keeps the values that `${name:=value}`, printf -v, and a read of a text in the command, give their variables.
func (w *writeProtectWalk) given(s FrameShellSeg) {
	for _, word := range s.Words {
		if len(word.Text) > writeProtectLongest || !strings.Contains(word.Text, "${") {
			continue
		}
		for _, m := range writeProtectDefault.FindAllStringSubmatch(word.Text, -1) {
			if m[2] == "=" {
				w.value(m[1], m[3])
			}
		}
	}
	switch args := s.Words; {
	case s.Prog() == "printf" && len(args) > 3 && args[1].Text == "-v":
		for _, v := range args[3:] {
			w.value(args[2].Text, v.Text)
		}
	case s.Prog() == "read":
		for _, r := range s.Redirs {
			for _, name := range args[1:] {
				if r.Op == "<<<" {
					w.value(name.Text, "("+r.Target.Text+")")
				}
			}
		}
	}
}

// writeProtectTurn is the argument by which pushd and popd name a directory they hold.
var writeProtectTurn = regexp.MustCompile(`^[-+][0-9]+$`)

// move is a change of directory. One that may not have happened leaves the directory before it too: at once, or behind a
// test when the chain of the test ends.
func (w *writeProtectWalk) move(s FrameShellSeg, at *writeProtectFrame) {
	if s.After == "|" || s.After == "|&" || s.After == "&" {
		return // a process of its own, with nothing behind it in the same one
	}
	args := s.Words[1:]
	if s.Prog() != "cd" && len(args) > 0 && writeProtectTurn.MatchString(args[0].Text) {
		for _, dirs := range at.pushed { // `pushd +1`: one of those there are
			at.dirs = w.also(at.dirs, dirs)
		}
		return
	}
	for done := false; !done && len(args) > 0 && len(args[0].Text) > 1 && args[0].Text[0] == '-'; args = args[1:] {
		done = args[0].Text == "--"
	}
	from, to := at.dirs, at.was // `cd -`
	switch {
	case s.Prog() == "popd":
		if to = from; len(at.pushed) > 0 {
			to, at.pushed = at.pushed[len(at.pushed)-1], at.pushed[:len(at.pushed)-1]
		}
	case len(args) > 0 && args[0].Text != "-":
		to = w.join(at.dirs, args[0].Text)
	case len(args) == 0 && s.Prog() == "cd":
		to = []string{"~"}
	}
	if s.Prog() == "pushd" {
		if last := len(at.pushed) - 1; len(args) == 0 && last >= 0 { // the two on top change places
			to, at.pushed = at.pushed[last], at.pushed[:last]
		}
		if len(at.pushed) == writeProtectDirs {
			w.unread = true
			return
		}
		at.pushed = append(slices.Clone(at.pushed), from)
	}
	if s.Branches > 0 || at.inner || s.Before == "|" || s.Before == "||" || s.Bg {
		to = w.also(to, from)
	} else if at.tested {
		at.owed = w.also(at.owed, from)
	}
	at.dirs, at.was = to, from
}

// option adds the directories that a program is told to work in.
func (w *writeProtectWalk) option(s FrameShellSeg, dirs []string) []string {
	var words []string
	if slices.Contains(writeProtectInDir, s.Prog()) {
		for _, word := range s.Words[1:] {
			words = append(words, word.Text)
		}
	} else if slices.Contains(s.Wrap, "env") {
		words = s.Wrap
		if writeProtectCluster(words[len(words)-1]) && len(s.Words) > 0 {
			words = append(slices.Clone(words), s.Words[0].Text) // the reader takes the directory for the program
		}
	}
	in := dirs
	for i, word := range words {
		dir, ok := strings.CutPrefix(word, "-C")
		if writeProtectCluster(word) {
			dir, ok = "", true
		}
		if long, is := strings.CutPrefix(word, "--directory="); is {
			dir, ok = long, true
		} else if long, is := strings.CutPrefix(word, "--chdir="); is {
			dir, ok = long, true
		} else if ok && dir == "" || word == "--directory" || word == "--chdir" {
			ok = i+1 < len(words)
			if ok {
				dir = words[i+1]
			}
		}
		if ok && dir != "" {
			in = w.join(in, dir)
		}
	}
	return w.also(in, dirs)
}

// writeProtectCluster says whether a word is several one-letter options, the last of them C.
func writeProtectCluster(word string) bool {
	if len(word) < 3 || word[0] != '-' || word[len(word)-1] != 'C' {
		return false
	}
	for i := 1; i < len(word); i++ {
		if !base.IsAlphaC(word[i]) {
			return false
		}
	}
	return true
}

// join is every directory that a word can name from any of dirs. One too long to be a path is not gone to.
func (w *writeProtectWalk) join(dirs []string, word string) (out []string) {
	if w.unread {
		return dirs
	}
	for _, way := range w.ways(word) {
		for _, dir := range dirs {
			if w.judged++; w.judged > writeProtectJudged {
				w.unread = true
			}
			if w.unread {
				return dirs
			}
			to := writeProtectNamed(way)
			if dir != "" && !writeProtectFree(way) {
				to = dir + "/" + to
			}
			root := strings.HasPrefix(to, "/")
			if to = strings.Join(record.PathSteps(to), "/"); to == "" && root {
				to = "/"
			}
			if len(to) <= writeProtectLongest {
				out = w.also(out, []string{to})
			}
		}
	}
	if out == nil {
		return dirs
	}
	return out
}

// also adds what is not there yet. When as many are there as are kept, one near the stories takes the place of
// one that is not. With none to replace, the text counts as not read.
func (w *writeProtectWalk) also(dirs, more []string) []string {
	out := slices.Clone(dirs)
	for _, d := range more {
		switch {
		case slices.Contains(out, d):
		case len(out) == writeProtectDirs:
			if !w.set.Near(d) {
				continue
			}
			if i := slices.IndexFunc(out, func(kept string) bool { return !w.set.Near(kept) }); i >= 0 {
				out[i] = d
			} else {
				w.unread = true
			}
		default:
			out = append(out, d)
		}
	}
	return out
}

// writeProtectFree says whether a word names its file from wherever the command is: from the disk's root, from a home
// directory, or from a variable or an output that is not known and may hold such a place.
func writeProtectFree(word string) bool {
	return strings.HasPrefix(word, "/") || strings.HasPrefix(word, "~") || strings.HasPrefix(word, writeProtectUnknown+"/") || word == writeProtectUnknown
}

// writeProtectNamed is a reading as a path: what is not known is any name, and in front of a path a directory somewhere.
func writeProtectNamed(way string) string {
	if rest, ok := strings.CutPrefix(way, writeProtectUnknown); ok && (rest == "" || rest[0] == '/') {
		way = writeProtectSomewhere + rest
	}
	return strings.NewReplacer(writeProtectUnknown, "*", writeProtectAnyName, "*").Replace(way)
}

// writeProtectStar says whether the shell itself reads something in a word as it stands in the text, live, and whether it
// reads a pattern in the last step, last. A mark of a pattern, and a variable or an
// output that may hold one, count outside quotes.
func writeProtectStar(raw string) (live, last bool) {
	quote := byte(0)
	for i := 0; i < len(raw); i++ {
		switch c := raw[i]; {
		case c == '/':
			last = false
		case quote != 0:
			if c == quote {
				quote = 0
			} else if c == '\\' && quote == '"' {
				i++
			}
		case c == '\\':
			i++
		case c == '"' || c == '\'':
			quote = c
		case strings.IndexByte("*?[$`", c) >= 0:
			live, last = true, true
		}
	}
	return live, last
}

// handed reads a text that a shell runs, and each text that a variable in it stands for.
func (w *writeProtectWalk) handed(text string, dirs []string, deep int) {
	if w.judged += writeProtectHanded; deep >= writeProtectDeep || w.judged > writeProtectJudged {
		w.unread = w.unread || w.judged > writeProtectJudged
		return
	}
	w.text(text, dirs, deep+1, true)
	if strings.HasPrefix(text, "$") {
		for _, way := range w.ways(text) {
			if way != text && !strings.ContainsAny(way, writeProtectUnknown+writeProtectAnyName) && w.judged <= writeProtectJudged {
				w.judged += writeProtectHanded
				w.text(way, dirs, deep+1, true)
			}
		}
	}
}

// writeProtectAs says how the words of a command count.
type writeProtectAs struct {
	run    bool // a shell runs the command
	covers bool // a pattern counts for each protected file that it can find
	given  bool // a shell runs a text among the words too
}

// words judges every path in the words of a command.
func (w *writeProtectWalk) words(words []FrameShellWord, dirs []string, deep int, as writeProtectAs) {
	for _, word := range words {
		if word.Quoted && deep < writeProtectDeep && strings.ContainsAny(word.Text, " \t\n;") {
			w.text(word.Text, dirs, deep+1, false)
		}
		if as.given {
			w.handed(strings.ReplaceAll(word.Text, `\n`, "\n"), dirs, deep) // as printf writes it
		}
		if len(word.Text) > writeProtectLongest {
			continue
		}
		if w.judged > writeProtectJudged {
			return
		}
		live, spread := writeProtectStar(word.Raw)
		plain := writeProtectBraced.ReplaceAllLiteralString(word.Text, "")
		quoted := !live && strings.ContainsAny(plain, "*?[") // a pattern for the program, as in `find -name`
		spread = spread && as.run
		// The shell looks for files behind a pattern outside quotes, and has done so for the members of an array.
		live = live || plain != word.Text && strings.Contains(word.Text, "[")
		// A text with blanks, or in a heredoc, that no shell runs is as often a program or a message as a command.
		names := as.run && !(word.Quoted && strings.ContainsAny(word.Text, " \t\n"))
		for _, way := range w.ways(word.Text) {
			if !quoted {
				w.path(way, dirs, spread, names, names && as.covers && (live || !strings.ContainsAny(way, "*?[")) && !strings.HasPrefix(way, "-") && !strings.HasSuffix(way, "/"))
			}
			// A path behind an option's name, a revision or a mark, one of several in a program's text, and one of several in
			// a variable that stands without quotes.
			if parts := strings.FieldsFunc(way, func(r rune) bool {
				return strings.ContainsRune("=@:,;()'\"<>|&", r) || !word.Quoted && strings.ContainsRune(" \t\n", r)
			}); len(parts) > 1 || len(parts) == 1 && parts[0] != way {
				for _, part := range parts {
					if !quoted || !strings.ContainsAny(part, "*?[") {
						w.path(part, dirs, spread, names, names && as.covers && !strings.ContainsAny(part, "*?["))
					}
				}
			}
		}
	}
}

// path judges one path from each directory. names says that a protected file other than a story counts too, covers that one
// which a pattern in the word or in the directory can find does.
func (w *writeProtectWalk) path(word string, dirs []string, spread, names, covers bool) {
	if word == writeProtectUnknown {
		return // it may be any text
	}
	judged := &w.judged
	if !strings.HasSuffix(word, ".md") && !strings.ContainsAny(word, "*?["+writeProtectUnknown+writeProtectAnyName) {
		if !names || !strings.Contains(word, ".") || strings.HasSuffix(word, "/") { // a last slash: a directory, or an edit of `sed`
			return
		}
		judged = &w.named
	}
	free := writeProtectFree(word)
	covers = covers && !free && !strings.ContainsAny(word, writeProtectUnknown+writeProtectAnyName)
	spread = spread || strings.Contains(word[strings.LastIndex(word, "/")+1:], writeProtectAnyName)
	word = writeProtectNamed(word)
	for _, dir := range dirs {
		to := word
		if dir != "" && !free {
			to = dir + "/" + word
		}
		if covers && strings.ContainsAny(dir, "*?[") {
			*judged += strings.Count(dir, "/") // Covers reads it from each pattern
		}
		if *judged += 1 + len(to)/writeProtectUsual; *judged > writeProtectJudged {
			w.unread = w.unread || judged == &w.judged
			return
		}
		if w.set.Reaches(to, spread) || names && w.set.Names(to) || covers && w.set.Covers(dir, word) {
			if to = strings.Join(record.PathSteps(to), "/"); !slices.Contains(w.hits, to) {
				w.hits = append(w.hits, to)
			}
		}
		if free {
			return
		}
	}
}

// ways are the readings of a word: each value that the command gives a variable in it, and each member of a brace
// list. What is not known is writeProtectUnknown.
func (w *writeProtectWalk) ways(word string) (out []string) {
	if !strings.ContainsAny(word, "$`{") {
		return []string{word}
	}
	reads := []string{word}
	for i := 0; i < len(reads); i++ {
		if len(reads[i]) > writeProtectLongest {
			continue
		}
		if strings.Contains(reads[i], "${") && len(reads) < writeProtectWays {
			if plain := writeProtectDefault.ReplaceAllString(reads[i], "${3}"); !slices.Contains(reads, plain) {
				reads = append(reads, plain)
			}
		}
		n, mark := len(reads), writeProtectUnknown
		if n < writeProtectWays {
			reads = shcmdCommitFill(reads, reads[i], func(name string) []string { return w.vars[name] })
			if reads[len(reads)-1] == shcmdCommitLost {
				reads = reads[:len(reads)-1]
				n, mark = len(reads), writeProtectAnyName // values are left out
			}
		}
		if len(reads) == n {
			out = w.braces(out, writeProtectUnknowns(reads[i], mark))
		}
	}
	return out
}

// writeProtectBraced finds a variable in braces: the marks in it are no pattern.
var writeProtectBraced = regexp.MustCompile(`\$\{[^{}]*\}`)

// writeProtectDefault finds a variable that is given a text to stand for when it has no value.
var writeProtectDefault = regexp.MustCompile(`\$\{([A-Za-z0-9_@*]+):?([-=])((?:[^{}]|\$\{[^{}]*\})*)\}`)

// writeProtectUnknowns puts a mark for each variable and each output in a word.
func writeProtectUnknowns(word, mark string) string {
	var out strings.Builder
	for i := 0; i < len(word); {
		rest, n := word[i:], 0
		switch {
		case rest[0] == '`':
			if end := strings.IndexByte(rest[1:], '`'); end >= 0 {
				n = end + 2
			}
		case strings.HasPrefix(rest, "$("):
			n = writeProtectClose(rest[1:], '(', ')') + 1
		case strings.HasPrefix(rest, "${"):
			n = writeProtectClose(rest[1:], '{', '}') + 1
		case rest[0] == '$':
			for n = 1; n < len(rest) && (rest[n] == '_' || base.IsAlnumC(rest[n])); n++ {
			}
			if n == 1 && len(rest) > 1 && strings.IndexByte("?!#@*$-", rest[1]) >= 0 {
				n = 2
			}
		}
		if n > 1 {
			out.WriteString(mark)
			i += n
			continue
		}
		out.WriteByte(rest[0])
		i++
	}
	return out.String()
}

// writeProtectClose is how long the group is that a text begins with, 0 when nothing closes it.
func writeProtectClose(text string, open, shut byte) int {
	deep := 0
	for i := 0; i < len(text); i++ {
		switch text[i] {
		case open:
			deep++
		case shut:
			if deep--; deep == 0 {
				return i + 1
			}
		}
	}
	return 0
}

// braces adds the readings of a word's brace lists to out. A list from one member to another (`{1..5}`) is
// any one character, and every list once enough readings are kept any name.
func (w *writeProtectWalk) braces(out []string, word string) []string {
	from := 0
	for {
		at := strings.IndexByte(word[from:], '{')
		if at < 0 {
			return append(out, word)
		}
		at += from
		n := writeProtectClose(word[at:], '{', '}')
		if n == 0 {
			return append(out, word)
		}
		head, tail := word[:at], word[at+n:]
		members := writeProtectMembers(word[at+1 : at+n-1])
		switch {
		case len(members) > 1 && len(out)+len(members) <= writeProtectWays:
			for _, m := range members {
				out = w.braces(out, head+m+tail)
			}
			return out
		case len(members) > 1:
			for _, m := range members {
				w.left(head + m + tail)
			}
			word, from = head+writeProtectAnyName+tail, at+1
		case strings.Contains(members[0], ".."):
			word, from = head+"?"+tail, at+1
		default:
			from = at + 1 // text: a list has more members than one
		}
	}
}

// writeProtectMembers cuts the inside of a brace list at its own commas.
func writeProtectMembers(list string) (out []string) {
	deep, from := 0, 0
	for i := 0; i < len(list); i++ {
		switch list[i] {
		case '{':
			deep++
		case '}':
			deep--
		case ',':
			if deep == 0 {
				out, from = append(out, list[from:i]), i+1
			}
		}
	}
	return append(out, list[from:])
}
