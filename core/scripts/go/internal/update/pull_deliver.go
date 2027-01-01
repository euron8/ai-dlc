package update

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/record"
)

// pullDeliverCalls is the work of other units that deliver asks for.
type pullDeliverCalls struct {
	Artifacts   pullArtifacts
	Drain       func(w base.World, dist, theirs string) ([]LedgerBlock, error)
	Adjudicable func(base.World, ClassifyRefs) ClassifyAnswer[ClassifySubject]
	Bmad        func(base.World, []string) base.Result
	Body        func(w base.World, notes ...string) ([]byte, error)
}

// PullDeliver is `pull deliver [--whole <path>]... <base> <theirs>`: what the pull changed is committed, pushed, and put in a pull
// request. The operator's own changes stay as they were, in the index and in the files. It merges nothing. Run again after a failure at any point,
// it goes on where it stopped.
func PullDeliver(w base.World, args []string) base.Result {
	return pullDeliver(w, args, pullDeliverCalls{SelfupArtifacts, LedgerDrain, ClassifyAdjudicable, checks.CloseBmadInvocations, pullPRBody})
}

// pullDelivery is one run of the step. What it holds is read before the first write.
type pullDelivery struct {
	*pullRun
	calls  pullDeliverCalls
	ask    pullDeliverAsk
	pair   pullPair
	kept   pullKept
	always []string
	branch string

	record  pullCommitRecord  // of the last commit that is not known to be whole and settled
	hooked  pullHooked        // what a commit hook of the project added to the commit; no Paths, nothing
	settled []string          // notes of an index an earlier run left
	unsure  []string          // notes of what the tree cannot tell of an update without records
	modes   []pullNotIn       // core files that are on disk in another mode than the release's
	made    []string          // files made from a template that such an update changes
	copies  []applyTakenCopy  // files the project had changed at places where the release has them no more
	remote  bool              // there is an origin
	open    pullPR            // the branch's pull request, Number "" for none
	merged  map[string]string // the address of each merged one, by the last commit that it took
	cut     string            // the branch it goes into when none is open, "" for not known
	subject string

	rendered  []ApplyDecision
	approval  pullApprovalAnswer
	decisions []byte // the decisions file as it will be; decided says that it differs from what is there
	decided   bool
	bmad      pullBmad
	bmadID    string

	notes []string // printed, and carried into the commit's message and the pull request
}

func pullDeliver(w base.World, args []string, calls pullDeliverCalls) base.Result {
	ask, ok := pullDeliverParse(args)
	if !ok {
		return pullUsage(w, PullDeliverVerb, "[--whole <path>]... <base> <theirs>")
	}
	pair, word, err := pullCommits(w, ask.From, ask.Theirs)
	if word != "" {
		return pullRefuse(w, "deliver "+word, 2, err)
	}
	r, err := pullBegin(w, pair, true)
	if err != nil {
		return pullStop(w, "deliver begin", err)
	}
	d := &pullDelivery{pullRun: r, calls: calls, ask: ask, pair: pair}
	if err := d.ready(); err != nil {
		return d.stop(err, "refused")
	}
	if err := d.firstWrites(); err != nil {
		return d.stop(err, "refused")
	}
	d.drain()
	if err := d.commit(); err != nil {
		var stop *pullRefused
		if errors.As(err, &stop) && stop.What == pullHookedWhat {
			return d.stop(err, "committed")
		}
		return d.stop(err, "refused")
	}
	return d.publish()
}

// stop ends the step. outcome is the word of an exit 1.
func (d *pullDelivery) stop(err error, outcome string) base.Result {
	res := pullStop(d.W, "deliver", err)
	var stop *pullRefused
	if errors.As(err, &stop) {
		res.Values["refused"], _, _ = strings.Cut(stop.What, " ") // a path may follow
	}
	if res.Exit == 1 {
		res.Values["outcome"] = outcome
	}
	return res
}

func pullNo(what string, format string, args ...any) error {
	return &pullRefused{What: what, Exit: 1, Told: fmt.Sprintf(format, args...)}
}

func pullUnknown(what string, err error) error {
	return &pullRefused{What: what, Exit: 2, Told: err.Error()}
}

