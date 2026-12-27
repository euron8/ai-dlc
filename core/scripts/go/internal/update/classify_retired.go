package update

import (
	"fmt"
	"slices"
	"strings"

	"ai-dlc/internal/base"
)

const classifyLayerRoot = ".claude/skills/ai-dlc/"

// rulebook is the release's list; empty, and refused, when it could not be read.
func (l *classifyLooker) rulebook() []string {
	globs, err := classifyRulebook(l.r.Dist, l.r.Theirs)
	if err != nil {
		l.refuse("rulebook-unreadable", "%v", err)
	}
	return globs
}

// layers reads the project's own layer files whose names end in one of the given ways. A file or directory that
// could not be read is a refusal, and the others are read all the same.
func (l *classifyLooker) layers(ends ...string) (files []classifyRetiredText) {
	for _, dir := range []string{classifyLayerRoot + "extensions", classifyLayerRoot + "overrides"} {
		if is, ok := l.isDir(dir); !is || !ok {
			continue
		}
		if at, _, err := l.r.Proj.Lstat(dir); err != nil || at.IsLink {
			l.refuse("layers-unreadable", "%s is a link: its files were not read. Put the directory itself there", dir)
			continue
		}
		names, _, err := l.r.Proj.Walk(dir)
		if err != nil {
			l.refuse("layers-unreadable", "%s could not be listed: %v", dir, err)
			continue
		}
		for _, name := range names {
			if slices.ContainsFunc(ends, func(e string) bool { return strings.HasSuffix(name, e) }) {
				if text, ok := l.text(name); ok {
					files = append(files, classifyRetiredText{name, text})
				}
			}
		}
	}
	return files
}

// text is a file that was seen to be there.
func (l *classifyLooker) text(name string) (string, bool) {
	data, there, err := l.r.Proj.Read(name)
	if err == nil && !there {
		err = fmt.Errorf("it went away")
	}
	if err != nil {
		l.refuse("project-unreadable", "%s could not be read: %v", base.ShownName(name), err)
	}
	return string(data), err == nil
}

// show is a file that ref's tree names.
func (l *classifyLooker) show(ref, path string) string {
	data, there, err := l.r.Dist.Show(ref, path)
	if err == nil && !there {
		err = fmt.Errorf("%s is not in %s", base.ShownName(path), ref)
	}
	if err != nil {
		l.refuse("release-unreadable", "%v", err)
	}
	return string(data)
}

// table is the replaced programs theirs no longer holds; ok is false when the release could not be asked.
func (l *classifyLooker) table() (n classifyRetiredTable, ok bool) {
	n = classifyRetiredTableOf(base.ReplacedAll(), func(old string) bool {
		there, err := l.r.Dist.Has(l.r.Theirs, old)
		if err != nil {
			l.refuse("release-unreadable", "%v", err)
		}
		return err == nil && !there
	}, base.Replaced)
	return n, len(l.refusals) == 0
}

// installed finds the uses in the project's copy of a core file.
func (l *classifyLooker) installed(n classifyRetiredTable, at string) []ClassifyFinding {
	if _, there, err := l.r.Proj.Stat(at); err == nil && !there {
		return nil
	}
	text, _ := l.text(at)
	return n.uses(classifyRetiredText{at, text}, strings.HasSuffix(at, ".md"))
}

