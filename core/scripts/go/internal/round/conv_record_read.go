package round

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// convRecordFile is a record as it was read once in this run.
type convRecordFile struct {
	There bool
	Data  []byte
}

type convRecordKey struct {
	Record string
	Pass   int
}

// convRecordAnswer says whether a record resolves a pass. A sound one is OK; any other has a Why that names the
// record and ends in its fix.
type convRecordAnswer struct {
	OK        bool
	Named     bool // its `resolves:` names the pass it was asked about
	Why       string
	After     bool   // its after-state is the only thing wrong
	Short     string // with After or Unnamed: the part of Why a finding about it holds
	Timed     bool   // it was judged on its timed decision
	Unbounded bool   // its citation was verified with no time of its own
	Kind      string
	Odd       bool          // refused here for what a looser reading takes: it lifts nothing and counts as a release
	Unread    bool          // refused because an operator history that would tell whose words it quotes cannot be read
	Unnamed   bool          // refused, or with After, because a pass it rests on owes an artifact_sha and names none
	Shaless   bool          // refused for a quoted span that cannot be looked for, the pass naming no artifact_sha, and maybe for more
	Undated   []convShaOwed // the passes it rests on that name no artifact_sha, and of which it cannot be told whether they owe one
}

// convShaOwed is what a pass without an artifact_sha owes. Word is "" when it owes one, and then Why and Fix say so; else it is why none is
// held against it, a reason word of convKDateAt, and Why is the sentence, "" for a pass that owes none.
type convShaOwed struct{ Word, Why, Fix string }

// convShaAsk says whether the pass at idx, which names no artifact_sha, owes one. A history that cannot be read is an error, and on the
// second look (convBlind) the pass owes none. It prints nothing and writes nothing to r.core: a record can be asked about for an attempt.
func (r *convRun) convShaAsk(idx int) (convShaOwed, error) {
	p := r.passes[idx]
	stamp, word, why := r.convKDateAt(convKNamedRelease, p)
	switch word {
	case "":
		value, at := r.convShaOpened(p)
		return convShaOwed{Why: convUnnamed(p, stamp), Fix: convUnnamedFix(p.File, value, at)}, nil
	case convKStampUnread:
		if !convBlind(r.w) {
			return convShaOwed{}, fmt.Errorf("%s names no artifact_sha, and whether it owes one cannot be told: the install history of the project above it cannot be read", base.ShownName(p.File))
		}
	case convWhyLegacy:
	default:
		why = convBase(p.File) + " names no artifact_sha, and whether it owes one cannot be told: " + why
	}
	return convShaOwed{Word: word, Why: why}, nil
}

// convShaOpened is the artifact_sha a pass would name for the bytes it was opened over, and the map record that gives them; both "" when
// no record of it can be read, and for a pass that names more than one file, for a record is of one.
func (r *convRun) convShaOpened(p convPass) (value, at string) {
	words := convKArtifactWords(p.Data)
	if len(words) == 0 || len(convKOtherArtifacts(words)) > 0 {
		return "", ""
	}
	o := convKOpeningRead(r.w, p.File, words[0])
	if o.Found != convKSound {
		return "", ""
	}
	if value = convShaOf(o.Record, convBase(words[0]) == convKManifestName); value == "" {
		return "", ""
	}
	return value, o.At
}

// convFile reads a file that may not be there. One that may be there and cannot be read is an error.
func (r *convRun) convFile(path string) (convRecordFile, error) {
	is, err := mergeAdvPlaceIsFile(r.w, path)
	if err != nil {
		return convRecordFile{}, fmt.Errorf("%s cannot be read: %w", base.ShownName(path), err)
	}
	if !is {
		return convRecordFile{}, nil
	}
	data, err := r.w.FS.ReadFile(path)
	if mergePathGone(err) {
		return convRecordFile{}, nil
	}
	if err != nil {
		return convRecordFile{}, fmt.Errorf("%s cannot be read: %w", base.ShownName(path), err)
	}
	return convRecordFile{There: true, Data: data}, nil
}

// convRecordRead reads a record once in a run.
func (r *convRun) convRecordRead(path string) (convRecordFile, error) {
	if f, ok := r.core.files[path]; ok {
		return f, nil
	}
	f, err := r.convFile(path)
	if err != nil {
		return f, err
	}
	if r.core.files == nil {
		r.core.files = map[string]convRecordFile{}
	}
	r.core.files[path] = f
	return f, nil
}

