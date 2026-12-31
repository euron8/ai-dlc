package update

import (
	"errors"
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

func init() {
	rotate := func(apply bool) func(base.World, []string) base.Result {
		return func(w base.World, args []string) base.Result { return ledgerRotatorOf(w).verb(w, args, apply) }
	}
	for _, v := range []base.Verb{
		{Name: LedgerReverifyVerb, Usage: "[<theirs>] [--base <ref>] [--dist <repo>] [--ledger <file>]", Run: ledgerReverifyRun},
		{Name: LedgerRotateVerb, Usage: "[<ledger>] [--archive <file>]", Run: rotate(false)},
		{Name: LedgerRotateApplyVerb, Usage: "[<ledger>] [--archive <file>]", Run: rotate(true)},
		{Name: LedgerDrainVerb, Usage: "[<theirs>] [--dist <repo>]", Run: ledgerDrainRun},
		{Name: LedgerDigestVerb, Usage: "<file>", Run: ledgerDigestRun},
		{Name: LedgerIdsVerb, Usage: "<file>", Run: ledgerIDsRun},
	} {
		base.Register(v)
	}
}

// ledgerArgs reads [<theirs>] and the options a verb takes, each with a value.
func ledgerArgs(args []string, options map[string]*string) (theirs string, err error) {
	for i := 0; i < len(args); i++ {
		to, option := options[args[i]]
		switch {
		case option:
			if i++; i == len(args) || args[i] == "" {
				return "", fmt.Errorf("%s needs a value", args[i-1])
			}
			*to = args[i]
		case strings.HasPrefix(args[i], "-"):
			return "", fmt.Errorf("unknown option %s", base.ShownName(args[i]))
		case args[i] == "" || theirs != "":
			return "", errors.New("it takes one release, by name")
		default:
			theirs = args[i]
		}
	}
	return theirs, nil
}

// ledgerClone fills in the clone and the release a caller left out: the project's own clone, and the newest
// release in it. A clone the caller names has no newest release this program could know. had is as projShared takes it.
func ledgerClone(w base.World, had Proj, dist, theirs string) (string, string, error) {
	if dist != "" {
		if theirs == "" {
			return "", "", errors.New("--dist needs the release by name too")
		}
		return dist, theirs, nil
	}
	dir, there, err := cloneFind(w, had, w.Root)
	if err != nil {
		return "", "", err
	}
	if !there {
		return "", "", errors.New("the project has no clone of the distribution yet; name one with --dist")
	}
	if theirs == "" {
		theirs = cloneHead
	}
	return dir, theirs, nil
}

func ledgerReverifyRun(w base.World, args []string) base.Result {
	var refs LedgerRefs
	var ledger string
	theirs, err := ledgerArgs(args, map[string]*string{"--base": &refs.Base, "--dist": &refs.Dist, "--ledger": &ledger})
	var rows []LedgerRow
	if err == nil {
		rows, err = ledgerReverify(w, Proj{}, ledger, func(p Proj) (LedgerRefs, error) {
			var err error
			if refs.Dist, refs.Theirs, err = ledgerClone(w, p, refs.Dist, theirs); err != nil || refs.Base != "" {
				return refs, err
			}
			stamp, had, err := StampRead(p)
			if err != nil {
				return refs, err
			}
			if !had || !stamp.Commit.Present || stamp.Commit.Value == "" {
				return refs, fmt.Errorf("%s names no commit, so the release the project is on is not known; name it with --base", StampRel)
			}
			refs.Base = stamp.Commit.Value
			return refs, nil
		})
	}
	for _, r := range rows {
		fmt.Fprintf(w.Stdout, "%s\t%s\t%s\n", r.Status, base.ShownName(r.Entry), base.ShownName(r.Detail))
	}
	if err != nil {
		fmt.Fprintf(w.Stderr, "%s: %v\n", LedgerReverifyVerb, err)
		return base.Result{Exit: 2}
	}
	if len(rows) == 0 {
		return base.Result{Status: "SKIP", Reason: "empty"}
	}
	return base.Result{}
}

func ledgerDrainRun(w base.World, args []string) base.Result {
	var dist string
	var rows []LedgerBlock
	var notes []string
	theirs, err := ledgerArgs(args, map[string]*string{"--dist": &dist})
	if err == nil {
		had, _ := ProjOpen(w, w.Root) // for both openings below; one that does not open: each of them says why
		if dist, theirs, err = ledgerClone(w, had, dist, theirs); err == nil {
			rows, notes, err = ledgerDrain(w, DistOpen(w, dist), had, theirs)
		}
	}
	if err != nil {
		fmt.Fprintf(w.Stderr, "%s: REFUSED: %v. Drain nothing from this run.\n", LedgerDrainVerb, err)
		return base.Result{Exit: 2}
	}
	for _, n := range notes {
		fmt.Fprintf(w.Stderr, "%s: note: %s\n", LedgerDrainVerb, n)
	}
	for _, b := range rows {
		fmt.Fprintf(w.Stdout, "%s\t%s\t%d\t%s\t%s\n", b.Status, b.Path, b.Index, b.Digest, base.ShownLine(b.Heading))
	}
	if len(rows) == 0 {
		return base.Result{Status: "SKIP", Reason: "empty"}
	}
	return base.Result{}
}
