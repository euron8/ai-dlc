package hooks

import (
	"errors"
	"io/fs"
	"slices"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/state"
)

// writeArtpathGitUnset is dropped from the environment of every git started here: an inherited value would
// point the question at another repository, or change what a pathspec means.
var writeArtpathGitUnset = base.GitVars()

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

// writeArtpathRules is what the project declares: nothing and no error when it has no grammar. An error with no roots
// means that they are not known; one beside roots, that the areas or the ids are not. Ids that could not be read exempt
// no file.
func writeArtpathRules(w base.World) (state.SyncPathsRules, error) {
	r, _, err := state.SyncPathsDeclared(w, "")
	if err != nil && len(r.Roots) == 0 {
		if _, none := base.ArtifactGrammarFile(w, w.Root, ""); none != nil {
			return state.SyncPathsRules{}, nil
		}
	}
	return r, err
}

// writeArtpathTaken is why a Write cannot simply go to dest, "" when it can: something is there, or a file stands where a
// directory above it has to be. A link above it is followed, as the writing tool follows it.
func writeArtpathTaken(w base.World, dest string) string {
	st, err := w.FS.Lstat(w.Root + "/" + dest)
	switch {
	case err == nil && st.IsDir:
		return "a directory is there, so the file needs another name"
	case err == nil && st.IsLink:
		return "a link is there already. See what it leads to, and settle which of the two is the artifact"
	case err == nil:
		return "a file is there already, and a Write there replaces it. Read that one and settle which of the two is the artifact"
	case !base.NothingThere(err):
		return "whether a file is there could not be told: " + err.Error()
	}
	for i := len(dest) - 1; i > 0; i-- {
		if dest[i] != '/' {
			continue
		}
		if st, err := w.FS.Stat(w.Root + "/" + dest[:i]); err == nil {
			if !st.IsDir {
				return dest[:i] + " is a file, and has to be a directory first"
			}
			break
		}
	}
	return ""
}

// writeArtpathWrite refuses a Write whose target is under a scan root, is not ignored by git, and carries the
// path's one sprint in its file name. It says where the file belongs, or why that cannot be told. It has no objection
// in a project with no stamp or no grammar, and to a target outside the project. A name that carries the sprint is refused too when something the answer rests on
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
	rules, unruled := writeArtpathRules(w)
	if unknown == nil && len(rules.Roots) == 0 {
		unknown = unruled
	}
	for _, rel := range rels {
		if !writeArtpathUnder(rules.Asked, rel) || !writeArtpathBlamed(rel, rules.NotSprint) {
			continue
		}
		if out := writeArtpathGit(w, "check-ignore", "-q", "--", rel); out.Err == nil && out.Exit == 0 {
			continue
		}
		at := writeArtpathPlaceOf(rules, unruled, rel, writeArtpathContent(p))
		if at.Dest != "" {
			at.Why = writeArtpathTaken(w, at.Dest)
		}
		return Answer{
			Deny:    writeArtpathDeny(rel, at),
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
	rules, unruled := writeArtpathRules(w)
	if len(rules.Roots) == 0 {
		if unruled != nil {
			return unchecked(unruled.Error())
		}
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
	for _, r := range rules.Asked {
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
	var found []string // the files with no report yet, in the listing's order
	for _, u := range untracked {
		name := u[strings.LastIndexByte(u, '/')+1:]
		if !writeArtpathNamed(name) || !writeArtpathMentions(texts, name) || marked[writeArtpathKey(u)] == u {
			continue
		}
		there, err := writeArtpathThere(w, u)
		if err != nil {
			why = err.Error()
		}
		if there && writeArtpathBlamed(u, rules.NotSprint) {
			found = append(found, u)
		}
	}
	var places map[string]writeArtpathPlace
	if len(found) > 0 {
		places = writeArtpathPlaces(w, rules, unruled, untracked)
	}
	for _, u := range found {
		at := places[u]
		if !at.Unread {
			claimed, err := writeArtpathClaim(w, marks, u)
			if err != nil {
				why = "the marker of a report could not be written: " + err.Error()
				break // what cannot be marked is not reported; what was claimed before it still is
			}
			if !claimed {
				continue
			}
		}
		lines += writeArtpathLine(u, at)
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

// writeArtpathThere: a listed path leads to a regular file.
func writeArtpathThere(w base.World, rel string) (bool, error) {
	st, err := w.FS.Stat(w.Root + "/" + rel)
	return err == nil && st.IsRegular, writeUnless(err)
}

// writeArtpathPlaces is the place of every misnamed untracked file, not only of those a call names: one that is not
// reported now, or was in an earlier call, can need the same destination, and neither then gets it.
func writeArtpathPlaces(w base.World, rules state.SyncPathsRules, unruled error, untracked []string) map[string]writeArtpathPlace {
	places := map[string]writeArtpathPlace{}
	var moves []state.SyncPathsMove
	for _, u := range untracked {
		if !writeArtpathBlamed(u, rules.NotSprint) {
			continue
		}
		var h state.SyncPathsHeader
		if unruled == nil && checks.ArtpathLegacyStory(u) {
			h = state.SyncPathsHeaderOf(w, u)
		}
		at := writeArtpathPlaceOf(rules, unruled, u, h)
		if at.Unread && unruled == nil {
			// Of a link the answer never changes, so it is said once.
			if st, err := w.FS.Lstat(w.Root + "/" + u); err == nil && st.IsLink {
				at = writeArtpathPlace{Why: "it is a symbolic link, which `" + base.Command(state.SyncArtifactPathsVerb) + "` neither reads nor moves"}
			}
		}
		places[u] = at
		if there, err := writeArtpathThere(w, u); at.Dest != "" && (there || err != nil) {
			moves = append(moves, state.SyncPathsMove{Src: u, Dest: at.Dest})
		}
	}
	for u, why := range state.SyncPathsBlocked(w, moves) {
		at := places[u]
		at.Why = why
		places[u] = at
	}
	return places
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
		b, _ := base.ReadPlain(w.FS, marks+"/"+name+"/path")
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
