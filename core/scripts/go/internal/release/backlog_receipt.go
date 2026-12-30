package release

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// Running receipts: the one place a `verify:` line is acted on.

// backlogGitUnset is what a receipt's shell, and every git this unit starts, must not inherit: a caller's
// repository, index or injected configuration.
var backlogGitUnset = append(base.GitVars(), "GIT_CONFIG_PARAMETERS", "GIT_CONFIG_COUNT", "GIT_CONFIG_KEY_0", "GIT_CONFIG_VALUE_0")

// backlogGitEnv is what every git this package starts is given: an object is read as it is, never as what `git
// replace` or a grafts file puts in its place, and git's words are not translated.
var backlogGitEnv = []string{"LC_ALL=C", "GIT_NO_REPLACE_OBJECTS=1", "GIT_GRAFT_FILE=/dev/null/ai-dlc-no-grafts"}

// backlogGit runs git in dir with the caller's git variables dropped.
func backlogGit(w base.World, dir string, args ...string) base.Out {
	return w.Run(base.Cmd{Dir: dir, Argv: append([]string{"git"}, args...), Unset: backlogGitUnset, Env: backlogGitEnv})
}

// backlogCommit is the full id of the commit a name leads to; is is false when it leads to none. The error is a git that
// did not say: it ends with 1 for a name that leads to no commit, and with more when it fails.
func backlogCommit(w base.World, dir, name string) (id string, is bool, err error) {
	out := backlogGit(w, dir, "rev-parse", "--verify", "--quiet", name+"^{commit}")
	switch {
	case out.Err == nil && out.Exit == 0:
		return strings.TrimRight(string(out.Stdout), "\n"), true, nil
	case out.Err == nil && out.Exit == 1 && !record.ObjectUnread(out):
		o, unread := record.RefUnread(func(args ...string) base.Out { return backlogGit(w, dir, args...) }, name)
		if !unread {
			return "", false, nil
		}
		out = o
	}
	return "", false, fmt.Errorf("git could not look for the commit %s%s", name, base.GitSaid(out))
}

// backlogLedger is a ledger found and read: where it is, the tree it belongs to, and its parse.
type backlogLedger struct {
	Path    string // the file, every link in its directory resolved
	Dir     string // its directory
	Top     string // the top of the git tree it sits in, asked once: a receipt that moves the tree ends it, and the next git there fails
	Version string // that tree's version
	Raw     []byte
	Doc     backlogDoc
}

// backlogDefaultLedger is the live backlog of a tree.
func backlogDefaultLedger(root string) string {
	return filepath.Join(root, backlogDocs, "backlog"+backlogMD)
}

// backlogLedgerOpen finds and reads a ledger. An empty name is the live backlog under the World's root. Every
// failure is a reason the caller could not run.
func backlogLedgerOpen(w base.World, name string) (backlogLedger, error) {
	var l backlogLedger
	if name == "" {
		name = backlogDefaultLedger(w.Root)
	}
	p, err := base.PhysicalFile(w.FS, w.Cwd, name)
	if err != nil {
		return l, fmt.Errorf("the ledger %s cannot be resolved: %v", name, err)
	}
	info, err := w.FS.Stat(p)
	if err != nil || !info.IsRegular {
		return l, fmt.Errorf("the ledger %s is not a readable file", p)
	}
	raw, err := w.FS.ReadFile(p)
	if err != nil {
		return l, fmt.Errorf("the ledger %s cannot be read: %v", p, err)
	}
	if !backlogText(raw) {
		return l, fmt.Errorf("the ledger %s holds bytes that are not UTF-8 text; nothing in it was judged", p)
	}
	l.Path, l.Dir, l.Raw = p, filepath.Dir(p), raw
	top := backlogGit(w, l.Dir, "rev-parse", "--show-toplevel")
	if top.Err != nil || top.Exit != 0 {
		return l, fmt.Errorf("git does not say which tree the ledger %s is in, so no receipt and no sha can be judged%s", p, base.GitSaid(top))
	}
	l.Top = strings.TrimRight(string(top.Stdout), "\n")
	vf, err := w.FS.ReadFile(filepath.Join(l.Top, "VERSION"))
	if err != nil {
		return l, fmt.Errorf("the tree %s has no readable version file: %v", l.Top, err)
	}
	v, ok := backlogVersionOf(vf)
	if !ok {
		return l, fmt.Errorf("the version file of %s does not hold a version of digits and dots", l.Top)
	}
	l.Version = v
	l.Doc = backlogParse(raw, v)
	return l, nil
}

