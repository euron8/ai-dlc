package checks

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"strconv"
	"strings"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/steer"
)

// EscResolutionVerb is the rule on escalations the record says the operator decided. Its four forms:
// `accepted` (does the escalation file hold an operator authorization with the shape of a citation),
// `releases CORE-EDIT <path>` (does a timed decision release that edit), `entry <header>` (escEntryCited: is every citation of
// one entry the operator's, a captured answer accepted) and `sprint <N>` (the gate rule:
// every such entry of the sprint, and every suppression in force, is backed by words the operator sent at
// the cited time or by a timed decision they let pass, and no hard block was relabelled as the lead's own).
const EscResolutionVerb = base.EscalationResolutionVerb

const escResolutionUsage = "accepted | releases CORE-EDIT <path> | sprint <N> [--escalations <file>] [--transcript <file>] [--dir <directory>] | entry '<header>' --dir <directory>"

func init() {
	base.Register(base.Verb{Name: EscResolutionVerb, Usage: escResolutionUsage, Run: EscResolution})
}

// The git variables a hook exports: a git this rule starts must read the repository the file is in.
var escGitUnset = base.GitVars()

const escGitTimeout = 120 * time.Second

func escGit(w base.World, dir string, args ...string) base.Out {
	return w.Run(base.Cmd{Dir: dir, Argv: append([]string{"git"}, args...), Unset: escGitUnset, Timeout: escGitTimeout})
}

// escPendingPath is the escalation file of the work tree the caller stands in; outside any, the project's.
// The caller stands outside every work tree only when no directory from where it stands upward holds a
// git entry. A git that could not be started, did not end, or failed where such an entry is: which tree the
// caller stands in is not known, and that is an error.
func escPendingPath(w base.World) (string, error) {
	top := w.Root
	out := escGit(w, "", "rev-parse", "--show-toplevel")
	if out.Err != nil {
		return "", checksErrorf("git could not say which work tree %s is in: %w", w.Cwd, out.Err)
	}
	t := strings.TrimSuffix(string(out.Stdout), "\n") // the one line end git writes: any other is in the name
	switch {
	case out.Exit == 0 && t != "":
		top = t
	default:
		if at := escGitEntry(w, w.Cwd); at != "" {
			return "", checksErrorf("git could not say which work tree %s is in (exit %d), and %s is there", w.Cwd, out.Exit, at)
		}
	}
	return top + "/docs" + "/escalations/" + "pending" + ".md", nil
}

// escGitEntry is the nearest git entry from a directory upward, or the first place that could not be looked at;
// "" when there is none. The walk is over the directory a link leads to, as git's own is.
func escGitEntry(w base.World, dir string) string {
	real, err := base.PhysicalPath(w.FS, w.Cwd, dir)
	if err != nil {
		return dir
	}
	for dir = strings.TrimRight(real, "/"); ; {
		at := dir + "/.git"
		if _, err := w.FS.Lstat(at); err == nil || !base.NothingThere(err) {
			return at
		}
		cut := strings.LastIndexByte(dir, '/')
		if cut < 0 {
			return ""
		}
		dir = dir[:cut]
	}
}

// escRead reads a plain file. No such name is there == false. A name that is there and is not a plain file
// that can be read, a link that leads nowhere included, is an error: it is never the absent state.
func escRead(w base.World, path string) (text []byte, there bool, err error) {
	if _, err := w.FS.Lstat(path); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, false, nil
		}
		return nil, false, checksErrorf("%s cannot be read: %w", path, err)
	}
	if text, err = checksReadFile(w, path); err != nil {
		return nil, false, checksErrorf("%s is there and cannot be read as a plain file: %w", path, err)
	}
	if err = escText(path, text, false); err != nil {
		return nil, false, err
	}
	return text, true, nil
}

// escParse reads an escalation file's text for the resolution rule.
func escParse(path string, text []byte, archived bool) (record.SuppressEntryDoc, []escEntry, error) {
	doc, err := record.SuppressEntriesParse(text)
	if err == nil {
		var entries []escEntry
		if entries, err = escEntries(doc, archived); err == nil {
			return doc, entries, nil
		}
	}
	return doc, nil, checksErrorf("%s: %w", path, err)
}