// convSiblings lists the resolution records in the directory a file is in, in name order.
// One with a blank in its path is listed unread. For the second look (convBlindFS) a directory that cannot be listed holds
// none, whatever was found in it by name: a record another file names is still read.
func (r *convRun) convSiblings(file string) ([]string, error) {
	dir := convDir(file)
	disk := r.w.FS
	blind, second := disk.(convBlindFS)
	if second {
		disk = blind.FS
	}
	names, err := disk.ReadDir(dir)
	if err != nil {
		if second {
			return nil, nil
		}
		return nil, fmt.Errorf("the records beside %s cannot be listed: %w", base.ShownName(file), err)
	}
	var out []string
	for _, n := range names {
		if !convSiblingRecord(n) {
			continue
		}
		p := strings.TrimSuffix(dir, "/") + "/" + n
		if convHoldsBlank(p) {
			out = append(out, p)
			continue
		}
		f, err := r.convRecordRead(p)
		if err != nil {
			return nil, err
		}
		if f.There {
			out = append(out, p)
		}
	}
	return out, nil
}

// convRecordValid says whether a record resolves the pass at idx. The answer is kept for the run; a walked
// after-state failure is recorded the first time it is met.
func (r *convRun) convRecordValid(rec string, idx int) (convRecordAnswer, error) {
	key := convRecordKey{rec, idx}
	a, known := r.core.records[key]
	if !known {
		var err error
		if a, err = r.convRecordByFile(rec, idx); err != nil {
			return a, err
		}
		if r.core.records == nil {
			r.core.records = map[convRecordKey]convRecordAnswer{}
		}
		r.core.records[key] = a
		if a.After && idx < r.convLast() {
			if r.core.AfterWalked == "" {
				r.core.AfterWalked, r.core.OwesWalked = a.Why, a.Unnamed
			}
			r.core.after = append(r.core.after, convAfterMiss{Short: a.Short, Why: a.Why, Record: rec})
		}
	}
	if a.Unbounded {
		r.core.Unbounded++
	}
	return a, nil
}

// convRecordAsk is convRecordText, and then, for a record in which nothing else is refused, whether the pass it resolves names the sha that
// its before value is held against. It counts as a release where it did without that question, and nowhere else.
func (r *convRun) convRecordAsk(rec string, idx int) (convRecordAnswer, error) {
	a, err := r.convRecordText(rec, idx, false)
	if err != nil || r.passes[idx].Sha != "" || !a.OK && (!a.Shaless || a.After) {
		return a, err
	}
	owed, err := r.convShaAsk(idx)
	if err != nil {
		return a, err
	}
	if owed.Word != "" {
		a.Undated = append(a.Undated, owed)
		return a, nil
	}
	counted := a.OK || a.Odd
	if !a.OK { // what else the text has to say behind the cut that cannot be shown
		b, err := r.convRecordText(rec, idx, true)
		if err != nil || !b.OK {
			b.Odd, b.After = counted, counted && b.After
			return b, err
		}
	}
	a.OK, a.Odd, a.Unnamed = false, counted, true
	a.Short, a.Why = owed.Why, rec+": "+owed.Why+". Fix: "+owed.Fix+"."
	return a, nil
}

