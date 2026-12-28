package update

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/state"
)

// oldNamesUsage is what `replaced` takes.
const oldNamesUsage = "[<root>] [--all] [--dist <repository>] [--theirs <commit>]"

// oldNamesArgs is a call of `replaced`, read.
type oldNamesArgs struct {
	Root, Dist, Theirs string
	All                bool
}

// oldNamesParse reads the arguments; ok is false for any other call than oldNamesUsage says.
func oldNamesParse(args []string) (a oldNamesArgs, ok bool) {
	for i := 0; i < len(args); i++ {
		to := &a.Root
		switch w := args[i]; {
		case w == "--all" && !a.All:
			a.All = true
			continue
		case w == "--dist" || w == "--theirs":
			if w == "--dist" {
				to = &a.Dist
			} else {
				to = &a.Theirs
			}
			i++
			if i == len(args) {
				return a, false
			}
		case strings.HasPrefix(w, "-"):
			return a, false
		}
		if *to != "" || args[i] == "" || strings.HasPrefix(args[i], "-") {
			return a, false
		}
		*to = args[i]
	}
	return a, true
}

// oldNamesOurs marks in ours where a project holds the files of a release: what lies under core/, at its installed
// path. Everything else in the distribution is its own and is never installed under its name.
func oldNamesOurs(ours map[string]bool, files []DistFile) {
	for _, f := range files {
		if !strings.HasPrefix(f.Path, "core/") {
			continue
		}
		if at, ok := base.MapToInstalled(f.Path); ok {
			ours[at] = true
		}
	}
}

// oldNamesTests is where a project's tests lie.
const oldNamesTests = "tests/fixtures/"

// oldNamesList is every old name there is to find: each file with a row, and each old test ever installed.
func oldNamesList(rows []base.Replacement, tests []string) []string {
	var olds []string
	seen := map[string]bool{}
	for _, r := range rows {
		if !seen[r.Old] {
			seen[r.Old] = true
			olds = append(olds, r.Old)
		}
	}
	for _, t := range tests {
		olds = append(olds, "core/fixtures/"+t+"/")
	}
	return olds
}

// oldNamesOwnFiles are the project's own files, and the places where a file of ours lies or lay.
type oldNamesOwnFiles struct{ files, lay map[string]bool }

// oldNamesOwn takes the files that are there and not ours, and the old files.
func oldNamesOwn(files []string, olds []string) oldNamesOwnFiles {
	own := oldNamesOwnFiles{map[string]bool{}, map[string]bool{}}
	for _, f := range files {
		own.files[f] = true
	}
	for _, o := range olds {
		if at, ok := base.MapToInstalled(o); ok && strings.HasPrefix(o, "core/") { // the rest was never installed
			own.lay[at] = true
			delete(own.files, at) // an old file of ours that the project kept
		}
	}
	return own
}

// names says whether a name written in one of the project's files is that of a file of its own: from the project's root,
// from the directory of the file that names it, or as the end of a longer path, of which a file name alone does not count. A
// path that ends in a place of ours is ours, whatever file of the project's own has the end of it as its path.
func (own oldNamesOwnFiles) names(in, name string) bool {
	for at := range own.lay { // what stands before it can be a letter, as in \n of a JSON text
		if strings.HasSuffix(name, at) {
			return false
		}
	}
	if own.files[strings.TrimPrefix(name, "./")] || own.files[path.Join(path.Dir(in), name)] {
		return true
	}
	for rest := name; ; {
		dir, after, _ := strings.Cut(rest, "/")
		if dir == "core" || !strings.Contains(after, "/") {
			return false // core/ is where the distribution holds what we install
		}
		if own.files[after] {
			return true
		}
		rest = after
	}
}

// oldNamesHit is one line of a project's file that names an old file.
type oldNamesHit struct {
	Path string
	base.OldHit
}

// oldNamesMay is a word of a project's file that may mean something old, and in a form that leaves it to a person.
type oldNamesMay struct {
	Path string
	Line int
	Text string
}

