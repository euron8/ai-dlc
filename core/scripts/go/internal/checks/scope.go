package checks

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

const scopeUsage = "[--snapshot <file>] [--answers <file>] [--backlog <file>] [--requests <file>] [--escalations <file>] [--repo <dir>] [--quiet]"

func init() {
	base.Register(base.Verb{Name: ScopeVerb, Usage: scopeUsage, Run: Scope})
}

// scopeBacklog reads a carry-over backlog file and gives its lines.
func scopeBacklog(w base.World, path string) ([]string, error) {
	b, err := record.CloseBacklogRead(w, path)
	return b.Lines, err
}

// scopeVerify checks a timed decision.
var scopeVerify = record.DecVerify

// scopeRun is one check of one routing record.
type scopeRun struct {
	w     base.World
	quiet bool

	snapshot, answers, backlog, requests, escalations, repo string

	text  string // the snapshot
	value string // scope_confirmed
	cite  string // its cite, without its label
	at    string // the time of the scope answer; "" when it has none
	timed bool
	found []ScopeEntry // the answers' entries
}

// Scope is `check scope-confirmation`. Exit 0, outcome `confirmed`: the scope was confirmed, and what it
// deferred is filed. Exit 1, outcome `refused`: it was not. Exit 1, outcome `pending`, with its cause: it
// cannot be decided here. Exit 2: a record could not be read.
func Scope(w base.World, args []string) base.Result {
	r := &scopeRun{w: w}
	flags := map[string]*string{
		"--snapshot": &r.snapshot, "--answers": &r.answers, "--backlog": &r.backlog,
		"--requests": &r.requests, "--escalations": &r.escalations, "--repo": &r.repo,
	}
	r.snapshot = record.SnapshotPath(w)
	r.answers = record.OutputPath(w, record.HistoryAnswersName)
	r.requests = record.OutputPath(w, record.HistoryRequestsName)
	r.backlog = record.OutputPath(w, scopeBacklogRel)
	r.escalations = record.DecPendingPaths(w)[0]
	r.repo = w.Root
	for i := 0; i < len(args); i++ {
		if args[i] == "--quiet" {
			r.quiet = true
			continue
		}
		to, ok := flags[args[i]]
		switch {
		case args[i] == "-h" || args[i] == "--help":
			return base.Usage(w, ScopeVerb)
		case !ok:
			return base.Refuse(w, "%s: unknown argument: %s", ScopeVerb, base.ShownName(args[i]))
		case i+1 >= len(args) || args[i+1] == "":
			return base.Refuse(w, "%s: %s needs a value", ScopeVerb, args[i])
		}
		*to = args[i+1]
		i++
	}
	return r.judge()
}

// scopeBacklogRel is the carry-over backlog under the output directory, and scopeArchiveName its archive
// beside it.
const (
	scopeBacklogRel  = "planning-artifacts/" + "carry-over-backlog" + ".md"
	scopeArchiveName = "carry-over-backlog-archive" + ".md"
)

func (r *scopeRun) say(format string, a ...any) {
	if !r.quiet {
		fmt.Fprintf(r.w.Stdout, format+"\n", a...)
	}
}

func (r *scopeRun) fail(format string, a ...any) {
	fmt.Fprintf(r.w.Stderr, "FAIL: "+format+"\n", a...)
}

func (r *scopeRun) refused(format string, a ...any) base.Result {
	r.fail(format, a...)
	return base.Result{Exit: 1, Values: map[string]string{"outcome": ScopeRefused}}
}

func (r *scopeRun) pending(cause, format string, a ...any) base.Result {
	r.say("PENDING: "+format, a...)
	return base.Result{Exit: 1, Values: map[string]string{"outcome": ScopePending, "cause": cause}}
}

func (r *scopeRun) unread(format string, a ...any) base.Result {
	return base.Refuse(r.w, ScopeVerb+": "+format, a...)
}

// file says whether a plain file stands at path. An error is a path that could not be looked at, or one
// that holds something else.
func (r *scopeRun) file(path string) (bool, error) {
	st, err := r.w.FS.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !st.IsRegular {
		return false, fmt.Errorf("%s is not a plain file", base.ShownName(path))
	}
	return true, nil
}