// backlogRunReceipt answers for one entry, running what its receipt names in the ledger's tree. An error
// means the receipt could not be started at all.
func backlogRunReceipt(w base.World, top string, e backlogEntry) (BacklogRow, error) {
	plan := backlogReceiptRead(e)
	switch plan.Kind {
	case backlogReceiptShell:
		parse := w.Run(base.Cmd{Dir: top, Argv: []string{"bash", "-n", "-c", backlogShellWrap(plan.Text)}, Unset: backlogGitUnset})
		if parse.Err != nil {
			return BacklogRow{}, fmt.Errorf("the shell could not be started for %s: %v", e.Label, parse.Err)
		}
		if parse.Exit != 0 {
			return BacklogRow{Class: BacklogNeedsReview, Label: e.Label, Detail: "unresolved: the sh receipt does not parse as one line; it was not run. Write it on one line"}, nil
		}
		run := w.Run(base.Cmd{
			Dir:    top,
			Argv:   []string{"bash", "-c", `set -uo pipefail; eval "$1"`, backlogReceiptName, plan.Text},
			Unset:  backlogGitUnset,
			Env:    goTestEnv(w),
			Stdout: io.Discard,
		})
		if run.Err != nil {
			return BacklogRow{}, fmt.Errorf("the receipt of %s could not be run: %v", e.Label, run.Err)
		}
		return backlogShellRow(e.Label, run.Exit, run.Stderr), nil
	case backlogReceiptHas, backlogReceiptLacks:
		p := filepath.Join(top, plan.Path)
		info, err := w.FS.Stat(p)
		if err != nil || !info.IsRegular {
			return BacklogRow{Class: BacklogNeedsReview, Label: e.Label, Detail: "unresolved: '" + plan.Path + "' is not a file in this tree"}, nil
		}
		data, err := w.FS.ReadFile(p)
		if err != nil {
			return BacklogRow{}, fmt.Errorf("the file %s named by %s cannot be read: %v", p, e.Label, err)
		}
		if !backlogText(data) {
			return BacklogRow{Class: BacklogNeedsReview, Label: e.Label, Detail: "unresolved: '" + plan.Path + "' holds bytes that are not UTF-8 text, so what it holds cannot be read line by line"}, nil
		}
		return backlogAnchorRow(e.Label, plan.Kind, plan.Path, backlogHolds(data, plan.Anchor)), nil
	}
	return plan.Row, nil
}

// backlogHolds says whether one line of a file holds the anchor.
func backlogHolds(data []byte, anchor string) bool {
	for _, line := range bytes.Split(data, []byte("\n")) {
		if bytes.Contains(line, []byte(anchor)) {
			return true
		}
	}
	return false
}

// errBacklogNoEntries is BacklogReverify's error for a ledger that holds no entry and is not declared empty.
var errBacklogNoEntries = errors.New("the ledger holds no entry and is not declared empty: an empty reading is not a clean one")

// BacklogReverify reads a ledger ("" is the live backlog under the World's root) and answers one row per
// entry, in order, running each open entry's receipt in the ledger's tree. A closed entry is reported
// ALREADY-CLOSED and one waiting for its release PENDING, their receipts not run; with closedToo the
// receipt of every entry is run. A ledger declared empty gives no row and no error. It writes nothing.
func BacklogReverify(w base.World, ledger string, closedToo bool) ([]BacklogRow, error) {
	l, err := backlogLedgerOpen(w, ledger)
	if err != nil {
		return nil, err
	}
	if len(l.Doc.Entries) == 0 {
		if BacklogDeclaredEmpty(l.Raw) {
			return nil, nil
		}
		return nil, errBacklogNoEntries
	}
	rows := make([]BacklogRow, 0, len(l.Doc.Entries))
	for _, e := range l.Doc.Entries {
		if !closedToo {
			switch e.State {
			case backlogClosed:
				rows = append(rows, BacklogRow{Class: BacklogAlreadyClosed, Label: e.Label, Detail: "closed and waiting to be rotated"})
				continue
			case backlogPending:
				rows = append(rows, BacklogRow{Class: BacklogPending, Label: e.Label, Detail: "closed for a release that is not out yet"})
				continue
			}
		}
		row, err := backlogRunReceipt(w, l.Top, e)
		if err != nil {
			return nil, err
		}
		rows = append(rows, row)
	}
	return rows, nil
}
