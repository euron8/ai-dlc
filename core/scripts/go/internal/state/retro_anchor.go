package state

import (
	"errors"
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/record"
)

// RetroAnchorVerb gives the sprint its entry in the audit anchors.
const RetroAnchorVerb = "retro anchor"

func init() {
	base.Register(base.Verb{Name: RetroAnchorVerb, Usage: "<N>", Run: RetroAnchor})
}

// retroAnchorKeep is how many entries stay in the live file.
const retroAnchorKeep = 3

func retroAnchorsRel() string { return retroStateRel(record.CloseAnchorsName) }

// RetroAnchor renders the file's header again, adds the sprint's entry when there is none, moves all but the
// newest three entries to the archive, and asks the anchors rule about the result. The archive is written first: a
// call that ends between the two writes leaves an entry in both files, and the next one takes it out of the live one.
func RetroAnchor(w base.World, args []string) base.Result {
	if len(args) != 1 || !retroSprintOK(args[0]) {
		return base.Usage(w, RetroAnchorVerb)
	}
	w, no := retroOwn(w, RetroAnchorVerb)
	if no != nil {
		return *no
	}
	w.Cwd = w.Root // the rule names the file as it is given to it: from the root
	n, rel := args[0], retroAnchorsRel()
	archRel := record.CloseAnchorsArchiveName(rel)
	refused := func(file string, err error) base.Result {
		fmt.Fprintf(w.Stdout, "ANCHOR: HARD_BLOCK %s: %v; nothing was written\n", file, retroSaid(err))
		return retroAnswer(1, "refused")
	}
	schema, err := record.CloseAnchorsLoadSchema(w)
	if err != nil {
		return retroCannot(w, RetroAnchorVerb, err)
	}
	live, found, err := retroReadText(w, retroAt(w, rel))
	if err != nil {
		return retroCannot(w, RetroAnchorVerb, err)
	}
	archive, archived, err := retroReadText(w, retroAt(w, archRel))
	if err != nil {
		return retroCannot(w, RetroAnchorVerb, err)
	}
	p, err := record.RetroAnchorsAdd(string(live), string(archive), schema.Label, n, retroAnchorKeep)
	if err != nil {
		return refused(rel, err)
	}
	if len(p.Moved) > 0 {
		text, err := record.RetroAnchorsArchive(string(archive), schema.Label, p.Moved)
		if err != nil {
			return refused(archRel, err)
		}
		if err := retroAnchorWrite(w, archRel, archive, archived, text); err != nil {
			return retroCannot(w, RetroAnchorVerb, fmt.Errorf("%s: %w; nothing moved", archRel, err))
		}
	}
	if err := retroAnchorWrite(w, rel, live, found, p.Text); err != nil {
		return retroCannot(w, RetroAnchorVerb, fmt.Errorf("%s: %w; run it again", rel, err))
	}
	if p.Added {
		fmt.Fprintf(w.Stdout, "ANCHOR: sprint %s entry appended\n", n)
	} else {
		fmt.Fprintf(w.Stdout, "ANCHOR: sprint %s already has an entry\n", n)
	}
	if len(p.Moved) > 0 {
		fmt.Fprintf(w.Stdout, "ANCHOR: pruned %d of %d entr(ies) to %s\n", len(p.Moved), p.Entries, archRel)
	}
	r := retroCall(w, checks.CloseAuditAnchors, rel)
	retroShow(w, r)
	switch r.Exit {
	case 0:
		return retroAnswer(0, "done")
	case 1:
		fmt.Fprintf(w.Stdout, "ANCHOR: HARD_BLOCK %s refused %s\n", checks.CloseAuditAnchorsVerb, rel)
		return retroAnswer(1, "refused")
	}
	return retroCannot(w, RetroAnchorVerb, fmt.Errorf("%s could not judge %s", checks.CloseAuditAnchorsVerb, rel))
}