// escVerify puts one release to the timed-decision check and reads its answer; what the check prints is
// kept out of this verb's own output.
func escVerify(w base.World, corpus steer.Corpus, pending []string, id, kind string, targets ...string) escTimed {
	args := append([]string{id, "--release", kind}, targets...)
	switch {
	case corpus.Dir != "":
		args = append(args, "--dir", corpus.Dir)
	case corpus.Transcript != "":
		args = append(args, "--transcript", corpus.Transcript)
	}
	for _, p := range pending {
		args = append(args, "--pending", p)
	}
	var out, errs bytes.Buffer
	quiet := w
	quiet.Stdout, quiet.Stderr = &out, &errs
	res := record.DecVerify(quiet, args)
	t := escTimed{Outcome: res.Values["outcome"], Exit: res.Exit, Line: res.Values["line"]}
	if t.Line == "" {
		t.Line = strings.TrimRight(errs.String(), "\n")
		if i := strings.IndexByte(t.Line, '\n'); i >= 0 {
			t.Line = t.Line[:i]
		}
	}
	if t.Line == "" {
		t.Line = "the timed-decision check gave no answer"
	}
	if t.Outcome == "" {
		t.Outcome, t.Exit = record.DecUnverifiable, 2
	}
	if v := res.Values["reply"]; v != "" {
		t.Reply = strings.Split(v, "\n")
	}
	if v := res.Values["late"]; v != "" {
		t.Late = strings.Split(v, "\n")
	}
	return t
}

func escPrint(w base.World, lines []string) {
	for _, l := range lines {
		fmt.Fprintln(w.Stdout, l)
	}
}

// EscResolution is the verb. Exit 0 yes or pass, or SKIP `empty` at a gate with no escalation file, or only
// a blank one, and no archive; 1 no, or a finding; 2 the question could not be answered.
func EscResolution(w base.World, args []string) base.Result {
	if len(args) == 0 {
		return base.Usage(w, EscResolutionVerb)
	}
	switch args[0] {
	case "accepted":
		if len(args) != 1 {
			return base.Usage(w, EscResolutionVerb)
		}
		return escAccepted(w)
	case "releases":
		if len(args) != 3 || args[1] != "CORE-EDIT" || args[2] == "" {
			return base.Usage(w, EscResolutionVerb)
		}
		return escReleases(w, args[2])
	case "sprint":
		return escSprint(w, args[1:])
	case "entry":
		return escEntryCited(w, args[1:])
	}
	return base.Usage(w, EscResolutionVerb)
}

func escAccepted(w base.World) base.Result {
	pending, err := escPendingPath(w)
	if err != nil {
		return base.Refuse(w, "%s: %v; nothing was judged", EscResolutionVerb, err)
	}
	text, there, err := escRead(w, pending)
	if err != nil {
		return base.Refuse(w, "%s: %v; nothing was judged", EscResolutionVerb, err)
	}
	if !there {
		fmt.Fprintf(w.Stdout, "NONE: no escalation file (%s), so no operator authorization exists\n", base.ShownName(pending))
		return base.Result{Exit: 1, Values: map[string]string{"terminal": "0", "authorized": "0", "first": ""}}
	}
	_, entries, err := escParse(pending, text, false)
	if err != nil {
		return base.Refuse(w, "%s: %v; nothing was judged", EscResolutionVerb, err)
	}
	ans, terminal, shaped, _, _ := escAuthorized(escScope(entries, "", true, nil, nil), base.ShownName(pending), true, "", nil, nil)
	escPrint(w, ans.Lines)
	return base.Result{Exit: ans.Exit, Values: map[string]string{
		"terminal": strconv.Itoa(terminal), "authorized": strconv.Itoa(shaped), "first": ans.First}}
}