func (r *scopeRun) judge() base.Result {
	text, err := anchorText(r.w, r.snapshot)
	if err != nil {
		return r.unread("the pipeline snapshot cannot be read: %v. A verdict on a snapshot that is not there would be about nothing.", err)
	}
	r.text = text
	for _, f := range []string{scopeValueField, scopeCiteField, scopeSprintField, coverageCiteField} {
		if ScopeFieldDoubt(r.text, f) {
			return r.unread("%s of %s cannot be read: a blank outside ASCII stands beside it", f, base.ShownName(r.snapshot))
		}
	}
	if ScopeDeferredDoubt(r.text) {
		return r.unread("%s of %s cannot be read: a blank outside ASCII stands before its colon", scopeDeferredField, base.ShownName(r.snapshot))
	}

	live, answersErr := r.file(r.answers)
	if live {
		var list record.DecHistList
		if list, answersErr = specHistory(r.w, r.answers); answersErr == nil {
			r.found = ScopeEntriesOf(list)
		}
	}
	r.say("answers_entries_scanned: %d", len(r.found))
	r.say("  snapshot: %s", base.ShownName(r.snapshot))
	r.say("  answers:  %s", base.ShownName(r.answers))
	r.say("  backlog:  %s", base.ShownName(r.backlog))

	if !strings.Contains(r.text, scopeRequestField) {
		return r.pending(ScopeNoRecord, "EXAMINED NOTHING — the snapshot carries no routing record, so there is nothing to confirm.")
	}
	r.value = ScopeField(r.text, scopeValueField)
	r.cite = ScopeField(r.text, scopeCiteField)
	if r.value == "timed" {
		if res, ok := r.decided(); !ok {
			return res
		}
	} else {
		if answersErr != nil {
			return r.unread("the operator's answers cannot be read: %v. Entries that were not read are not entries that are not there.", answersErr)
		}
		if !live {
			return r.pending(ScopeNoAnswers, "%s is not there, so the hook that records the operator's answers is not installed and nothing could have recorded the confirmation. Install it and this check can decide.", base.ShownName(r.answers))
		}
		if res, ok := r.confirmed(); !ok {
			return res
		}
	}

	items, list := r.deferred()
	if items.Exit == 2 {
		return items
	}
	locked := r.locked(list)
	if locked.Exit != 0 {
		return locked
	}
	return items
}

// decided checks the timed form: the scope decision was shown to the operator and released this scope.
func (r *scopeRun) decided() (base.Result, bool) {
	sprint := ScopeField(r.text, scopeSprintField)
	ask, _ := CoverageCite(ScopeField(r.text, coverageCiteField))
	if !scopeDecisionRe.MatchString(r.cite) || !scopeDigitsRe.MatchString(sprint) || ask == "" || strings.HasPrefix(ask, "--") {
		return r.refused("scope_confirmed is 'timed', which needs scope_confirmed_cite: DP-<s>-<n>, an integer sprint_id and a user_request_cite; read '%s', '%s' and '%s'.", base.ShownLine(r.cite), base.ShownLine(sprint), base.ShownLine(ask)), false
	}
	args := []string{r.cite, "--release", "Confirm", "scope", "S" + sprint, ask}
	for _, id := range ScopeAlso(r.text) {
		args = append(args, "--also", id)
	}
	for _, f := range []string{r.escalations, strings.TrimSuffix(r.escalations, ".md") + "-archive" + ".md"} {
		there, err := r.file(f)
		if err == nil && there {
			err = specNul(r.w, f)
		}
		if err != nil {
			return r.unread("the escalations file cannot be read: %v", err), false
		}
		args = append(args, "--pending", f)
	}
	// The decision's own lines are part of this answer, not lines of this check's output.
	var out bytes.Buffer
	quiet := r.w
	quiet.Stdout, quiet.Stderr = &out, &out
	res := scopeVerify(quiet, args)
	first, _, _ := strings.Cut(out.String(), "\n")
	first = base.ShownLine(first)

	when, after := "", ""
	switch outcome := res.Values["outcome"]; {
	case outcome == record.DecReleased && res.Exit == 0:
		when = res.Values["shown"]
	case outcome == record.DecAnswered:
		confirmation := "Confirm scope S" + sprint
		if !utf8.Valid(out.Bytes()) {
			return r.refused("the recorded answer to the scope decision %s holds a byte that is not valid UTF-8, so no line of it is read as '%s'. Put the scope as a new decision.", r.cite, confirmation), false
		}
		if !ScopeReplyConfirms(res.Values["reply"], confirmation) {
			return r.refused("the operator answered the scope decision %s with something other than '%s':\n%sApply that reply to the scope and put the corrected scope as a new decision.", r.cite, confirmation, out.String()), false
		}
		when, _, _ = strings.Cut(res.Values["heading"], " ")
		if after = res.Values["after"]; after != "" {
			after = " Said after it was checked, and not recorded for this decision: " + after
		}
	case outcome == record.DecUnverifiable && res.Exit == 2:
		return r.pending(ScopeUnverifiable, "the scope decision %s could not be verified here: %s", r.cite, first), false
	default:
		return r.refused("the scope decision %s does not release this sprint's scope: %s", r.cite, first), false
	}
	r.timed = true
	if at := ScopeTimedStamp(when); scopeStampRe.MatchString(at) {
		r.at = at
	}
	r.say("PASS  scope_confirmed: timed; %s was shown to the operator and released this scope (%s).%s", r.cite, first, after)
	return base.Result{}, true
}