// retroAnchorWrite writes a file whose new text was worked out from was; when another writer changed it since,
// nothing is written.
func retroAnchorWrite(w base.World, rel string, was []byte, found bool, text string) error {
	if found && text == string(was) {
		return nil
	}
	if !found {
		return retroWrite(w, retroAt(w, rel), []byte(text))
	}
	return record.RetroRewrite(w, retroAt(w, rel), was, func(now []byte) ([]byte, error) {
		if string(now) != string(was) {
			return nil, errors.New("another writer changed it")
		}
		return []byte(text), nil
	})
}

// backfill writes the commit the retro was merged as into the sprint's entry, in a commit that holds nothing else.
func (f *retroFinishing) backfill(sha string) error {
	w, rel := f.w, retroAnchorsRel()
	fmt.Fprintln(w.Stdout, "FINISH: phase anchor backfill")
	schema, err := record.CloseAnchorsLoadSchema(w)
	if err != nil {
		return err
	}
	text, found, err := retroReadText(w, retroAt(w, rel))
	if err != nil {
		return err
	}
	was := record.RetroAnchorsHeld{}
	if found {
		if _, was, err = record.RetroAnchorsFill(string(text), schema.Label, f.n, retroAnchorsAsIs, retroAnchorsAsIs); err != nil {
			return fmt.Errorf("%s: %w", rel, err)
		}
	}
	if !was.Found {
		fmt.Fprintf(w.Stdout, "FINISH: no audit-anchors entry for sprint %s — the anchor step did not run\n", f.n)
		return nil
	}
	if err := f.anchorsClean(string(text), schema.Label, was); err != nil {
		return err
	}
	out, held, err := record.RetroAnchorsFill(string(text), schema.Label, f.n, sha, w.Now().UTC().Format("2006-01-02T15:04:05Z"))
	if err != nil {
		return fmt.Errorf("%s: %w", rel, err)
	}
	if held.Sha == "" || strings.HasPrefix(held.Sha, retroAnchorsAsIs) {
		return fmt.Errorf("the entry of sprint %s in %s gives no commit after the backfill: a line in it that is no `name: value`, or a carriage return, stands before its sha; take that out, commit the file, then run `%s` again", f.n, rel, f.again())
	}
	if err := retroAnchorWrite(w, rel, text, true, out); err != nil {
		return fmt.Errorf("%s: %w", rel, err)
	}
	said := "audit-anchor backfilled with " + held.Sha
	if !retroAnchorHexRe.MatchString(held.Sha) {
		fmt.Fprintf(w.Stdout, "FINISH: the entry of sprint %s holds sha %q, which is neither %s nor a commit name: left as it is\n", f.n, held.Sha, retroAnchorsAsIs)
		said = "audit-anchor closing time written"
	}
	return f.commit("chore(s"+f.n+"): backfill audit-anchor SHA after retro PR #"+f.pr+" merge", said, rel)
}

var retroAnchorHexRe = regexp.MustCompile(`^[0-9a-f]{7,40}$`)

// retroAnchorsAsIs filled into an entry leaves it as it is.
const retroAnchorsAsIs = "PENDING"

// anchorsClean refuses an anchors file that differs from HEAD's by anything but this sprint's backfill, as an
// earlier call that did not reach its commit left it: the commit would carry that change under the backfill's name.
func (f *retroFinishing) anchorsClean(text, label string, was record.RetroAnchorsHeld) error {
	rel := retroAnchorsRel()
	id, err := retroBlobAt(f.w, "HEAD", rel)
	if err != nil {
		return err
	}
	if id == "" {
		if ignored, err := retroGitAsk(f.w, "check-ignore", "-q", "--", rel); err != nil || ignored {
			return err
		}
		return fmt.Errorf("%s is not in HEAD, so its backfill cannot be a commit of its own", rel)
	}
	head, err := retroBlobBytes(f.w, id)
	if err != nil || string(head) == text {
		return err
	}
	if filled, _, err := record.RetroAnchorsFill(string(head), label, f.n, was.Sha, was.ClosedAt); err == nil && filled == text {
		return nil
	}
	return fmt.Errorf("%s holds a change that is not this sprint's backfill: commit it or put it back, then run `%s` again", rel, f.again())
}