// ready asks every question whose answer can stop the step before it writes, and works out the first writes.
func (d *pullDelivery) ready() (err error) {
	w := d.W
	if d.branch, err = pullBranch(d.Proj); err != nil {
		return pullUnknown("deliver-branch", err)
	}
	if !strings.HasPrefix(d.branch, pullBranchPrefix) {
		return pullNo("deliver-not-on-update-branch", "the project is on %s, and an update is delivered from its own %s* branch alone. Nothing was written.", pullBranchSaid(d.branch), pullBranchPrefix)
	}
	if err := d.midway(); err != nil { // before a finish is named: that would record what the merge has left in the user's files
		return err
	}
	unfinished, err := record.StatefileApplying(w)
	if err != nil {
		return pullUnknown("deliver-marker", err)
	}
	if unfinished {
		return pullNo("deliver-pull-unfinished", "this pull has not finished: %s comes first. Nothing was written.", applyRun(PullFinishVerb, d.pair.from, d.pair.theirs)+applyCarriedHint)
	}
	if d.kept, err = pullKeptRead(w, d.GitDir); err != nil {
		return pullUnknown("deliver-records", err)
	}
	if pullUntangled(d.branch, d.pair.theirs, d.kept) {
		return pullNo("deliver-untangle", "%s", pullUntangleWords)
	}
	if err := d.stillHooked(); err != nil {
		return err
	}
	if err := d.notOurs(); err != nil {
		return err
	}
	if err := d.unproven(); err != nil {
		return err
	}
	if err := d.settle(); err != nil {
		return err
	}
	listed, err := d.calls.Artifacts(w, d.GitDir, d.pair.theirs)
	if err != nil {
		return pullUnknown("deliver-records", err)
	}
	d.always = pullAlwaysOf(listed)
	if err := d.decide(); err != nil {
		return err
	}

	g, err := d.gather()
	if err != nil {
		return err
	}
	if err := d.splitNames(g); err != nil {
		return err
	}
	if err := d.foreign(g); err != nil {
		return err
	}
	note, err := pullWritesCheck(d.Proj, g, d.kept, d.pair, "deliver", pullDeliverAgain(d.pair, d.ask.Whole), d.ask.Whole...)
	if err != nil {
		return err
	}
	if note != "" {
		fmt.Fprintln(w.Stdout, note)
	}
	if _, _, err := d.pick(g); err != nil {
		return err
	}
	if err := d.pullRequest(); err != nil {
		return err
	}
	if err := d.named(); err != nil {
		return err
	}
	return d.probe()
}

// notOurs refuses a release that the records here do not vouch for: nothing of it is committed or pushed then.
func (d *pullDelivery) notOurs() error {
	theirs := d.pair.theirs
	if applied, err := d.applied(); err != nil {
		return pullUnknown("deliver-records", err)
	} else if applied {
		return nil
	}
	head, err := pullHeadStamp(d.Proj)
	if err != nil {
		return pullUnknown("deliver-records", err)
	}
	named, others, on := pullStampNames(d.Proj, theirs), d.kept.others(theirs), d.kept.Writes.Theirs
	switch {
	case head.names(theirs) && (named || !others):
		return pullNo("deliver-committed", "the project's commit holds this release already, and the records here are not of it, so what else that commit holds is not known. Nothing was written. If it is merged, nothing is left to do. If it is not, look the branch's commits over (`git log --stat`), then push it (`git push -u origin %s`) and open its pull request yourself.", nextQuote(d.branch))
	case others:
		return pullNo("deliver-pull-unfinished", "the update to %s, whose files are recorded here, is not delivered, and this command names another release. Nothing was written. End that one first (%s).", on, pullFinishThat(d.Proj, on))
	case head.Commit.Value != "" && !head.names(d.pair.from): // an apply here could take the project back a release
		return pullNo("deliver-not-applied", "the project's commit is at %s, and this command is of an update from %s: it is not the update under way here. Nothing was written. If that release came after this one, nothing is left to do for this one. %s tells what the project is owed.", base.ShownName(head.Commit.Value), d.pair.from, applyRun(PullResolveVerb))
	}
	back := "Run"
	if named { // by a finish without its apply; an apply refuses beside such a stamp
		back = "The stamp names it all the same: put the stamp back (`git checkout HEAD -- " + StampRel + "`), then run"
	}
	return pullNo("deliver-not-applied", "no apply of this release has begun to write in this project, so nothing here is its own. Nothing was written. %s %s first.", back, applyRun(PullApplyVerb, d.pair.from, theirs))
}

