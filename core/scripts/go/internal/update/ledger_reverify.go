package update

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// ledgerRun is one re-verification.
type ledgerRun struct {
	w        base.World
	p        Proj
	h        *ledgerHistory
	dist     string // the clone, as a receipt gets it
	ledger   string // from the project's root; "" when it is not in the project
	receipts []ledgerReceipt
	commits  []ledgerCommit
	spots    []ledgerSpot // the placed theirs_has and theirs_lacks receipts of all open entries
	shown    map[string]string
	rows     []LedgerRow
	count    ledgerCounts

	theirsTree, theirsTreeWhy string
	differs, asked            bool // whether the two releases differ, and whether that was asked
	project                   int  // 0 not asked, 1 the project has tracked files, 2 it has none
}

// errLedgerInput is the run that could not start; its row says why.
var errLedgerInput = errors.New("the ledger could not be held against the release; nothing was re-verified")

// LedgerReverify re-runs the receipts of the open entries of the project at w.Root. An empty ledger names
// LedgerFile. An error means the run did not finish; rows may come with it, and a caller prints them. No row
// and no error means there was nothing to say.
func LedgerReverify(w base.World, refs LedgerRefs, ledger string) ([]LedgerRow, error) {
	return ledgerReverify(w, ledger, func(Proj) (LedgerRefs, error) { return refs, nil })
}

// ledgerReverify asks for the releases only once it has read a ledger that holds an entry.
func ledgerReverify(w base.World, ledger string, refsOf func(Proj) (LedgerRefs, error)) ([]LedgerRow, error) {
	r := &ledgerRun{w: w, shown: map[string]string{}}
	var err error
	if r.p, err = ProjOpen(w, w.Root); err != nil {
		return nil, err
	}
	doc, had, err := r.read(ledger)
	if err != nil {
		return r.rows, err
	}
	if !had || len(ledgerEntries(doc)) == 0 {
		return nil, nil
	}
	if _, err := r.p.OwnGit(); err != nil {
		return nil, err
	}
	refs, err := refsOf(r.p)
	if err != nil {
		return nil, err
	}
	if err := r.open(refs); err != nil {
		return r.rows, err
	}
	says := ledgerGrammarSays(doc)
	closes := make([]ledgerCloses, len(says))
	for i, s := range says {
		closes[i] = s.ledgerCloses
	}
	r.receipts = ledgerReceipts(doc, closes)
	if err := r.search(); err != nil {
		return r.rows, err
	}
	for i := 0; i < len(r.receipts); {
		n := i + 1
		for n < len(r.receipts) && r.receipts[n].Ord > 1 {
			n++
		}
		if err := r.entry(r.receipts[i:n]); err != nil {
			return r.rows, err
		}
		i = n
	}
	if d := r.count.detail(); d != "" {
		r.add(LedgerReceiptsUndecided, "(receipt base controls)", d)
	}
	for _, s := range ledgerSwallows(doc, closes) {
		r.add(LedgerEntrySwallowed, s.Entry, s.detail())
	}
	for _, m := range ledgerMidLines(doc, closes) {
		r.add(LedgerNeedsReview, m.Entry, fmt.Sprintf("mid-line receipt: line %d holds `verify: %s` in the middle of a sentence and the entry has no receipt on a line of its own, so nothing was run. Move the receipt to the start of a line.", m.Line, m.Verb))
	}
	return r.rows, nil
}