// convRecordText judges a record by its text. past leaves out whether a quoted span shows its cut.
func (r *convRun) convRecordText(rec string, idx int, past bool) (convRecordAnswer, error) {
	div := r.passes[idx]
	refuse := func(a convRecordAnswer, why string) (convRecordAnswer, error) {
		a.OK, a.Why = false, rec+": "+why
		return a, nil
	}
	file, err := r.convRecordRead(rec)
	if err != nil {
		return convRecordAnswer{}, err
	}
	if !file.There {
		return refuse(convRecordAnswer{}, "the record does not exist. Fix: write it, or name the record that was written.")
	}
	if !strings.Contains(string(file.Data), convRecordOpen) {
		return refuse(convRecordAnswer{}, "the file carries no "+convRecordOpen+" block, so it is no resolution record. Fix: write the block, or name the record that was written.")
	}
	f := convRecordFactsOf(file.Data)
	a := convRecordAnswer{Kind: f.Kind}
	a.Named = f.Resolves != "" && convResolvesName(f.Resolves) == convBase(div.File)
	if why := convRecordBound(f, r.passes, idx); why != "" {
		return refuse(a, why)
	}
	// settle ends the answer for a record nothing but its after-state is still to be asked of: loose is why it is
	// refused though a looser reading takes it, "" when it is not. The after-state is said first: it stops the
	// series whatever else is wrong.
	settle := func(loose string) (convRecordAnswer, error) {
		a.Odd = loose != ""
		in := convAfterIn{Full: r.full(), F: f, Resolved: convBase(div.File), Last: idx == r.convLast()}
		var next convShaOwed // with Fix: the pass that declares the record does not say what it read
		if !in.Last && convBase(r.passes[idx+1].Resolves) == convBase(rec) {
			if p := r.passes[idx+1]; p.Sha != "" {
				in.Next, in.NextDir, in.NextSha = convBase(p.File), convDir(p.File), p.Sha
				in.Read = r.convMadeReads(f, idx)
			} else if next, err = r.convShaAsk(idx + 1); err != nil {
				return a, err
			} else if next.Word != "" {
				a.Undated = append(a.Undated, next)
			}
		}
		bad, fix := convAfterJudge(in)
		if bad == "" && loose == "" && next.Fix != "" {
			bad, fix, a.Unnamed = next.Why, next.Fix, true
		}
		if bad != "" {
			a.After, a.Short = true, convBase(rec)+": "+bad+"."
			why := bad + ". Fix: " + fix + "."
			if loose != "" {
				why += " And " + loose
			}
			return refuse(a, why)
		}
		if loose != "" {
			return refuse(a, loose)
		}
		a.OK = true
		return a, nil
	}
	if at, _ := convBadBytes(file.Data, convRecordOpen, convRecordClose); at != "" {
		return settle("its " + at + " holds bytes that are not UTF-8 text. Fix: write the line again as plain text.")
	}
	if odd := convRecordOdd(f); odd != "" {
		return settle(odd)
	}
	var loose []string
	if !convKindKnown(f.Kind) {
		loose = append(loose, convKindRefused(f.Kind))
	}
	cut := ""
	if convSpanOwed(f) && !past {
		var taken bool
		if cut, taken, err = r.convCutShown(file.Data, f, div); err != nil {
			return a, err
		}
		a.Shaless = cut != "" && div.Sha == "" && len(convCutSpans(convDeltaText(file.Data))) > 0
		if taken || cut != "" && convCutUncounted(f) {
			loose, cut = append(loose, convCutRefused(f, cut)), ""
		}
	}
	archived := false
	if f.Archive != "" {
		if archived, err = mergeAdvPlaceIsDir(r.w, f.Archive); err != nil {
			return a, fmt.Errorf("the archive %s that %s names cannot be looked at: %w", base.ShownName(f.Archive), base.ShownName(rec), err)
		}
	}
	if why := convRecordKind(f, r.passes, idx, cut, archived); why != "" {
		return refuse(a, why)
	}
	loose = append(loose, convDeltaBlank(f))

	var v convReleased
	if f.Auth == "" && f.Timed != "" {
		a.Timed = true
		v, err = r.convReleaseTimed(rec, f, idx)
	} else {
		v, err = r.convReleaseCited(rec, f, idx)
	}
	if err != nil {
		return a, err
	}
	a.Unbounded, a.Unread = v.Unbounded, v.Unread
	if v.Why != "" && !v.Odd {
		return refuse(a, v.Why)
	}
	loose = append(loose, v.Why)
	if !v.Open {
		why := convMenu(f)
		if why != "" && !convMenuLoose(f) {
			return refuse(a, why)
		}
		loose = append(loose, why)
	}
	for _, why := range loose {
		if why != "" {
			return settle(why)
		}
	}
	return settle("")
}

