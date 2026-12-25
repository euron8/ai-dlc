package release

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// The push rules that read text and history and run no receipt: R10, R11, R12, R14 and CITE1.

// errBacklogTextNoBase is what a rule that needs the push's base answers without one.
var errBacklogTextNoBase = errors.New("the base ref shares no history with HEAD, or does not resolve, so nothing could be judged against it")

// backlogTextLoaded refuses a ledger with no entry that is not declared empty.
func backlogTextLoaded(r *backlogRun) error {
	if len(r.L.Doc.Entries) == 0 && !BacklogDeclaredEmpty(r.L.Raw) {
		return errBacklogNoEntries
	}
	return nil
}

// backlogTextTrackedPaths lists the tracked paths of the ledger's tree. An empty list is an error.
func backlogTextTrackedPaths(r *backlogRun) ([]string, error) {
	out := backlogGit(r.W, r.L.Top, "ls-files", "-z")
	if out.Err != nil || out.Exit != 0 || len(out.Stdout) == 0 {
		return nil, fmt.Errorf("the tracked files of %s cannot be listed", r.L.Top)
	}
	return strings.Split(strings.TrimSuffix(string(out.Stdout), "\x00"), "\x00"), nil
}

// backlogTextRel is a path from the top of the ledger's tree.
func backlogTextRel(r *backlogRun, path string) (string, error) {
	if !strings.HasPrefix(path, r.L.Top+"/") {
		return "", fmt.Errorf("%s is outside the tree %s", path, r.L.Top)
	}
	return path[len(r.L.Top)+1:], nil
}

// backlogTextAt reads a file of a commit. ok is false when the commit has no such file; anything else that
// keeps it from being read is an error.
func backlogTextAt(r *backlogRun, rev, rel string) (data []byte, ok bool, err error) {
	ls := backlogGit(r.W, r.L.Top, "ls-tree", "-z", "--full-tree", rev, "--", rel)
	if ls.Err != nil || ls.Exit != 0 {
		return nil, false, fmt.Errorf("the files of commit %s cannot be listed: %s", rev, strings.TrimRight(string(ls.Stderr), "\n"))
	}
	if len(ls.Stdout) == 0 {
		return nil, false, nil
	}
	// "<mode> <type> <object>\t<path>"
	meta := strings.Split(strings.SplitN(string(ls.Stdout), "\t", 2)[0], " ")
	if len(meta) != 3 || meta[1] != "blob" || !strings.HasPrefix(meta[0], "100") {
		return nil, false, fmt.Errorf("%s is not a plain file in commit %s", rel, rev)
	}
	blob := backlogGit(r.W, r.L.Top, "cat-file", "blob", meta[2])
	if blob.Err != nil || blob.Exit != 0 {
		return nil, false, fmt.Errorf("%s cannot be read from commit %s", rel, rev)
	}
	return blob.Stdout, true, nil
}

// backlogTextRules judges rules R10, R11, R12 and R14 over the live ledger.
func backlogTextRules(r *backlogRun) backlogVerdict {
	var v backlogVerdict
	if v.Err = backlogTextLoaded(r); v.Err != nil {
		return v
	}
	spans := backlogTextSpans(r.L.Doc)

	found, partial, closing := backlogTextPartials(spans, r.L.Version, r.L.Path)
	v.Findings = append(v.Findings, found...)
	v.Notes = append(v.Notes, fmt.Sprintf("R12: %d PARTIAL of %d entries, %d closing, %d not `verify: manual`", partial, len(spans), closing, len(found)))

	found, landed := backlogTextLandedLines(r.L.Doc, spans, r.L.Path)
	v.Findings = append(v.Findings, found...)
	v.Notes = append(v.Notes, fmt.Sprintf("R14: %d close lines, %d in no form rotation moves", landed, len(found)))

	for _, rule := range []func(*backlogRun, []backlogTextSpan) backlogVerdict{backlogTextAnchors, backlogTextShaRule} {
		one := rule(r, spans)
		v.Findings = append(v.Findings, one.Findings...)
		v.Notes = append(v.Notes, one.Notes...)
		v.Err = errors.Join(v.Err, one.Err)
	}
	return v
}

