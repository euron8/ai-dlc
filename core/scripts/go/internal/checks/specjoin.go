package checks

import (
	"bytes"
	"errors"
	"fmt"
	"unicode/utf8"

	"ai-dlc/internal/base"
)

func init() {
	base.Register(base.Verb{Name: SpecJoinVerb, Usage: SpecJoinUsage, Run: SpecJoin})
}

func specJoinIsFile(w base.World, path string) bool {
	if path == "" {
		return false
	}
	st, err := w.FS.Stat(path)
	return err == nil && st.IsRegular
}

// specJoinRead reads a file as text. A file that is not UTF-8 text, or holds a NUL, is not read in part.
func specJoinRead(w base.World, path string) (string, error) {
	b, err := w.FS.ReadFile(path)
	switch {
	case err != nil:
		return "", err
	case !utf8.Valid(b):
		return "", errors.New("it is not UTF-8 text")
	case bytes.IndexByte(b, 0) >= 0:
		return "", errors.New("it holds a NUL byte")
	}
	return string(b), nil
}

// SpecJoin is `check spec-join`: it joins a spec's locked requirements, capabilities, functional
// requirements, stories and architecture decisions by their ids. Exit 0 when every join closes, 1 for a
// finding, 2 when a file could not be read or a join had nothing to read. A path is taken against where the
// caller stands.
func SpecJoin(w base.World, args []string) base.Result {
	a, problem := SpecJoinParse(args)
	switch problem {
	case "":
	case "usage":
		return base.Usage(w, SpecJoinVerb)
	default:
		return base.Refuse(w, "%s: %s", SpecJoinVerb, problem)
	}
	b := specJoinJudge(w, a)
	for _, l := range b.Lines {
		if l.Err {
			fmt.Fprintln(w.Stderr, l.Text)
		} else {
			fmt.Fprintln(w.Stdout, l.Text)
		}
	}
	switch {
	case b.Refused:
		return base.Result{Exit: 2}
	case b.Failed:
		return base.Result{Exit: 1}
	}
	return base.Result{}
}

