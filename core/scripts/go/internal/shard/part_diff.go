package shard

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// PartDiffMapVerb partitions a story diff for its reviewers.
const PartDiffMapVerb = "part diff map"

// PartDiffAnswer is what a diff map came to. Exactly one of Rows, Serial and Refused is set.
type PartDiffAnswer struct {
	Rows     []record.PartDiffRow
	Serial   string // why one reviewer takes the whole diff
	Refused  string // why there is no answer; nothing was written
	Exit     int    // with Refused: 1 the project's state refuses, 2 the question could not be asked or answered
	Manifest record.PartDiffManifest
}

func partDiffNo(exit int, format string, a ...any) PartDiffAnswer {
	return PartDiffAnswer{Refused: fmt.Sprintf(format, a...), Exit: exit}
}

// PartDiffMap makes the map of base..sha in a worktree and, with a shard directory, records a partition there.
// The captures list changes whether the diff partitions, never the map.
func PartDiffMap(w base.World, o PartDiffOptions) PartDiffAnswer {
	var captures map[string]bool
	if o.CapturesSet {
		data, ok := partDiffRead(w, o.Captures)
		if !ok {
			return partDiffNo(2, "--exclude-captures file %s is not a readable file; an unread list would exclude nothing and read exactly like one that matched nothing", base.ShownName(o.Captures))
		}
		captures = partDiffCaptures(data)
	}
	limits, fault := partDiffLimitsOf(o, w.Env(partDiffMinFilesEnv))
	if fault != "" {
		return partDiffNo(2, "%s", fault)
	}
	wt, fault := partDiffWorktree(w, o.Worktree)
	if fault != "" {
		return partDiffNo(2, "%s", fault)
	}
	if fault := partDiffShaFault(o.Sha); fault != "" {
		return partDiffNo(2, "%s", fault)
	}
	sha, ok := partDiffCommit(w, wt, o.Sha)
	if !ok {
		return partDiffNo(2, "frozen sha %s names no commit in %s", o.Sha, base.ShownName(wt))
	}
	if sha != o.Sha {
		return partDiffNo(2, "frozen sha %s resolves to %s; pass the commit object name itself", o.Sha, sha)
	}
	from, ok := partDiffCommit(w, wt, o.Base)
	if !ok {
		return partDiffNo(2, "base '%s' names no commit in %s", o.Base, base.ShownName(wt))
	}
	if exit := partDiffAncestor(w, wt, from, sha); exit != 0 {
		return partDiffNo(exit, "base %s is not an ancestor of the frozen sha %s; the two-dot range would charge the story with every commit on the base's side (pass the merge base)", from, sha)
	}
	roots, err := base.ArtifactScanRoots(w, wt, "")
	if err != nil {
		return partDiffNo(2, "the scan roots of %s could not be read: %v", base.ShownName(wt), err)
	}
	if partDiffFilled(roots) == 0 {
		return partDiffNo(2, "%s declares no scan root", base.ShownName(wt))
	}
	numstat, fault := partDiffNumstat(w, wt, from, sha)
	if fault != "" {
		return partDiffNo(2, "%s", fault)
	}
	files, stop, stopped := partDiffFiles(numstat, roots, limits, captures, o.CapturesSet)
	if stopped {
		return stop
	}

	m := record.PartDiffManifest{Worktree: wt, Base: from, Sha: sha, MinFiles: limits.MinFiles, MaxParts: limits.MaxParts}
	mapped, residue := files, []string(nil)
	if o.NarrowFrom != "" {
		var no PartDiffAnswer
		if mapped, residue, m.NarrowFrom, no = partDiffNarrowFrom(w, wt, from, sha, o.NarrowFrom, files); no.Refused != "" {
			return no
		}
	}
	rows, serial := partDiffPartition(mapped, residue, limits.MaxParts)
	if serial != "" {
		return PartDiffAnswer{Serial: serial}
	}
	if o.NarrowFrom != "" {
		whole, wholeSerial := partDiffSet(files, nil, limits.MaxParts)
		if why := partDiffNarrowTooWide(m.NarrowFrom, len(rows), len(whole), wholeSerial != ""); why != "" {
			return partDiffNo(1, "%s", why)
		}
	}
	m.Parts = rows
	if o.ShardDir != "" {
		dir, ok := partDiffReal(w, o.ShardDir, true)
		if !ok {
			return partDiffNo(2, "cannot create %s", base.ShownName(o.ShardDir))
		}
		if err := record.PartDiffManifestWriteSaid(w, dir, o.ShardDir, m); err != nil {
			exit := 2
			if errors.Is(err, record.ErrPartDiffManifestDiffers) {
				exit = 1
			}
			return partDiffNo(exit, "%s", err.Error())
		}
	}
	return PartDiffAnswer{Rows: rows, Manifest: m}
}