func escReleases(w base.World, target string) base.Result {
	pending, err := escPendingPath(w)
	if err != nil {
		return base.Refuse(w, "%s: %v; nothing was judged", EscResolutionVerb, err)
	}
	archive := escArchiveBeside(pending)
	text, there, err := escRead(w, pending)
	if err == nil {
		_, _, err = escRead(w, archive)
	}
	if err != nil {
		return base.Refuse(w, "%s: %v; nothing was judged", EscResolutionVerb, err)
	}
	none := map[string]string{"decision": "", "first": ""}
	if !there {
		fmt.Fprintf(w.Stdout, "NONE: no escalation file (%s), so no timed decision releases CORE-EDIT %s\n", base.ShownName(pending), base.ShownName(target))
		return base.Result{Exit: 1, Values: none}
	}
	_, entries, err := escParse(pending, text, false)
	if err != nil {
		return base.Refuse(w, "%s: %v; nothing was judged", EscResolutionVerb, err)
	}
	ask := func(id, kind string, targets ...string) escTimed {
		return escVerify(w, steer.Corpus{}, []string{pending, archive}, id, kind, targets...)
	}
	ans, _, _, decision, notes := escAuthorized(escScope(entries, "", true, nil, nil), base.ShownName(pending), false, "CORE-EDIT", []string{target}, ask)
	escPrint(w, ans.Lines)
	escPrint(w, notes)
	return base.Result{Exit: ans.Exit, Values: map[string]string{"decision": decision, "first": ans.First}}
}

// EscAuditPast answers whether the operator authorized an audit to start from a commit. selected is the text
// of the escalation entries that name the commit, chosen by the caller; pending are the escalation files a
// timed decision is read from. Yes when a selected RESOLVED or OVERRIDDEN entry carries an operator
// authorization with the shape of a citation, or names a timed decision that releases AUDIT-PAST for sha.
func EscAuditPast(w base.World, selected []byte, pending []string, sha string) EscAnswer {
	const where = "the selected entries"
	err := escText(where, selected, false)
	var entries []escEntry
	if err == nil {
		_, entries, err = escParse(where, selected, false)
	}
	if err != nil {
		return EscAnswer{Exit: 2, Lines: []string{fmt.Sprintf("%v; nothing was judged", err)}}
	}
	ask := func(id, kind string, targets ...string) escTimed {
		if len(pending) == 0 {
			return escTimed{Outcome: record.DecUnverifiable, Exit: 2, Line: "no escalation file was named to read the decision from"}
		}
		return escVerify(w, steer.Corpus{}, pending, id, kind, targets...)
	}
	ans, _, _, _, notes := escAuthorized(escScope(entries, "", true, nil, nil), where, true, "AUDIT-PAST", []string{sha}, ask)
	ans.Lines = append(ans.Lines, notes...)
	return ans
}

// escSprintAsk is the gate form's arguments. Pending "" is the escalation file of the work tree the caller
// stands in.
type escSprintAsk struct{ Sprint, Pending, Transcript, Dir string }

// escSprintArgs reads the gate form's arguments; why is what is wrong with them.
func escSprintArgs(args []string) (ask escSprintAsk, why string) {
	if len(args) == 0 {
		return ask, "sprint needs a number"
	}
	if ask.Sprint = escSprintNumber(args[0]); ask.Sprint == "" {
		return ask, fmt.Sprintf("the sprint must hold a number (got %q)", args[0])
	}
	into := map[string]*string{"--escalations": &ask.Pending, "--transcript": &ask.Transcript, "--dir": &ask.Dir}
	given := map[string]bool{}
	for i := 1; i < len(args); i += 2 {
		p, ok := into[args[i]]
		switch {
		case !ok:
			return ask, fmt.Sprintf("unknown argument %q", args[i])
		case i+1 == len(args):
			return ask, args[i] + " needs a value"
		case given[args[i]]:
			return ask, args[i] + " is given twice"
		case p == &ask.Pending && args[i+1] == "":
			return ask, args[i] + " names no file"
		}
		given[args[i]] = true
		*p = args[i+1]
	}
	return ask, ""
}

// escCorpus is the corpus a citation is checked over: the directory when it holds a transcript, else the
// one file when it is there, else none. This session's own corpus is never taken. One that is named, is there
// and cannot be looked into is an error.
func escCorpus(w base.World, transcript, dir string) (steer.Corpus, bool, error) {
	if steer.HoldsTranscript(w, dir) && escNamesTranscript(w, dir) {
		return steer.Corpus{Dir: dir}, true, nil
	}
	if dir != "" {
		if err := escNoTranscript(w, dir); err != nil {
			return steer.Corpus{}, false, checksErrorf("the transcript directory %s could not be read: %w", dir, err)
		}
	}
	if transcript != "" {
		st, err := w.FS.Stat(transcript)
		if err == nil && !st.IsRegular {
			return steer.Corpus{}, false, checksErrorf("the transcript %s is there and is no plain file", transcript)
		}
		if err == nil {
			if _, err = w.FS.ReadTail(transcript, 0); err == nil {
				return steer.Corpus{Transcript: transcript}, true, nil
			}
		}
		if err != nil && !base.NothingThere(err) {
			return steer.Corpus{}, false, checksErrorf("the transcript %s could not be read: %w", transcript, err)
		}
	}
	return steer.Corpus{}, false, nil
}

