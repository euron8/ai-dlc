package update

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// typedProgram is the program's place in a project, written out: a printed command with another path finds nothing there.
const typedProgram = "scripts/ai-dlc/go/ai-dlc-update"

// typedOther is the place of the second program. A command of it is wanted with "ai-dlc" as its first word.
const typedOther = "scripts/ai-dlc/go/ai-dlc"

var typedStart = regexp.MustCompile("[^\\s`(]*(?:ai-dlc-update|/ai-dlc) [a-z]") // a command of either program, whatever its path

// typedSpan is the command of the program that starts at a place in text: all that stands between its backquotes, or the rest of the
// line where it stands alone or behind NEXT. fault says why no reader can tell where it ends.
func typedSpan(text string, at int) (line, fault string) {
	if at > 0 && text[at-1] == '`' {
		quoted := false
		for i := at; i < len(text); i++ {
			switch {
			case text[i] == '\'':
				quoted = !quoted
			case text[i] == '`' && !quoted:
				return text[at:i], ""
			case text[i] == '\\' && !quoted:
				i++
			}
		}
		return text[at:], "its backquote is not closed"
	}
	before := text[strings.LastIndexByte(text[:at], '\n')+1 : at]
	if strings.TrimSpace(strings.TrimPrefix(before, "NEXT ")) != "" {
		return text[at:], "it is not set off by backquotes"
	}
	line, _, _ = strings.Cut(text[at:], "\n")
	return line, ""
}

// typedOne says why a line is more than one command with its words, "" when it is not.
func typedOne(line string) string {
	quoted := false
	for i := 0; i < len(line); i++ {
		switch c := line[i]; {
		case c == '\'':
			quoted = !quoted
		case quoted:
		case c == '\\' && i+1 < len(line) && line[i+1] == '\'':
			i++
		case strings.IndexByte(";&|<>()$`\\\"*?[]{}~#!\n", c) >= 0:
			return "a shell takes more from it than words: " + line[i:]
		}
	}
	if quoted {
		return "a quote is open at its end"
	}
	return ""
}

// typedProject is a scratch project in which printed lines are typed.
type typedProject struct {
	t *testing.T
	w base.World
}

// What a line may change in a project, beside the paths of files: "index:" and the path of an entry of the index.
const (
	typedAll     = "everything by " // and the one line that may
	typedStashed = "a new stash entry"
	typedHead    = "HEAD"
	typedRemote  = "the remote's branch" // and what git notes of it here
)

// typedBare stands before a verb that a text names without its words, because the program does not know them there.
const typedBare = "only the verb"

const typedBy = "by, it's/"

// typedBystanders lays files of the user's own, for the project's next commit.
func typedBystanders(t testing.TB, root string) {
	t.Helper()
	for _, f := range []string{"edited", "staged", "mode"} {
		put(t, root, typedBy+f, "before\n")
	}
}

func (p typedProject) holdsFile(rel string) bool {
	_, err := os.Lstat(filepath.Join(p.w.Root, rel))
	return err == nil
}

