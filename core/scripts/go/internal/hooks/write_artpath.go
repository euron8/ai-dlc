package hooks

import (
	"errors"
	"io/fs"
	"slices"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
)

// writeArtpathGitUnset is dropped from the environment of every git started here: an inherited value would
// point the question at another repository, or change what a pathspec means.
var writeArtpathGitUnset = []string{
	"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR", "GIT_PREFIX",
	"GIT_LITERAL_PATHSPECS", "GIT_GLOB_PATHSPECS", "GIT_NOGLOB_PATHSPECS", "GIT_ICASE_PATHSPECS",
}

func writeArtpathGit(w base.World, args ...string) base.Out {
	return w.Run(base.Cmd{Dir: w.Root, Argv: append([]string{"git"}, args...), Unset: writeArtpathGitUnset})
}

// writeArtpathActive: the project carries the version stamp of an installed AI/DLC. unknown is set when it could
// not be looked at.
func writeArtpathActive(w base.World) (active bool, unknown error) {
	stamp := w.Root + "/.claude/.ai-dlc-version"
	st, err := w.FS.Stat(stamp)
	return err == nil && st.IsRegular, writeUnless(err)
}

// writeArtpathRoots is the scan roots of the project: none and no error when it has no grammar to declare them.
func writeArtpathRoots(w base.World) ([]string, error) {
	roots, err := base.ArtifactScanRoots(w, w.Root, "")
	if err != nil {
		if _, none := base.ArtifactGrammarFile(w, w.Root, ""); none != nil {
			return nil, nil
		}
	}
	return roots, err
}

// writeArtpathIDs is the project's declared not-sprint ids. When they cannot be read nothing is hidden: a
// failed read never exempts a file.
func writeArtpathIDs(w base.World) []string {
	ids, err := base.ArtifactNotSprintIDs(w, w.Root)
	if err != nil {
		return nil
	}
	return ids
}

// writeArtpathWrite refuses a Write whose target is under a scan root, is not ignored by git, and carries the
// path's one sprint in its file name. It has no objection in a project with no stamp or no grammar, and to a
// target outside the project. A name that carries the sprint is refused too when something the answer rests on
// is there, or may be, and could not be read. Git failing to say "ignored" leaves the target judged.
func writeArtpathWrite(w base.World, p Payload) Answer {
	// A path's own trailing newlines, and a NUL no path can hold, are not part of the name that is judged.
	target := strings.TrimRight(strings.ReplaceAll(writeString(p, "file_path"), "\x00", ""), "\n")
	if target == "" {
		return Answer{}
	}
	active, unknown := writeArtpathActive(w)
	if !active && unknown == nil {
		return Answer{}
	}
	full := target
	if !strings.HasPrefix(full, "/") {
		full = w.Root + "/" + full
	}
	// The path as the writing tool folds it is a path of its own: a link in it is followed like any other.
	readings := []string{target, writeFolded(full)}
	if bare, ok := writeUndotted(target); ok {
		readings = append(readings, bare, writeFolded(bare))
	}
	var rels, all []string
	var unread error
	for _, reading := range readings {
		more, err := writeArtpathRels(w, reading)
		if all = append(all, more...); unread == nil {
			unread = err
		}
	}
	for _, rel := range all {
		if writeArtpathNamed(rel[strings.LastIndexByte(rel, '/')+1:]) {
			rels = append(rels, rel)
		}
	}
	if len(rels) == 0 {
		// Every reading that keeps the last name as given has the name the target itself ends in.
		spelled := writeFolded(target)
		if unread == nil || !writeArtpathNamed(spelled[strings.LastIndexByte(spelled, '/')+1:]) {
			return Answer{}
		}
	}
	if unknown == nil {
		unknown = unread
	}
	roots, err := writeArtpathRoots(w)
	if unknown == nil {
		unknown = err
	}
	for _, rel := range rels {
		if !writeArtpathUnder(roots, rel) {
			continue
		}
		suggest, blamed := writeArtpathJudge(rel, writeArtpathIDs(w))
		if !blamed {
			continue
		}
		if out := writeArtpathGit(w, "check-ignore", "-q", "--", rel); out.Err == nil && out.Exit == 0 {
			continue
		}
		return Answer{
			Deny:    writeArtpathDeny(rel, suggest),
			Context: writeContext(w, "ai-dlc-artifact-path-guard", evPre, writeArtpathContext),
		}
	}
	if unknown != nil {
		return Answer{
			Deny:    writeArtpathUnread(target, unknown.Error()),
			Context: writeContext(w, "ai-dlc-artifact-path-guard", evPre, writeArtpathContext),
		}
	}
	return Answer{}
}