// escNamesTranscript says whether a directory has a transcript, a plain file that can be read, under a name that does not open
// with a dot. steer.HoldsTranscript also counts a directory of such a name, and the corpus then read holds the dot-named
// files beside it. Where such a directory and no such file is there, this alone refuses a citation that a dot-named file
// bears out.
func escNamesTranscript(w base.World, dir string) bool {
	names, err := w.FS.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, name := range names {
		if strings.HasPrefix(name, ".") || !strings.HasSuffix(name, ".jsonl") {
			continue
		}
		if st, err := w.FS.Stat(dir + "/" + name); err != nil || !st.IsRegular {
			continue
		}
		if _, err := w.FS.ReadTail(dir+"/"+name, 0); err == nil {
			return true
		}
	}
	return false
}

// escNoTranscript is nil when a directory that gave no transcript has none to give: it is not there, or every
// plain file in it can be read. Anything in it that could not be looked at is the error.
func escNoTranscript(w base.World, dir string) error {
	st, err := w.FS.Stat(dir)
	if err != nil {
		if base.NothingThere(err) {
			return nil
		}
		return err
	}
	if !st.IsDir {
		return nil
	}
	names, err := w.FS.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, name := range names {
		at := dir + "/" + name
		st, err := w.FS.Stat(at)
		if err == nil && st.IsRegular {
			_, err = w.FS.ReadTail(at, 0)
		}
		if err != nil && !base.NothingThere(err) {
			return err
		}
	}
	return nil
}

// escInForce is the keys of a file's suppressions in force at this gate.
func escInForce(w base.World, file string) (map[string]bool, error) {
	rows, err := SuppressWaivers(w, SuppressOptions{Escalations: file})
	if err != nil {
		return nil, err
	}
	keys := map[string]bool{}
	for _, r := range rows {
		if r.Status == escSuppressed {
			keys[r.Key] = true
		}
	}
	return keys, nil
}

// escUnborn says whether the branch a directory's work tree is on has no commit yet: git can say which branch
// HEAD names, and the branch has no value. Git answers neither question for a branch it cannot read.
func escUnborn(w base.World, dir string) bool {
	branch := escGit(w, dir, "symbolic-ref", "-q", "HEAD")
	if branch.Err != nil || branch.Exit != 0 {
		return false
	}
	value := escGit(w, dir, "rev-parse", "-q", "--verify", "HEAD")
	return value.Err == nil && value.Exit == 1 // 1 is git saying there is no such value; anything above is a failure
}

// escHistory reads what the relabel check needs from git. why is set when the history cannot say anything:
// that fails nothing. An error is a history that is there and could not be read.
func escHistory(w base.World, pending string) (patches []string, why string, err error) {
	cut := strings.LastIndexByte(pending, '/')
	dir, name := pending[:cut+1], pending[cut+1:]
	shallow := escGit(w, dir, "rev-parse", "--is-shallow-repository")
	switch {
	case shallow.Err != nil:
		return nil, "", checksErrorf("the history of %s could not be read: %w", pending, shallow.Err)
	case shallow.Exit != 0:
		if at := escGitEntry(w, strings.TrimRight(dir, "/")); at != "" {
			return nil, "", checksErrorf("the history of %s could not be read: git exits %d, and %s is there", pending, shallow.Exit, at)
		}
		return nil, "the escalation file is in no git work tree", nil
	case strings.TrimRight(string(shallow.Stdout), "\r\n") == "true":
		return nil, "this is a shallow clone", nil
	}
	last := escGit(w, dir, "log", "-1", "--format=%H", "--", name)
	if last.Err != nil {
		return nil, "", checksErrorf("the history of %s could not be read: %w", pending, last.Err)
	}
	if last.Exit != 0 {
		// A branch with no commit yet has no history to fail on; any other failure is one.
		if !escUnborn(w, dir) {
			return nil, "", checksErrorf("the history of %s could not be read (git log exit %d)", pending, last.Exit)
		}
		return nil, "the escalation file has no committed version", nil
	}
	if len(bytes.TrimRight(last.Stdout, "\r\n")) == 0 {
		return nil, "the escalation file has no committed version", nil
	}
	log := escGit(w, dir, "log", "-p", "-U8", "--no-color", "--text", "--no-textconv", "--format=tformat:"+escPatchMark, "--", name)
	if log.Err != nil || log.Exit != 0 {
		return nil, "", checksErrorf("the history of %s could not be read (git log exit %d, %v)", pending, log.Exit, log.Err)
	}
	return escLines(log.Stdout), "", nil
}