// partDiffNarrowFrom reads the prior review and splits the reviewable files by it. rel is the prior's path in
// its own work tree. No captures list is handed on: a merge makes this split again and has none.
func partDiffNarrowFrom(w base.World, wt, from, sha, prior string, files []partDiffFile) (in []partDiffFile, residue []string, rel string, no PartDiffAnswer) {
	stop := func(exit int, format string, a ...any) ([]partDiffFile, []string, string, PartDiffAnswer) {
		return nil, nil, "", partDiffNo(exit, format, a...)
	}
	if _, ok := partDiffRead(w, prior); !ok {
		return stop(2, "--narrow-from file %s is not a readable file", base.ShownName(prior))
	}
	dir, abs, ok := partDiffNamed(w, prior)
	if !ok {
		return stop(2, "cannot enter the directory of --narrow-from %s", base.ShownName(prior))
	}
	top := partDiffGit(w, dir, "rev-parse", "--show-toplevel")
	topDir, err := "", error(nil)
	if top.Err == nil && top.Exit == 0 {
		_, topDir, err = base.PhysicalPathAsked(w.FS, w.Cwd, partDiffText(top.Stdout))
	}
	if err != nil || top.Err != nil || topDir == "" && partDirUnderGit(w, dir) {
		return stop(2, "git cannot name the work tree that holds --narrow-from %s", base.ShownName(abs))
	}
	if topDir == "" {
		return stop(1, "--narrow-from file %s is not inside a git work tree, so the manifest cannot record it repo-relative", base.ShownName(abs))
	}
	rel = strings.TrimPrefix(abs, topDir+"/")
	n := PartNarrow(w, wt, abs, sha, "")
	if n.Word != PartRouteNarrow {
		return stop(1, "--narrow-from %s does not narrow (--narrow answered '%s'); run the full re-review partition", base.ShownName(rel), partDiffFirstLine([]byte(n.Line)))
	}
	if n.Base != from {
		return stop(1, "--narrow-from: the base %s is not the prior's reviewed-sha %s; a narrowed partition is of the delta from it", from, n.Base)
	}
	in, residue, ok = partDiffNarrow(files, n.Named)
	if !ok {
		return stop(1, "the named parts and the residue part do not hold every reviewable file exactly once; a narrowed map would drop a reworked file")
	}
	return in, residue, rel, no
}

// partDiffGit runs git in a worktree, for the repository the worktree is in.
func partDiffGit(w base.World, wt string, args ...string) base.Out {
	return base.GitWorld(w).Run(base.Cmd{Argv: append([]string{"git", "-C", wt}, args...), Env: []string{"LC_ALL=C"}})
}

// partDiffNumstat is what git prints for the files of from..sha and their changed lines.
func partDiffNumstat(w base.World, wt, from, sha string) (numstat []byte, fault string) {
	got := partDiffGit(w, wt, "-c", "core.quotePath=false", "diff", "--numstat", "--no-relative", "--no-renames", "--no-textconv", "--no-ext-diff", from+".."+sha)
	if got.Err != nil || got.Exit != 0 {
		return nil, fmt.Sprintf("git diff --numstat %s..%s failed in %s: %s", from, sha, base.ShownName(wt), base.ShownName(partDiffFirstLine(got.Stderr)))
	}
	return got.Stdout, ""
}

// partDiffText is a command's answer without its last newlines.
func partDiffText(out []byte) string { return strings.TrimRight(string(out), "\n") }

// partDiffCommit resolves a name to a commit's full object name.
func partDiffCommit(w base.World, wt, name string) (string, bool) {
	out := partDiffGit(w, wt, "rev-parse", "--verify", "--quiet", name+"^{commit}")
	return partDiffText(out.Stdout), out.Err == nil && out.Exit == 0
}

// partDiffAncestor is 0 when a is an ancestor of b (or b itself), 1 when it is not, 2 when git could not say.
func partDiffAncestor(w base.World, wt, a, b string) int {
	switch out := partDiffGit(w, wt, "merge-base", "--is-ancestor", a, b); {
	case out.Err != nil || out.Exit > 1 || out.Exit < 0:
		return 2
	default:
		return out.Exit
	}
}