func specJoinJudge(w base.World, a SpecJoinArgs) *SpecJoinBook {
	b := SpecJoinNewBook("", "")
	shown := base.ShownName
	// read hands over a file's text, or records why the run stops there.
	read := func(path, missing string) (string, bool) {
		if !specJoinIsFile(w, path) {
			b.Refuse("DISARMED — %s", missing)
			return "", false
		}
		text, err := specJoinRead(w, path)
		if err != nil {
			b.Refuse("DISARMED — %s could not be read: %v", shown(path), err)
			return "", false
		}
		return text, true
	}

	if a.Baseline != "" {
		text, ok := read(a.Baseline, "--baseline names an unreadable file: "+shown(a.Baseline)+". An unreadable baseline is not an empty one; exiting rather than reporting every baselined failure as new. TWO WAYS TO GET HERE, WITH OPPOSITE REMEDIES. If the ledger reached zero entries, the terminal state is to DELETE the file and stop passing --baseline — an empty ledger is not a ledger, and a flag pointed at a path nothing writes is a standing invitation to re-baseline. If the file should exist, check it is COMMITTED: a baseline is a gate INPUT, and an ignore rule as ordinary as *.txt swallows it, leaving it present for its author and absent on every fresh clone.")
		if !ok {
			return b
		}
		b = SpecJoinNewBook(a.Baseline, text)
	}

	if st, err := w.FS.Stat(a.Spec); a.Spec == "" || err != nil || !st.IsDir {
		b.Refuse("DISARMED — --spec must name the spec folder (holding SPEC.md and .memlog.md); got '%s'.", specJoinOr(shown(a.Spec), "<none>"))
		return b
	}
	kernel, memlog := a.Spec+"/SPEC.md", a.Spec+"/.memlog.md"
	kernelText, ok := read(kernel, "no SPEC.md in "+shown(a.Spec)+". Run bmad-spec before this gate; a missing kernel is not an empty one.")
	if !ok {
		return b
	}
	if !specJoinIsFile(w, memlog) {
		b.Refuse("DISARMED — no .memlog.md in %s. The memlog is the append-only decision-of-record and the anchor surface for requirement text; without it join (1) cannot be checked at all.", shown(a.Spec))
		return b
	}
	prdText, ok := read(a.PRD, "--prd must name a readable PRD; got '"+specJoinOr(shown(a.PRD), "<none>")+"'.")
	if !ok {
		return b
	}

	caps, refusal := SpecJoinCaps(shown(kernel), kernelText)
	if refusal != "" {
		b.Refuse("%s", refusal)
		return b
	}

	// Read as bytes: a line that is not text is judged on its own (specJoinView).
	journal, err := w.FS.ReadFile(memlog)
	if err != nil {
		b.Refuse("DISARMED — %s could not be read: %v", shown(memlog), err)
		return b
	}
	var declared []string
	if a.Locked != "" {
		if _, ok := read(a.Locked, "--locked-requirements names an unreadable file: "+shown(a.Locked)+". An unreadable declaration is not an empty one; exiting rather than closing join (1) against a population nobody supplied. If this sprint genuinely ships no locked-requirements file, omit the flag — the memlog scan is the documented fallback and it reports what it read."); !ok {
			return b
		}
		blocks, err := specJoinLocked(w, a.Locked)
		if err != nil {
			b.Refuse("DISARMED — could not extract LOCKED_REQUIREMENTS blocks from %s: %v. An opener with no recognised closer extracts as NOTHING, which is indistinguishable from a sprint that locked no requirements, so this refuses rather than closing join (1) against an empty set.", shown(a.Locked), err)
			return b
		}
		if declared, refusal = SpecJoinDeclared(shown(a.Locked), blocks); refusal != "" {
			b.Refuse("%s", refusal)
			return b
		}
	}
	requirements := b.Requirements(shown(memlog), SpecJoinEntries(string(journal)), shown(a.Locked), declared)
	if b.Refused {
		return b
	}

	frs := b.Plan(shown(a.PRD), prdText, caps)
	if b.Refused {
		return b
	}
	for _, s := range a.Stories {
		text, ok := read(s, "--story names an unreadable file: "+shown(s))
		if !ok {
			return b
		}
		b.Story(s, text, shown(kernel), shown(a.PRD), caps, frs)
	}
	if a.Spine != "" {
		text, ok := read(a.Spine, "--spine names an unreadable file: "+shown(a.Spine))
		if !ok {
			return b
		}
		if b.Spine(a.Spine, text, shown(kernel), caps); b.Refused {
			return b
		}
	}
	if a.Lint != "" {
		text, ok := read(a.Lint, "--spine-lint names an unreadable file: "+shown(a.Lint))
		if !ok {
			return b
		}
		if b.Lint(shown(a.Lint), text); b.Refused {
			return b
		}
	}
	if a.Trace != "" {
		text, ok := read(a.Trace, "--trace-verdict names an unreadable file: "+shown(a.Trace)+". bmad-testarch-trace writes gate-decision.json only when the gate was evaluated AND produced PASS/CONCERNS/FAIL/WAIVED; its absence therefore means the gate did NOT evaluate, which is not the same as passing.")
		if !ok {
			return b
		}
		if b.Trace(shown(a.Trace), text); b.Refused {
			return b
		}
	}

	baselined := b.Close()
	if !b.Failed {
		b.say("%s: PASS (%d locked requirement(s), %d capability(ies), %d story(ies), %d recorded note(s), %d baselined)", SpecJoinVerb, requirements, len(caps), len(a.Stories), b.Notes, baselined)
		b.say("  spec:          %s", shown(a.Spec))
		b.say("  prd:           %s", shown(a.PRD))
		b.say("  stories:       %s", specJoinOr(specShownAll(a.Stories), "(none)"))
		b.say("  spine:         %s", specJoinOr(shown(a.Spine), "(none given)"))
		b.say("  spine-lint:    %s", specJoinOr(shown(a.Lint), "(none given)"))
		b.say("  trace-verdict: %s", specJoinOr(shown(a.Trace), "(none given)"))
	}
	return b
}

func specJoinOr(s, none string) string {
	if s == "" {
		return none
	}
	return s
}