// plant changes them: an edit, a staged edit with a later one on top, a mode, a new file, an ignored one, and a stash entry where
// there is none. undo takes it all back.
func (p typedProject) plant() (undo func()) {
	p.t.Helper()
	root := p.w.Root
	exclude := filepath.Join(root, ".git/info/exclude")
	was, _ := os.ReadFile(exclude)
	put(p.t, root, ".git/info/exclude", string(was)+"\n"+typedBy+"ignored\n")
	put(p.t, root, typedBy+"edited", "mine\n")
	put(p.t, root, typedBy+"staged", "mine\n")
	staged := []string{typedBy + "staged"}
	near := !p.holdsFile(typedNear)
	if near {
		put(p.t, root, typedNear, "mine\n")
		staged = append(staged, typedNear)
	}
	git(p.t, p.w, root, append([]string{"add", "-f", "--"}, staged...)...)
	for _, f := range staged {
		put(p.t, root, f, "mine, later\n")
	}
	must(p.t, os.Chmod(filepath.Join(root, typedBy+"mode"), 0o755))
	put(p.t, root, typedBy+"new", "mine\n")
	put(p.t, root, typedBy+"ignored", "mine\n")
	got := git(p.t, p.w, root, "status", "--porcelain", "-uall", "--ignored", "--", typedBy)
	changed := strings.Count(got, "\n") + 1
	if changed == 4 && git(p.t, p.w, root, "config", "core.fileMode") == "false" { // git does not see the mode
		changed++
	}
	if changed != 5 {
		p.t.Fatalf("the user's own files are not all changed:\n%s", got)
	}
	stash := ""
	if len(p.stashed()) == 0 {
		staged := git(p.t, p.w, root, "commit-tree", "-p", "HEAD", "-m", "staged", "HEAD^{tree}")
		stash = git(p.t, p.w, root, "commit-tree", "-p", "HEAD", "-p", staged, "-m", "mine", "HEAD^{tree}")
		git(p.t, p.w, root, "stash", "store", "-m", "mine", stash)
	}
	return func() {
		p.t.Helper()
		git(p.t, p.w, root, "reset", "-q", "--", typedBy)
		if near {
			git(p.t, p.w, root, "rm", "-q", "-f", "--cached", "--", typedNear)
			must(p.t, os.Remove(filepath.Join(root, typedNear)))
		}
		typedBystanders(p.t, root)
		must(p.t, os.Chmod(filepath.Join(root, typedBy+"mode"), 0o644))
		must(p.t, os.Remove(filepath.Join(root, typedBy+"new")))
		must(p.t, os.Remove(filepath.Join(root, typedBy+"ignored")))
		must(p.t, os.WriteFile(exclude, was, 0o644))
		ids := p.stashed()
		for i, id := range ids {
			if id == stash {
				git(p.t, p.w, root, "stash", "drop", "-q", fmt.Sprintf("stash@{%d}", len(ids)-1-i))
			}
		}
	}
}