// confirmed checks that the record's confirmation is an answer the operator gave.
func (r *scopeRun) confirmed() (base.Result, bool) {
	n := len(r.found)
	switch r.value {
	case "confirmed", "corrected":
	case "":
		return r.refused("the routing record carries no 'scope_confirmed' field, and the operator's answers are recorded (%d of them): the pause at which the operator confirms the scope did not happen. A sprint may not plan against a scope no operator saw.", n), false
	default:
		return r.refused("scope_confirmed is '%s', which is not one of confirmed|corrected|timed. There is no value for 'does not apply': every sprint resolves a scope.", base.ShownLine(r.value)), false
	}
	r.cite, _ = CoverageCite(r.cite)
	switch {
	case r.cite == "":
		return r.refused("scope_confirmed is '%s' but there is no scope_confirmed_cite. Copy the SHA256 of the matching entry of %s, or write 'none'.", r.value, base.ShownName(r.answers)), false
	case r.cite == "none" && n > 0:
		return r.refused("scope_confirmed_cite is 'none', but %s holds %d recorded answers. Cite the entry, do not write 'none' over it.", base.ShownName(r.answers), n), false
	case r.cite == "none":
		r.say("PASS  scope_confirmed: %s; cite 'none' against an empty capture file.", r.value)
		r.say("      Honest gap: the operator dismissed the prompt and the lead said so.")
		return base.Result{}, true
	case !scopeHexRe.MatchString(r.cite):
		return r.refused("scope_confirmed_cite '%s' is not a hex SHA256 and is not 'none'.", base.ShownLine(r.cite)), false
	}
	e, found, malformed := ScopeCited(r.found, r.cite)
	switch {
	case malformed:
		return r.refused("scope_confirmed_cite '%s' names a malformed entry in %s, so where the operator's answer ends is not known. Ask the scope question again and cite the new entry.", r.cite, base.ShownName(r.answers)), false
	case !found:
		return r.refused("scope_confirmed_cite '%s' resolves to no entry in %s (%d entries scanned). The hash is copied from a recorded entry, never computed.", r.cite, base.ShownName(r.answers), n), false
	}
	if !utf8.ValidString(e.Time) {
		return r.refused("scope_confirmed_cite '%s' names an entry in %s whose time is not UTF-8 text, so when the operator answered is not known. Ask the scope question again and cite the new entry.", r.cite, base.ShownName(r.answers)), false
	}
	if scopeStampRe.MatchString(e.Time) {
		r.at = e.Time
	}
	r.say("PASS  scope_confirmed: %s; cite resolves to a recorded answer of the operator.", r.value)
	return base.Result{}, true
}