// applied is false where the records show that no apply of this release has begun: the writes on record are of another one, or this one's
// snapshot stands and no apply followed it. Without any record an earlier engine may have made the update.
func (d *pullDelivery) applied() (bool, error) {
	switch {
	case d.kept.Writes.Theirs == d.pair.theirs:
		return true, nil
	case d.kept.Writes.Theirs != "":
		return false, nil
	case d.kept.Snapshot.Theirs != d.pair.theirs:
		return true, nil
	}
	return pullApplyRan(d.W, d.GitDir, d.kept.Snapshot.Run)
}

func pullBranchSaid(branch string) string {
	if branch == "" {
		return "no branch"
	}
	return base.ShownName(branch)
}

// decide works out the rows this step adds to the decisions file. A verdict of the register that cannot be rendered is told, and the session
// writes its row itself.
func (d *pullDelivery) decide() error {
	text, _, err := d.Proj.Read(KeyRegisterRel)
	if err == nil && len(text) > 0 {
		var refs ClassifyRefs
		var register []classifyLayerRecord
		if register, err = classifyLayerRegister(string(text)); err == nil {
			refs, err = classifyOpen(d.W, d.pair.rel, d.Proj, d.pair.dist, d.pair.from, d.pair.theirs, d.pair.root)
		}
		if err == nil {
			open := d.calls.Adjudicable(d.W, refs)
			if err = open.Err(); err == nil {
				d.rendered = pullAdjudications(open.Rows, register, pullOwedIDs(string(text)))
			}
		}
	}
	if err != nil {
		fmt.Fprintf(d.W.Stderr, "pull: the rows of the layer verdicts were NOT rendered from %s: %v\npull: FALLBACK: add the row of each verdict on an override or an extension to %s yourself (six columns, a tab between them, decider model) before you run %s\n", KeyRegisterRel, shownErr(err), KeyDecisionsRel, pullDeliverAgain(d.pair, d.ask.Whole))
	}
	d.approval = pullApproval(d.W, d.Proj, d.GitDir, d.pair.theirs)
	var row *ApplyDecision
	if d.approval.preapproved() {
		row = &ApplyDecision{Kind: pullApproved, Path: "-", Digest: "-", Decider: "script", Verdict: d.approval.Form, Evidence: d.approval.Source}
	} else if d.approval.Exit == 2 {
		fmt.Fprintf(d.W.Stderr, "pull: whether the operator approved this merge could not be told, so no approval is recorded: %s\n", d.approval.Reason)
	}
	was, _, err := d.Proj.Read(KeyDecisionsRel)
	if err == nil {
		d.decisions, err = pullDeliverDecisions(was, d.rendered, row)
	}
	if err != nil {
		return pullUnknown("decisions-read", fmt.Errorf("%s: %w", KeyDecisionsRel, err))
	}
	d.decided = !bytes.Equal(was, d.decisions)
	return nil
}

func (d *pullDelivery) gather() (pullGathered, error) {
	var more []string
	for _, r := range d.rendered {
		more = append(more, r.Path)
	}
	g, err := pullGather(d.W, d.Proj, d.GitDir, d.kept.Snapshot, d.pair, d.always, more...)
	if err != nil {
		return g, pullUnknown("deliver-status", err)
	}
	return g, nil
}

// splitNames refuses a file whose name a list of one path to a line cannot hold.
func (d *pullDelivery) splitNames(g pullGathered) error {
	if odd := pullSplitNames(g.Selected.Take); len(odd) > 0 {
		return pullUnknown("deliver-path-name", fmt.Errorf("a file of the update has a tab or a line end in its name, and the lists that later steps read cannot hold one: %s. Rename it, or commit its removal by itself when it is gone, then run %s. Nothing was committed", strings.Join(odd, ", "), pullDeliverAgain(d.pair, d.ask.Whole)))
	}
	return nil
}