// writeArtpathRels is the target inside the project, as a path from its root, in each reading that puts it
// there: the file the system opens, by the names the disk holds and by those asked for, and the path as written. A
// relative target is taken from the root.
// unknown is set when a reading could not be taken for a reason other than that nothing is there.
func writeArtpathRels(w base.World, target string) (rels []string, unknown error) {
	add := func(rel string) {
		if rel != "" && !slices.Contains(rels, rel) {
			rels = append(rels, rel)
		}
	}
	if !strings.HasPrefix(target, "/") {
		target = w.Root + "/" + target
	}
	stored, asked, err := writeFileNamed(w, target)
	unknown = writeUnless(err)
	if err == nil {
		roots, err := writeRootNamed(w)
		if err != nil {
			unknown = writeUnless(err)
		}
		for _, r := range roots {
			for _, at := range []string{stored, asked} {
				if rel, ok := strings.CutPrefix(at, r); ok {
					add(rel)
				}
			}
		}
	}
	spelled := writeFolded(target)
	if rel, ok := strings.CutPrefix(spelled, writeFolded(w.Root)+"/"); ok {
		add(rel)
		return rels, unknown
	}
	// The root under another name of its own: the first directory above the target that is the root.
	for i := 1; i < len(spelled); i++ {
		if spelled[i] != '/' {
			continue
		}
		if same, err := w.FS.SameFile(spelled[:i], w.Root); err != nil {
			if unknown == nil {
				unknown = writeUnless(err)
			}
			break // nothing below a missing directory is the root
		} else if same {
			add(spelled[i+1:])
			break
		}
	}
	return rels, unknown
}

// writeArtpathBash reports, once each, the untracked files under the scan roots whose names carry the sprint
// and which the call's own text names. The call has run; nothing is undone. It starts no git for a call whose
// text holds no name that could be blamed. When the check of such a call could not be made, or not of every
// file, that is said each time.
func writeArtpathBash(w base.World, p Payload) Answer {
	command, _ := writeField(p, "command")
	texts := writeArtpathTexts(command, p.ToolResponse)
	if !writeArtpathWords(texts) {
		return Answer{}
	}
	unchecked := func(why string) Answer { return Answer{Feedback: writeArtpathUnchecked(why)} }
	active, unknown := writeArtpathActive(w)
	if unknown != nil {
		return unchecked(unknown.Error())
	}
	if !active {
		return Answer{}
	}
	roots, err := writeArtpathRoots(w)
	if err != nil {
		return unchecked(err.Error())
	}
	if len(roots) == 0 {
		return Answer{}
	}
	out := writeArtpathGit(w, "rev-parse", "--git-path", "ai-dlc-artifact-path-reported")
	marks := strings.TrimSuffix(string(out.Stdout), "\n")
	if out.Err == nil && out.Exit != 0 {
		if at, err := writeGitAbove(w, w.Root); at == "" && err == nil {
			return Answer{} // the project is in no checkout: nothing in it is untracked
		}
	}
	if out.Err != nil || out.Exit != 0 || marks == "" {
		return unchecked(writeGitWhy("rev-parse", out))
	}
	if !strings.HasPrefix(marks, "/") {
		marks = w.Root + "/" + marks
	}
	// The markers are read BEFORE the listing: a marker made after it is of a file the listing may not hold.
	marked := writeArtpathMarked(w, marks)

	args := []string{"ls-files", "-o", "--exclude-standard", "-z", "--"}
	for _, r := range roots {
		args = append(args, ":(literal)"+r)
	}
	out = writeArtpathGit(w, args...)
	if out.Err != nil || out.Exit != 0 {
		// Before the prune: an empty answer would read as "every marked file is gone".
		return unchecked(writeGitWhy("ls-files", out))
	}
	untracked := strings.Split(string(out.Stdout), "\x00")
	partial := len(out.Stderr) > 0
	writeArtpathPrune(w, marks, marked, untracked, partial)

	lines, why := "", ""
	if partial {
		why = "git ls-files did not list every file: " + strings.TrimRight(string(out.Stderr), "\n")
	}
	var ids []string
	read := false
	for _, u := range untracked {
		name := u[strings.LastIndexByte(u, '/')+1:]
		if !writeArtpathNamed(name) || !writeArtpathMentions(texts, name) {
			continue
		}
		at := w.Root + "/" + u
		if st, err := w.FS.Stat(at); err != nil {
			if err = writeUnless(err); err != nil {
				why = err.Error()
			}
			continue
		} else if !st.IsRegular {
			continue
		}
		if !read {
			ids, read = writeArtpathIDs(w), true
		}
		suggest, blamed := writeArtpathJudge(u, ids)
		if !blamed {
			continue
		}
		claimed, err := writeArtpathClaim(w, marks, u)
		if err != nil {
			why = "the marker of a report could not be written: " + err.Error()
			break // what cannot be marked is not reported; what was claimed before it still is
		}
		if claimed {
			lines += writeArtpathLine(u, suggest)
		}
	}
	feedback := ""
	if lines != "" {
		feedback = writeArtpathFeedback(lines)
	}
	if why != "" {
		if feedback != "" {
			feedback += "\n"
		}
		feedback += writeArtpathUnchecked(why)
	}
	return Answer{Feedback: feedback}
}

