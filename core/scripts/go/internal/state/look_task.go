package state

import (
	"slices"
	"strings"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
)

const (
	lookTasksFlag = "--tasks-dir"
	lookTasksEnv  = "AI_DLC_LOOK_TASKS_DIR"
	lookTaskEnd   = ".output"
	lookNewest    = "newest"
)

// lookTaskRoots is where the harness keeps the background tasks' output, one directory for each user below it.
var lookTaskRoots = []string{"/private/tmp", "/tmp"}

// lookTaskLine says whether a line of a task's output is one to show: a gate's, or an exit's.
func lookTaskLine(line string) bool {
	if record.LookGateLine(line) || strings.HasPrefix(line, "rc=") {
		return true
	}
	rest, ok := strings.CutPrefix(line, "exit")
	if !ok {
		rest, ok = strings.CutPrefix(line, "EXIT")
	}
	return ok && rest != "" && strings.IndexByte(" =:", rest[0]) >= 0
}

// lookTaskFile is one task's output.
type lookTaskFile struct {
	Path string
	Time time.Time
	Size int64
}

// taskDirs is the directories to look in: the one given, the environment's, or this project's under roots.
// The harness gives each user one directory, closed to every other. So one that is closed to all others and that this
// process can read is this user's; one so closed that it cannot read is another's, and holds nothing of this
// project's. Any other says neither, and is a row and no place to look: a program of another user may have made it.
// A directory of this project's that cannot be read is a row too: the newest output may stand in it.
func (l *lookRun) taskDirs(roots []string) (dirs []string) {
	for _, dir := range []string{l.args.Value[lookTasksFlag], l.w.Env(lookTasksEnv)} {
		if dir != "" {
			return []string{dir}
		}
	}
	slug := record.TranscriptSlug(l.w.Root)
	for _, root := range roots {
		users, _, err := lookNames(l.w, root)
		if err != nil {
			l.rows.unresolved("%s (cannot be listed: %v)", root, err)
		}
		for _, user := range users {
			if !strings.HasPrefix(user, "claude-") {
				continue
			}
			i, err := l.w.FS.Stat(root + "/" + user)
			if err == nil && !i.IsDir {
				continue
			}
			project := root + "/" + user + "/" + slug
			private := err == nil && i.Mode&0o077 == 0
			if _, err := l.w.FS.Lstat(project); err != nil {
				if !lookAbsentErr(l.w, project, err) && !(private && i.Mode == 0o700) {
					l.rows.unresolved("task directories in %s/%s (cannot be read: %v)", root, base.ShownName(user), err)
				}
				continue
			}
			if !private {
				l.rows.unresolved("task directories in %s (open to other users, so it may not be this user's; pass %s <dir>)", base.ShownName(project), lookTasksFlag)
				continue
			}
			sessions, _, err := lookNames(l.w, project)
			if err != nil {
				l.rows.unresolved("task directories in %s (cannot be listed: %v)", base.ShownName(project), err)
			}
			for _, s := range sessions {
				dir := project + "/" + s + "/tasks"
				i, err := l.w.FS.Stat(dir)
				if err != nil && !lookAbsentErr(l.w, dir, err) {
					l.rows.unresolved("task output directory %s (cannot be read: %v)", base.ShownName(dir), err)
				}
				if err != nil || !i.IsDir {
					continue
				}
				if !slices.ContainsFunc(dirs, func(d string) bool { same, err := l.w.FS.SameFile(d, dir); return err == nil && same }) {
					dirs = append(dirs, dir)
				}
			}
		}
	}
	return dirs
}