// pick is what the commit takes of the selection, and the notes on what it leaves. A file whose change by the pull cannot be told
// from the operator's stops the step.
func (d *pullDelivery) pick(g pullGathered) (m pullMerged, notes []string, err error) {
	if err := d.splitNames(g); err != nil {
		return m, nil, err
	}
	if p := pullUnmerged(g.Selected.Take); p != "" {
		return m, nil, pullNo("deliver-unmerged "+base.ShownName(p), "%s is not merged: resolve it and stage it, then run %s. Nothing was committed.", base.ShownName(p), pullDeliverAgain(d.pair, d.ask.Whole))
	}
	if notes, err = d.leftNotes(g); err != nil {
		return m, nil, pullUnknown("deliver-status", err)
	}
	all := map[string]bool{}
	for _, some := range []map[string]bool{g.Named.Strong, g.Shipped} {
		for p, is := range some {
			all[p] = all[p] || is
		}
	}
	// A kept copy that the operator names is committed whole: the command a note prints carries the copy, which a finish
	// that was withheld for it would otherwise have the merge take apart again. One that stands and is removed from the
	// index is not: whole, its row would commit the removal.
	removed := map[string]bool{}
	for _, r := range g.Now {
		removed[r.Path] = removed[r.Path] || strings.HasPrefix(r.XY, "D")
	}
	asked, named := slices.Clone(d.ask.Whole), []string(nil)
	for _, c := range d.copies {
		p, err := keptStored(d.Proj, c.Path)
		if err != nil {
			return m, nil, pullUnknown("deliver-status", err)
		}
		_, stands, err := d.Proj.Lstat(p)
		if err != nil {
			return m, nil, pullUnknown("deliver-status", err)
		}
		switch {
		case stands && removed[p]:
			asked = slices.DeleteFunc(asked, func(a string) bool { return a == p })
		case slices.Contains(asked, p):
			all[p], named = true, append(named, p)
		}
	}
	whole := pullSet(asked)
	in := pullMergeIn{Take: g.Selected.Take, Keep: g.Named.Keep, Always: all, Overrides: g.Overrides, Whole: asked,
		Writes: &d.kept.Writes, State: g.State, Unlisted: g.Ledgers}
	if g.Begun {
		in.Snapshot = &d.kept.Snapshot
	}
	if m, err = pullMerge(d.Proj, in); err != nil {
		return m, nil, pullUnknown("deliver-dirty-merge", err)
	}
	if g.Begun { // after the merge: a selected file of which the commit takes nothing, or a part, is not taken
		kept, err := d.keptNotes(g, m)
		if err != nil {
			return m, nil, pullUnknown("deliver-status", err)
		}
		notes = append(notes, kept...)
	}
	added, err := d.operatorNew(in)
	if err != nil {
		return m, nil, pullUnknown("deliver-dirty-merge", err)
	}
	for _, p := range added {
		if whole[p] {
			m.Notes = append(m.Notes, pullWholeNote(p))
		} else {
			m.Refused = append(m.Refused, pullApartNot{p, pullNewWhy})
		}
	}
	for _, r := range g.Selected.Take { // named by the operator, and no step of the pull recorded it: it came or was staged since the last one
		if note := pullWholeNote(r.Path); whole[r.Path] && in.Snapshot != nil && !pullWrote(d.kept.Writes, r.Path) && !slices.Contains(m.Notes, note) {
			m.Notes = append(m.Notes, note)
		}
	}
	for _, r := range g.Selected.Take {
		if note := pullWholeNote(r.Path); slices.Contains(named, r.Path) && !slices.Contains(m.Notes, note) {
			m.Notes = append(m.Notes, note)
		}
	}
	notes = append(notes, m.Notes...)
	if len(m.Refused) > 0 {
		return m, nil, &pullRefused{What: "deliver-dirty-overlap", Exit: 1, Rows: append(notes, pullOverlapRows(m.Refused)...), Told: pullOverlapWords(d.pair, d.ask.Whole, m.Refused)}
	}
	return m, notes, nil
}