var (
	oldNamesRun    = regexp.MustCompile(`[A-Za-z0-9._/-]+`) // a name or a path as it can stand inside a word
	oldNamesRaw    = regexp.MustCompile(`(^|[^A-Za-z0-9])[rRfFbBuU]{1,2}["']`)
	oldNamesEsc    = regexp.MustCompile(`\\[nrtb]`)                         // a line end, a tab or a word's edge, as JSON or a pattern writes it
	oldNamesEither = regexp.MustCompile(`\{([^{}]*,[^{}]*)\}`)              // {a,b}
	oldNamesSet    = regexp.MustCompile(`\[([a-z0-9])[^\[\]]*\]([a-z0-9])`) // [v]alidate and [vV]alidate
	// oldNamesAny is what can stand for any text in a name: a variable, a command's output, a placeholder, a list in braces, a set.
	oldNamesAny = regexp.MustCompile(`\$\{\{[^}]*(\}\}|$)|\$\{[^}]*(\}|$)|\$\([^)]*(\)|$)|\$[A-Za-z_][A-Za-z0-9_]*|\$[0-9@*#?!$-]|<[^>]*>|\{[^{}]*\}|\[(\[[^\]]*\]|[^\[\]])*\]`)
)

// oldNamesLoose is what of the oldSigns `replaced` shows. The project's files are many, so a sign is passed over for one of
// these reasons and no other: it is on a line listed already; it is of a kind that Text says is not looked for (a flag or a
// mode, a folder, an old test, a plain word, a placeholder); what it names is a file of the project's own or one still shipped;
// the old name is a directory's here, only a part of a longer name, or a library file's with no ai_dlc before it; or it is a
// pattern that fits no old name from the beginning of a word on, or has fewer than three letters of its own.
type oldNamesLoose struct {
	signs *oldSigns
	stems []string        // the old names, as oldNamesStem has them; without the library's files, which are oldSignLibrary
	still map[string]bool // the names of those files we ship in which a bare old name means a file still there, such as a step
	own   oldNamesOwnFiles
	ours  map[string]bool
	dirs  map[string]bool // the names of the directories here, folded
}

func oldNamesLooseOf(rows []base.Replacement, tests []string, own oldNamesOwnFiles, ours map[string]bool) oldNamesLoose {
	l := oldNamesLoose{oldSignsOf(rows, tests), nil, map[string]bool{}, own, ours, map[string]bool{}}
	for _, files := range []map[string]bool{own.files, ours} {
		for f := range files {
			for _, d := range strings.Split(path.Dir(f), "/") {
				l.dirs[strings.ReplaceAll(base.LowerASCII(d), "_", "-")] = true
			}
		}
	}
	for _, o := range oldNamesList(rows, nil) {
		if !strings.Contains(o, "ai_dlc/") {
			l.stems = append(l.stems, oldNamesStem(o))
		}
	}
	for at := range ours {
		if strings.HasPrefix(at, ".claude/") && !own.lay[at] {
			l.still[oldNamesStem(at)] = true
		}
	}
	return l
}

// oldNamesStem is a path's file name in small letters, with dashes for underscores and no extension.
func oldNamesStem(name string) string {
	name = strings.ReplaceAll(base.LowerASCII(path.Base(name)), "_", "-")
	return strings.Trim(strings.TrimSuffix(name, path.Ext(name)), "-.")
}

// oldNamesReadings is a text as it is and, when it has a backslash, its lines with one read in two more ways: \n, \r, \t and
// \b as blanks, each backslash as the slash of a path, and a letter glued to a quote, as in r"name", as a blank.
func oldNamesReadings(text string) []string {
	odd := func(l string) bool {
		return strings.Contains(l, "\\") || strings.ContainsAny(l, `"'`) && oldNamesRaw.MatchString(l)
	}
	if !odd(text) {
		return []string{text}
	}
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		if !odd(l) {
			lines[i] = ""
		}
	}
	some := strings.Join(lines, "\n")
	return []string{text, oldNamesRaw.ReplaceAllString(oldNamesEsc.ReplaceAllString(some, "  "), "$1 "), strings.ReplaceAll(some, "\\", "/")}
}

// mays is what of a file's signs is left for a person.
func (l oldNamesLoose) mays(in, text string, hits []base.OldHit) (may []oldNamesMay) {
	listed := map[int]bool{}
	for _, h := range hits {
		listed[h.Line] = true
	}
	shown := map[int]bool{}
	for i, read := range oldNamesReadings(text) {
		for _, s := range l.signs.find(read) {
			if !listed[s.Line] && (i == 0 || !shown[s.Line]) && l.could(in, s) {
				may = append(may, oldNamesMay{in, s.Line, s.Text})
			}
		}
		for _, m := range may {
			shown[m.Line] = true
		}
	}
	slices.SortStableFunc(may, func(a, b oldNamesMay) int { return a.Line - b.Line })
	return may
}

