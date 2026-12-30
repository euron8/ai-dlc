package update

import (
	"fmt"
	"path/filepath"
	"slices"

	"ai-dlc/internal/base"
)

// LedgerDrainApplyVerb files one block that `ledger drain` offers as an entry of the ledger, once.
const LedgerDrainApplyVerb = "ledger drain-apply"

// The words its answer opens with.
const (
	LedgerFiled        = "FILED"
	LedgerAlreadyFiled = "ALREADY-FILED"
)

func init() {
	base.Register(base.Verb{Name: LedgerDrainApplyVerb, Usage: "[<theirs>] --digest <digest> --id <PC-S<N>-<SLUG>> [--dist <repo>]", Run: ledgerDrainApplyRun})
}

func ledgerDrainApplyRun(w base.World, args []string) base.Result {
	end := func(exit int, format string, a ...any) base.Result {
		fmt.Fprintf(w.Stderr, "%s: REFUSED: %s. Nothing was written.\n", LedgerDrainApplyVerb, fmt.Sprintf(format, a...))
		return base.Result{Exit: exit}
	}
	var dist, digest, id string
	theirs, err := ledgerArgs(args, map[string]*string{"--dist": &dist, "--digest": &digest, "--id": &id})
	switch {
	case err != nil:
		return end(2, "%v", err)
	case digest == "" || id == "":
		return end(2, "it needs --digest and --id")
	}
	var words []string // the release and the clone as they were given: the drain that is named reads what this call read
	if theirs != "" {
		words = append(words, theirs)
	}
	if dist != "" {
		words = append(words, "--dist", dist)
	}
	drain := applyRun(LedgerDrainVerb, words...)
	had, _ := ProjOpen(w, w.Root) // for the three openings below; one that does not open: each of them says why
	if dist, theirs, err = ledgerClone(w, had, dist, theirs); err != nil {
		return end(2, "%v", err)
	}
	if !ledgerIsDigest(digest) {
		return end(2, "%s is no digest; take one from %s", base.ShownName(digest), drain)
	}
	if why := ledgerFileID(id); why != "" {
		return end(2, "%s", why)
	}
	d := DistOpen(w, dist)
	release, err := d.Commit(theirs)
	if err != nil {
		return end(2, "%v", err)
	}
	rows, _, err := ledgerDrain(w, d, had, release)
	if err != nil {
		return end(2, "%v", err)
	}
	blocks := slices.DeleteFunc(rows, func(b LedgerBlock) bool { return b.Digest != digest })
	switch {
	case len(blocks) == 0:
		return end(1, "no block has the digest %s; take one from %s", digest, drain)
	case blocks[0].Status != LedgerPushCandidate:
		return end(1, "the block %s is %s: upstream declined it, so it is not filed", digest, blocks[0].Status)
	}

	r := ledgerRotatorOf(w)
	r.lockDir = had.OwnGit // the opening that the drain read through, which is open or the drain had refused
	dir, err := r.lockDir()
	if err != nil {
		return end(2, "%v", err)
	}
	// The lock of a rotation: it moves entries between the two files read here.
	unlock, err := w.Lock(base.LockSpec{Dir: filepath.Join(dir, ledgerRotateLock), Wait: r.wait})
	if err != nil {
		return end(2, "the ledger's lock could not be taken: %v", err)
	}
	defer unlock()
	ledger, archive, err := ledgerFiles(w, "", "")
	if err != nil {
		return end(2, "%v", err)
	}
	var doc []byte
	var mode uint32
	held := ""
	for _, f := range []string{archive, ledger} { // the ledger last: doc and mode are its
		if doc, _, mode, err = ledgerFile(w, f); err != nil {
			return end(2, "%v", err)
		}
		if err := ledgerTextOK(doc); err != nil {
			return end(2, "%s %v", base.ShownName(f), err)
		}
		if entry, filed := ledgerFiledAs(doc, digest); filed {
			fmt.Fprintf(w.Stdout, "%s\t%s\t%s\n", LedgerAlreadyFiled, digest, entry)
			return base.Result{Values: map[string]string{"outcome": LedgerAlreadyFiled}}
		}
		if held == "" && ledgerHoldsID(doc, id) {
			held = f
		}
	}
	if held != "" {
		return end(1, "%s is filed already, in %s; choose another id", id, base.ShownName(held))
	}
	if err := w.FS.Mkdir(filepath.Dir(ledger), 0o755); err != nil {
		return end(2, "the directory of the ledger %s could not be made: %v", base.ShownName(ledger), err)
	}
	if err := w.FS.WriteFile(ledger, ledgerWithBlock(doc, id, release, blocks), mode); err != nil {
		return end(2, "the ledger %s could not be written: %v", base.ShownName(ledger), err)
	}
	fmt.Fprintf(w.Stdout, "%s\t%s\t%s\n", LedgerFiled, digest, id)
	return base.Result{Values: map[string]string{"outcome": LedgerFiled}}
}