// deferred checks what the record says the scope deferred. list is the text of its bracketed list.
func (r *scopeRun) deferred() (res base.Result, list string) {
	value, has := ScopeDeferred(r.text)
	if !has {
		return r.undeferred(), ""
	}
	ok := base.Result{Values: map[string]string{"outcome": ScopeConfirmed}}
	list, none, readable := ScopeDeferredList(value)
	if none {
		r.say("PASS  scope_deferred_items: none (whether nothing was deferred is not checkable here).")
		return ok, ""
	}
	if !readable {
		return r.refused("scope_deferred_items is '%s': neither 'none' nor a bracketed list on one line such as [CO-S315-X, CO-S315-Y].", base.ShownLine(value)), ""
	}
	// Both files are read before any id is looked up: one that cannot be read answers for no id.
	i := strings.LastIndexByte(r.backlog, '/')
	files := []string{r.backlog, r.backlog[:i+1] + scopeArchiveName}
	lines := make([][]string, len(files))
	for i, f := range files {
		there, err := r.file(f)
		if err == nil && there {
			lines[i], err = scopeBacklog(r.w, f)
		}
		if err != nil {
			return r.unread("the carry-over backlog cannot be read: %v. A deferred id looked up in a file that could not be read would be a verdict about nothing.", err), ""
		}
	}
	bad := false
	items := ScopeListed(list)
	for _, id := range items {
		if !ScopeItemOK(id) {
			r.fail("scope_deferred_items holds '%s', which is no carry-over id: ids are CO-S<N>-<DESCRIPTOR>.", base.ShownLine(id))
			bad = true
			continue
		}
		at := 0
		status, filed, stated := ScopeBacklogStatus(lines[0], id)
		if !filed {
			at = 1
			status, filed, stated = ScopeBacklogStatus(lines[1], id)
		}
		switch {
		case !filed:
			r.fail("scope_deferred_items id '%s' resolves to no '### %s' heading in %s or its archive. A deferred part that was never filed is lost.", id, id, base.ShownName(r.backlog))
		case !stated:
			r.fail("'%s' in %s carries no status line.", id, base.ShownName(files[at]))
		case strings.HasPrefix(status, "CLOSED"):
			r.fail("scope_deferred_items id '%s' resolves to a CLOSED item in %s. A part deferred when the scope was confirmed cannot already be closed.", id, base.ShownName(files[at]))
		default:
			continue
		}
		bad = true
	}
	if len(items) == 0 {
		r.fail("scope_deferred_items is an empty list; write 'none' when nothing was deferred.")
		bad = true
	}
	r.say("deferred_items_checked: %d", len(items))
	if bad {
		return base.Result{Exit: 1, Values: map[string]string{"outcome": ScopeRefused}}, list
	}
	r.say("PASS  scope_deferred_items: %d id(s), each a filed, not-CLOSED carry-over item.", len(items))
	return ok, list
}