// stashed is the ids of the stash entries, the oldest first: git keeps each as a line of the log of refs/stash, and lists them from there.
func (p typedProject) stashed() (ids []string) {
	p.t.Helper()
	text, err := os.ReadFile(filepath.Join(p.w.Root, ".git/logs/refs/stash"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	must(p.t, err)
	for l := range strings.Lines(string(text)) {
		words := strings.Fields(l)
		if len(words) < 2 {
			p.t.Fatalf("no entry of the stash's log: %q", l)
		}
		ids = append(ids, words[1])
	}
	return ids
}

// typedOfGit are the parts of a .git that holds reads through git or by themselves, or that every command of git may touch.
var typedOfGit = []string{"logs", "refs", "index", "HEAD", "ORIG_HEAD", "FETCH_HEAD", "COMMIT_EDITMSG", "packed-refs", "config"}

// typedTree puts each file below dir into at, by the name of dir and its path there, with its mode. past says what is passed over.
func (p typedProject) typedTree(at map[string]string, name, dir string, past func(rel string, e fs.DirEntry) bool) {
	p.t.Helper()
	must(p.t, filepath.WalkDir(dir, func(path string, e fs.DirEntry, err error) error {
		if err != nil || path == dir {
			return err
		}
		rel := strings.TrimPrefix(path, dir+"/")
		if past(rel, e) {
			if e.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if e.IsDir() {
			return nil
		}
		info, err := e.Info()
		if err != nil {
			return err
		}
		text, err := os.ReadFile(path)
		if e.Type()&fs.ModeSymlink != 0 {
			var to string
			to, err = os.Readlink(path)
			text = []byte("-> " + to)
		}
		at[name+rel] = info.Mode().String() + " " + string(text)
		return err
	}))
}

// holds is all that a line could change: each file with its mode, each entry of the index and its marks, the branches, the stash, the
// settings, what else stands in .git, the home directory, and what stands beside the project.
func (p typedProject) holds() map[string]string {
	p.t.Helper()
	root, at := p.w.Root, map[string]string{}
	p.typedTree(at, "", root, func(_ string, e fs.DirEntry) bool { return e.Name() == ".git" })
	p.typedTree(at, "git:", filepath.Join(root, ".git"), func(rel string, e fs.DirEntry) bool {
		return e.Name() == "objects" || slices.Contains(typedOfGit, rel)
	})
	if home := string(p.w.Run(base.Cmd{Dir: root, Argv: []string{"/bin/bash", "-c", `printf %s "$HOME"`}}).Stdout); !filepath.IsAbs(home) {
		p.t.Fatalf("no home: %q", home)
	} else {
		p.typedTree(at, "home:", home, func(string, fs.DirEntry) bool { return false })
	}
	p.typedTree(at, "beside:", filepath.Dir(root), func(rel string, e fs.DirEntry) bool { // the numbered ones are the test's
		return e.IsDir() && (rel == filepath.Base(root) || strings.Trim(rel, "0123456789") == "")
	})
	for _, l := range strings.Split(git(p.t, p.w, root, "ls-files", "-s", "-v", "-z"), "\x00") { // the mark, the mode, the id and the stage
		if entry, path, ok := strings.Cut(l, "\t"); ok {
			at["index:"+path] += entry + "\n"
		}
	}
	at[typedHead] = git(p.t, p.w, root, "rev-parse", "HEAD", "--symbolic-full-name", "HEAD")
	_, head, _ := strings.Cut(at[typedHead], "\n") // the branch, or HEAD itself when it is on none
	for _, l := range strings.Split(git(p.t, p.w, root, "for-each-ref", "--format=%(refname) %(objectname)"), "\n") {
		switch ref, id, _ := strings.Cut(l, " "); ref {
		case "refs/stash": // without it git lists no entry, whatever its log holds
			for _, id := range p.stashed() {
				at["stash:"+id] = "there"
			}
		case head:
		default:
			at["ref:"+ref] = id
		}
	}
	for _, l := range strings.Split(git(p.t, p.w, root, "config", "--local", "--list"), "\n") {
		key, value, _ := strings.Cut(l, "=")
		at["config:"+key] += value + "\n"
	}
	return at
}

// changed is the names of what differs between two such readings.
func typedChanged(was, now map[string]string) (names []string) {
	for name, text := range was {
		if got, there := now[name]; !there || got != text {
			names = append(names, name)
		}
	}
	for name := range now {
		if _, there := was[name]; !there {
			if strings.HasPrefix(name, "stash:") {
				name = typedStashed
			}
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

// line types a printed shell line in the project, beside changes of the user's own, and holds that it changes nothing but may.
func (p typedProject) line(line string, may ...string) base.Out {
	p.t.Helper()
	if len(may) == 1 && strings.HasPrefix(may[0], typedAll) {
		if line != may[0][len(typedAll):] {
			p.t.Fatalf("`%s` is printed, want `%s`", line, may[0][len(typedAll):])
		}
		return p.shell(p.w.Root, line)
	}
	out, undo, more := p.lineMore(line, may)
	if len(more) > 0 {
		p.t.Fatalf("`%s` changes %q as well", line, more)
	}
	undo()
	return out
}

// lineMore types the line and is what it changes beside may.
func (p typedProject) lineMore(line string, may []string) (out base.Out, undo func(), more []string) {
	p.t.Helper()
	undo = p.plant()
	was := p.holds()
	out = p.shell(p.w.Root, line)
	for _, name := range typedChanged(was, p.holds()) {
		remote := strings.HasPrefix(name, "ref:refs/remotes/") || strings.HasPrefix(name, "config:branch.") || strings.HasPrefix(name, "beside:remote.git/")
		if !slices.Contains(may, name) && !(remote && slices.Contains(may, typedRemote)) {
			more = append(more, name)
		}
	}
	return out, undo, more
}

// shell types a line as it stands, in dir, with a gh that only fails: no test reaches the real one.
func (p typedProject) shell(dir, line string) base.Out {
	p.t.Helper()
	if tmp, err := filepath.EvalSymlinks(os.TempDir()); err != nil || tmp == "/" || dir == "" {
		p.t.Fatalf("no directory of the test's own: %q %v", dir, err)
	} else if at, err := filepath.EvalSymlinks(dir); err != nil || !strings.HasPrefix(at, tmp+"/") {
		p.t.Fatalf("%q is not below %q: %v", dir, tmp, err)
	}
	bin := p.t.TempDir()
	must(p.t, os.WriteFile(filepath.Join(bin, "gh"), []byte("#!/bin/sh\nexit 97\n"), 0o755))
	return p.w.Run(base.Cmd{Dir: dir, Argv: []string{"/bin/bash", "-c", `PATH="$0:$PATH"; eval "$1"`, bin, line}})
}

// received types a line of either program in a directory that holds nothing but a recorder at the place of each, and is the words that the
// recorder was given, "ai-dlc" before those of the second program.
func (p typedProject) received(line string) ([]string, string) {
	p.t.Helper()
	dir := p.t.TempDir()
	at := filepath.Join(dir, typedProgram)
	must(p.t, os.MkdirAll(filepath.Dir(at), 0o755))
	must(p.t, os.WriteFile(at, []byte("#!/bin/bash\nprintf '%s\\0' \"$@\" > got\n"), 0o755))
	must(p.t, os.WriteFile(filepath.Join(dir, typedOther), []byte("#!/bin/bash\nprintf '%s\\0' ai-dlc \"$@\" > got\n"), 0o755))
	out := p.shell(dir, line)
	got, err := os.ReadFile(filepath.Join(dir, "got"))
	if err != nil {
		return nil, string(out.Stderr)
	}
	said := string(out.Stderr)
	if left, err := os.ReadDir(dir); err != nil || len(left) != 2 { // the programs and got
		said += fmt.Sprintf("it makes other files: %v %v", left, err)
	}
	words := strings.Split(string(got), "\x00")
	return words[:len(words)-1], said
}

// typed holds that text prints these commands of the program and no other, each set off from the text, and each the program's path and
// words that a shell hands over as they are given here, a verb and then its words, with nothing before, between or after them.
func (p typedProject) typed(text string, want ...[]string) (faults []string) {
	p.t.Helper()
	rest := text
	var bare []string
	want = slices.DeleteFunc(slices.Clone(want), func(w []string) bool {
		if w[0] == typedBare {
			bare = append(bare, w[1])
		}
		return w[0] == typedBare
	})
	starts := typedStart.FindAllStringIndex(text, -1)
	if len(starts) != len(want) {
		return []string{"it prints " + strings.Repeat("|", len(starts)) + " commands, want " + strings.Repeat("|", len(want))}
	}
	for i, at := range starts {
		words := append(strings.Fields(want[i][0]), want[i][1:]...)
		line, fault := typedSpan(text, at[0])
		if fault == "" {
			fault = typedOne(line)
		}
		rest = strings.Replace(rest, line, "", 1)
		got, said := p.received(line)
		if fault != "" || said != "" || !slices.Equal(got, words) {
			faults = append(faults, line+": the program is given "+strings.Join(got, "|")+", want "+strings.Join(words, "|")+". "+fault+" "+said)
		}
	}
	for _, verb := range bare { // the whole commands are out of rest by now
		if !strings.Contains(rest, verb) {
			faults = append(faults, "it does not name "+verb)
		}
		rest = strings.Replace(rest, verb, "", 1)
	}
	if left := typedAny().FindString(rest); left != "" {
		faults = append(faults, "it also has, in another form: "+left)
	}
	return faults
}

// typedAny is a command of either program or of a script it takes the place of, in any form: its name with something behind it, or a verb.
var typedAny = sync.OnceValue(func() *regexp.Regexp {
	var verbs []string
	for _, v := range base.Verbs() {
		if strings.Contains(v.Name, " ") {
			verbs = append(verbs, regexp.QuoteMeta(v.Name))
		}
	}
	return regexp.MustCompile(`ai-dlc-update['"]?[ \t]+[-'"a-z]\S*|(?:` + "`" + `|\bsh |\brun )[^\s` + "`" + `]*scripts/ai-dlc/[^\s` + "`" + `]+\.sh['"]? +\S+|\b(?:` + strings.Join(verbs, "|") + `)\b`)
})

// The check of the printed commands finds a wrong path, a lost word, a word too many and a word that is not quoted.
func TestTypedFindsAFault(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t)
	p := typedProject{t: t, w: w}
	id := strings.Repeat("a1", 20)
	const at = typedProgram + " "
	finish := []string{"pull finish", id, id}
	one, whole := [][]string{finish}, at+"pull finish "+id+" "+id
	for _, c := range []struct {
		text string
		want [][]string
		ok   bool
	}{
		{"run `" + whole + "`: it goes on", one, true},
		{"  " + whole + "\nmore", one, true},
		{"NEXT " + whole, one, true},
		{"run `" + whole + "`, then `" + at + "pull resolve`.", [][]string{finish, {"pull resolve"}}, true},
		{"run `" + at + `pull record ` + id + ` ` + id + ` -- 'it'\''s a b'` + "`", [][]string{{"pull record", id, id, "--", "it's a b"}}, true},
		{"run `" + at + `pull cut-from 'a` + "`" + `b'` + "`", [][]string{{"pull cut-from", "a`b"}}, true},
		{"run `" + typedOther + " derivation owed`, or `" + whole + "`", [][]string{{"ai-dlc derivation owed"}, finish}, true},
		{"run `" + typedOther + " derivation owed`", [][]string{{"derivation owed"}}, false},
		{"run `ai-dlc derivation owed`", [][]string{{"ai-dlc derivation owed"}}, false},
		{"run `" + typedOther + " pull finish " + id + " " + id + "`", one, false},
		{"run " + whole + ": it goes on", one, false},
		{"run `" + whole + " and more", one, false},
		{"run `ai-dlc-update pull finish " + id + " " + id + "`", one, false},
		{"run `scripts/ai-dlc/ai-dlc-update pull finish " + id + " " + id + "`", one, false},
		{"run `" + at + "pull finish " + id + "`, then", one, false},
		{"run `" + whole + " " + id + "`", one, false},
		{"run `" + whole + " whole`", one, false},
		{"run `" + whole + " && git reset --hard`", one, false},
		{"run `" + whole + "; true`", one, false},
		{"run `" + whole + " > x`", one, false},
		{"run `cd /nowhere && " + whole + "`", one, false},
		{"run `GIT_DIR=/x " + whole + "`", one, false},
		{"run `" + at + "pull record " + id + " " + id + " -- it's a b`", [][]string{{"pull record", id, id, "--", "it's a b"}}, false},
		{"run `" + whole + "`", nil, false},
		{"run `" + whole + "`, or ai-dlc-update --pull deliver", one, false},
		{"run `" + whole + "`, or '/x y/ai-dlc-update' pull deliver", one, false},
		{"run `" + whole + "`, or `" + pullScripts + "pull.sh deliver`", one, false},
		{"run `" + whole + "`, then pull deliver", one, false},
		{"run `" + whole + "`, then pull finish", [][]string{finish, {typedBare, "pull finish"}}, true},
		{"run `" + whole + "`", [][]string{finish, {typedBare, "pull finish"}}, false},
	} {
		if faults := p.typed(c.text, c.want...); (len(faults) == 0) != c.ok {
			t.Errorf("%s: %q", c.text, faults)
		}
	}
}

// The compare sees what a line does beside its own work, wherever that is, and passes a line that does only that. Each fault has a file or a
// name of its own, so that the names say which of them were seen.
func TestTypedSeesWhatALineChanges(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.WorldToChange(t, basetest.OnlyThisTest, basetest.Named("it's a b"))
	p := typedProject{t: t, w: w}
	edited := []string{"added", "kept", "reverted"}
	for _, f := range append([]string{"f", "skipped", "assumed", "mode"}, edited...) {
		put(t, w.Root, f, f+"\n")
	}
	typedBystanders(t, w.Root)
	git(t, w, w.Root, "add", "-A")
	git(t, w, w.Root, "commit", "-q", "-m", "project")
	for _, f := range edited {
		put(t, w.Root, f, "mine\n")
	}
	put(t, w.Root, ".git/ai-dlc-pull/pull-writes", "a record\n")
	put(t, w.Root, ".git/hooks/pre-commit", "#!/bin/sh\n")
	faults, names := []string{"rm -f -- f"}, []string{"kept"} // the stash takes the edit of kept away
	for _, c := range []struct{ line, more string }{
		{"rm -rf .git/ai-dlc-pull", "git:ai-dlc-pull/pull-writes"},
		{"rm .git/hooks/pre-commit", "git:hooks/pre-commit"},
		{"echo x >> .git/info/exclude", "git:info/exclude"},
		{"git stash drop -q", "stash:"},
		{"git stash push -q -- kept", typedStashed},
		{"git update-index --skip-worktree -- skipped", "index:skipped"},
		{"git update-index --assume-unchanged -- assumed", "index:assumed"},
		{"git add -- added", "index:added"},
		{"git checkout -q -- reverted", "reverted"},
		{"chmod +x mode", "mode"},
		{"git config user.name x", "config:user.name"},
		{"git tag x", "ref:refs/tags/x"},
		{"git -c user.name=t -c user.email=t@example.invalid commit -q --allow-empty -m x", typedHead},
		{"echo x > ~/x", "home:x"},
		{"echo x > ../beside", "beside:beside"},
		{"git clean -fdq", typedBy + "new"},
		{"git clean -fdqX", typedBy + "ignored"},
	} {
		faults, names = append(faults, c.line), append(names, c.more)
	}
	for _, c := range []struct {
		line string
		more []string
	}{
		{"rm -f -- f", nil},
		{"rm -f -- f no-such", nil},
		{strings.Join(faults, " && "), names},
		{"rm -f -- f && git checkout -q --detach && rm .git/refs/stash", []string{typedHead, "ref:refs/heads/main", "stash:"}}, // the log stays
	} {
		put(t, w.Root, "f", "f\n")
		out, undo, more := p.lineMore(c.line, []string{"f"})
		if out.Err != nil || out.Exit != 0 {
			t.Fatalf("%s: exit %d %v\n%s", c.line, out.Exit, out.Err, out.Stderr)
		}
		for i, name := range more {
			if strings.HasPrefix(name, "stash:") { // its id comes of the time of day
				more[i] = "stash:"
			}
		}
		slices.Sort(more)
		slices.Sort(c.more)
		if !slices.Equal(more, c.more) {
			t.Errorf("%s: more %q, want %q", c.line, more, c.more)
		}
		if len(c.more) == 0 {
			undo()
		}
	}
}

// inParts runs the rows of a long test in four parts beside one another. Each part has its own project and runs every fourth row.
func inParts(t *testing.T, rows func(t *testing.T, mine func() bool)) {
	const parts = 4
	for part := range parts {
		t.Run(strconv.Itoa(part), func(t *testing.T) {
			basetest.Beside(t)
			at := -1
			rows(t, func() bool { at++; return at%parts == part })
		})
	}
}