// could says whether a sign is shown.
func (l oldNamesLoose) could(in string, s oldSign) bool {
	switch s.Kind {
	case oldSignName, oldSignStem, oldSignLibrary, oldSignPattern:
	default:
		return false
	}
	if oldSignLibName.MatchString(strings.ReplaceAll(s.Text, "\\", "")) {
		return true
	}
	word := oldNamesRun.ReplaceAllStringFunc(s.Text, func(name string) string {
		if at := strings.TrimRight(strings.Trim(name, "_"), "._"); l.own.names(in, at) || l.kept(at) || l.own.names(in, name) || l.kept(name) {
			return " "
		}
		return name
	})
	word = strings.ReplaceAll(word, "`/`", "` `") // two names, each in code
	word = oldNamesSet.ReplaceAllString(base.LowerASCII(word), "$1$2")
	folded := oldSignFold.Replace(word)
	for _, at := range oldSignRun.FindAllStringIndex(folded, -1) {
		run, rest := strings.Trim(folded[at[0]:at[1]], "-"), folded[at[1]:]
		if strings.HasPrefix(rest, "/") && l.dirs[run] || strings.HasPrefix(rest, ".go") {
			continue
		}
		if l.still[run] && !oldSignScript.MatchString(rest) && !l.signs.in(folded, false) {
			continue
		}
		if slices.Contains(l.stems, run) {
			return true
		}
	}
	return s.Kind == oldSignPattern && l.signs.in(oldSignFold.Replace(base.LowerASCII(word)), false) || l.fits(word)
}

// fits says whether the last name in a path with a pattern in it fits an old name: the letters it has of its own come in that
// order in the old name, from its beginning when the pattern does not begin with something that stands for any text.
func (l oldNamesLoose) fits(word string) bool {
	word = strings.NewReplacer("\\", "", "\"", " ", "'", " ", "`", " ").Replace(base.LowerASCII(word))
	words := []string{word}
	for i := 0; i < len(words); i++ {
		if at := oldNamesEither.FindStringSubmatchIndex(words[i]); at != nil && len(words) < 200 {
			for _, one := range strings.Split(words[i][at[2]:at[3]], ",") {
				words = append(words, words[i][:at[0]]+one+words[i][at[1]:])
			}
			words[i] = ""
		}
	}
	parts := strings.Split(oldNamesAny.ReplaceAllString(strings.Join(words, " "), "*"), "*") // the fold drops a star
	for i := range parts {
		parts[i] = oldSignFold.Replace(parts[i])
	}
	word = strings.Join(parts, "*")
	for _, name := range strings.FieldsFunc(word, func(r rune) bool { return strings.ContainsRune("=:;,|() ", r) }) {
		name = strings.TrimRight(name[strings.LastIndexByte(name, '/')+1:], "._?") // the end of a sentence
		if !strings.ContainsAny(name, "*?+\u2026") && !strings.Contains(name, "..") && !strings.HasSuffix(name, "-") {
			continue
		}
		name = strings.TrimRight(name, "*+")
		if ext := path.Ext(name); oldSignScript.MatchString(ext) {
			name = strings.TrimSuffix(name, ext)
		}
		own := strings.FieldsFunc(name, func(r rune) bool { return !base.IsAlnumC(byte(r)) || r > 127 })
		if len(strings.Join(own, "")) < 3 {
			continue
		}
		open := !base.IsAlnumC(name[0])
		if slices.ContainsFunc(l.stems, func(old string) bool {
			for i, part := range own {
				at := strings.Index("-"+old, "-"+part) // where a word of the old name begins
				if at < 0 || i == 0 && !open && at > 0 {
					return false
				}
				old = old[at+len(part):]
			}
			return true
		}) {
			return true
		}
	}
	return false
}

// kept says whether a path is that of a file which the releases read hold and never lost.
func (l oldNamesLoose) kept(name string) bool {
	for rest, more := name, true; more; _, rest, more = strings.Cut(rest, "/") {
		if l.ours[rest] && !l.own.lay[rest] {
			return true
		}
	}
	return false
}