// undeferred decides a record with no deferred-items field: owed when the scope answer was given at or after
// the commit that first stamped the release that owes it.
func (r *scopeRun) undeferred() base.Result {
	answered, ok := ScopeAnswerTime(r.at)
	if !ok {
		return r.pending(ScopeLegacy, "scope_deferred_items is absent and the confirmation has no recorded time (cite '%s'), so whether the field was owed cannot be decided.", r.cite)
	}
	git := func(args ...string) base.Out {
		return r.w.Run(base.Cmd{Argv: append([]string{"git", "-C", r.repo}, args...), Unset: adoptGitUnset, Env: []string{"LC_ALL=C"}})
	}
	is, err := r.repository(git)
	if err != nil {
		return r.unread("git cannot be asked about %s: %v", base.ShownName(r.repo), err)
	}
	if !is {
		return r.pending(ScopeLegacy, "scope_deferred_items is absent and %s is not a git work tree, so the release that introduced the field cannot be dated against the answer.", base.ShownName(r.repo))
	}
	out := git("log", "--no-color", "--no-ext-diff", "-p", "--format=C %ct", "--", ".claude/.ai-dlc-version")
	stamped, ok := ScopeStampedAt(string(out.Stdout))
	switch {
	case out.Err == nil && out.Exit != 0 && ScopeGitSays(out.Stderr, "your current branch '", "' does not have any commits yet"):
		return r.pending(ScopeLegacy, "scope_deferred_items is absent and %s has no commit, so no commit stamps the version file at %s or later.", base.ShownName(r.repo), ScopeRelease)
	case out.Err != nil || out.Exit != 0:
		return r.unread("the history of the version stamp in %s cannot be read: %s", base.ShownName(r.repo), scopeGitWhy(out))
	case !ok:
		return r.pending(ScopeLegacy, "scope_deferred_items is absent and no commit in %s stamps the version file at %s or later: this project predates the field.", base.ShownName(r.repo), ScopeRelease)
	case answered < stamped:
		return r.pending(ScopeLegacy, "scope_deferred_items is absent, and the scope answer (%s) predates the first commit that stamps %s or later. The record is a legacy one.", r.at, ScopeRelease)
	}
	return r.refused("the routing record carries no 'scope_deferred_items' field, and the scope answer it cites (%s) was given on %s or later, which owes it. File every deferred part of the ask in the carry-over backlog and record the ids, or write 'scope_deferred_items: none'.", r.at, ScopeRelease)
}

// locked checks that no live deferral request names an item of the confirmed scope. Exit 0 for none.
func (r *scopeRun) locked(list string) base.Result {
	there, err := r.file(r.escalations)
	if err != nil {
		return r.unread("the escalations file cannot be read: %v", err)
	}
	if !there {
		r.say("locked_scope_deferrals_scanned: 0 (no escalations file at %s; nothing deferred)", base.ShownName(r.escalations))
		return base.Result{}
	}
	if err := specNul(r.w, r.escalations); err != nil {
		return r.unread("the escalations file cannot be read: %v", err)
	}
	doc, err := record.SuppressEntriesRead(r.w, r.escalations)
	if err != nil {
		return r.unread("%v", err)
	}
	l := ScopeLocked{Asked: map[string]bool{}, Deferred: ScopeRatified(list), From: r.at}
	if s := ScopeField(r.text, scopeSprintField); scopeDigitsRe.MatchString(s) {
		l.Sprint = s
	}
	ask, _ := CoverageCite(ScopeField(r.text, coverageCiteField))
	asked, why := false, "no resolvable user_request_cite"
	if ask != "" && ask != "none" {
		there, err := r.file(r.requests)
		var hist record.DecHistList
		if err == nil && there {
			hist, err = specHistory(r.w, r.requests)
		}
		if err != nil {
			return r.unread("the operator's requests cannot be read: %v. Entries that were not read are not entries that are not there.", err)
		}
		e, found, malformed := ScopeCited(ScopeEntriesOf(hist), ask)
		if asked = found; found {
			for _, id := range ScopeNamed(strings.Join(e.Body, "\n")) {
				l.Asked[id] = true
			}
		}
		if malformed {
			why = "user_request_cite names a malformed entry, whose text cannot be delimited"
		}
	}
	if !asked {
		r.say("SKIP  locked-scope ask leg: %s (cite '%s', requests %s), so ids the operator's ask named are NOT joined; only CO-S<sprint_id>- ids are.", why, base.ShownLine(ask), base.ShownName(r.requests))
	}
	if l.Sprint == "" {
		r.say("SKIP  locked-scope sprint leg: the snapshot carries no integer sprint_id, so CO-S<N>- ids are NOT joined.")
	}
	hits, n := ScopeDeferrals(doc, l)
	for _, h := range hits {
		r.fail("a live DEFERRAL_REQUEST defers an item the operator confirmed:\n      entry: %s\n      locked id(s): %s\n      A confirmed item is never deferred by the lead. Put the deferral to the operator and record the answer on this entry.", base.ShownLine(h.Entry), strings.Join(h.IDs, " "))
	}
	from := r.at
	if from == "" {
		from = "the start of the file"
	}
	r.say("locked_scope_deferrals_scanned: %d (sprint %s; ask ids %d; window from %s)", n, specJoinOr(l.Sprint, "unknown"), len(l.Asked), from)
	switch {
	case hits != nil:
		return base.Result{Exit: 1, Values: map[string]string{"outcome": ScopeRefused}}
	case asked && l.Sprint != "":
		r.say("PASS  no live DEFERRAL_REQUEST names a confirmed-scope item (ask leg: %d id(s); sprint leg: CO-S%s- ids).", len(l.Asked), l.Sprint)
	case asked:
		r.say("PARTIAL  locked-scope arm: only the ask leg ran (%d id(s)); CO-S<N>- items are NOT checked.", len(l.Asked))
	case l.Sprint != "":
		r.say("PARTIAL  locked-scope arm: only the sprint leg ran (CO-S%s- ids); ids the operator's ask named are NOT checked.", l.Sprint)
	default:
		r.say("SKIP  locked-scope arm: both legs SKIPPED; %d live deferral(s) were scanned against nothing.", n)
	}
	return base.Result{}
}

