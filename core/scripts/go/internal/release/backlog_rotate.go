package release

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"time"

	"ai-dlc/internal/base"
)

// Rotation: closed entries leave the live backlog for its archive. It moves and never deletes, and an
// entry leaves only when its close holds: its receipt, and the commit or release its close line names.

// backlogRotateWait is how long an apply waits for another apply's lock.
const backlogRotateWait = 2 * time.Minute

// backlogRefuse prints a refusal and returns Exit 1 with its outcome word.
func backlogRefuse(w base.World, outcome, head string, lines []string) base.Result {
	fmt.Fprintf(w.Stderr, "backlog rotate: REFUSED (%s): %s\n", outcome, base.ShownName(head))
	for _, l := range lines {
		fmt.Fprintf(w.Stderr, "  %s\n", base.ShownName(l))
	}
	fmt.Fprintln(w.Stderr, "  Nothing was moved and nothing was written.")
	return base.Result{Exit: 1, Values: map[string]string{"outcome": outcome}}
}

// backlogCannot prints why the verb could not run and returns Exit 2.
func backlogCannot(w base.World, verb string, format string, a ...any) base.Result {
	fmt.Fprintf(w.Stderr, "%s: %s\n", verb, base.ShownName(fmt.Sprintf(format, a...)))
	return base.Result{Exit: 2}
}

// backlogLabels joins entry labels with spaces.
func backlogLabels(es []backlogEntry) string {
	out := make([]string, len(es))
	for i, e := range es {
		out[i] = e.Label
	}
	return strings.Join(out, " ")
}

