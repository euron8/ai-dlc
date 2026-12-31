package checks

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

const coverageUsage = "--requests <file> --brief <file> --sprint <n> [--cite-sha <sha>] [--snapshot <file>] [--session <id>] [--gate-step <step.md>]"

func init() {
	base.Register(base.Verb{Name: CoverageVerb, Usage: coverageUsage, Run: Coverage})
}

// coverageCiteField is the routing record's field that pins the sprint's request.
const coverageCiteField = "user_request_cite"

// Coverage is `check request-coverage`. Exit 0: every identifier the request names is covered or
// dispositioned. Exit 0 with SKIP `empty`: the request names no identifier. Exit 0 with SKIP
// `not-yet-authored`: the brief is absent at an opening planning step. Exit 1: an identifier is uncovered.
// Exit 2: nothing was compared.
func Coverage(w base.World, args []string) base.Result {
	var requests, brief, sprint, cite, snapshot, session, step string
	flags := map[string]*string{
		"--requests": &requests, "--brief": &brief, "--sprint": &sprint, "--cite-sha": &cite,
		"--snapshot": &snapshot, "--session": &session, "--gate-step": &step,
	}
	for i := 0; i < len(args); i += 2 {
		to, ok := flags[args[i]]
		if !ok {
			if args[i] == "-h" || args[i] == "--help" {
				return base.Usage(w, CoverageVerb)
			}
			return base.Refuse(w, "%s: unknown argument: %s", CoverageVerb, base.ShownName(args[i]))
		}
		if i+1 >= len(args) {
			return base.Refuse(w, "%s: %s needs a value", CoverageVerb, args[i])
		}
		*to = args[i+1]
	}
	if requests == "" || brief == "" || sprint == "" {
		return base.Usage(w, CoverageVerb)
	}
	refuse := func(format string, a ...any) base.Result {
		return base.Refuse(w, CoverageVerb+": "+format+" Nothing was compared.", a...)
	}
	if !specShapeDigits(sprint) {
		return refuse("--sprint must be a number in the digits 0 to 9, got: %s.", base.ShownName(sprint))
	}
	if step != "" && !coverageStepName(step) {
		return refuse("--gate-step must be a step file's name (<name>.md), got: %s.", base.ShownName(step))
	}

	hist, err := specHistory(w, requests)
	if err != nil || !hist.Whole {
		return refuse("the operator's requests cannot be read (%v). Without them there is no record of what was asked.", err)
	}
	entries := make([]CoverageEntry, len(hist.Entries))
	for i, e := range hist.Entries {
		entries[i] = CoverageEntryOf(e)
	}

	if session != "" {
		if _, err := record.TranscriptLocate(w, session); err != nil {
			return refuse("session %s cannot be tied to this project: %v.", base.ShownName(session), err)
		}
		if mine, all := CoverageSessions(entries, session); mine == 0 {
			return refuse("no captured request for session %s in %s: it holds %d entr(ies) carrying a session id, and none is this one, so the capture ran and did not record this session.", base.ShownName(session), base.ShownName(requests), all)
		}
	}

	st, err := w.FS.Stat(brief)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return refuse("the brief cannot be read: %v.", err)
	}
	if err != nil {
		if step == "" {
			return refuse("the brief is not there: %s.", base.ShownName(brief))
		}
		open, err := CoverageOpeningSteps(w)
		if err != nil {
			return refuse("the brief is not there: %s, and --gate-step %s cannot be placed: %v.", base.ShownName(brief), step, err)
		}
		for _, o := range open {
			if o == step && len(entries) > 0 {
				fmt.Fprintf(w.Stdout, "NOT-YET-AUTHORED: %s is not owed at the opening planning gate (%s)\n", base.ShownName(brief), step)
				return base.Result{Status: "SKIP", Reason: "not-yet-authored"}
			}
		}
		return refuse("the brief is not there: %s.", base.ShownName(brief))
	}
	if !st.IsRegular {
		return refuse("the brief is not a plain file: %s.", base.ShownName(brief))
	}
	blocks, err := AnchorBlocks(w, brief)
	if err != nil {
		return refuse("the LOCKED blocks of %s cannot be taken: %v.", base.ShownName(brief), err)
	}
	blocks = CoverageBlocks(blocks)

	if cite == "" && snapshot != "" {
		text, err := anchorText(w, snapshot)
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			return refuse("the snapshot cannot be read: %v.", err)
		case ScopeFieldDoubt(text, coverageCiteField):
			return refuse("%s of %s cannot be read: a blank outside ASCII stands beside it.", coverageCiteField, base.ShownName(snapshot))
		default:
			if cite = ScopeField(text, coverageCiteField); cite == "none" {
				cite = ""
			}
		}
	}
	cite, ok := CoverageCite(cite)
	if !ok {
		return refuse("the cite is '%s' with no digest after the label: the routing record cites a hash that resolves to nothing.", coverageCiteLabel)
	}

	origin, err := record.StatefileOriginRead(w)
	if err != nil {
		return refuse("the declaration of how the harness opens its own prompts cannot be read (%v), so its entries cannot be told from an operator's requests.", err)
	}

	entry, refusal, at := CoveragePick(entries, cite, origin.Prefixes)
	switch refusal {
	case CoverageNoEntries:
		return refuse("%s carries no operator-request entries. An empty capture is not an empty ask: it means nothing was recorded.", base.ShownName(requests))
	case CoverageNoCite:
		return refuse("no captured request carries SHA256 %s: the routing record cites a hash that resolves to nothing.", base.ShownName(cite))
	case CoverageHarnessCite:
		return refuse("SHA256 %s resolves to an entry the harness raised, not an operator's request: the routing record cites a background event as the sprint's ask.", base.ShownName(cite))
	case CoverageQuoteCite:
		return refuse("SHA256 %s resolves to an entry that only quotes an earlier one (%s). It holds no words of the operator's own, so it is not a request. Cite the entry it quotes.", base.ShownName(cite), base.ShownLine(entry.Heading))
	case CoverageNoOperator:
		return refuse("%s carries %d entr(ies), and every one was raised by the harness or only quotes an earlier one. There is no ask to compare the plan against.", base.ShownName(requests), len(entries))
	case CoverageMalformed:
		remedy := "Pin the sprint's ask with --cite-sha, or have the operator send it again."
		if cite != "" {
			remedy = "Have the operator send the request again and cite that entry."
		}
		return refuse("%s holds a malformed entry (%s), so the operator's words cannot be read whole. %s", base.ShownName(requests), base.ShownLine(at.Heading), remedy)
	}

	ask := strings.Join(entry.Body, "\n")
	if !utf8.ValidString(ask) {
		return refuse("the request (%s) is not text in UTF-8.", base.ShownLine(entry.Heading))
	}
	wanted, doubt := CoverageIdentifiers(ask)
	if doubt != nil {
		return refuse("line(s) %s of the request (%s) cannot be judged: a character outside ASCII stands where an identifier would begin, go on or end.", anchorNumbers(doubt), base.ShownLine(entry.Heading))
	}

	own, unsure := CoverageScope(blocks, sprint)
	if unsure {
		return refuse("a line of the LOCKED blocks of %s cannot be told from the head of an LR bullet: a character outside ASCII stands where a digit would.", base.ShownName(brief))
	}
	if len(own) == 0 {
		return refuse("no LOCKED bullet in %s declares an LR-S%s- id (%d block(s) scanned): this sprint has no declared scope to compare the request against.", base.ShownName(anchorBase(brief)), sprint, len(blocks))
	}
	covered, uncovered := CoverageJudge(wanted, own, blocks)

	out := w.Stdout
	fmt.Fprintf(out, "identifiers_scanned: %d\n", len(wanted))
	fmt.Fprintf(out, "identifiers_covered: %d\n", len(covered))
	fmt.Fprintf(out, "locked_blocks: %d  committed_bullets_for_sprint_%s: %d\n", len(blocks), sprint, len(own))
	fmt.Fprintf(out, "request: %s (%s)\n", base.ShownLine(entry.Time), base.ShownLine(entry.Command))
	if len(wanted) == 0 {
		fmt.Fprintln(out, "NOT-APPLICABLE: EXAMINED NOTHING — the operator's request named no CO-/LR-/CAP-/Epic- identifier.")
		fmt.Fprintln(out, "  This check has no subject here and is NOT evidence that scope is faithful.")
		return base.Result{Status: "SKIP", Reason: "empty"}
	}
	if len(uncovered) > 0 {
		fmt.Fprintln(out)
		fmt.Fprintf(out, "FAIL: %d identifier(s) the operator named reach neither this sprint's LOCKED\n", len(uncovered))
		fmt.Fprintln(out, "      block nor a disposition inside it:")
		for _, u := range uncovered {
			fmt.Fprintf(out, "        %s\n", u)
		}
		fmt.Fprintln(out)
		fmt.Fprintln(out, "      Each must stand there as the request writes it: a longer identifier that opens with it does not name it.")
		fmt.Fprintln(out, "      For a range, <first>..<last>, any one identifier of its series is enough.")
		fmt.Fprintf(out, "      Either the work is in scope -- in which case the head of an LR-S%s- bullet of the LOCKED block must\n", sprint)
		fmt.Fprintf(out, "      name %s, before its first `:**`, or on its first line when it has none --\n", uncovered[0])
		fmt.Fprintln(out, "      or it is not, in which case say THAT, inside the block, by name:")
		fmt.Fprintf(out, "        <!-- NOT-IN-SCOPE: %s — <reason> -->\n", uncovered[0])
		fmt.Fprintln(out, "      Do NOT resolve this by editing the operator's captured request.")
		return base.Result{Exit: 1}
	}
	fmt.Fprintln(out, "PASS: every identifier the operator named is covered or dispositioned.")
	return base.Result{}
}

// coverageStepName says whether a word is a step file's name: letters, digits, `_`, `.` and `-`, then `.md`.
func coverageStepName(s string) bool {
	stem, ok := strings.CutSuffix(s, ".md")
	if !ok || stem == "" {
		return false
	}
	for i := 0; i < len(stem); i++ {
		c := stem[i]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '.' || c == '-') {
			return false
		}
	}
	return true
}
