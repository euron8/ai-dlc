package round

import (
	"slices"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/seal"
	"ai-dlc/internal/shard"
)

func init() {
	base.Register(base.Verb{Name: MergeAdversarialVerb,
		Usage: "[--dry-run] [--rerun <shard>.md@<ISO>]... [--document <path> | --subject <N> [--base <sha>] [--elicitation]] <shard-dir>",
		Run:   MergeAdversarial})
}

// MergeAdversarial merges the shards of one adversarial pass, or of one elicitation round, into its pass file:
// the summed findings, one provenance block whose dispatch ids come from the harness's records, and a verdict
// computed again. It writes the file once and never over other bytes, publishes the snapshots the next pass
// joins, and appends the row that attests the file. A refusal or a dry run leaves nothing on disk.
//
// Exit 0 with Values `result` (merged, unchanged or dry-run), `record`, `shards`, `critical`, `major`,
// `underived`, for a pass `verdict`, `blocking` and `ceiling`, and with re-runs `superseded`. Exit 1: refused,
// with `owners` naming the shards at fault, one blank between two, when a refusal names any. Exit 2: something
// the merge reads could not be read.
func MergeAdversarial(w base.World, args []string) base.Result {
	a, usage, refusal := mergeAdvMainParse(args, false)
	if usage {
		return base.Usage(w, MergeAdversarialVerb)
	}
	if refusal != "" {
		return mergeAdvMainEnd(w, mergeAdvMainNo("%s", refusal), false)
	}
	r := mergeAdvMainRun{w: w}
	for _, phase := range []func() *mergeAdvMainStop{
		func() (stop *mergeAdvMainStop) { r.m, stop = mergeAdvMapBuild(w, a); return stop },
		func() *mergeAdvMainStop { return mergeAdvMapDerive(w, &r.m) },
		r.set, r.sealed, r.records, r.admit, r.judge, r.repair, r.verdict, r.divergence, r.finish,
	} {
		if stop := phase(); stop != nil {
			return mergeAdvMainEnd(w, stop, a.DryRun)
		}
	}
	mergeSay(w.Stdout, "%s", mergeAdvOutLine(r.pass, r.result, r.cut.Superseded))
	return base.Result{Values: mergeAdvOutValues(r.pass, r.result, r.cut.Superseded)}
}

// mergeAdvMainEnd prints why a merge stopped: every refusal of the phase when all is set, else the first.
func mergeAdvMainEnd(w base.World, stop *mergeAdvMainStop, all bool) base.Result {
	lines, owners := stop.Lines(all)
	if stop.Exit != 1 {
		for i, l := range lines {
			lines[i] = mergeLine(l)
		}
		return base.Refuse(w, "%s", strings.Join(lines, "\n"))
	}
	for _, l := range lines {
		mergeSay(w.Stdout, "%s", "REFUSED: "+l)
	}
	res := base.Result{Exit: 1}
	if len(owners) > 0 {
		res.Values = map[string]string{"owners": strings.Join(owners, " ")}
	}
	return res
}

// mergeAdvMainRun is one merge; each phase fills what the later ones read, and none writes before finish.
type mergeAdvMainRun struct {
	w      base.World
	m      mergeAdvMapped
	groups []shard.PartCrossGroup
	shards mergeAdvSetFound
	rec    mergeAdvPlaceRecords
	sealer map[string]string // by shard path: the agent whose tool sealed it last
	rows   []mergeAdvJoinRow
	led    mergeAdvLedgerRows
	cut    mergeAdvRerunCut
	ids    map[string]string
	read   []mergeAdvLoopShard
	disk   []byte // the pass file as it stands
	there  bool
	staged map[string][]byte
	gone   string // why the repair join is pending, when only snapshots are gone
	pass   mergeAdvOutPass
	result string
}

func (r *mergeAdvMainRun) notes(lines ...string) {
	for _, l := range lines {
		mergeSay(r.w.Stderr, "%s", l)
	}
}