// oldNamesReport is what `replaced` found.
type oldNamesReport struct {
	Hits      []oldNamesHit
	May       []oldNamesMay            // what a person has to look at
	Counted   map[string]oldNamesCount // places that are not in Hits, by the kind of file
	Skimmed   int                      // how many files of those kinds were read for sure names only
	Leftovers []string                 // directories of old tests that are still there, with nothing in them but what we shipped
	Look      []oldNamesDir            // directories under an old test's name that hold something else
	NotJudged []string                 // what is no text to read, each with its reason
	Read      int                      // how many files were read
}

// oldNamesDir is a directory of the project under the name of an old test, with what in it is not a file we shipped there.
type oldNamesDir struct {
	Path  string
	Other []string
}

// oldNamesShown is how many of those files are named.
const oldNamesShown = 5

// oldNamesShipped reads what `git diff-tree --raw -z` wrote: by path in the distribution, the blobs that were ever there.
func oldNamesShipped(raw string) (map[string]map[string]bool, error) {
	shipped := map[string]map[string]bool{}
	for words := strings.Split(raw, "\x00"); len(words) > 1; words = words[2:] {
		row := strings.Split(words[0], " ")
		if len(row) != 5 || !strings.HasPrefix(row[0], ":") || words[1] == "" {
			return nil, fmt.Errorf("git listed a change in a form this program does not know")
		}
		if at := words[1]; strings.HasPrefix(row[1], "100") {
			if shipped[at] == nil {
				shipped[at] = map[string]bool{}
			}
			shipped[at][row[3]] = true
		}
	}
	return shipped, nil
}

// oldNamesNot says what a reader has to search for without this program.
const oldNamesNot = `
Not looked for, so that nothing above tells of it:
- a script that is meant without its name, and an old option or mode with no name beside it
- an old test's bare name, an old name that is one plain word, such as retro, and an old name without its extension that a file we still ship has too, such as sprint-review
- an old folder with no file named, such as reconcile/
- a file of the old Python library that is named without ai_dlc
- a name with a placeholder, such as validate-<name>, or put together in another way, such as validate-%s
- a pattern with fewer than three letters of a name, with no extension outside code, open at both ends, or that begins inside a word of a name, such as *idate-*.sh`

// oldNamesCount is how much of one kind of file was counted and not listed.
type oldNamesCount struct{ Places, Files int }

// The kinds of file whose places are counted: written by the pipeline or rendered, and mostly of work that is done. In the documents
// still in use an update asks about the commands of derivation blocks; any other place in them is seen with --all alone.
const (
	oldNamesRecords  = "the pipeline's own records under _bmad-output/"
	oldNamesRendered = "agent definitions, which `" + applyDeriveProgram + " sync agents` renders"
)

// oldNamesKind is the kind a file is counted under, "" when its places are listed. Of the pipeline's output three files are
// listed: the snapshot, which sessions go on reading, and two whose lines are run as commands, the ledger with its receipts and
// the carry-over backlog with its Falsifier lines.
func oldNamesKind(path, text string) string {
	switch {
	case path == "_bmad-output/pipeline-snapshot.md", path == LedgerFile, path == "_bmad-output/"+record.CloseBacklogName:
		return ""
	case strings.HasPrefix(path, "_bmad-output/"):
		return oldNamesRecords
	case strings.HasPrefix(path, ".claude/agents/") && strings.Contains(text, "\n"+state.SyncAgentsPrefix):
		return oldNamesRendered
	}
	return ""
}

// Outcome is the one word a caller keys on: "found" when there is something to change.
func (r oldNamesReport) Outcome() string {
	if len(r.Hits)+len(r.Leftovers)+len(r.Look)+len(r.May) > 0 {
		return "found"
	}
	return "none"
}