// ClassifyRetiredNames finds every use in the project's own files of a program that a release replaced: in its
// layer files, and in its copies of the core files that both it and the pull changed. Nothing else is opened, so a
// closed sprint's records are never judged.
func ClassifyRetiredNames(w base.World, r ClassifyRefs) ClassifyAnswer[ClassifyFinding] {
	l := &classifyLooker{r: r, detector: "retired-names"}
	n, ok := l.table()
	if !ok {
		return ClassifyAnswer[ClassifyFinding]{Refusals: l.refusals}
	}
	if len(n.rows) == 0 {
		return classifyAnswered[ClassifyFinding](l, nil, []string{"the release still holds every program the table of replaced ones names, so no file was opened"})
	}
	var rows []ClassifyFinding
	files := l.layers(".md", ".json")
	for _, f := range files {
		rows = append(rows, n.uses(f, true)...)
	}
	buckets, seen := ClassifyBuckets(w, r), classifyRetiredSet{}
	if err := buckets.Err(); err != nil {
		l.refuse("buckets-unknown", "which core files the project changed is not known: %v", err)
	}
	for _, f := range buckets.Rows {
		if strings.Contains(f.Bucket, "CLASSIFY") && f.Project != "" && !seen[f.Project] {
			seen[f.Project] = true
			rows = append(rows, l.installed(n, f.Project)...)
		}
	}
	var notes []string
	if len(rows) == 0 {
		notes = []string{fmt.Sprintf("%d replaced program(s) looked for in %d layer file(s) and %d changed core file(s); no use found", len(n.rows), len(files), len(seen))}
	}
	return classifyAnswered(l, classifyRetiredSort(rows), notes)
}

// ClassifyRetiredNamesIn answers for the installed copy of one core file.
func ClassifyRetiredNamesIn(w base.World, r ClassifyRefs, core string) ClassifyAnswer[ClassifyFinding] {
	l := &classifyLooker{r: r, detector: "retired-names"}
	at, placed := base.MapToInstalled(core)
	if !placed || !strings.HasPrefix(core, "core/") {
		l.refuse("not-placed", "%s is no core file that install puts in a project", base.ShownName(core))
		return ClassifyAnswer[ClassifyFinding]{Refusals: l.refusals}
	}
	n, ok := l.table()
	if !ok {
		return ClassifyAnswer[ClassifyFinding]{Refusals: l.refusals}
	}
	return classifyAnswered(l, classifyRetiredSort(l.installed(n, at)), nil)
}

// ClassifyRetiredTests finds installed core tests that theirs no longer ships. Those that went with the shell
// programs are one row.
func ClassifyRetiredTests(w base.World, r ClassifyRefs) ClassifyAnswer[ClassifyFinding] {
	l := classifyLook(r, "retired-tests")
	if len(l.refusals) > 0 {
		return ClassifyAnswer[ClassifyFinding]{Refusals: l.refusals}
	}
	root, _ := base.MapToInstalled(classifyTestsCore)
	root = strings.TrimSuffix(root, "/")
	if is, ok := l.isDir(root); !is || !ok {
		return classifyAnswered[ClassifyFinding](l, nil, nil)
	}
	var rows []ClassifyFinding
	var notes []string
	ships, marked := classifyTestsOf(l.names)
	for _, name := range marked.list() {
		if is, _ := l.isDir(root + "/" + name); is {
			rows = append(rows, classifyTestMarked(root+"/"+name))
		}
	}
	if !l.history() {
		return classifyAnswered(l, classifyRetiredSort(rows), nil)
	}
	dirs, _, err := r.Proj.Dirs(root)
	if err != nil {
		l.refuse("project-unreadable", "%s could not be listed: %v", root, err)
	}
	commit, went := l.changeover(ships)
	var old []string
	for _, at := range dirs {
		name := strings.TrimPrefix(at, root+"/")
		if ships[name] {
			continue
		}
		if went[name] {
			old = append(old, name)
			continue
		}
		if last, ok := l.last(name); ok && last != "" {
			rows = append(rows, classifyTestDeleted(at, last, r.Theirs))
		}
	}
	if len(old) > 0 {
		slices.Sort(old)
		row, note := classifyTestsChangeover(root, commit, old)
		rows, notes = append(rows, row), append(notes, note)
	}
	return classifyAnswered(l, classifyRetiredSort(rows), notes)
}