// set reads the shard directory against the map.
func (r *mergeAdvMainRun) set() *mergeAdvMainStop {
	var err error
	if r.groups, err = shard.PartCrossGroups(len(r.m.Rows)); err != nil {
		return mergeAdvMainCannot("%v", err)
	}
	dir, err := mergePhysical(r.w, r.m.At.ShardDir)
	if err != nil {
		return mergeAdvMainCannot("the shard directory %s does not resolve: %v", r.m.At.ShardDir, err)
	}
	var entries []mergeAdvSetEntry
	names, err := mergeAdvPlaceNames(r.w, dir)
	if err != nil {
		return mergeAdvMainCannot("the shard directory %s cannot be listed: %v", r.m.At.ShardDir, err)
	}
	for _, name := range names {
		info, there, err := mergeStat(r.w, dir+"/"+name)
		if err != nil {
			return mergeAdvMainCannot("%s/%s cannot be read: %v", r.m.At.ShardDir, name, err)
		}
		if there {
			entries = append(entries, mergeAdvSetEntry{name, info.IsRegular})
		}
	}
	r.shards = mergeAdvSetWalk(r.m, r.groups, entries)
	r.notes(r.shards.Notes...)
	if stop := mergeAdvMainRefused(r.shards.Refusals); stop != nil {
		return stop
	}
	refusal := ""
	if r.rec, refusal = mergeAdvPlaceRecPaths(r.m.At); refusal != "" {
		return mergeAdvMainNo("%s", refusal)
	}
	return nil
}

// sealed refuses a shard whose bytes moved after its last sealed write, and one the session wrote last.
func (r *mergeAdvMainRun) sealed() *mergeAdvMainStop {
	var paths, keys []string
	for _, s := range r.shards.Shards {
		paths, keys = append(paths, s.Path), append(keys, s.Key)
	}
	seals, err := seal.Check(r.w, r.rec.State, paths)
	if err != nil {
		return mergeAdvMainCannot("the content-seal check over %s did not run: %v", r.rec.Writes, err)
	}
	var found []mergeAdvMainRefusal
	for i, s := range seals {
		if s.Status == seal.StatusMismatch {
			found = append(found, mergeAdvMainRefusal{keys[i], s.File + " " + s.Text})
		}
	}
	if len(found) > 0 {
		return mergeAdvMainRefused(found)
	}
	last, err := seal.LastToolRow(r.w, r.rec.State, paths)
	if err != nil {
		return mergeAdvMainCannot("the content-seal last-tool-row read over %s did not run: %v", r.rec.Writes, err)
	}
	r.sealer = map[string]string{}
	for i, l := range last {
		switch {
		case l.Has && l.Row.Actor == seal.ActorSession:
			found = append(found, mergeAdvMainRefusal{keys[i], mergeAdvSetSessionText(l.File, l.Row.Tool, l.Row.TS)})
		case l.Has && l.Row.Actor == seal.ActorAgent:
			r.sealer[l.File] = l.Row.AgentID
		}
	}
	return mergeAdvMainRefused(found)
}

// records joins each shard to the dispatch that wrote it.
func (r *mergeAdvMainRun) records() (stop *mergeAdvMainStop) {
	if r.led, stop = mergeAdvLedgerRead(r.w, r.rec, r.m.Out); stop != nil {
		return stop
	}
	above, _ := mergeAdvPlaceSplit(r.rec.State)
	root, err := mergePhysical(r.w, above)
	if err != nil {
		return mergeAdvMainCannot("cannot resolve the tree holding %s: %v", r.rec.State, err)
	}
	if refusal := mergeAdvJoinTree(r.led.Writes, r.rec.Prefix, root); refusal != "" {
		return mergeAdvMainNo("%s", refusal)
	}
	in := mergeAdvJoinIn(r.led.Writes, r.rec.Prefix)
	specs, refusal := mergeAdvRerunSpecs(r.m.mergeAdvMainArgs.Reruns, r.shards.Shards, r.m.At.ShardDir)
	if refusal != "" {
		return mergeAdvMainNo("%s", refusal)
	}
	r.cut.Rows = mergeAdvJoinAll(r.led.Writes, r.rec.Prefix)
	if len(specs) > 0 {
		var no *mergeAdvMainRefusal
		if r.cut, no = mergeAdvRerunNarrow(specs, in, r.rec.Prefix); no != nil {
			return mergeAdvMainRefused([]mergeAdvMainRefusal{*no})
		}
	}
	metas, stop := mergeAdvLedgerMetas(r.w, r.cut.Rows, r.rec.Writes)
	if stop != nil {
		return stop
	}
	ids, two, stop := mergeAdvJoinDispatches(r.shards.Shards, r.cut.Rows, metas, r.led, r.rec)
	if stop != nil {
		return stop
	}
	if two != nil {
		return mergeAdvMainRefused([]mergeAdvMainRefusal{mergeAdvJoinTwice(*two, in, r.sealer[two.Shard.Path])})
	}
	r.ids = ids
	if refusal := mergeAdvJoinElsewhere(r.led.Writes, r.rec.Prefix, r.m.Elicitation); refusal != "" {
		return mergeAdvMainNo("%s", refusal)
	}
	for _, s := range specs {
		if ids[s.Key] == "" {
			continue // the loop refuses the shard
		}
		if refusal := mergeAdvRerunBind(s, ids[s.Key], r.led.Spawns, r.rec.Spawns); refusal != "" {
			return mergeAdvMainRefused([]mergeAdvMainRefusal{{s.Key, refusal}})
		}
	}
	return nil
}