func escSprint(w base.World, args []string) base.Result {
	refuse := func(why any) base.Result {
		return base.Refuse(w, "%s: %v; nothing was judged", EscResolutionVerb, why)
	}
	given, why := escSprintArgs(args)
	if why != "" {
		fmt.Fprintf(w.Stderr, "%s: %s\n", EscResolutionVerb, why)
		return base.Usage(w, EscResolutionVerb)
	}
	sprint, transcript, dir, pending := given.Sprint, given.Transcript, given.Dir, given.Pending
	var err error
	if pending == "" {
		if pending, err = escPendingPath(w); err != nil {
			return refuse(err)
		}
	}
	archive := escArchiveBeside(pending)
	text, there, err := escRead(w, pending)
	if err != nil {
		return refuse(err)
	}
	oldText, archived, err := escRead(w, archive)
	if err != nil {
		return refuse(err)
	}
	if !archived && escPlain.blank(string(text)) {
		state := "is blank"
		if !there {
			state = "is not there"
		}
		fmt.Fprintf(w.Stdout, "%s: nothing to examine: %s %s and no archive is beside it\n", EscResolutionVerb, base.ShownName(pending), state)
		return base.Result{Status: "SKIP", Reason: "empty"}
	}
	doc, entries, err := escParse(pending, text, false)
	if err != nil {
		return refuse(err)
	}
	_, oldEntries, err := escParse(archive, oldText, true)
	if err != nil {
		return refuse(err)
	}

	// The in-force set is asked only of a side that holds a suppression field; owed and not given refuses.
	var inForce, inForceOld map[string]bool
	if escOwed(entries) {
		if inForce, err = escInForce(w, pending); err != nil {
			return refuse(checksErrorf("an entry in %s carries a suppression, and whether it is in force could not be read: %w", pending, err))
		}
	}
	if escOwed(oldEntries) {
		if inForceOld, err = escInForce(w, archive); err != nil {
			return refuse(checksErrorf("an entry in %s carries a suppression, and whether it is in force could not be read: %w", archive, err))
		}
	}
	recs := escScope(append(append([]escEntry{}, entries...), oldEntries...), sprint, false, inForce, inForceOld)

	corpus, named, err := escCorpus(w, transcript, dir)
	if err != nil {
		return refuse(err)
	}
	files := []string{pending}
	if archived {
		files = append(files, archive)
	}
	ask := func(id, kind string, targets ...string) escTimed {
		return escVerify(w, corpus, files, id, kind, targets...)
	}

	// The relabel: a hard block of this sprint, committed as one, that now reads as the lead's own call.
	values := map[string]string{"unjudged": ""}
	var findings []base.Finding
	relabelled := 0
	if rows := escAutonomousOf(entries, sprint); len(rows) > 0 {
		patches, why, err := escHistory(w, pending)
		switch {
		case err != nil:
			return refuse(err)
		case why != "":
			values["unjudged"] = "relabel: " + why
			fmt.Fprintf(w.Stderr, "%s: %s, so a hard block relabelled as the lead's own call cannot be read here\n", EscResolutionVerb, why)
		default:
			hard := escCommittedHard(doc.Lines, patches)
			if n := escDoubled(rows, hard); n > 0 {
				values["unjudged"] = fmt.Sprintf("relabel: %d heading(s) committed as a hard block are held twice", n)
				fmt.Fprintf(w.Stderr, "%s: %d heading(s) committed as a hard block are held twice, so which entry was the hard block cannot be read; they are not judged\n", EscResolutionVerb, n)
			}
			for _, row := range escRelabelled(rows, hard) {
				said := "it names no timed decision"
				if row.Timed != "" {
					t := ask(row.Timed, "ENTRY", strings.TrimRight(row.Header, escBlanksPlain))
					if t.released() {
						continue
					}
					said = t.Line
				}
				relabelled++
				findings = append(findings, base.Finding{Rule: escRuleRelabel, Path: pending, Line: row.Line,
					Text: fmt.Sprintf("[%s] was committed as HARD_BLOCK and is now DECIDED_AUTONOMOUSLY; a hard block is resolved by the operator's own words or by a timed decision they let pass: %s", escShort(row.Header), said)})
			}
		}
	}

	verdicts := make([]escVerdict, len(recs))
	var pairs []steer.CitePair
	var waiting []int
	for i, rec := range recs {
		verdicts[i] = escFirst(rec, ask, named)
		if verdicts[i].Cite {
			pairs = append(pairs, steer.CitePair{Quote: verdicts[i].Quote, AuthorizedAt: verdicts[i].At})
			waiting = append(waiting, i)
		}
	}
	if len(pairs) > 0 {
		quoting, err := record.DecQuotingProjects(w, files)
		if err != nil {
			return refuse(err)
		}
		answers, err := steer.CiteBatch(w, corpus, "", pairs, quoting...)
		for n, i := range waiting {
			var ans steer.CiteAnswer
			given := err == nil && n < len(answers)
			if given {
				ans = answers[n]
			} else if err != nil {
				ans.Notes = []string{err.Error()}
			}
			verdicts[i] = escCited(recs[i], verdicts[i], ans, given)
		}
	}

	checked, suppressed, timed, unbounded, refused := len(recs), 0, 0, 0, 0
	report := ""
	for i, v := range verdicts {
		rec := recs[i]
		if rec.Status == escSuppressed {
			suppressed++
		}
		for _, n := range v.Notes {
			fmt.Fprintln(w.Stdout, n)
		}
		path := pending
		if rec.Archived {
			path = archive
		}
		switch {
		case v.Rule != "":
			refused++
			findings = append(findings, base.Finding{Rule: v.Rule, Path: path, Line: rec.Line, Text: v.Text})
		case v.Released:
			timed++
		default:
			report = v.Report
			if v.At == "" {
				unbounded++
			}
		}
	}
	values["checked"], values["suppressed"] = strconv.Itoa(checked), strconv.Itoa(suppressed)
	values["timed"], values["unbounded"] = strconv.Itoa(timed), strconv.Itoa(unbounded)
	values["relabelled"], values["corpus"] = strconv.Itoa(relabelled), report

	exit := escGateExit(verdicts, relabelled)
	if exit != 0 {
		if relabelled > 0 {
			fmt.Fprintf(w.Stderr, "%s: %d S%s hard block(s) relabelled as the lead's own call\n", EscResolutionVerb, relabelled, sprint)
		}
		if refused > 0 {
			fmt.Fprintf(w.Stderr, "%s: %d of %d S%s entr(ies) in scope not backed by a verified operator message or a released timed decision\n", EscResolutionVerb, refused, checked, sprint)
		}
		return base.Result{Exit: exit, Findings: findings, Values: values}
	}
	if checked == 0 {
		fmt.Fprintf(w.Stdout, "%s: PASS: no S%s escalation in scope needs an operator citation\n", EscResolutionVerb, sprint)
		return base.Result{Values: values}
	}
	fmt.Fprintf(w.Stdout, "%s: PASS: all %d S%s escalation(s) in scope are backed by a verified operator message or a released timed decision (RESOLVED or OVERRIDDEN %d, SUPPRESSED %d). unbounded-citation: %d verified with no time bound.\n",
		EscResolutionVerb, checked, sprint, checked-suppressed, suppressed, unbounded)
	if report == "" {
		report = "cite: no citation was put to the citation check on this run."
	}
	fmt.Fprintln(w.Stdout, "      "+base.ShownName(report))
	if timed > 0 {
		fmt.Fprintf(w.Stdout, "      timed-decision: %d of these are released by a verified timed decision, not a quoted message.\n", timed)
	}
	return base.Result{Values: values}
}