// partDiffReal is the physical path a caller's words lead to, as the system opens them: a ".." after a link is
// taken from where the link leads. The World's own calls take it as text and open another file, so every path a
// caller names goes through here once. ok is false when no program could open it. With toMake the path is a
// directory to be made, and a missing part of it is taken as made. Every name in it is as it was asked for: a
// partition asked for by another name than the stored one is another partition.
func partDiffReal(w base.World, p string, toMake bool) (at string, ok bool) {
	if p == "" {
		return "", false
	}
	if !strings.HasPrefix(p, "/") {
		p = w.Cwd + "/" + p
	}
	isDir := true
	for _, part := range strings.Split(p, "/")[1:] {
		if !isDir {
			return "", false
		}
		switch part {
		case "", ".":
			continue
		case "..":
			// A directory that may not be searched has no ".." to take, as for the system.
			if _, err := w.FS.Lstat(at + "/.search"); err != nil && !base.NothingThere(err) {
				return "", false
			}
			at = at[:max(strings.LastIndexByte(at, '/'), 0)]
			continue
		}
		next := at + "/" + part
		st, err := w.FS.Stat(next)
		switch {
		case err == nil:
			if _, at, err = base.PhysicalPathAsked(w.FS, w.Cwd, next); err != nil {
				return "", false
			}
			at, isDir = strings.TrimSuffix(at, "/"), st.IsDir
		case toMake && errors.Is(err, fs.ErrNotExist):
			if _, gone := w.FS.Lstat(next); !base.NothingThere(gone) {
				return "", false // a link that leads nowhere, or a name that cannot be looked at: nothing can be made there
			}
			at = next
		default:
			return "", false
		}
	}
	if at == "" {
		return "/", true
	}
	return at, true
}

// partDiffRead reads a file a caller named. A directory, a missing file and an unreadable one are not ok.
func partDiffRead(w base.World, p string) ([]byte, bool) {
	real, ok := partDiffReal(w, p, false)
	if !ok {
		return nil, false
	}
	if st, err := w.FS.Stat(real); err != nil || st.IsDir {
		return nil, false
	}
	data, err := w.FS.ReadFile(real)
	return data, err == nil
}

// partDiffNamed is a file a caller named, under its own name in the physical path of its directory.
func partDiffNamed(w base.World, p string) (dir, abs string, ok bool) {
	under, name := ".", p
	if i := strings.LastIndexByte(p, '/'); i >= 0 {
		under, name = p[:i+1], p[i+1:]
	}
	if dir, ok = partDiffReal(w, under, false); !ok {
		return "", "", false
	}
	return dir, strings.TrimSuffix(dir, "/") + "/" + name, true
}

// partDiffWorktree is the physical path of a directory git can work in. A caller's GIT_DIR of another repository is a
// fault.
func partDiffWorktree(w base.World, p string) (wt, fault string) {
	wt, ok := partDiffReal(w, p, false)
	if !ok {
		return "", "no worktree directory at " + base.ShownName(p)
	}
	if st, err := w.FS.Stat(wt); err != nil || !st.IsDir {
		return "", "no worktree directory at " + base.ShownName(p)
	}
	if _, err := base.OwnGitWorld(w, wt); err != nil {
		return "", err.Error()
	}
	if out := partDiffGit(w, wt, "rev-parse", "--git-dir"); out.Err != nil || out.Exit != 0 {
		return "", base.ShownName(wt) + " is not inside a git repository"
	}
	return wt, ""
}

func partDiffMapRun(w base.World, args []string) base.Result {
	o, fault := partDiffArgs(args)
	if fault != "" {
		return base.Refuse(w, "%s%s", partDiffRefusedPrefix, base.ShownName(fault))
	}
	a := PartDiffMap(w, o)
	switch {
	case a.Refused != "":
		fmt.Fprintf(w.Stderr, "%s%s\n", partDiffRefusedPrefix, base.ShownName(a.Refused))
		return base.Result{Exit: a.Exit}
	case a.Serial != "":
		fmt.Fprintf(w.Stdout, "SERIAL: %s\n", a.Serial)
		return base.Result{Values: map[string]string{"serial": a.Serial}}
	}
	for _, r := range a.Rows {
		fmt.Fprintln(w.Stdout, r.Line())
	}
	return base.Result{}
}

func init() {
	base.Register(base.Verb{Name: PartDiffMapVerb, Usage: partDiffMapUsage, Run: partDiffMapRun})
}