// admit reads the shards, refuses those that hold a zero byte, and has every completion marker admitted, in
// name order.
func (r *mergeAdvMainRun) admit() (stop *mergeAdvMainStop) {
	if r.read, stop = mergeAdvLoopRead(r.w, r.m, r.shards); stop != nil {
		return stop
	}
	named := slices.Clone(r.read)
	slices.SortFunc(named, func(a, b mergeAdvLoopShard) int { return strings.Compare(a.Path, b.Path) })
	var found []mergeAdvMainRefusal
	for _, s := range named {
		if refusal := mergeAdvHdrZero(s.Data, s.Path); refusal != "" {
			found = append(found, mergeAdvMainRefusal{s.Key, refusal})
		}
	}
	if len(found) > 0 {
		return mergeAdvMainRefused(found)
	}
	marked, stop := mergeAdvLoopMarks(named, r.m.At.ShardDir)
	if stop != nil || len(marked) == 0 {
		return stop
	}
	got, err := seal.AdmitMarker(r.w, marked)
	if err != nil {
		return mergeAdvMainCannot("the marker admission over %s did not run: %v", r.m.At.ShardDir, err)
	}
	for i, a := range got {
		if !a.Admitted {
			found = append(found, mergeAdvMainRefusal{named[i].Key, a.Text})
		}
	}
	return mergeAdvMainRefused(found)
}

// judge runs the shard loop and holds each start to its dispatch's window.
func (r *mergeAdvMainRun) judge() *mergeAdvMainStop {
	for i := range r.read {
		r.read[i].ID = r.ids[r.read[i].Key]
	}
	sum, found, err := mergeAdvLoopRun(r.w, r.m, r.shards, r.groups, r.read, r.rec.Writes, r.m.DryRun)
	if err != nil {
		return mergeAdvMainCannot("%v", err)
	}
	if len(found) == 0 || r.m.DryRun {
		in := mergeAdvJoinIn(r.led.Writes, r.rec.Prefix)
		for _, l := range mergeAdvBoundCheck(sum.Bounds, r.cut.Rows, in, r.led.Spawns, r.rec) {
			if l.Refused {
				found = append(found, l.mergeAdvMainRefusal)
			} else {
				r.notes("WARN: " + l.Text)
			}
		}
	}
	if stop := mergeAdvMainRefused(found); stop != nil {
		return stop
	}
	if r.m.Mode == mergeAdvDeriveFiles && r.m.From != "" {
		sum.ShaList = ""
		for _, u := range r.m.Units {
			sha, ok, err := mergeAdvKeysSha(r.w, r.m.Stories+"/"+u.Name)
			if !ok || err != nil {
				return mergeAdvMainCannot("story file %s/%s is unreadable", r.m.Stories, u.Name)
			}
			sum.ShaList += mergeAdvLoopPair(u.Name, sha)
		}
	}
	r.pass = mergeAdvOutPass{mergeAdvMapped: r.m, Shards: len(r.shards.Shards), Sum: sum, Reruns: r.cut.Lines}
	var stop *mergeAdvMainStop
	r.disk, r.there, stop = mergeAdvOutDisk(r.w, r.m)
	return stop
}