// backlogTextAnchors is rule R10.
func backlogTextAnchors(r *backlogRun, spans []backlogTextSpan) backlogVerdict {
	var v backlogVerdict
	texts, at := backlogTextOpenReceipts(spans)
	if len(texts) == 0 {
		v.Notes = append(v.Notes, "R10: 0 open sh receipts: nothing was observed")
		return v
	}
	paths, err := backlogTextTrackedPaths(r)
	if err != nil {
		v.Err = fmt.Errorf("R10: %w", err)
		return v
	}
	tracked := backlogTextTrack(paths)
	first := func(rel string) (string, bool) {
		p := filepath.Join(r.L.Top, rel)
		if info, err := r.W.FS.Stat(p); err != nil || !info.IsRegular {
			return "", false
		}
		data, err := r.W.FS.ReadFile(p)
		if err != nil {
			return "", false
		}
		if lines := record.LedgerSplit(data); len(lines) > 0 {
			return lines[0], true
		}
		return "", true
	}
	var found []base.Finding
	bad := map[int]bool{}
	anchored, partly := 0, 0
	for i, text := range texts {
		a, ok := backlogTextAnchorRead(text, tracked, first)
		if a.Partial {
			partly++
		}
		why := ""
		switch {
		case !ok:
			why = "its receipt holds a control byte and was not read"
		case a.Unanchored != "":
			why = "its receipt reads " + a.Unanchored + " with no anchor on it, so a renamed subject would read as an answer. Assert first that the file still holds a word the subject cannot lack, and exit 9 when it does not: `grep -q '<anchor>' " + a.Unanchored + " || exit 9`"
		case a.Tracked:
			anchored++
		}
		if why == "" || bad[at[i].Entry.Start] {
			continue
		}
		bad[at[i].Entry.Start] = true
		line := at[i].AskedAt
		if line < 0 {
			line = at[i].Entry.Start
		}
		found = append(found, base.Finding{Rule: "R10", Path: r.L.Path, Line: line + 1, Text: at[i].Entry.Label + ": " + why})
	}
	v.Notes = append(v.Notes, fmt.Sprintf("R10: %d open sh receipts read, %d entries unanchored (ceiling %d), %d receipts anchored, %d not fully read", len(texts), len(found), r.Limits.Unanchored, anchored, partly))
	if len(found) > r.Limits.Unanchored {
		v.Findings = found
		return v
	}
	for _, f := range found {
		v.Notes = append(v.Notes, "R10: under the ceiling: "+f.Text)
	}
	return v
}