// Text is the answer: the outcome alone on the first line, each file with the lines that name an old file, then once for
// each old file what took its place.
func (r oldNamesReport) Text(rows []base.Replacement) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n", r.Outcome())
	var named []string
	files := 0
	seen := map[string]bool{}
	for i := 0; i < len(r.Hits); {
		path, at, olds := r.Hits[i].Path, map[string][]string{}, []string(nil)
		for ; i < len(r.Hits) && r.Hits[i].Path == path; i++ {
			h := r.Hits[i]
			if at[h.Old] == nil {
				olds = append(olds, h.Old)
			}
			at[h.Old] = append(at[h.Old], strconv.Itoa(h.Line))
			if !seen[h.Old] {
				seen[h.Old] = true
				named = append(named, h.Old)
			}
		}
		files++
		for j, old := range olds {
			olds[j] = old + " at " + strings.Join(at[old], ", ")
		}
		fmt.Fprintf(&b, "%s: %s\n", base.ShownName(path), strings.Join(olds, "; "))
	}
	if len(named) > 0 {
		b.WriteString("\nWhat took the place of each:\n")
	}
	for _, old := range named {
		if strings.HasPrefix(old, "core/fixtures/") {
			fmt.Fprintf(&b, "%s: an old test of AI/DLC, deleted: nothing runs in its place\n", old)
			continue
		}
		for _, row := range rows {
			if row.Old != old {
				continue
			}
			use := ""
			if row.Form != "" {
				use = " " + row.Form
			}
			if row.Verb != "" {
				fmt.Fprintf(&b, "%s%s: run scripts/ai-dlc/go/%s\n", old, use, row.Verb)
			} else {
				fmt.Fprintf(&b, "%s%s: %s\n", old, use, row.Note)
			}
		}
	}
	if len(r.May) > 0 {
		b.WriteString("\nWords that may mean an old file, in a form that this program cannot be sure of; look at each:\n")
	}
	for i := 0; i < len(r.May); {
		path, at, words := r.May[i].Path, map[string][]string{}, []string(nil)
		for ; i < len(r.May) && r.May[i].Path == path; i++ {
			m := r.May[i]
			if at[m.Text] == nil {
				words = append(words, m.Text)
			}
			at[m.Text] = append(at[m.Text], strconv.Itoa(m.Line))
		}
		for j, w := range words {
			words[j] = base.ShownName(w) + " at " + strings.Join(at[w], ", ")
		}
		fmt.Fprintf(&b, "%s: %s\n", base.ShownName(path), strings.Join(words, "; "))
	}
	if len(r.Leftovers) > 0 {
		b.WriteString("\nOld tests of AI/DLC that are still here, each file on disk as we shipped it (an edit that is only staged is not seen); delete each directory:\n")
	}
	for _, d := range r.Leftovers {
		fmt.Fprintf(&b, "%s\n", base.ShownName(d))
	}
	if len(r.Look) > 0 {
		b.WriteString("\nDirectories under the name of an old test of AI/DLC, with something that we did not ship. Look at each. A file that git does not hold is lost when you delete it. The project's test run passes over a directory of such a name: a test of your own needs another one.\n")
	}
	for _, d := range r.Look {
		names := make([]string, 0, oldNamesShown)
		for i := 0; i < len(d.Other) && i < oldNamesShown; i++ {
			names = append(names, base.ShownName(d.Other[i]))
		}
		more := ""
		if n := len(d.Other) - oldNamesShown; n > 0 {
			more = fmt.Sprintf(" and %d more", n)
		}
		fmt.Fprintf(&b, "%s: %s%s\n", base.ShownName(d.Path), strings.Join(names, ", "), more)
	}
	if len(r.NotJudged) > 0 {
		b.WriteString("\nNot judged:\n")
	}
	for _, n := range r.NotJudged {
		fmt.Fprintf(&b, "%s\n", n)
	}
	b.WriteString("\n")
	for _, kind := range []string{oldNamesRecords, oldNamesRendered} {
		if c := r.Counted[kind]; c.Places > 0 {
			fmt.Fprintf(&b, "not listed: %d places in %d files, %s; --all lists them\n", c.Places, c.Files, kind)
		}
	}
	b.WriteString(oldNamesNot + "\n")
	if r.Skimmed > 0 {
		fmt.Fprintf(&b, "%d files of the pipeline's records and of rendered agent definitions were not searched for words that may mean an old file; --all does\n", r.Skimmed)
	}
	fmt.Fprintf(&b, "%d of the project's own files read, %d places in %d files listed, %d words to look at, %d old tests left, %d directories to look at\n", r.Read, len(r.Hits), files, len(r.May), len(r.Leftovers), len(r.Look))
	return b.String()
}
