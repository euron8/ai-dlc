package push

import (
	"fmt"
	"io"
	"sync"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/state"
)

func init() { base.SetMain("ai-dlc-push", Main) }

// Main is the program a push runs: git's ref lines on standard input, its two arguments unused. It runs
// every rule of the layout's table whatever the others answered, then the project's own tests, says how
// the push ended, records it, and returns 0 to let it through or 1 to stop it. It never returns another number:
// an exit of 2 means that the program was not built or did not get this far, and then nothing was recorded.
// The record is the last thing written: a program ended while it prints has recorded nothing, and the hook file
// that sees it end that way writes the line.
func Main(w base.World, args []string) (exit int) {
	installed := w.Layout == base.Installed
	// The commit this push judges, asked for once. A test of the project can move HEAD, and the record is about the
	// commit that was judged. A git that failed is not asked again at the end: its answer could be another commit's, and
	// then no record is written.
	judged := sync.OnceValues(func() (string, error) { return headCommit(w) })
	defer func() {
		if p := recover(); p != nil {
			fmt.Fprintf(w.Stderr, "ai-dlc-push: panic: %v\n", p)
			fmt.Fprint(w.Stdout, "\npre-push: BLOCKED. The push program failed; its message is above.\n\n")
			if installed {
				writeRecord(w, record.PrepushKindBlocked, judged)
			}
			exit = 1
		}
	}()

	refs, err := io.ReadAll(w.Stdin)
	red := err != nil
	if err != nil {
		fmt.Fprintf(w.Stderr, "pre-push: git's ref lines cannot be read: %s\n", why(err))
	}
	shipped := map[string]bool{}
	for _, n := range base.ShippedTestNames() {
		shipped[n] = true
	}
	rows := Rows(w.Layout)
	for _, r := range rows {
		if r.When == BeforeDeleteOnly {
			bad, _ := runRow(w, r, refs, shipped)
			red = red || bad
		}
	}
	if err == nil && deleteOnly(string(refs)) {
		fmt.Fprint(w.Stdout, "\npre-push: every ref in this push is a delete (all-zero local sha): no tree is delivered, so no later step runs.\n\n")
		if red {
			return 1
		}
		return 0
	}
	if installed {
		judged()
	}
	for _, r := range rows {
		if r.When == OnTheTree {
			bad, _ := runRow(w, r, nil, shipped)
			red = red || bad
		}
	}
	var ends []testEnd
	if installed {
		bad, got := testStep(w, rows, shipped)
		red, ends = red || bad, got
	}

	kind := outcome(red, ends)
	switch kind {
	case record.PrepushKindGreen:
		fmt.Fprint(w.Stdout, "\npre-push: every check of ai-dlc-push passed.\n\n")
	case record.PrepushKindRefused:
		fmt.Fprint(w.Stdout, "\npre-push: REFUSED. A test made no progress and was stopped; no verdict exists for it. Re-run the push once; a second REFUSED is handled as BLOCKED (steps/handoff.md step 3).\n\n")
	default:
		sayBlocked(w, installed)
	}
	if installed {
		writeRecord(w, kind, judged)
	}
	if kind == record.PrepushKindGreen {
		return 0
	}
	return 1
}

func sayBlocked(w base.World, installed bool) {
	fmt.Fprint(w.Stdout, "\npre-push: BLOCKED. Fix the above.")
	if installed {
		fmt.Fprint(w.Stdout, " A pipeline agent does not bypass this hook: at a handoff, follow steps/handoff.md step 3: a push that exited non-zero runs "+base.Command(state.SessionHandoffBlockedVerb)+", which reads the refusal record this hook wrote and either pauses the pipeline or names the remedy.")
	}
	fmt.Fprint(w.Stdout, "\n\n")
}

// headCommit is the full id of the commit checked out in the pushing worktree.
func headCommit(w base.World) (string, error) {
	out := base.Git(base.GitWorld(w), w.Root, "rev-parse", "--verify", "-q", "HEAD")
	if out.Err != nil {
		return "", out.Err
	}
	id := base.TrimSpaceC(string(out.Stdout))
	if out.Exit != 0 || id == "" {
		return "", fmt.Errorf("no commit is checked out at %q", w.Root)
	}
	return id, nil
}

// writeRecord notes how the push ended, for the commit it judged. When it cannot, it says so and the push ends as
// it would have.
func writeRecord(w base.World, kind record.PrepushKind, judged func() (string, error)) {
	id, err := judged()
	if err == nil {
		err = record.PrepushAppend(w, w.Root, kind, id)
	}
	if err != nil {
		fmt.Fprintf(w.Stderr, "pre-push: refusal record not written (%s)\n", why(err))
	}
}
