package state

import (
	"path/filepath"
	"strings"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// LookStory is the verb: what the records say of one story. Its entry and its status are read as HEAD holds
// them; a story file that differs from HEAD's is flagged.
func LookStory(w base.World, args []string) base.Result {
	l, res, stop := lookStart(w, LookStoryVerb, args, nil)
	if stop {
		return res
	}
	if len(l.args.Words) != 1 || lookStoryID(l.args.Words[0]) == "" {
		return base.Usage(w, LookStoryVerb)
	}
	none, err := l.storyOwnGit()
	if err != nil {
		return base.Refuse(w, "%s: %v", LookStoryVerb, err)
	}
	id := l.storyAtHead(l.args.Words[0], lookStoryID(l.args.Words[0]), none)
	sprint := l.sprint()
	l.storyReviews(sprint, id)
	l.storySpawns(sprint, id)
	l.storyLease()
	pending := record.DecPendingPaths(l.w)[0]
	if lines, ok := l.lines(pending); ok {
		if !l.quoteHits(pending, lookHits(lines, lookHeadingNames(id)), 5) {
			l.rows.absent("pending escalation heading naming %s in %s", id, l.rel(pending))
		}
	}
	l.storyGateLogs(sprint, id)
	return l.end()
}

// storyGit runs git for the project, whatever repository the caller's environment points git at.
func (l *lookRun) storyGit(dir string, args ...string) base.Out {
	return l.w.Run(base.Cmd{Dir: dir, Argv: append([]string{"git"}, args...), Unset: base.GitVars()})
}

// storyOwnGit refuses a caller whose GIT_DIR names another repository than the project's, or none, and a repository
// git cannot read. none is a project in no repository, asked about without GIT_DIR: git finds none, and neither the
// project's directory nor one above it holds a .git.
func (l *lookRun) storyOwnGit() (none bool, err error) {
	_, err = base.OwnGitDir(l.w, l.w.Root)
	if err == nil || l.w.Env("GIT_DIR") != "" {
		return false, err
	}
	if in := l.storyGit(l.w.Root, "rev-parse", "--git-dir"); in.Err != nil || in.Exit == 0 {
		return false, err // git did not start, or the project has a repository and GIT_DIR is set to nothing
	}
	for dir := l.w.Root; ; dir = filepath.Dir(dir) {
		if _, there := l.w.FS.Lstat(filepath.Join(dir, ".git")); !base.NothingThere(there) {
			return false, err
		}
		if dir == filepath.Dir(dir) {
			return true, nil
		}
	}
}

// storyAtHead is the story's rows at HEAD, and the id its file says. none is a project in no repository.
func (l *lookRun) storyAtHead(word, id string, none bool) string {
	out := l.storyGit(l.w.Root, "rev-parse", "--verify", "--quiet", "HEAD")
	sha := base.TrimSpaceC(string(out.Stdout))
	unborn := none
	if !none && out.Err == nil && out.Exit == 1 {
		// A branch with no commit yet and a branch file git cannot read are both exit 1; git names the branch of the first alone.
		at := l.storyGit(l.w.Root, "symbolic-ref", "--quiet", "HEAD")
		unborn = at.Err == nil && at.Exit == 0
	}
	if !unborn && (out.Err != nil || out.Exit != 0) {
		l.rows.unresolved("HEAD commit in %s (git exit %d)", base.ShownName(l.w.Root), out.Exit)
		return id
	}
	if out.Exit != 0 {
		l.rows.absent("HEAD commit in %s (a story's rows are read at HEAD)", base.ShownName(l.w.Root))
		return id
	}
	l.rows.add("at %s", sha)
	tree, err := record.SprintTree(l.w, l.w.Root)
	var rows []record.SprintStory
	if err == nil {
		rows, err = record.SprintStoriesAt(l.w, tree, sha)
	}
	if err != nil {
		view := strings.TrimPrefix(record.OutputPath(l.w, "implementation-artifacts/sprint-status.yaml"), l.w.Root+"/")
		// Absent only from trees git can read: it then lists nothing, and that is no error.
		held := l.storyGit(l.w.Root, "ls-tree", sha, "--", view)
		if held.Err == nil && held.Exit == 0 && len(held.Stdout) == 0 {
			l.rows.absent("implementation view at HEAD (%s)", lookCut(err.Error(), 160))
		} else {
			l.rows.unresolved("implementation view at HEAD (%s)", lookCut(err.Error(), 160))
		}
		return id
	}
	row, found, several := lookStoryRow(rows, word, id)
	if len(several) > 0 {
		l.rows.unresolved("story %s at HEAD: %d entries name it: %s", id, len(several), strings.Join(several, " "))
		return id
	}
	if !found {
		l.rows.absent("implementation-view entry for story %s at HEAD", id)
		return id
	}
	l.rows.add("row %s status=%s file=%s resolved=%s", row.Key, lookOr(row.Status), lookOr(base.ShownName(row.File)), lookOr(base.ShownName(row.Resolved)))
	if row.Resolved == "" {
		return id
	}
	if own := lookStoryIndex(row.Resolved[strings.LastIndexByte(row.Resolved, '/')+1:]); own != "" {
		id = own
	}
	at, err := record.SprintStoryStatusAt(l.w, tree, sha, row.Resolved)
	if err != nil {
		l.rows.unresolved("story status at HEAD for %s (%s)", base.ShownName(row.Resolved), lookCut(err.Error(), 140))
	} else {
		l.rows.quote("story-status@%.12s story=%s %s", sha, lookOr(at.Status), at.How)
		l.rows.quote("story-status@%.12s row=%s %s", sha, lookOr(at.RowStatus), at.RowWhy)
	}
	l.storyFile(tree, sha, row.Resolved)
	return id
}

// storyFile is the story file of the working tree: whether it is HEAD's, and its status lines.
func (l *lookRun) storyFile(tree, sha, rel string) {
	path, shown := tree+"/"+rel, base.ShownName(rel)
	lines, ok := l.lines(path)
	if !ok {
		return
	}
	// Two object names are compared, and not `git diff`, which may write the index.
	head := l.storyGit(tree, "rev-parse", "--verify", "--quiet", sha+":"+rel)
	now := l.storyGit(tree, "hash-object", "--", path)
	mode, known := l.storyMode(tree, sha, rel, path)
	switch {
	case head.Err != nil || now.Err != nil || head.Exit != 0 || now.Exit != 0 || !known:
		l.rows.unresolved("%s against HEAD's (git could not say whether it differs)", shown)
	case base.TrimSpaceC(string(head.Stdout)) != base.TrimSpaceC(string(now.Stdout)) || mode:
		l.rows.add("DIRTY %s (working tree differs from HEAD; the lines below are the working tree's)", shown)
	}
	if !l.quoteHits(path, lookHits(lines, lookStoryFields), 4) {
		l.rows.absent("status: or verdict: line in %s", shown)
	}
}

// storyMode says whether the file may be run where HEAD's may not, or the reverse, in a repository that keeps
// that. known is false when git could not say.
func (l *lookRun) storyMode(tree, sha, rel, path string) (differs, known bool) {
	keeps := l.storyGit(tree, "config", "--type=bool", "--get", "core.fileMode")
	if keeps.Err != nil || keeps.Exit > 1 {
		return false, false
	}
	if base.TrimSpaceC(string(keeps.Stdout)) == "false" {
		return false, true
	}
	head := l.storyGit(tree, "ls-tree", sha, "--", rel)
	i, err := l.w.FS.Stat(path)
	if head.Err != nil || head.Exit != 0 || len(head.Stdout) == 0 || err != nil {
		return false, false
	}
	return strings.HasPrefix(string(head.Stdout), "100755 ") != (i.Mode&0o100 != 0), true
}

func (l *lookRun) storyReviews(sprint, id string) {
	if sprint == "" {
		return // the row that says there is no sprint number stands above
	}
	dir := l.w.Root + "/docs/reviews/s" + sprint
	names, _, err := lookNames(l.w, dir)
	if err != nil {
		l.rows.unresolved("%s (cannot be listed: %v)", l.rel(dir), err)
		return
	}
	n := 0
	for _, name := range names {
		if !strings.HasPrefix(name, id+"-") || !strings.HasSuffix(name, ".md") {
			continue
		}
		n++
		path := dir + "/" + name
		if lines, ok := l.lines(path); ok && !l.quoteHits(path, lookHits(lines, lookReviewFields), 3) {
			l.rows.add("%s: no verdict:, reviewed-sha: or seat-complete: line", l.rel(path))
		}
	}
	if n == 0 {
		l.rows.absent("review file %s/%s-*.md", l.rel(dir), id)
	}
}

func (l *lookRun) storySpawns(sprint, id string) {
	path := l.rel(record.SpawnLedgerPath(l.w))
	ledger, err := record.SpawnRead(l.w)
	switch {
	case err != nil:
		l.rows.unresolved("%s (cannot be read: %v)", path, err)
		return
	case ledger.Absent:
		l.rows.absent("%s", path)
		return
	}
	hits := lookSpawnRows(ledger.Rows, sprint, id)
	for _, r := range hits {
		l.rows.quote("%s:%d ts=%s name=%s role=%s shard=%s", path, r.Line, lookOr(r.TS), lookOr(r.Name), lookOr(r.Role), lookOr(r.Shard))
	}
	if len(hits) == 0 {
		l.rows.absent("spawn-ledger row naming story %s", id)
	}
	if ledger.Skipped > 0 {
		l.rows.unresolved("%s: %d damaged lines were not read", path, ledger.Skipped)
	}
}

func (l *lookRun) storyLease() {
	path := l.rel(record.LeasePath(l.w))
	lease, err := record.LeaseRead(l.w)
	switch {
	case err != nil:
		l.rows.unresolved("%s (cannot be read: %v)", path, err)
	case lease == record.Lease{}:
		l.rows.absent("%s (no beat in flight)", path)
	default:
		word := "run out"
		if lease.Live(l.w.Now()) {
			word = "in flight"
		}
		l.rows.add("%s: %s, until=%s pid=%d", path, word, time.Unix(lease.Until, 0).UTC().Format(time.RFC3339), lease.Pid)
	}
}

func (l *lookRun) storyGateLogs(sprint, id string) {
	main := record.GatelogPath(l.w)
	files, found, there := []string{main}, false, false
	if sprint != "" {
		dir := record.OutputPath(l.w, "implementation-artifacts/s"+sprint)
		names, _, err := lookNames(l.w, dir)
		if err != nil {
			l.rows.unresolved("%s (cannot be listed: %v)", l.rel(dir), err)
		}
		for _, n := range names {
			if strings.HasPrefix(n, "gate-log") && strings.HasSuffix(n, ".md") {
				files = append(files, dir+"/"+n)
			}
		}
	}
	for _, path := range files {
		data, is, err := lookRead(l.w, path)
		if !is {
			continue
		}
		there = true
		if err != nil {
			l.rows.unresolved("%s (cannot be read: %v)", l.rel(path), err)
		} else if l.quoteHits(path, lookHits(lookLines(data), lookHeadingNames(id)), 3) {
			found = true
		}
	}
	switch {
	case !there:
		l.rows.absent("gate log %s", l.rel(main))
	case !found:
		l.rows.absent("gate-log heading naming story %s", id)
	}
}