// repair counts a CRITICAL two shards report once, and derives which MAJORs the repair before this pass
// introduced. A pass file already there keeps the way its counts were taken.
func (r *mergeAdvMainRun) repair() *mergeAdvMainStop {
	if r.m.Elicitation {
		return nil
	}
	p := &r.pass
	p.Measure = mergeAdvRepairWords
	if r.there {
		p.Measure = mergeAdvRepairMeasure(r.disk)
	}
	if !r.there || mergeAdvDeriveHeader(r.disk, "findings_critical_paired") != "" {
		var pairs []mergeAdvPairShard
		for _, s := range r.read {
			pairs = append(pairs, mergeAdvPairShard{s.Key, s.Data, s.Parsed})
		}
		var notes []string
		p.Paired, notes = mergeAdvPairCriticals(pairs)
		r.notes(notes...)
		p.Sum.Critical -= int64(p.Paired)
		p.Sum.Prior -= int64(p.Paired)
	}
	list, source := p.Sum.ShaList, func(stem string) string { return r.m.Stories + "/" + stem + ".md" }
	switch r.m.Mode {
	case mergeAdvDeriveDocument:
		list, source = r.m.DocSHA, func(string) string { return r.m.Document }
	case mergeAdvDeriveSubject:
		list, source = r.m.ShaList, func(stem string) string {
			for _, f := range r.m.Mapped.Files {
				if f.Stem == stem {
					return r.m.Root + "/" + f.Path
				}
			}
			return ""
		}
	}
	notarized := mergeAdvRepairPairs(list)
	var err error
	if r.staged, err = mergeAdvSnapStage(r.w, notarized, source); err != nil {
		return mergeAdvMainCannot("%v", err)
	}
	_, name := mergeAdvPlaceSplit(r.m.Out)
	p.Repair, err = mergeAdvRepairDerive(r.w, mergeAdvRepairAsk{Body: []byte(p.Sum.Body.String()), Name: name, Pairs: notarized,
		SprintDir: r.m.Phys, Artifact: r.m.Artifact, Pass: r.m.PassN, Measure: p.Measure,
		Snapshot: func(sha string) ([]byte, bool, error) { data, ok := r.staged[sha]; return data, ok, nil }})
	if err != nil {
		return mergeAdvMainCannot("the passes %s is judged by could not be read: %v", r.m.Out, err)
	}
	if p.Repair.SnapsOnly {
		r.gone = p.Repair.Why
	}
	stood, stop := false, (*mergeAdvMainStop)(nil)
	if r.there {
		stood, stop = r.stands(name)
	}
	if stop == nil {
		r.notes(mergeAdvRepairNotes(p.Repair, stood)...)
	}
	return stop
}

// stands puts the repair-introduced counts of the pass file that is there in place of the derived ones, where the
// bytes to derive from are gone or arm R lets the declared ones stand, and says so. They stand only while the merge's
// own row records the file's bytes. A merge that finds its file there writes no row, so the row it is held to is
// the one that was written with the file.
func (r *mergeAdvMainRun) stands(name string) (stood bool, stop *mergeAdvMainStop) {
	got := &r.pass.Repair
	digits, keys := convRiDeclared(r.disk)
	kind := convRiStands(digits, keys, *got)
	lets := got.State == mergeAdvRepairDerived && (kind == convRiFewer || kind == convRiOld)
	if !lets && !got.SnapsOnly {
		return false, nil
	}
	status, stop := mergeAdvOutAttested(r.w, r.rec.State, mergeAdvOutAt(r.m))
	if stop != nil {
		return false, stop
	}
	introduced, unjoined, stored, ok := mergeAdvVerdictStored(r.disk)
	stood = ok && status == seal.AttestAttested
	switch {
	case stood && lets:
		r.notes(convRiNote(kind, name, digits, keys, digits, *got))
	case stood || status != seal.AttestAttested:
		r.notes(mergeAdvVerdictStands(r.m.Out, status, introduced, r.gone))
	}
	if stood {
		got.Introduced, got.Unjoined, got.Keys = introduced, unjoined, stored
	}
	return stood, nil
}