// scopeGitWhy is why a git gave no answer, on one line.
func scopeGitWhy(out base.Out) string {
	if out.Err != nil {
		return out.Err.Error()
	}
	return base.ShownName(strings.TrimRight(string(out.Stderr), "\n"))
}

// repository says whether the directory asked about stands in a git repository. It is no when git says so and
// neither that directory nor one above it holds a `.git` or is a bare repository. An error is a directory that is
// not there or cannot be looked at, a git that fails otherwise, and a repository that git passes over: it cannot
// be read, and one around it does not answer for it.
func (r *scopeRun) repository(git func(...string) base.Out) (bool, error) {
	dir, err := base.PhysicalPath(r.w.FS, r.w.Cwd, r.repo)
	if err != nil {
		return false, err
	}
	st, err := r.w.FS.Stat(dir)
	if err != nil {
		return false, err
	}
	if !st.IsDir {
		return false, errors.New("it is not a directory")
	}
	holder, ask := "", "--show-toplevel"
	for at := strings.TrimSuffix(dir, "/"); ; at = at[:strings.LastIndexByte(at, '/')] {
		tree, err := r.there(at + "/.git")
		if err != nil {
			return false, err
		}
		bare := false
		if !tree {
			if bare, err = r.bare(at); err != nil {
				return false, err
			}
		}
		if bare {
			ask = "--absolute-git-dir"
		}
		if tree || bare {
			holder = at + "/"
			break
		}
		if at == "" {
			break
		}
	}
	out := git("rev-parse", "--git-dir")
	if out.Err != nil || out.Exit != 0 && (holder != "" || !ScopeGitSays(out.Stderr, "not a git repository")) {
		return false, errors.New(scopeGitWhy(out))
	}
	if out.Exit != 0 || holder == "" {
		return out.Exit == 0, nil
	}
	if out = git("rev-parse", ask); out.Err != nil || out.Exit != 0 {
		return false, errors.New(scopeGitWhy(out))
	}
	top := strings.TrimSuffix(string(out.Stdout), "\n")
	if same, err := r.w.FS.SameFile(top, holder); err != nil {
		return false, err
	} else if !same {
		return false, fmt.Errorf("git answers from %s and passes over the repository of %s", base.ShownName(top), base.ShownName(holder))
	}
	return true, nil
}

// bare says whether a directory is a bare repository, whole or damaged: it holds two of the three names git
// knows one by.
func (r *scopeRun) bare(at string) (bool, error) {
	n := 0
	for _, name := range []string{"HEAD", "objects", "refs"} {
		is, err := r.there(at + "/" + name)
		if err != nil {
			return false, err
		}
		if is {
			n++
		}
	}
	return n >= 2, nil
}

// there says whether a name exists. An error is one that cannot be looked at.
func (r *scopeRun) there(path string) (bool, error) {
	if _, err := r.w.FS.Lstat(path); err == nil || !errors.Is(err, fs.ErrNotExist) {
		return err == nil, err
	}
	return false, nil
}