// history says whether the release repository can tell a test core deleted from one the project wrote.
func (l *classifyLooker) history() bool {
	out := l.r.Dist.Git(nil, "rev-parse", "--is-shallow-repository")
	if out.Err != nil || out.Exit != 0 {
		l.refuse("history-unavailable", "whether the release repository holds its whole history could not be told%s", distSaid(out))
		return false
	}
	last, ok := l.last("")
	if ok && (string(out.Stdout) != "false\n" || last == "") {
		l.refuse("history-unavailable", "the release repository is shallow or has no history of %s, so a test core deleted cannot be told from one of the "+
			"project's own. The tests marked .dist-only were looked at. Ask again with a full clone", classifyTestsCore)
		return false
	}
	return ok
}

// last is the last commit on any branch that touched a test, as its id and day; "" when none did.
func (l *classifyLooker) last(test string) (string, bool) {
	out := l.r.Dist.Git(nil, "--literal-pathspecs", "log", "--no-show-signature", "--no-color", "--format=%H %ad", "--date=short", "-1",
		"--all", l.r.Theirs, "--", classifyTestsCore+test)
	if out.Err != nil || out.Exit != 0 {
		l.refuse("history-unavailable", "the history of %s could not be read%s", base.ShownName(classifyTestsCore+test), distSaid(out))
		return "", false
	}
	id, day, _ := strings.Cut(strings.TrimSuffix(string(out.Stdout), "\n"), " ")
	if id == "" {
		return "", true
	}
	return id + " (" + day + ")", true
}

// changeover is the commit that moved core to Go and the tests it deleted. One release did it: theirs holds the Go
// programs and no core test at all, and the last commit on theirs' own line that touched the tests is the one that
// took them away. What the commit before it shipped went with it; a test gone or marked earlier did not.
func (l *classifyLooker) changeover(ships classifyRetiredSet) (commit string, went classifyRetiredSet) {
	if _, moved := l.theirs["core/scripts/go/go.mod"]; !moved || len(ships) > 0 {
		return "", nil
	}
	out := l.r.Dist.Git(nil, "--literal-pathspecs", "rev-list", "--first-parent", "-1", l.r.Theirs, "--", classifyTestsCore)
	commit = strings.TrimSuffix(string(out.Stdout), "\n")
	if out.Err != nil || out.Exit != 0 {
		l.refuse("history-unavailable", "the commit that deleted core's shell tests could not be found%s", distSaid(out))
		return "", nil
	}
	if commit == "" {
		return "", nil
	}
	files, err := l.r.Dist.Files(commit + "^1")
	if err != nil {
		l.refuse("history-unavailable", "the release before %s could not be read: %v", commit, err)
		return "", nil
	}
	paths := make([]string, len(files))
	for i, f := range files {
		paths[i] = f.Path
	}
	all, marked := classifyTestsOf(paths)
	return commit, all.without(marked)
}

// ClassifyRetiredContract finds layer entries that rest on a contract the pull retires.
func ClassifyRetiredContract(w base.World, r ClassifyRefs) ClassifyAnswer[ClassifyFinding] {
	l := classifyLook(r, "retired-contract")
	globs := l.rulebook()
	of := func(ref string, side map[string]classifySide) (shapes, paths classifyRetiredSet) {
		shapes, paths = classifyRetiredSet{}, classifyRetiredSet{}
		for path := range side {
			if classifyRulebookHas(globs, path) {
				paths[path] = true
				classifyRetiredShapes(shapes, l.show(ref, path))
			}
		}
		return shapes, paths
	}
	was, had := of(r.Base, l.from)
	is, has := of(r.Theirs, l.theirs)
	if len(l.refusals) > 0 {
		return ClassifyAnswer[ClassifyFinding]{Refusals: l.refusals}
	}
	var notes []string
	if len(had) == 0 {
		l.unjudged = append(l.unjudged, "the base release holds no rulebook file, so nothing is said of a retired path")
	}
	shapes, paths := was.without(is), had.without(has).list()
	if len(shapes) == 0 && len(paths) == 0 {
		return classifyAnswered[ClassifyFinding](l, nil, append(notes, fmt.Sprintf("the pull retires no contract shape (%d at base, %d at theirs) and no rulebook "+
			"path (%d at base, %d at theirs), so no layer file was opened: nothing is said of the layers. %s", len(was), len(is), len(had), len(has), classifyRetiredContractLimit)))
	}
	files := l.layers(".md", ".json")
	rows := classifyRetiredContractRows(shapes, paths, files)
	if len(rows) == 0 {
		notes = append(notes, fmt.Sprintf("%d retired shape(s) and %d retired rulebook path(s) checked against %d layer file(s); no match. %s",
			len(shapes), len(paths), len(files), classifyRetiredContractLimit))
	}
	return classifyAnswered(l, rows, notes)
}