// read reads the ledger. One that was named must be there; the project's own may be missing.
func (r *ledgerRun) read(ledger string) (doc []byte, had bool, err error) {
	if ledger == "" {
		r.ledger = LedgerFile
		if doc, had, err = r.p.Read(LedgerFile); err == nil && !had {
			if _, link, lerr := r.p.Lstat(LedgerFile); lerr != nil || link {
				return nil, false, fmt.Errorf("the ledger %s is a link to nothing", LedgerFile)
			}
		}
	} else {
		shown := base.ShownName(ledger)
		at, perr := "", errors.New("its path has a \"..\" part; name it without one")
		if !slices.Contains(strings.Split(ledger, "/"), "..") {
			at, perr = base.PhysicalFile(r.w.FS, r.w.Cwd, ledger)
		}
		if perr == nil {
			var info base.Info
			if info, perr = r.w.FS.Stat(at); perr == nil && !info.IsRegular {
				perr = errors.New("it is not a file")
			}
		}
		if perr != nil {
			r.add(LedgerInputUnresolved, shown, fmt.Sprintf("the ledger cannot be read: %v. Nothing was re-verified.", perr))
			return nil, false, errLedgerInput
		}
		r.ledger, _ = strings.CutPrefix(at, r.p.Root()+"/")
		if r.ledger == at {
			r.ledger = ""
		}
		had = true
		doc, err = r.w.FS.ReadFile(at)
	}
	if err != nil {
		return nil, false, fmt.Errorf("the ledger cannot be read: %w", err)
	}
	if err := ledgerTextOK(doc); err != nil {
		return nil, false, fmt.Errorf("the ledger %w", err)
	}
	return doc, had, nil
}

// open resolves the two releases, once, to commits.
func (r *ledgerRun) open(refs LedgerRefs) error {
	r.h = &ledgerHistory{d: distShared(r.w, refs.rel, refs.Dist)}
	for _, x := range []struct {
		what, ref string
		to        *string
	}{{"base", refs.Base, &r.h.base}, {"theirs", refs.Theirs, &r.h.theirs}} {
		id, err := r.h.d.Commit(x.ref)
		if err != nil {
			r.add(LedgerInputUnresolved, base.ShownName(x.ref), fmt.Sprintf("%s does not resolve in the clone: %v. Nothing was re-verified.", x.what, err))
			return errLedgerInput
		}
		*x.to = id
	}
	var err error
	if r.dist, err = base.PhysicalPath(r.w.FS, r.w.Cwd, refs.Dist); err != nil {
		return err
	}
	return r.h.open(refs.Theirs)
}

// add adds a row. A field holds no tab and no line end.
func (r *ledgerRun) add(status, entry, detail string) {
	flat := func(s string) string {
		return strings.Map(func(c rune) rune {
			if c < ' ' || c == 0x7f {
				return ' '
			}
			return c
		}, s)
	}
	r.rows = append(r.rows, LedgerRow{Status: status, Entry: flat(entry), Detail: flat(detail)})
}