// operatorNew is the selected files that the operator had and no commit holds, but for those that are now what the release ships.
func (d *pullDelivery) operatorNew(in pullMergeIn) ([]string, error) {
	if in.Snapshot == nil {
		return nil, nil
	}
	head, err := pullTree(d.Proj, "HEAD")
	if err != nil {
		return nil, err
	}
	files := pullOperatorNew(in.Snapshot, in.Take, in.Always, head)
	if len(files) == 0 {
		return nil, nil
	}
	ships, err := pullShips(d.W, d.pair)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, p := range files {
		same, err := pullAsShipped(d.Proj, ships, p)
		if err != nil {
			return nil, err
		}
		if !same {
			out = append(out, p)
		}
	}
	return out, nil
}

// leftNotes are the notes on changed files the commit leaves out, and on what could not be told. The whole lists are files of the run.
func (d *pullDelivery) leftNotes(g pullGathered) (notes []string, err error) {
	if !g.Begun {
		return nil, nil
	}
	if g.StateWhy != nil {
		notes = append(notes, "NOTE deliver-state-unfiltered "+base.ShownName(g.StateWhy.Error())+" -- pipeline state files changed since the first apply may be in this commit, and so may files of yours made, removed or edited since the last step: none is looked for")
	}
	list := func(name string, files []string) error {
		var b strings.Builder
		for _, f := range files {
			b.WriteString(pullPathOut(f) + "\n")
		}
		return d.W.FS.WriteFile(d.Dir+"/"+name, []byte(b.String()), 0o644)
	}
	owed, err := record.OwedText(d.W, record.OwedPath(d.W))
	if err != nil && !errors.Is(err, record.ErrOwedAbsent) {
		fmt.Fprintf(d.W.Stderr, "pull: whether the commit leaves out a file with an owed derivation could not be told: %v\n", shownErr(err))
	}
	if left := pullOwedLeft(record.OwedParseLoose(owed), g.Now, g.Selected.Take, d.pair.theirs); len(left) > 0 {
		if err := list("deliver.stateskip", left); err != nil {
			return nil, err
		}
		notes = append(notes, pullOwedLeftNote(left, "ai-dlc-pull/"+d.Name+"/deliver.stateskip under the git dir"))
	}
	var agents []string
	for _, r := range pullAgentsLeft(d.kept.Snapshot, g.Now, g.Selected.Take) {
		text, err := d.agentNow(r)
		if err != nil {
			return nil, err
		}
		if text {
			agents = append(agents, r.Path)
		}
	}
	if len(agents) > 0 {
		notes = append(notes, pullAgentsNote(agents, pullDeliverAgain(d.pair, d.ask.Whole, agents...)))
	}
	if was := g.Selected.WasIgnored; len(was) > 0 {
		if err := list("deliver.ignored", was); err != nil {
			return nil, err
		}
		notes = append(notes, pullIgnoredLeftNote(was, "ai-dlc-pull/"+d.Name+"/deliver.ignored under the git dir"))
	}
	return notes, nil
}

// keptStored is rel with each name as its directory holds it, which is how git names the file. A path that leads out
// of the project is kept as given.
func keptStored(p Proj, rel string) (string, error) {
	at, err := base.PhysicalFile(p.w.FS, p.root, rel)
	if err != nil {
		return "", err
	}
	if in, ok := strings.CutPrefix(at, p.root+"/"); ok {
		return in, nil
	}
	return rel, nil
}

// keptNotes is a note for each kept copy of which this commit leaves out what no commit holds: all of it, or what m
// merged the pull's change beside. The project's commit that cannot be read is a line of its own.
func (d *pullDelivery) keptNotes(g pullGathered, m pullMerged) (notes []string, err error) {
	status, take, was := map[string]bool{}, map[string]bool{}, pullSet(g.Selected.WasIgnored)
	for _, r := range g.Now {
		status[r.Path] = true
	}
	for _, r := range g.Selected.Take {
		take[r.Path] = true
	}
	merged := map[string]string{}
	for _, e := range m.Entries {
		merged[e.Path] = e.Blob
	}
	var head map[string]pullEntry
	var unread error
	for _, c := range d.copies {
		path := c.Path
		_, stands, err := d.Proj.Lstat(path)
		if err != nil {
			return nil, err
		}
		if stands {
			if path, err = keptStored(d.Proj, path); err != nil {
				return nil, err
			}
		}
		inHead := false
		if !status[path] {
			if head == nil && unread == nil {
				head, unread = pullTree(d.Proj, "HEAD")
			}
			if unread != nil {
				notes = append(notes, pullKeptUnread(path, unread))
				continue
			}
			_, inHead = head[path]
		}
		// A merged entry that is the file as git would store it holds all of it: the operator committed the rest.
		part := false
		if blob, apart := merged[path]; apart && stands && !m.Same[path] {
			data, _, err := d.Proj.Read(path)
			if err != nil {
				return nil, err
			}
			form, err := pullFormBlob(d.Proj, path, data, false)
			if err != nil {
				return nil, err
			}
			part = form != blob
		}
		taken := take[path] && !m.Same[path] && !part
		if pullKeptUncommitted(stands, taken, status[path] || part, inHead, was[path]) {
			notes = append(notes, pullKeptCopyNote(path, part, c.Changed, pullDeliverAgain(d.pair, d.ask.Whole, path)))
		}
	}
	return notes, nil
}