// verdict computes the verdict. One that is met only because repair-introduced MAJORs were taken off stands
// only after an attested pass that read the same way.
func (r *mergeAdvMainRun) verdict() *mergeAdvMainStop {
	p, ok := &r.pass, false
	repair := int64(p.Repair.Introduced)
	if p.Verdict, p.Blocking, ok = mergeAdvVerdictOf(p.Sum, repair); !ok {
		return mergeAdvMainNo("the MAJOR counts of %s cannot be subtracted", r.m.Out)
	}
	owes, ok := mergeAdvVerdictOwesConfirming(p.Verdict, p.Measure, p.Sum, repair)
	if !ok {
		return mergeAdvMainNo("the MAJOR counts of %s cannot be subtracted", r.m.Out)
	}
	if !owes || r.m.Elicitation {
		return nil
	}
	before, err := mergeAdvDerivePred(r.w, r.m.Phys, r.m.Artifact, r.m.PassN)
	if err != nil {
		return mergeAdvMainCannot("the passes beside %s could not be listed: %v", r.m.Out, err)
	}
	name, status := "", ""
	if before != "" {
		data, err := r.w.FS.ReadFile(before)
		if err != nil {
			return mergeAdvMainCannot("%s cannot be read: %v", before, err)
		}
		provisional, ok := mergeAdvDerivePredProvisional(data)
		if !ok {
			return mergeAdvMainNo("the finding counts of %s cannot be summed", before)
		}
		if provisional {
			var stop *mergeAdvMainStop
			if status, stop = mergeAdvOutAttested(r.w, r.rec.State, before); stop != nil {
				return stop
			}
			_, name = mergeAdvPlaceSplit(before)
		}
	}
	if status != seal.AttestAttested {
		p.Verdict = mergeAdvVerdictNotMet
		r.notes(mergeAdvVerdictUnconfirmed(p.Sum, repair, name, status))
	}
	return nil
}

// divergence stamps a pass whose shards together found more criticals in the scope of the pass before than
// that pass had, or a shard of which declares the divergence.
func (r *mergeAdvMainRun) divergence() *mergeAdvMainStop {
	p := &r.pass
	if p.Sum.Divergent {
		p.Diverged = mergeAdvVerdictShardDeclared
		return nil
	}
	if r.m.Elicitation || p.Sum.Prior <= 0 {
		return nil
	}
	names, err := mergeAdvPlaceNames(r.w, r.m.Phys)
	if err != nil {
		return mergeAdvMainCannot("the passes beside %s could not be listed: %v", r.m.Out, err)
	}
	earlier, ok := mergeAdvVerdictEarlier(names, r.m.Artifact, r.m.PassN)
	if !ok {
		return mergeAdvMainNo("the passes beside %s carry a number that cannot be read", r.m.Out)
	}
	for _, e := range earlier {
		at := r.m.Phys + "/" + e.Name
		is, err := mergeAdvPlaceIsFile(r.w, at)
		if err != nil {
			return mergeAdvMainCannot("%s cannot be read: %v", at, err)
		}
		if !is {
			continue
		}
		data, err := r.w.FS.ReadFile(at)
		if err != nil {
			return mergeAdvMainCannot("%s cannot be read: %v", at, err)
		}
		before, there, ok := mergeAdvVerdictCriticals(data)
		if !ok {
			return mergeAdvMainNo("the CRITICAL count of %s cannot be read", at)
		}
		if !there {
			continue
		}
		if p.Diverged = mergeAdvVerdictDivergence(p.Sum.Prior, e.Name, before); p.Diverged != "" {
			p.Verdict = mergeAdvVerdictDivergent
		}
		return nil
	}
	return nil
}

// finish renders the pass file and writes it, or finds it there already.
func (r *mergeAdvMainRun) finish() *mergeAdvMainStop {
	era, ok, err := mergeAdvPlaceRead(r.w, r.m.At.ShardDir+"/.era")
	if err != nil {
		return mergeAdvMainCannot("%s/.era cannot be read: %v", r.m.At.ShardDir, err)
	}
	r.pass.Era = ok && r.m.PassN == 1 && mergeAdvKeysCarries(era, base.EraToken)
	out := mergeAdvOutRender(r.pass)
	disk := mergeAdvOutAsWritten(out, r.disk)
	if r.there && !mergeAdvOutSame(r.pass, out, disk) {
		return mergeAdvMainNo("%s", mergeAdvOutDiffers(r.pass, out, disk, r.gone))
	}
	switch {
	case r.m.DryRun:
		r.result = mergeAdvOutDry
		return nil
	case r.there:
		r.result = mergeAdvOutUnchanged
		mergeAdvOutPublish(r.w, r.m, r.staged)
		return nil
	}
	r.result = mergeAdvOutMerged
	return mergeAdvOutWrite(r.w, r.m, r.rec.State, out, r.staged)
}