// A reported path is remembered as the directory <marks>/<key> holding the file `path`. A directory being
// made or taken down has a name of its own that starts with writeArtpathWork, then the process.
const writeArtpathWork = ".work-"

func writeArtpathWorkDir(w base.World, marks, key string) string {
	return marks + "/" + writeArtpathWork + strconv.Itoa(w.Pid) + "-" + key
}

// writeArtpathClaim makes the marker of p. claimed: this caller made it. Not claimed and no error: it was
// there. The directory is filled first and then renamed onto its name, which the system refuses when a
// filled directory holds it: of several callers one succeeds, and no marker is ever without its path.
func writeArtpathClaim(w base.World, marks, p string) (claimed bool, err error) {
	key := writeArtpathKey(p)
	at := marks + "/" + key
	if _, err := w.FS.Lstat(at); err == nil {
		return false, nil
	}
	work := writeArtpathWorkDir(w, marks, key)
	if err := w.FS.Mkdir(work, 0o755); err != nil {
		return false, err
	}
	if err = w.FS.WriteFile(work+"/path", []byte(p+"\n"), 0o644); err == nil {
		if err = w.FS.Rename(work, at); err == nil {
			return true, nil
		}
	}
	writeArtpathDrop(w, work)
	if _, there := w.FS.Lstat(at); there == nil {
		return false, nil
	}
	return false, err
}

// writeArtpathMarked is every marker's key and path. It also takes down what a process that is gone left half
// made.
func writeArtpathMarked(w base.World, marks string) map[string]string {
	marked := map[string]string{}
	names, _ := w.FS.ReadDir(marks)
	for _, name := range names {
		if rest, ok := strings.CutPrefix(name, writeArtpathWork); ok {
			pid, _, _ := strings.Cut(rest, "-")
			if n, err := strconv.Atoi(pid); err == nil && n != w.Pid {
				if _, alive := w.Alive(n); !alive {
					writeArtpathDrop(w, marks+"/"+name)
				}
			}
			continue
		}
		if st, err := w.FS.Stat(marks + "/" + name); err != nil || !st.IsDir {
			continue
		}
		b, _ := w.FS.ReadFile(marks + "/" + name + "/path")
		marked[name] = strings.TrimSuffix(string(b), "\n")
	}
	return marked
}

// writeArtpathPrune removes the markers whose file is no longer untracked, so that a file made again under the
// name is reported again. partial: git listed with a complaint, so a file it left out may still be there; its
// marker then goes only when the file is gone.
func writeArtpathPrune(w base.World, marks string, marked map[string]string, untracked []string, partial bool) {
	if len(marked) == 0 {
		return
	}
	still := map[string]bool{}
	for _, u := range untracked {
		still[u] = u != ""
	}
	for key, p := range marked {
		if still[p] {
			continue
		}
		if partial && p != "" {
			if _, err := w.FS.Lstat(w.Root + "/" + p); !errors.Is(err, fs.ErrNotExist) {
				continue
			}
		}
		// Off its name in one step, so that a claim made meanwhile never finds it half gone.
		work := writeArtpathWorkDir(w, marks, key)
		if w.FS.Rename(marks+"/"+key, work) == nil {
			writeArtpathDrop(w, work)
		}
	}
}

// writeArtpathDrop removes a directory of files.
func writeArtpathDrop(w base.World, dir string) {
	names, _ := w.FS.ReadDir(dir)
	for _, name := range names {
		_ = w.FS.Remove(dir + "/" + name)
	}
	_ = w.FS.Remove(dir)
}