// backlogTextShaRule is rule R11: a verified sha this branch adds to a close line, in the ledger or its
// archive as committed, is a commit the base ref holds. A sha that moves between the two files is not added.
func backlogTextShaRule(r *backlogRun, _ []backlogTextSpan) backlogVerdict {
	var v backlogVerdict
	if r.Reentered {
		v.Notes = append(v.Notes, "R11: SKIPPED: this run was started by a receipt; the outer run judges the added shas")
		return v
	}
	fail := func(err error) backlogVerdict {
		v.Err = fmt.Errorf("R11: %w", err)
		return v
	}
	if r.MergeBase == "" || r.Head == "" {
		return fail(errBacklogTextNoBase)
	}
	archive := filepath.Join(r.L.Dir, "backlog.archive"+backlogMD)
	paths := []string{r.L.Path, archive}
	var now, was [][]byte
	for i, p := range paths {
		rel, err := backlogTextRel(r, p)
		if err != nil {
			return fail(err)
		}
		head, ok, err := backlogTextAt(r, r.Head, rel)
		if err != nil {
			return fail(err)
		}
		if !ok && i == 0 {
			return fail(fmt.Errorf("the ledger %s is not in the commit being pushed", rel))
		}
		old, _, err := backlogTextAt(r, r.MergeBase, rel)
		if err != nil {
			return fail(err)
		}
		now, was = append(now, head), append(was, old)
	}
	seen := map[string]bool{}
	for i, doc := range now {
		for _, s := range backlogTextAddedShas(doc, was...) {
			if seen[s.Sha] {
				continue
			}
			seen[s.Sha] = true
			why := ""
			full := backlogGit(r.W, r.L.Top, "rev-parse", "--verify", "--quiet", s.Sha+"^{commit}")
			if full.Err != nil {
				return fail(fmt.Errorf("git could not be run: %v", full.Err))
			}
			if full.Exit != 0 || !strings.HasPrefix(string(full.Stdout), s.Sha) {
				why = "does not name a commit"
			} else {
				anc := backlogGit(r.W, r.L.Top, "merge-base", "--is-ancestor", strings.TrimRight(string(full.Stdout), "\n"), r.Base)
				if anc.Err != nil || anc.Exit > 1 {
					return fail(fmt.Errorf("whether %s is on %s could not be asked: %s", s.Sha, r.Base, strings.TrimRight(string(anc.Stderr), "\n")))
				}
				if anc.Exit == 1 {
					why = "is not on " + r.Base
				}
			}
			if why != "" {
				v.Findings = append(v.Findings, base.Finding{Rule: "R11", Path: paths[i], Line: s.Line, Text: "the sha " + s.Sha + " of a close line added for v" + s.Version + " " + why +
					". Write the form with no sha, `**LANDED (v<version>).**`, or name a commit " + r.Base + " holds"})
			}
		}
	}
	v.Notes = append(v.Notes, fmt.Sprintf("R11: %d verified shas added since %s, %d not on %s", len(seen), r.MergeBase, len(v.Findings), r.Base))
	return v
}

// backlogCiteRule judges rule CITE1 over the live ledger and its archive as they stand, against the push's
// base.
func backlogCiteRule(r *backlogRun) backlogVerdict {
	var v backlogVerdict
	if r.Reentered {
		v.Notes = append(v.Notes, "CITE1: SKIPPED: this run was started by a receipt; the outer run judges the citations")
		return v
	}
	fail := func(err error) backlogVerdict {
		v.Err = fmt.Errorf("CITE1: %w", err)
		return v
	}
	if err := backlogTextLoaded(r); err != nil {
		return fail(err)
	}
	if r.MergeBase == "" {
		return fail(errBacklogTextNoBase)
	}
	docs := []backlogTextCiteDoc{
		{Path: r.L.Path, Now: r.L.Raw},
		{Path: strings.TrimSuffix(r.L.Path, backlogMD) + ".archive" + backlogMD},
	}
	data, err := r.W.FS.ReadFile(docs[1].Path)
	switch {
	case err == nil && !backlogText(data):
		return fail(fmt.Errorf("the archive %s holds bytes that are not UTF-8 text", docs[1].Path))
	case err != nil && !errors.Is(err, fs.ErrNotExist):
		return fail(fmt.Errorf("the archive %s cannot be read: %v", docs[1].Path, err))
	}
	docs[1].Now = data
	for i := range docs {
		if docs[i].Rel, err = backlogTextRel(r, docs[i].Path); err != nil {
			return fail(err)
		}
		if docs[i].Base, _, err = backlogTextAt(r, r.MergeBase, docs[i].Rel); err != nil {
			return fail(err)
		}
	}
	tracked, err := backlogTextTrackedPaths(r)
	if err != nil {
		return fail(err)
	}
	read := func(rel string) ([]byte, bool) {
		p := filepath.Join(r.L.Top, rel)
		if info, err := r.W.FS.Stat(p); err != nil || !info.IsRegular {
			return nil, false
		}
		data, err := r.W.FS.ReadFile(p)
		return data, err == nil
	}
	found, n := backlogTextCiteJudge(docs[0], docs[1], tracked, read)
	v.Findings = found
	v.Notes = append(v.Notes, fmt.Sprintf("CITE1: %d entries changed since %s, %d citations on their evidence lines, %d in a consumer path and not judged, %d findings", n.Entries, r.MergeBase, n.Citations, n.Consumer, len(found)))
	return v
}