// taskFiles is every task output of the directories, the newest first. A directory that cannot be listed is a
// row.
func (l *lookRun) taskFiles(dirs []string) (files []lookTaskFile) {
	for _, dir := range dirs {
		names, there, err := lookNames(l.w, dir)
		if !there || err != nil {
			l.rows.unresolved("task output directory %s (cannot be listed)", base.ShownName(dir))
			continue
		}
		unread := 0
		for _, n := range names {
			if strings.HasPrefix(n, ".") || !strings.HasSuffix(n, lookTaskEnd) {
				continue
			}
			if i, err := l.w.FS.Stat(dir + "/" + n); err != nil {
				unread++
			} else if i.IsRegular {
				files = append(files, lookTaskFile{dir + "/" + n, i.ModTime, i.Size})
			}
		}
		if unread > 0 {
			l.rows.unresolved("%d task outputs in %s (they cannot be read; one of them may be the newest)", unread, base.ShownName(dir))
		}
	}
	slices.SortFunc(files, func(a, b lookTaskFile) int {
		if lookNewer(a.Time, a.Path, b.Time, b.Path) {
			return -1
		}
		return 1
	})
	return files
}

// taskLines is the lines of a task's output that say how it went.
func (l *lookRun) taskLines(path string, lines []string) {
	if !l.quoteHits(path, lookHits(lines, lookTaskLine), 12) {
		l.rows.add("%s: no GATE-RESULT, GATE-RUN or exit line", l.rel(path))
	}
}

func (l *lookRun) taskNoDir() {
	l.rows.absent("task output directory (pass %s <dir> or set %s)", lookTasksFlag, lookTasksEnv)
}

// LookTask is the verb: one background task's output, by its id or the newest.
func LookTask(w base.World, args []string) base.Result {
	l, res, stop := lookStart(w, LookTaskVerb, args, map[string]int{lookTasksFlag: lookFlagValue})
	if stop {
		return res
	}
	if len(l.args.Words) != 1 || !lookPlainName(l.args.Words[0]) {
		return base.Usage(w, LookTaskVerb)
	}
	id := l.args.Words[0]
	dirs := l.taskDirs(lookTaskRoots)
	if len(dirs) == 0 {
		l.taskNoDir()
		return l.end()
	}
	files := l.taskFiles(dirs)
	at := slices.IndexFunc(files, func(f lookTaskFile) bool {
		return id == lookNewest || f.Path[strings.LastIndexByte(f.Path, '/')+1:] == id+lookTaskEnd
	})
	if at < 0 {
		l.rows.absent("task output %s%s", id, lookTaskEnd)
		return l.end()
	}
	path := files[at].Path
	status, err := round.WaitStatusOf(l.w, round.WaitStatusOptions{Since: "0"}, []string{path})
	if err != nil {
		l.rows.unresolved("status of %s (%v)", base.ShownName(path), err)
	}
	for _, line := range status.Lines {
		if lookOpens(round.WaitWordDelivered, round.WaitWordWaiting, round.WaitWordUnfinished, round.WaitWordUnsettled)(line) {
			l.rows.quote("%s", line)
		}
	}
	lines, ok := l.lines(path)
	if !ok {
		return l.end()
	}
	// A delivered output is one that holds text. Whether the task has ended the file does not say.
	l.rows.add("%s lines=%d last written %s ago", base.ShownName(path), len(lines), l.w.Now().Sub(files[at].Time).Round(time.Second))
	l.taskLines(path, lines)
	from := max(len(lines)-8, 0)
	for i, line := range lines[from:] {
		l.rows.add("%s:%d: %s", base.ShownName(path), from+i+1, lookCut(line, lookTextCut))
	}
	return l.end()
}

// taskGateRun is the rows of the newest task output that holds the last line of a gate run.
func (l *lookRun) taskGateRun() {
	dirs := l.taskDirs(lookTaskRoots)
	if len(dirs) == 0 {
		l.taskNoDir()
		return
	}
	for _, f := range l.taskFiles(dirs) {
		data, _, err := lookRead(l.w, f.Path)
		if err != nil {
			l.rows.unresolved("%s (cannot be read: %v)", l.rel(f.Path), err)
			continue
		}
		lines := lookLines(data)
		if len(lookHits(lines, lookOpens(record.LookGateRun))) > 0 {
			l.rows.add("task %s", l.rel(f.Path))
			l.taskLines(f.Path, lines)
			return
		}
	}
	l.rows.absent("task output holding a GATE-RUN line")
}