// BacklogRotate reports or makes a rotation. The first word of args is `report` or `apply`; then an
// optional ledger path and an optional `--archive <path>`. With no ledger it is the live backlog under the
// World's root, and the archive is the file beside the ledger. `report` writes nothing. `apply` writes the
// archive, then the live file, under one lock; run again after a stop between the two it finishes the move
// and doubles nothing. The live file keeps the count of empty lines it ended in.
//
// Exit 0: moved, or would move (Values "moved": the labels; "pending": entries closed for a release that
// is not out; "outcome": "completed" when it finished an interrupted move). Exit 0 with SKIP `empty`: no
// entry is closed. Exit 1 with Values "outcome": `fence`, `no-outcome`, `receipt`, `sha`, `changelog`,
// `conservation`, `marker`, `archive-is-ledger`. Exit 2: it could not run.
func BacklogRotate(w base.World, args []string) base.Result {
	const verb = "backlog rotate"
	if w.Layout != base.Distribution {
		return backlogCannot(w, verb, "this tree is not the distribution; nothing was read")
	}
	if len(args) == 0 || (args[0] != "report" && args[0] != "apply") {
		return backlogCannot(w, verb, "the first word must be report or apply")
	}
	apply := args[0] == "apply"
	ledgerArg, archiveArg := "", ""
	for i := 1; i < len(args); i++ {
		switch {
		case args[i] == "--archive":
			if i+1 >= len(args) || args[i+1] == "" {
				return backlogCannot(w, verb, "--archive needs a path")
			}
			archiveArg = args[i+1]
			i++
		case strings.HasPrefix(args[i], "-"):
			return backlogCannot(w, verb, "unknown option %s", args[i])
		case ledgerArg != "":
			return backlogCannot(w, verb, "more than one ledger named")
		default:
			ledgerArg = args[i]
		}
	}
	l, err := backlogLedgerOpen(w, ledgerArg)
	if err != nil {
		return backlogCannot(w, verb, "%v", err)
	}
	archive := filepath.Join(l.Dir, "backlog.archive"+backlogMD)
	if archiveArg != "" {
		if archive, err = base.PhysicalFile(w.FS, w.Cwd, archiveArg); err != nil {
			return backlogCannot(w, verb, "the archive %s cannot be resolved: %v", archiveArg, err)
		}
	}
	archiveRaw, hadArchive, err := backlogReadArchive(w, archive)
	if err != nil {
		return backlogCannot(w, verb, "%v", err)
	}
	if archive == l.Path {
		return backlogRefuse(w, "archive-is-ledger", "the archive path names the ledger itself", nil)
	}
	if hadArchive {
		same, err := w.FS.SameFile(l.Path, archive)
		if err != nil {
			return backlogCannot(w, verb, "the archive %s cannot be compared with the ledger: %v", archive, err)
		}
		if same {
			return backlogRefuse(w, "archive-is-ledger", "the archive path names the ledger itself", nil)
		}
	}
	for _, p := range []string{l.Path, archive} {
		if info, err := w.FS.Lstat(p); err == nil && info.IsLink {
			return backlogCannot(w, verb, "%s is a symbolic link, and a move would put a plain file in its place; name the file it points to", p)
		}
	}

	if f := backlogFenceFindings(l.Doc); len(f) > 0 {
		return backlogRefuse(w, "fence", "the ledger "+l.Path+" cannot be cut safely", f)
	}
	split := backlogCut(l.Doc)
	for _, e := range split.Pending {
		v := "the release its close line names"
		if e.PendingVersion != "" {
			v = "v" + e.PendingVersion
		}
		fmt.Fprintf(w.Stdout, "  %s  PENDING, not moved: %s is not out yet (the tree is at %s)\n", e.Label, v, l.Version)
	}
	if len(split.NoOutcome) > 0 {
		return backlogRefuse(w, "no-outcome", "an efficiency close carries no line opening `Outcome measured:` and no line "+backlogDroppedForm, split.NoOutcome)
	}
	values := map[string]string{"moved": backlogLabels(split.Entries), "pending": backlogLabels(split.Pending)}
	if len(split.Entries) == 0 {
		fmt.Fprintln(w.Stdout, "backlog rotate: no entry is closed; nothing to move.")
		return base.Result{Status: "SKIP", Reason: "empty", Values: values}
	}
	if len(l.Raw) > 0 && l.Raw[len(l.Raw)-1] != '\n' {
		return backlogRefuse(w, "conservation", "the ledger's last line has no newline, so its lines cannot be counted once each; end the file with a newline", nil)
	}
	if !backlogConserved(split.Live, split.Moved, len(l.Doc.Lines)) {
		return backlogRefuse(w, "conservation", "the split does not account for every line of the ledger once", nil)
	}
	labels := map[string]bool{}
	for _, e := range split.Entries {
		if labels[e.Label] {
			return backlogRefuse(w, "conservation", "two entries to move carry the id "+e.Label+", so the archive would hold it twice; give one of them its own id", nil)
		}
		labels[e.Label] = true
	}
	movedLines := backlogPick(l.Doc.Lines, split.Moved)
	if _, done := backlogArchiveAfter(archiveRaw, hadArchive, backlogJoin(movedLines)); hadArchive && !done {
		var twice []string
		for _, e := range split.Entries {
			if backlogArchiveHolds(archiveRaw, l.Doc.Lines[e.Start:e.End]) {
				twice = append(twice, e.Label+"  its text is already in "+archive)
			}
		}
		if len(twice) > 0 {
			return backlogRefuse(w, "conservation", "an entry to move is already in the archive, and the archive does not end with the whole set to move, so an earlier move cannot be finished as it stands and a move would write the entry twice; take the entry's copy out of the archive, or out of the ledger", twice)
		}
	}
	fmt.Fprintf(w.Stdout, "backlog rotate: %d closed entr(y|ies) to move to %s\n", len(split.Entries), base.ShownName(archive))
	for _, e := range split.Entries {
		fmt.Fprintf(w.Stdout, "  %s\n", base.ShownName(l.Doc.Lines[e.Start]))
	}
	if split.LiveEntries == 0 {
		if census := backlogCensus(movedLines); len(census) > len(split.Entries) {
			return backlogRefuse(w, "marker", fmt.Sprintf("this move empties the ledger, but the moved set holds %d lines that open like a backlog entry against %d entr(y|ies) moved; one of them is an entry the grammar cannot see", len(census), len(split.Entries)), census)
		}
	}
	liveLines, marked := backlogRemainder(backlogPick(l.Doc.Lines, split.Live), backlogTrailing(l.Doc.Lines), split.LiveEntries)
	liveOut := backlogJoin(liveLines)
	if split.LiveEntries == 0 {
		if !BacklogDeclaredEmpty(liveOut) {
			return backlogRefuse(w, "marker", "no entry would stay, but what stays cannot be declared empty: a backlog id is still written in it, or the marker is not its last line", nil)
		}
		note := ""
		if marked {
			note = " (added)"
		}
		fmt.Fprintf(w.Stdout, "  no entry stays; the live file ends in the empty marker%s.\n", note)
	}

	// The evidence of every entry that would leave. Receipts run here, before any lock is taken.
	var refused []string
	outcome := ""
	worse := func(o string) {
		rank := map[string]int{"": 0, "changelog": 1, "sha": 2, "receipt": 3}
		if rank[o] > rank[outcome] {
			outcome = o
		}
	}
	fmt.Fprintln(w.Stdout, "  evidence of the entries to move:")
	for _, e := range split.Entries {
		row, err := backlogRunReceipt(w, l.Top, e)
		if err != nil {
			return backlogCannot(w, verb, "%v", err)
		}
		if row.Class != BacklogCloseCandidate && row.Class != BacklogHandReview {
			refused = append(refused, e.Label+"  "+row.Class+": "+row.Detail)
			worse("receipt")
		}
		sha, version, _ := BacklogLandedForm(e.Landed)
		named := ""
		switch {
		case sha != "":
			got := backlogGit(w, l.Dir, "cat-file", "-e", sha+"^{commit}")
			if got.Err != nil {
				return backlogCannot(w, verb, "git could not be started: %v", got.Err)
			}
			named = "sha " + sha + " resolves"
			if got.Exit != 0 {
				named = "sha " + sha + " does not resolve"
				refused = append(refused, e.Label+"  its close line's "+named+", so it attests to no commit of this repository")
				worse("sha")
			}
		case version != "":
			changelog, err := w.FS.ReadFile(filepath.Join(l.Top, "CHANGELOG"+backlogMD))
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				return backlogCannot(w, verb, "the changelog of %s cannot be read: %v", l.Top, err)
			}
			named = "no sha, v" + version
			if !backlogHeading(changelog, version) {
				named = "no sha, and v" + version + " has no heading in the changelog"
				refused = append(refused, e.Label+"  its close line names "+named)
				worse("changelog")
			}
		default:
			named = "no sha and no version in an accepted form"
			refused = append(refused, e.Label+"  its close line names "+named)
			worse("sha")
		}
		fmt.Fprintf(w.Stdout, "  %s  %s  [%s]\n", e.Label, row.Class, named)
	}
	if len(refused) > 0 {
		return backlogRefuse(w, outcome, "an entry is closed in form, but its evidence does not hold", refused)
	}
	if !apply {
		fmt.Fprintln(w.Stdout, "  (report only)")
		return base.Result{Values: values}
	}

	common := backlogGit(w, l.Dir, "rev-parse", "--git-common-dir")
	if common.Err != nil || common.Exit != 0 {
		return backlogCannot(w, verb, "the git directory of %s cannot be found", l.Dir)
	}
	commonDir := strings.TrimRight(string(common.Stdout), "\n")
	if !strings.HasPrefix(commonDir, "/") {
		commonDir = filepath.Join(l.Dir, commonDir)
	}
	unlock, err := w.Lock(base.LockSpec{Dir: filepath.Join(commonDir, "ai-dlc-backlog-rotate.lock"), Wait: backlogRotateWait})
	if err != nil {
		return backlogCannot(w, verb, "the rotation lock could not be taken: %v", err)
	}
	defer unlock()
	again, err := w.FS.ReadFile(l.Path)
	if err != nil || !bytes.Equal(again, l.Raw) {
		return backlogCannot(w, verb, "the ledger %s changed while its receipts ran; nothing was written, run it again", l.Path)
	}
	archiveNow, hadNow, err := backlogReadArchive(w, archive)
	if err != nil {
		return backlogCannot(w, verb, "%v", err)
	}
	if hadNow != hadArchive || !bytes.Equal(archiveNow, archiveRaw) {
		return backlogCannot(w, verb, "the archive %s changed while the receipts ran; nothing was written, run it again", archive)
	}
	archiveOut, done := backlogArchiveAfter(archiveNow, hadNow, backlogJoin(movedLines))
	if !done {
		if err := w.FS.WriteFile(archive, archiveOut, backlogMode(w, archive)); err != nil {
			return backlogCannot(w, verb, "the archive %s could not be written; the ledger is untouched: %v", archive, err)
		}
	}
	if err := w.FS.WriteFile(l.Path, liveOut, backlogMode(w, l.Path)); err != nil {
		return backlogCannot(w, verb, "the archive holds the moved entries but the ledger %s could not be written: %v; run it again to finish", l.Path, err)
	}
	if done {
		values["outcome"] = "completed"
		fmt.Fprintf(w.Stdout, "  applied: the archive already ended with these %d entr(y|ies); they are now out of %s\n", len(split.Entries), base.ShownName(l.Path))
	} else {
		fmt.Fprintf(w.Stdout, "  applied: %d entr(y|ies) added to %s and taken out of %s\n", len(split.Entries), base.ShownName(archive), base.ShownName(l.Path))
	}
	return base.Result{Values: values}
}

// backlogReadArchive reads an archive that may not exist yet.
func backlogReadArchive(w base.World, path string) (data []byte, had bool, err error) {
	info, err := w.FS.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil || !info.IsRegular {
		return nil, false, fmt.Errorf("the archive %s is not a readable file", path)
	}
	data, err = w.FS.ReadFile(path)
	if err != nil {
		return nil, false, fmt.Errorf("the archive %s cannot be read: %v", path, err)
	}
	return data, true, nil
}

// backlogMode is the mode a file is written with: the one it has, or rw-r--r-- for a new file.
func backlogMode(w base.World, path string) uint32 {
	if info, err := w.FS.Stat(path); err == nil {
		return info.Mode & 0o777
	}
	return 0o644
}