// pullRequest looks for the branch's open pull request. With none, the branch it goes into is worked out here, so that a wrong one stops the step.
// `gh pr view` is never used: it takes a closed or a merged one.
func (d *pullDelivery) pullRequest() error {
	out := d.Proj.Git(nil, "remote", "get-url", "origin")
	switch {
	case out.Err == nil && out.Exit == 0:
		d.remote = true
	case out.Err != nil || out.Exit != 2: // 2: no such remote
		return pullUnknown("deliver-remote", pullGitFailed("remote get-url origin", out))
	}
	var open []pullPR
	if d.remote {
		out := d.gh("pr", "list", "--head", d.branch, "--state", "all", "--limit", "100", "--json", "number,url,state,headRefOid", "--jq",
			`.[] | if .state == "OPEN" then "\(.number)\t\(.url)" elif .state == "MERGED" then "\(.number)\t\(.url)\t\(.headRefOid)" else empty end`)
		err := out.Err
		if err == nil && out.Exit != 0 {
			err = fmt.Errorf("gh pr list ended with exit %d%s", out.Exit, distSaid(out))
		}
		if err == nil {
			open, d.merged, err = pullPRList(out.Stdout)
		}
		if err != nil {
			return pullUnknown("deliver-gh-pr-lookup", fmt.Errorf("the branch's pull requests could not be listed, and nothing was written: origin must be a GitHub remote that gh can find and sign in to. Mend that and run %s. %w", pullDeliverAgain(d.pair, d.ask.Whole), err))
		}
	}
	switch len(open) {
	case 0:
		cut, _, err := pullCutFrom(d.Proj, d.branch)
		if err != nil {
			return pullUnknown("deliver-cut-from", err)
		}
		if pullSkillBranch(cut) {
			return pullNo("deliver-cut-from-skill-branch", "this branch was cut from %s, a branch the update cuts itself, and the pull request must not go into that one. Nothing was written.", base.ShownName(cut))
		}
		d.cut = cut
	case 1:
		d.open = open[0]
	default:
		var urls []string
		for _, o := range open {
			urls = append(urls, base.ShownName(o.URL))
		}
		return pullNo("deliver-gh-pr-multiple", "the branch has %d open pull requests (%s): close all but the one to update, then run %s. Nothing was written.", len(open), strings.Join(urls, " "), pullDeliverAgain(d.pair, d.ask.Whole))
	}
	return nil
}

func (d *pullDelivery) gh(args ...string) base.Out {
	return d.Proj.Run(base.Cmd{Argv: append([]string{"gh"}, args...)})
}

// named makes the subject from the two releases' versions.
func (d *pullDelivery) named() error {
	rel := d.pair.release(d.W)
	said := [2]string{d.pair.from, d.pair.theirs}
	for i, commit := range said {
		text, there, err := rel.Show(commit, "VERSION")
		if err != nil {
			return pullUnknown("deliver-version", err)
		}
		if there {
			said[i] = pullVersionSaid(text, commit)
		}
	}
	d.subject = pullDeliverSubject(said[0], said[1])
	return nil
}

const pullBmadManifest = "_bmad/_config/manifest.yaml"