// convCutShown says why no quoted span of a record's delta was in the bytes the resolved pass reviewed and is
// gone from the bytes the record names after; "" when one is. With the after sha unfilled only the first half
// is asked. taken says that one would be if a snapshot were read as the bytes it is named for, whatever it holds,
// and a file the after list leaves out counted as gone.
func (r *convRun) convCutShown(data []byte, f convRecordFacts, div convPass) (why string, taken bool, err error) {
	spans := convCutSpans(convDeltaText(data))
	if len(spans) == 0 {
		return fmt.Sprintf("scope_delta quotes no span of %d or more bytes", convCutSpanFloor), false, nil
	}
	name := convBase(div.File)
	befores, afters := convCutPairs(ConvBlockField(div.Data, "artifact_sha")), convCutPairs(f.RawAfter)
	// The texts of each side, and the same with each snapshot of other bytes among them.
	var before, after, anyBefore, anyAfter []string
	for _, p := range befores {
		text, ok, err := r.convCutBytes(div, p.Stem, p.Sha)
		if err != nil {
			return "", false, err
		}
		if ok {
			before = append(before, convCollapse(string(text)))
		}
		if ok || text != nil {
			anyBefore = append(anyBefore, convCollapse(string(text)))
		}
	}
	if len(anyBefore) == 0 {
		return "the bytes " + name + " reviewed are in no snapshot and in no commit of this checkout, so no removed span can be shown", false, nil
	}
	if f.shaPending() {
		if !convSpanGone(spans, before, nil) {
			return "no quoted span of scope_delta was in the bytes " + name + " reviewed", convSpanGone(spans, anyBefore, nil), nil
		}
		return "", false, nil
	}
	if len(afters) == 0 {
		return "artifact_sha_after names no sha256", false, nil
	}
	named, other := map[string]bool{}, ""
	for _, p := range afters {
		named[p.Stem] = true
		text, ok, err := r.convCutBytes(div, p.Stem, p.Sha)
		if err != nil {
			return "", false, err
		}
		if !ok {
			other = "the bytes artifact_sha_after names (" + p.Stem + " " + p.Sha + ") are in no snapshot, are not the file on disk and are in no commit, so no removed span can be shown"
			if text == nil {
				return other, false, nil
			}
		}
		anyAfter = append(anyAfter, convCollapse(string(text)))
	}
	taken = convSpanGone(spans, anyBefore, anyAfter)
	if other != "" {
		return other, taken, nil
	}
	after = anyAfter
	// A file the after list leaves out has gone only when it is not on disk.
	for _, p := range befores {
		if named[p.Stem] || p.Stem == "-" {
			continue
		}
		at, err := r.convCutPlace(div, p.Stem)
		if err != nil {
			return "", false, err
		}
		if at == "" {
			continue
		}
		still, err := r.convFile(at)
		if err != nil {
			return "", false, err
		}
		if still.There {
			after = append(after, convCollapse(string(still.Data)))
		}
	}
	if !convSpanGone(spans, before, after) {
		return "no quoted span of scope_delta was in the bytes " + name + " reviewed and is gone from the bytes artifact_sha_after names", taken, nil
	}
	return "", false, nil
}

// convArtifactAt is where the artifact a pass names is: looked for from the pass's directory as it is spelled
// and each directory above it, the nearest first; "" when no plain file is there.
func (r *convRun) convArtifactAt(p convPass, token string) (string, error) {
	if token == "" {
		return "", nil
	}
	dir := ""
	if !strings.HasPrefix(token, "/") {
		dir = convAbs(r.w, convDir(p.File))
	}
	for {
		at, ok, err := mergeAdvPlaceFile(r.w, strings.TrimSuffix(dir+"/", "/")+"/"+strings.TrimPrefix(token, "/"))
		if err != nil {
			return "", fmt.Errorf("the artifact %s of %s cannot be looked at: %w", base.ShownName(token), base.ShownName(p.File), err)
		}
		if ok {
			return at, nil
		}
		i := strings.LastIndexByte(dir, '/')
		if i <= 0 {
			return "", nil
		}
		dir = dir[:i]
	}
}

// convCutPlace is where the file a stem of a pass's artifact names is: the artifact itself for `-`, a file the
// sprint's subject manifest lists, or `<stem>.md` in the artifact's directory. "" when it is nowhere.
func (r *convRun) convCutPlace(p convPass, stem string) (string, error) {
	return r.convCutPlaceBy(p, convFirstWord(ConvBlockField(p.Data, "artifact")), stem)
}

// convCutPlaceBy is convCutPlace with the artifact given.
func (r *convRun) convCutPlaceBy(p convPass, token, stem string) (string, error) {
	if stem != "-" {
		manifest := "requirements-subject" + ".md"
		if convBase(token) != manifest {
			token = strings.TrimSuffix(token, "/") + "/" + stem + ".md"
		} else {
			f, err := r.convFile(convDir(p.File) + "/" + manifest)
			if err != nil {
				return "", err
			}
			token = convManifestFile(f.Data, stem)
		}
	}
	return r.convArtifactAt(p, token)
}

// convCutBytes is exactly the bytes of a sha256 a pass or a record names: the snapshot the merge kept, the file
// on disk while it still has that sha, or the committed version that has it. A snapshot of other bytes is handed
// back with false.
func (r *convRun) convCutBytes(p convPass, stem, sha string) ([]byte, bool, error) {
	if path, ok := record.MergeSnapshotPath(convDir(p.File), sha); ok {
		snap, err := r.convFile(path)
		if err != nil {
			return nil, false, err
		}
		if snap.There { // a snapshot of other bytes answers for no bytes, wherever else they stand
			return snap.Data, record.MergeSnapshotIs(sha, snap.Data), nil
		}
	}
	at, err := r.convCutPlace(p, stem)
	if err != nil || at == "" {
		return nil, false, err
	}
	disk, err := r.convFile(at)
	if err != nil {
		return nil, false, err
	}
	if disk.There && convSha(disk.Data) == sha {
		return disk.Data, true, nil
	}
	data, ok, err := convRecover(r.w, at, sha)
	if err != nil && convBlind(r.w) {
		return nil, false, nil
	}
	return data, ok, err
}