// search finds the commits that name any open entry, and places the receipts that read one file.
func (r *ledgerRun) search() error {
	var words []string
	for _, rc := range r.receipts {
		if id := ledgerNameID(rc.Entry); id != "" {
			words = ledgerAdd(ledgerAdd(words, id), ledgerSprintOf(rc.Entry))
		}
		if a, ok := ledgerReads(rc); ok {
			if at, placed := ledgerPlace(a.Path, r.h.files); placed && len(a.Texts) > 0 && !strings.Contains(a.Shown, `\`) {
				r.spots = append(r.spots, ledgerSpot{Entry: ledgerKey(rc.Entry), Path: at, Texts: a.Texts})
			}
		}
	}
	var err error
	r.commits, err = r.h.commits(words)
	return err
}

// ledgerReads is the anchor of a theirs_has or theirs_lacks receipt.
func ledgerReads(rc ledgerReceipt) (ledgerAnchor, bool) {
	verb, rest := ledgerDirective(rc.Text)
	if verb != ledgerVerbHas && verb != ledgerVerbLacks {
		return ledgerAnchor{}, false
	}
	a, _ := ledgerAnchorOf(rest)
	return a, true
}

// entry judges one open entry: the commits that name it, then its receipts.
func (r *ledgerRun) entry(receipts []ledgerReceipt) error {
	named, err := r.naming(receipts)
	if err != nil {
		return err
	}
	for _, rc := range receipts {
		if rc.Of == 0 {
			continue
		}
		at := len(r.rows)
		if err := r.receipt(rc, named); err != nil {
			return err
		}
		if rc.Of > 1 {
			for i := at; i < len(r.rows); i++ {
				r.rows[i].Detail += fmt.Sprintf(" [receipt %d/%d]", rc.Ord, rc.Of)
			}
		}
	}
	return nil
}

func ledgerCommitsShown(ids []string) string {
	short := make([]string, len(ids))
	for i, id := range ids {
		short[i] = id[:12]
	}
	if len(ids) == 1 {
		return "commit " + short[0]
	}
	return fmt.Sprintf("%d commits (newest first, none chosen): %s", len(ids), strings.Join(short, ","))
}

// naming adds the row of the commits that name the entry.
func (r *ledgerRun) naming(receipts []ledgerReceipt) (ledgerNaming, error) {
	label := receipts[0].Entry
	id := ledgerNameID(label)
	if id == "" {
		return ledgerNaming{}, nil
	}
	var holding []ledgerCommit
	for _, c := range r.commits {
		if strings.Contains(c.Message, id) {
			holding = append(holding, c)
		}
	}
	if len(holding) == 0 {
		r.sprint(label)
		return ledgerNaming{}, nil
	}
	known := true
	var paths, shown []string
	for _, rc := range receipts {
		a, ok := ledgerReads(rc)
		if !ok {
			continue
		}
		at, placed := ledgerPlace(a.Path, r.h.files)
		known = known && placed
		paths = ledgerAdd(paths, at)
		if at != a.Path {
			at = a.Path + " (found by its name at " + at + ")"
		}
		shown = ledgerAdd(shown, at)
	}
	var naming []ledgerCommit
	for i := range holding {
		if !ledgerMessageNames(holding[i].Message, id) {
			continue
		}
		if known && len(paths) > 0 && holding[i].cutsRelease() {
			if err := r.h.spanFiles(&holding[i]); err != nil {
				return ledgerNaming{}, err
			}
		}
		naming = append(naming, holding[i])
	}
	n := ledgerNamed(id, holding, paths, known, r.h.distOnly)
	where, files := ledgerCommitsShown(n.Commits), strings.Join(shown, "; ")
	var others []string
	if n.Status == LedgerNamedUpstream && known && len(paths) > 0 {
		to, all, err := r.attributed(label, receipts, naming, paths)
		if err != nil {
			return ledgerNaming{}, err
		}
		if all {
			n.Status, others = LedgerNamedSiblingAttributed, to
		}
	}
	const read = " Naming an entry is not absorbing it, so no version is given: read the commits."
	switch n.Status {
	case LedgerNamedCitedOnly:
		r.add(n.Status, label, "the distribution's history holds this id in "+where+", and only on a `Not-discharged:` line, which says the entry is still open.")
	case LedgerNamedDocsOnly:
		r.add(n.Status, label, "the distribution's history names this id in "+where+", and none of that changes a file a project receives or cuts a release."+read)
	case LedgerNamedOffSubject:
		r.add(n.Status, label, "the distribution's history names this id in "+where+", and none of that changes the files this entry's receipts read: "+files+". A commit that cuts a release was judged on everything since the release before it."+read)
	case LedgerNamedSiblingAttributed:
		r.add(n.Status, label, "the distribution's history names this id in "+where+" and changes a file its receipts read ("+files+"), but every change there holds the text of another entry the same commit names, and none holds this one's: "+strings.Join(others, ", ")+"."+read)
	default:
		more := ""
		if receipts[0].Of == 0 {
			more = " The entry has no receipt, so this is the only sign it gives."
		}
		r.add(n.Status, label, "the distribution's history names this id in "+where+"."+more+read)
	}
	return n, nil
}

// attributed asks whether the naming commits answer for other entries.
func (r *ledgerRun) attributed(label string, receipts []ledgerReceipt, naming []ledgerCommit, paths []string) ([]string, bool, error) {
	key := ledgerKey(label)
	var mine, others []ledgerSpot
	for _, s := range r.spots {
		if s.Entry == key {
			mine = append(mine, s)
		} else if slices.Contains(paths, s.Path) {
			others = append(others, s)
		}
	}
	want := 0
	for _, rc := range receipts {
		if _, ok := ledgerReads(rc); ok {
			want++
		}
	}
	if len(mine) < want || len(others) == 0 {
		return nil, false, nil
	}
	var spans []ledgerSpan
	for _, c := range naming {
		diff, err := r.h.diff(c, paths)
		if err != nil {
			return nil, false, err
		}
		spans = append(spans, ledgerSpan{Message: c.Message, Diff: diff})
	}
	to, all, err := ledgerAttributed(mine, others, spans)
	if err != nil {
		// Git prints a name with a quote in it in a form of its own; the plain row stays.
		return nil, false, nil
	}
	return to, all, nil
}

// sprint adds one row for a sprint's bare id that a commit holds: it does not say which entry is meant.
func (r *ledgerRun) sprint(label string) {
	sp := ledgerSprintOf(label)
	if sp == "" || slices.ContainsFunc(r.rows, func(x LedgerRow) bool { return x.Status == LedgerNamedAmbiguous && x.Entry == sp }) {
		return
	}
	var ids []string
	reach := false
	for _, c := range r.commits {
		if ledgerMessageNamesSprint(c.Message, sp) {
			ids = append(ids, c.ID)
			reach = reach || ledgerReaches(c, r.h.distOnly)
		}
	}
	if len(ids) == 0 {
		return
	}
	var entries, unasked []string
	for _, rc := range r.receipts {
		if strings.HasPrefix(rc.Entry, sp+"-") {
			entries = ledgerAdd(entries, rc.Entry)
			if ledgerNameID(rc.Entry) == "" {
				unasked = ledgerAdd(unasked, rc.Entry)
			}
		}
	}
	d := fmt.Sprintf("the distribution's history holds this sprint's bare id in %s; %d open entries carry it, and nothing says which is meant. Read the commits and decide for each entry.", ledgerCommitsShown(ids), len(entries))
	if !reach {
		d += " None of them changes a file a project receives or cuts a release."
	}
	if len(unasked) > 0 {
		d += " The history was not searched for these, whose title is more than an id: " + strings.Join(unasked, "; ") + "."
	}
	r.add(LedgerNamedAmbiguous, sp, d)
}

// receipt judges one receipt.
func (r *ledgerRun) receipt(rc ledgerReceipt, named ledgerNaming) error {
	verb, rest := ledgerDirective(rc.Text)
	if rc.Wide && verb != ledgerVerbManual {
		r.add(LedgerNeedsReview, rc.Entry, "unresolved: the receipt ends in a character that only some locales take for a space, and it may be part of what the receipt looks for. Remove it.")
		return nil
	}
	switch verb {
	case ledgerVerbHas, ledgerVerbLacks:
		return r.anchor(rc.Entry, verb, rest)
	case ledgerVerbSh:
		return r.sh(rc.Entry, rest, named)
	case ledgerVerbManual:
		if record.LedgerEntryID(rc.Entry) == "" {
			r.add(LedgerNeedsReview, rc.Entry, "unresolved: `verify: manual` stands under a title that is no entry id, so this row names no entry that can be found. Give the entry an id.")
			return nil
		}
		r.add(LedgerHandReview, rc.Entry, "verify: manual: nothing to run, by design. Judge the entry against theirs (v"+r.h.version+").")
		return nil
	}
	r.add(LedgerNeedsReview, rc.Entry, "unresolved: `"+base.ShownName(rc.Text)+"` opens with none of theirs_lacks, theirs_has, sh and manual.")
	return nil
}

func (r *ledgerRun) show(ref, file string) (string, error) {
	key := ref + ":" + file
	if s, ok := r.shown[key]; ok {
		return s, nil
	}
	b, _, err := r.h.d.Show(ref, file)
	if err != nil {
		return "", err
	}
	r.shown[key] = string(b)
	return string(b), nil
}

// anchor judges a theirs_has or theirs_lacks receipt.
func (r *ledgerRun) anchor(entry, verb, rest string) error {
	a, why := ledgerAnchorOf(rest)
	if why != "" {
		r.add(LedgerNeedsReview, entry, "unresolved: "+why+".")
		return nil
	}
	if ledgerIsScript(a.Path) && !r.h.has(a.Path) {
		r.add(LedgerNeedsReview, entry, "unresolved: "+ledgerGoneScript([]string{a.Path}, r.h.version))
		return nil
	}
	at, ok := ledgerPlace(a.Path, r.h.files)
	if !ok || !r.h.has(at) {
		r.add(LedgerNeedsReview, entry, fmt.Sprintf("unresolved: %s is no file at theirs (v%s), and no single file there has its name.", base.ShownName(a.Path), r.h.version))
		return nil
	}
	note := ""
	if at != a.Path {
		note = " The ledger's path " + a.Path + " is not one of the distribution's; the file was found by its name."
	}
	is, err := r.show(r.h.theirs, at)
	if err != nil {
		return err
	}
	was, err := r.show(r.h.base, at)
	if err != nil {
		return err
	}
	v, near := ledgerJudgeAnchor(verb, a, was, is)
	quoted := `"` + a.Shown + `"`
	if verb == ledgerVerbHas {
		r.count.Has++
	}
	switch v {
	case ledgerAnchorClosed:
		version, err := r.h.absorbedAt(at, func(text string) bool { return a.in(text) == (verb == ledgerVerbLacks) })
		if err != nil {
			return err
		}
		now := "now holds "
		if verb == ledgerVerbHas {
			now = "no longer holds "
		}
		r.add(LedgerCloseCandidate, entry, fmt.Sprintf("theirs:%s %s%s; upstream absorbed this at v%s. Confirm that it covers the entry, then annotate it 'ADOPTED UPSTREAM (v%s, verified <date>)'. Do not delete the entry.%s", at, now, quoted, version, version, note))
	case ledgerAnchorVacuous:
		where := "in both base and theirs"
		if verb == ledgerVerbHas {
			where = "in neither base nor theirs"
		}
		r.add(LedgerNeedsReview, entry, fmt.Sprintf("vacuous: %s is %s, so this %s receipt could never have read as live and closes nothing. Is it the wrong verb?%s", quoted, where, verb, note))
	case ledgerAnchorNearMiss:
		r.add(LedgerNeedsReview, entry, fmt.Sprintf("mis-anchored: %s is in neither release, and %q came in with this one, so the fix was written in another spelling. Read it and correct the receipt.%s", quoted, near, note))
	case ledgerAnchorNowhere:
		return r.nowhere(entry, at, quoted, note, a.Texts)
	default:
		if v == ledgerAnchorUndecided {
			r.count.HasBoth++
		}
		still := "still lacks "
		if verb == ledgerVerbHas {
			still = "still has "
		}
		r.add(LedgerStillLive, entry, "theirs:"+at+" "+still+quoted+"."+note)
	}
	return nil
}

// nowhere judges a theirs_lacks receipt whose text is in neither release: if the project does not have it
// either, no release will ever bring it.
func (r *ledgerRun) nowhere(entry, at, quoted, note string, texts []string) error {
	if r.project == 0 {
		r.project = 2
		if in := r.p.Git(nil, "rev-parse", "--is-inside-work-tree"); in.Err != nil {
			return fmt.Errorf("git could not be started in the project: %w", in.Err)
		} else if in.Exit == 0 && string(in.Stdout) == "true\n" {
			files := r.p.Git(nil, "ls-files", "-z")
			if files.Err != nil || files.Exit != 0 {
				return fmt.Errorf("the project's tracked files could not be listed%s", distSaid(files))
			}
			if len(files.Stdout) > 0 {
				r.project = 1
			}
		}
	}
	if r.project == 2 {
		r.add(LedgerStillLive, entry, "theirs:"+at+" still lacks "+quoted+". Whether the project has it was not checked: it has no tracked files."+note)
		return nil
	}
	for _, t := range texts {
		out := r.p.Git(nil, append([]string{"grep", "-q", "-F", "-e", t, "--", "."}, ledgerNotSearched(r.ledger)...)...)
		switch {
		case out.Err != nil || out.Exit > 1 || out.Exit < 0:
			return fmt.Errorf("the project could not be searched for a receipt's text%s", distSaid(out))
		case out.Exit == 1:
			r.add(LedgerNeedsReview, entry, "unfalsifiable: "+quoted+" is in neither release and nowhere in the project's tracked files, so no release can ever bring it. Look for a text the fix cannot be written without, or declare `verify: manual`."+note)
			return nil
		}
	}
	r.add(LedgerStillLive, entry, "theirs:"+at+" still lacks "+quoted+"."+note)
	return nil
}

// sh runs a `verify: sh` receipt and judges its exit.
func (r *ledgerRun) sh(entry, text string, named ledgerNaming) error {
	review := func(format string, a ...any) error {
		r.add(LedgerNeedsReview, entry, "unresolved: "+fmt.Sprintf(format, a...))
		return nil
	}
	if base.TrimBlank(text) == "" {
		return review("`verify: sh` names no command.")
	}
	program := "{ " + text + "\n}"
	parsed := r.p.Run(base.Cmd{Argv: []string{"bash", "-n", "-c", program}})
	if parsed.Err != nil {
		return fmt.Errorf("bash could not be started: %w", parsed.Err)
	}
	if parsed.Exit != 0 {
		said, _, _ := strings.Cut(string(parsed.Stderr), "\n")
		return review("the receipt does not parse as one line of shell (%s). A receipt is read to the end of its line.", said)
	}
	plan := ledgerShRead(text)
	if plan.DistAsPath {
		return review("the receipt reads $DIST as a directory. That is the clone's checkout, which need not stand at theirs (v%s). Read a file with `git -C \"$DIST\" show \"$THEIRS:<path>\"`, or read \"$THEIRS_TREE/<path>\".", r.h.version)
	}
	if plan.Tree && r.theirsTree == "" {
		if r.theirsTreeWhy == "" {
			dir, err := r.h.lay(r.w)
			if err != nil {
				r.theirsTreeWhy = err.Error()
			}
			r.theirsTree = dir
		}
		if r.theirsTreeWhy != "" {
			r.theirsTree = ""
			return review("the receipt reads $THEIRS_TREE, and the release could not be laid down (%s). It was not run.", r.theirsTreeWhy)
		}
	}
	exit, err := r.run(program, r.h.theirs)
	if err != nil {
		return err
	}
	var missing, gone []string
	if exit != 0 && ledgerShAnswers(exit) {
		for _, p := range plan.Project {
			info, there, err := r.p.Stat(strings.TrimRight(p, "/"))
			if err != nil || !there || strings.HasSuffix(p, "/") && !info.IsDir {
				missing = append(missing, p)
			}
		}
		for _, p := range plan.Scripts {
			if !r.h.has(p) {
				gone = append(gone, p)
			}
		}
		for _, p := range plan.Either { // the project's own, unless the distribution ever had it too
			if r.h.has(p) {
				continue
			}
			held, err := r.h.lines(nil, "rev-list", "-1", "--full-history", r.h.theirs, "--", ":(top,literal)"+p)
			if err != nil {
				return err
			}
			if len(held) > 0 {
				gone = append(gone, p)
			}
		}
	}
	if len(gone) > 0 {
		return review("the receipt exited %d, and %s", exit, ledgerGoneScript(gone, r.h.version))
	}
	if exit != 0 && ledgerShAnswers(exit) && len(plan.Unsaid) > 0 {
		return review("the receipt exited %d, and it names a path through a variable, which may be a script's: %s. Whether that file is still at theirs (v%s) cannot be told, and that exit may be for its absence. Name the file in full.", exit, strings.Join(plan.Unsaid, " "), r.h.version)
	}
	atBase, ran := 0, false
	if ledgerShAnswers(exit) && len(missing) == 0 {
		if atBase, ran, err = r.control(plan, program, exit); err != nil {
			return err
		}
	}
	switch ledgerJudgeSh(exit, missing, atBase, ran) {
	case ledgerShLive:
		r.live(entry, plan)
	case ledgerShNotRun:
		return review("the receipt exited %d: a command that is not there, git's own failure, or a signal. That is no answer. Point it at where its subject is now.", exit)
	case ledgerShMoved:
		return review("the receipt exited %d, but files of the project it names are not there: %s. That exit may be for their absence.", exit, strings.Join(missing, " "))
	case ledgerShClosedOlder:
		to := "find the first release at which the receipt stops reproducing, and annotate with that one"
		if named.Status == LedgerNamedUpstream {
			to = "read " + ledgerCommitsShown(named.Commits) + ", which name this entry, and annotate with the release that carries the one that absorbed it"
		} else if named.Status != "" {
			to += " (the commits of the " + named.Status + " row are not the answer)"
		}
		r.add(LedgerCloseCandidate, entry, fmt.Sprintf("verify sh: no longer reproduces at theirs, and already did not at base, so this pull did not absorb it and v%s is not the version to annotate with. To close, %s: 'ADOPTED UPSTREAM (v<that release>, verified <date>)'. Never make a version up.", r.h.version, to))
	case ledgerShClosed:
		checked := "it did reproduce at base."
		if !ran || !ledgerShAnswers(atBase) {
			checked = "whether it did at base was not checked, so confirm that this release is the one that absorbed it."
		}
		r.add(LedgerCloseCandidate, entry, fmt.Sprintf("verify sh: no longer reproduces at theirs (v%s); %s Then annotate the entry 'ADOPTED UPSTREAM (v%s, verified <date>)'. Do not delete it.", r.h.version, checked, r.h.version))
	}
	return nil
}

// run runs a receipt in the project with theirs bound to a commit. Its output goes nowhere, so a process it
// leaves behind has none to hold the run with.
func (r *ledgerRun) run(program, theirs string) (int, error) {
	out := r.p.Run(base.Cmd{Argv: []string{"bash", "-c", program}, OutputFile: "/dev/null", Group: base.GroupShared, Env: []string{
		"DIST=" + r.dist, "BASE=" + r.h.base, "THEIRS=" + theirs, "CONSUMER=" + r.p.Root(), "THEIRS_TREE=" + r.theirsTree}})
	if out.Err != nil {
		return 0, fmt.Errorf("a receipt could not be run: %w", out.Err)
	}
	return out.Exit, nil
}

// control runs a receipt again with theirs bound to base, where that can say something.
func (r *ledgerRun) control(plan ledgerShPlan, program string, exit int) (atBase int, ran bool, err error) {
	if !r.asked {
		changes, err := r.h.d.Changes(r.h.base, r.h.theirs)
		if err != nil {
			return 0, false, err
		}
		r.asked, r.differs = true, len(changes) > 0
	}
	if !r.differs {
		return 0, false, nil
	}
	if plan.Control != ledgerControlRuns {
		r.count.excluded(plan.Control)
		return 0, false, nil
	}
	if atBase, err = r.run(program, r.h.base); err != nil {
		return 0, false, err
	}
	r.count.control(exit, atBase)
	return atBase, true, nil
}

// live adds the row of a receipt that still reproduces.
func (r *ledgerRun) live(entry string, plan ledgerShPlan) {
	at := "verify sh: still reproduces at theirs (v" + r.h.version + ")"
	if plan.Upstream {
		r.add(LedgerStillLive, entry, at+".")
		return
	}
	if len(plan.Subjects) == 0 {
		r.add(LedgerStillLive, entry, at+". It names no release and no path, so whether a release can ever move it was not checked.")
		return
	}
	shipped, unplaced := ledgerShipped(plan.Subjects, r.h.files)
	if len(shipped) > 0 {
		var from []string
		for _, s := range plan.Subjects {
			if f, ok := shipped[s]; ok {
				from = append(from, s+" (shipped as "+f+")")
			}
		}
		r.add(LedgerNeedsReview, entry, "unfalsifiable: the receipt reads only the project's installed copy, and upstream ships what it reads: "+strings.Join(from, ", ")+". That copy is still base's when the ledger is re-verified, so no release can move the answer. Read the file at $THEIRS.")
		return
	}
	d := at + ", and no release can settle it: it reads only the project's own files, none of which upstream ships."
	for _, s := range plan.Subjects {
		for _, u := range unplaced {
			if filepath.Base(u) == filepath.Base(s) {
				d += " " + u + " has the name of " + s + ", and where it installs is not known."
			}
		}
	}
	r.add(LedgerStillLive, entry, d)
}