// probe checks the names of BMAD skills the rulebook calls, when the project's BMAD manifest is not the one the last delivered pull was
// checked with. A check that could not run says so and stops nothing.
func (d *pullDelivery) probe() error {
	w := d.W
	id, there, err := d.Proj.Hash(pullBmadManifest)
	switch {
	case err != nil:
		fmt.Fprintf(w.Stderr, "pull: %v\n", err)
		fmt.Fprintln(w.Stdout, "NOTE bmad-probe SKIP rc=hash")
		return nil
	case !there:
		fmt.Fprintln(w.Stdout, "NOTE bmad-probe no-manifest")
		return nil
	}
	rec := ""
	text, there, err := d.Proj.Read(pullBmadRel)
	if err == nil && there {
		rec, err = pullBmadParse(text)
	}
	if err != nil {
		return pullUnknown("deliver-bmad-record", fmt.Errorf("%s: %w. Remove the file to have the check made anew", pullBmadRel, err))
	}
	var res base.Result
	var said bytes.Buffer
	if rec != id {
		look := w
		look.Stdout, look.Stderr = &said, &said
		res = d.calls.Bmad(look, nil)
		for _, f := range res.Findings {
			fmt.Fprintln(&said, base.FindingLine(f))
		}
	}
	first, _, _ := strings.Cut(said.String(), "\n")
	d.bmad, d.bmadID = pullBmadDecide(rec, id, res.Exit, first), id
	if d.bmad.Note != "" {
		fmt.Fprintln(w.Stdout, d.bmad.Note)
	}
	if d.bmad.Stop {
		return pullNo("deliver-bmad-invocations", "%s%s Nothing was written.", said.String(), pullBmadWords(pullDeliverAgain(d.pair, d.ask.Whole)))
	}
	if d.bmad.Tell {
		fmt.Fprintf(w.Stderr, "%spull: %s\n", said.String(), pullBmadWords(pullDeliverAgain(d.pair, d.ask.Whole)))
	}
	return nil
}

// firstWrites are the step's own files, before the selection that commits them.
func (d *pullDelivery) firstWrites() error {
	if a := d.approval; a.preapproved() && a.Form == pullApprovalPull {
		// The entry is bound to this theirs at its first use, before the row that rests on it.
		path := pullRunsFile(d.GitDir, "merge-approvals")
		text, _, err := pullReadThere(d.W, path)
		bound := ""
		if err == nil {
			bound, err = pullApprovalBound(text, a.Source)
		}
		if err == nil && bound != d.pair.theirs {
			err = d.W.FS.WriteFile(path, append(text, a.Source+"\t"+d.pair.theirs+"\n"...), 0o644)
		}
		if err != nil {
			return pullUnknown("decisions-write", fmt.Errorf("the operator's approval could not be bound to this pull: %w", err))
		}
	}
	if d.decided {
		if err := d.put(KeyDecisionsRel, d.decisions); err != nil {
			return pullUnknown("decisions-write", err)
		}
	}
	if d.bmad.Write {
		if err := d.put(pullBmadRel, []byte(pullBmadWord+" 1 "+d.bmadID+"\n")); err != nil {
			return pullUnknown("deliver-bmad-record", err)
		}
	}
	return nil
}

func (d *pullDelivery) put(rel string, text []byte) error {
	at, err := d.Proj.Path(rel)
	if err == nil {
		err = d.W.FS.Mkdir(at[:strings.LastIndexByte(at, '/')], 0o755)
	}
	if err == nil {
		err = d.W.FS.WriteFile(at, text, 0o644)
	}
	if err != nil {
		return fmt.Errorf("%s could not be written: %w", base.ShownName(rel), err)
	}
	return nil
}

// drain prints the blocks the project's extensions offer upstream, for the session. It stops nothing.
func (d *pullDelivery) drain() {
	blocks, err := d.calls.Drain(d.W, d.pair.dist, d.pair.theirs)
	if err != nil {
		fmt.Fprintf(d.W.Stderr, "pull: nothing may be drained: %v\n", err)
		fmt.Fprintln(d.W.Stdout, "REFUSED push-drain rc=2")
		return
	}
	for _, b := range blocks {
		fmt.Fprintf(d.W.Stdout, "DECIDE %s %s drain\n", b.Status, base.ShownName(b.Path))
	}
}

func (d *pullDelivery) note(lines ...string) {
	for _, l := range lines {
		fmt.Fprintln(d.W.Stdout, l)
		d.notes = append(d.notes, l)
	}
}