// ClassifyRetiredPassage finds layer lines that repeat a passage the pull removes from core.
func ClassifyRetiredPassage(w base.World, r ClassifyRefs) ClassifyAnswer[ClassifyFinding] {
	l := &classifyLooker{r: r, detector: "retired-passage"}
	globs := l.rulebook()
	changes, err := r.Dist.Changes(r.Base, r.Theirs, "core")
	if err != nil {
		l.refuse("release-unreadable", "%v", err)
	}
	gone := classifyRetiredSet{}
	for _, glob := range globs {
		l.passages(w, glob, changes, gone)
	}
	if len(l.refusals) > 0 {
		return ClassifyAnswer[ClassifyFinding]{Refusals: l.refusals}
	}
	if len(gone) == 0 {
		return classifyAnswered[ClassifyFinding](l, nil, []string{"the pull deletes no rulebook line that can be compared, so no layer file was opened: nothing is said of the layers. " +
			classifyRetiredPassageLimit})
	}
	files := l.layers(".md")
	rows := classifyRetiredPassageRows(gone, files)
	var notes []string
	if len(rows) == 0 {
		notes = []string{fmt.Sprintf("%d deleted rulebook line(s) checked against %d layer file(s); no match. %s", len(gone), len(files), classifyRetiredPassageLimit)}
	}
	return classifyAnswered(l, rows, notes)
}

// passages adds to gone the lines the pull deletes from the files of one pattern. A file that moved within the
// pattern is compared with where it went.
func (l *classifyLooker) passages(w base.World, glob string, changes []DistChange, gone classifyRetiredSet) {
	var mine []DistChange
	came, left := false, false
	for _, c := range changes {
		if classifyMatch(glob, c.Path) {
			mine = append(mine, c)
			came, left = came || c.Status == 'A', left || c.Status == 'D'
		}
	}
	to := map[string]string{}
	if came && left {
		out := l.r.Dist.Git(nil, "diff", "--name-status", "-z", "-M", "-l0", "--diff-filter=R", "--no-relative", "--no-ext-diff", "--no-textconv",
			"-O/dev/null", l.r.Base, l.r.Theirs, "--", glob)
		err := out.Err
		if out.Exit != 0 && err == nil {
			err = fmt.Errorf("git failed%s", distSaid(out))
		}
		if err == nil {
			to, err = classifyRetiredRenames(string(out.Stdout))
		}
		if err != nil {
			l.refuse("release-unreadable", "which files of %s were renamed could not be told: %v", glob, err)
			return
		}
	}
	for _, c := range mine {
		if c.Status == 'A' {
			continue
		}
		was, now := l.show(l.r.Base, c.Path), ""
		if at, moved := to[c.Path]; moved {
			now = l.show(l.r.Theirs, at)
		} else if c.Status != 'D' {
			now = l.show(l.r.Theirs, c.Path)
		}
		blocks, err := ClassifyBlocks(w, []byte(was), []byte(now))
		if err != nil {
			l.refuse("not-compared", "%s: %v", base.ShownName(c.Path), err)
			continue
		}
		for _, b := range blocks {
			for _, line := range b.A {
				if plain, ok := classifyRetiredKeep(line); ok {
					gone[plain] = true
				}
			}
		}
	}
}
