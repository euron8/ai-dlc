package update

import (
	"maps"
	"slices"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// applyAsks is what became of the questions a pull put to the operator.
type applyAsks struct {
	Open, Short []ApplyAsk
	Untaken     map[ApplyAsk]string // of Open: the timed decision whose Delete is not taken
	Decisions   []ApplyDecision
}

// applyAnswers looks answers up. The history is read once, at the first question.
type applyAnswers struct {
	w    base.World
	read bool
	has  bool // there is a history; with none only a timed decision can answer
	hist record.DecHistList
}

func (a *applyAnswers) history() error {
	if a.read {
		return nil
	}
	at := record.HistoryAnswersPath(a.w)
	if _, err := a.w.FS.Lstat(at); base.NothingThere(err) {
		a.read = true
		return nil
	}
	h, err := record.DecHistReadBytes(a.w, at)
	if err != nil {
		return err
	}
	a.read, a.has, a.hist = true, true, h
	return nil
}

// by names what answered the ask, "" when nothing did.
func (a *applyAnswers) by(ask ApplyAsk, label string) (string, error) {
	by, _, err := a.byTimed(ask, label)
	return by, err
}

// byTimed is that, and what applyTimedAnswer says of a Delete that is not taken.
func (a *applyAnswers) byTimed(ask ApplyAsk, label string) (by, untaken string, err error) {
	if err := a.history(); err != nil {
		return "", "", err
	}
	if a.has {
		if ok, err := ApplyAnswered(a.hist, ask.Digest, label); err != nil || ok {
			return applyByHistory, "", err
		}
	}
	return applyTimedAnswer(a.w, ask, label)
}

// all looks every ask up. An ask that comes twice is one question.
func (a *applyAnswers) all(asks []ApplyAsk) (applyAsks, error) {
	out := applyAsks{Untaken: map[ApplyAsk]string{}}
	seen := map[ApplyAsk]bool{}
	for _, ask := range asks {
		if seen[ask] {
			continue
		}
		seen[ask] = true
		by, untaken, err := a.byTimed(ask, ApplyAnyAnswer)
		if err != nil {
			return applyAsks{}, err
		}
		if by != "" {
			out.Decisions = append(out.Decisions, applyAnsweredDecision(ask, by))
			continue
		}
		out.Open = append(out.Open, ask)
		if untaken != "" {
			out.Untaken[ask] = untaken
		}
		if a.has {
			short, err := ApplyShortCited(a.hist, ask.Digest)
			if err != nil {
				return applyAsks{}, err
			}
			if short {
				out.Short = append(out.Short, ask)
			}
		}
	}
	return out, nil
}

// applyLedgerAsks is every question in the pull's ledger. Each was put to the operator when it was written, so one
// without an answer is open whatever its file holds now.
func applyLedgerAsks(p Proj) ([]ApplyAsk, error) {
	rows, err := KeyLedgerRead(p)
	var out []ApplyAsk
	for _, r := range rows {
		out = append(out, ApplyAsk{Family: r.Family, Path: r.Path, Digest: r.Digest})
	}
	return out, err
}

// ApplyDropped is a file the release dropped and the pull left in place, by its path in the project, with the question
// whether it goes.
type ApplyDropped struct {
	Path string
	Ask  ApplyAsk
}

// ApplyDroppedAsks is every dropped file that the pull in flight left and that still stands, in the marker's order. The
// finish holds the stamp for each until it is gone or the answer to this ask, by its digest, is to keep it.
func ApplyDroppedAsks(w base.World, r ApplyRequest) ([]ApplyDropped, error) {
	a, err := applyOpen(w, r)
	if err != nil {
		return nil, err
	}
	marker, _, err := applyMarkerRead(w)
	if err != nil {
		return nil, err
	}
	return a.dropped(marker.Open)
}

// dropped passes over a name under which the volume finds a file of the release: to delete it would delete that file.
func (a *applyPull) dropped(open []applyMarkerOpen) (out []ApplyDropped, err error) {
	var was map[string]DistFile
	var ships map[string]bool
	for _, o := range open {
		if o.Word != applyOpenDeletion {
			continue
		}
		if _, there, err := a.refs.Proj.Lstat(o.Path); err != nil {
			return nil, err
		} else if !there {
			continue
		}
		if was == nil {
			if was, err = applyRelease(a.refs.Dist, a.refs.Base); err != nil {
				return nil, err
			}
			files, err := applyRelease(a.refs.Dist, a.refs.Theirs)
			if err != nil {
				return nil, err
			}
			ships = applyShips(files)
		}
		if one, err := a.shippedAs(ships, o.Path); err != nil {
			return nil, err
		} else if one {
			continue
		}
		ask := ApplyAsk{Family: applyDropFamily, Path: strings.TrimPrefix(applyDropCore(o.Path, applyKeys(was)), "core/")}
		if ask.Digest, err = a.dropDigest(o.Path, ask.Family+"\t"+ask.Path); err != nil {
			return nil, err
		}
		out = append(out, ApplyDropped{Path: o.Path, Ask: ask})
	}
	return out, nil
}

// dropDigest is KeyDigest, and in a project with no commit yet that of a file that is not committed.
func (a *applyPull) dropDigest(rel, row string) (string, error) {
	if a.noCommit() {
		return keyRowDigest(row, a.refs.Theirs, "-"), nil
	}
	return KeyDigest(a.refs.Dist, a.refs.Theirs, a.refs.Proj, rel, row)
}

// noCommit says that the project has no commit yet; a git that fails does not say it.
func (a *applyPull) noCommit() bool {
	head := applyGit(a.w, "rev-parse", "-q", "--verify", "HEAD^{commit}")
	return head.Err == nil && head.Exit == 1
}

// unsaved says whether what stands at rel is another than the last commit's plain file there, byte for byte.
func (a *applyPull) unsaved(rel string) (bool, error) {
	info, _, err := a.refs.Proj.Lstat(rel)
	if err != nil || !info.IsRegular || a.noCommit() {
		return true, err
	}
	was, _, err := a.refs.Proj.Head(rel)
	if err != nil {
		return true, err
	}
	now, _, err := a.refs.Proj.Hash(rel)
	return now != was, err
}

// keeps says whether the operator answered the ask, and that the file stays.
func (a *applyAnswers) keeps(ask ApplyAsk) (bool, error) { return a.says(ask, applyPullKeep) }

// says says whether the operator answered the ask with that word.
func (a *applyAnswers) says(ask ApplyAsk, word string) (bool, error) {
	if err := a.history(); err != nil {
		return false, err
	}
	if a.has {
		if verb, ok, err := applyAnswerVerb(a.hist, ask.Digest); err != nil || ok {
			return verb == word, err
		}
	}
	by, err := applyAnsweredBy(a.w, ask, ApplyAnyAnswer)
	return strings.HasSuffix(by, ": "+word), err
}

// ask is the question of a report's row. A row of an old place names the file by its place in core of today.
func (r KeyAsk) ask() ApplyAsk {
	ask := ApplyAsk{Family: r.Family, Path: r.Path, Digest: r.Digest}
	if strings.HasPrefix(r.Row, "ORPHANED-") {
		ask.old = applyOldPlace(r.Path)
	}
	return ask
}

// applyOldPlace is where an older layout had the core file; "" when no layout moved it.
func applyOldPlace(core string) string {
	for _, place := range classifyOldPlaces {
		if rest, ok := strings.CutPrefix(core, place[1]+"/"); ok {
			return place[0] + "/" + rest
		}
	}
	return ""
}

// place is where the file of a question stands in the project. A question of a dropped file names it as core does, and the
// pull's own list of questions leaves out the leading core/; any other question may name the installed file.
func (a ApplyAsk) place() string {
	if a.old != "" {
		return a.old
	}
	core := a.Path
	if a.Family == applyDropFamily || a.Family == applyUnknownFamily {
		core = "core/" + strings.TrimPrefix(a.Path, "core/")
	}
	if at, ok := base.MapToInstalled(core); ok {
		return at
	}
	return a.Path
}

// undeleted is each file the operator answered this pull should delete and that still stands, by its place in the project.
func (a *applyPull) undeleted(files map[string]DistFile) (out []ApplyDropped, err error) {
	last, _, err := a.answered(files)
	if err != nil {
		return nil, err
	}
	ships := applyShips(files)
	for _, at := range slices.Sorted(maps.Keys(last)) {
		if _, there, err := a.refs.Proj.Lstat(at); err != nil {
			return nil, err
		} else if !there {
			continue
		}
		if one, err := a.shippedAs(ships, at); err != nil {
			return nil, err
		} else if !one {
			out = append(out, last[at])
		}
	}
	return out, nil
}

// applyShips is the places in a project of the core files that a release holds.
func applyShips(files map[string]DistFile) map[string]bool {
	ships := map[string]bool{}
	for core := range files { // those outside core are the release's repository's own
		if at, ok := base.MapToInstalled(core); ok && strings.HasPrefix(core, "core/") {
			ships[at] = true
		}
	}
	return ships
}

// shippedAs says whether what stands at rel is one of ships under other letter case, on a volume that takes the two for one name.
// Two files whose names differ so are each listed in their directory.
func (a *applyPull) shippedAs(ships map[string]bool, rel string) (bool, error) {
	for at := range ships {
		if at == rel || base.LowerText(at) != base.LowerText(rel) {
			continue
		}
		if same, err := a.w.FS.SameFile(a.w.Root+"/"+at, a.w.Root+"/"+rel); err != nil || !same { // most are elsewhere, or are not there
			continue
		}
		both := true
		for _, name := range []string{at, rel} {
			listed, err := a.listed(name)
			if err != nil {
				return false, err
			}
			both = both && listed
		}
		if !both {
			return true, nil
		}
	}
	return false, nil
}

// listed says whether the directories on the way to rel list each of its names as rel spells it.
func (a *applyPull) listed(rel string) (bool, error) {
	dir := a.w.Root
	for _, name := range strings.Split(rel, "/") {
		names, err := a.w.FS.ReadDir(dir)
		if err != nil {
			return false, err
		}
		if !slices.Contains(names, name) {
			return false, nil
		}
		dir += "/" + name
	}
	return true, nil
}

// answered is the files that the operator answered are to go, and the ones that are to stay, by their place in the project. The questions are those the pull put: in its report's region before the write, and in its ledger after it.
// A file that the release ships, which files names, is never one of them.
func (a *applyPull) answered(files map[string]DistFile) (last map[string]ApplyDropped, stay map[string]bool, err error) {
	report, _, err := a.refs.Proj.Read(ReportRel)
	if err != nil {
		return nil, nil, err
	}
	var asks []ApplyAsk
	if region, ok := ReportRegionOf(report); ok {
		rows, err := KeyRegionAsks(a.refs.Dist, a.refs.Theirs, a.refs.Proj, []byte(region))
		if err != nil {
			return nil, nil, err
		}
		for _, r := range rows {
			asks = append(asks, r.ask())
		}
	}
	ledger, err := KeyLedgerRead(a.refs.Proj)
	if err != nil {
		return nil, nil, err
	}
	for _, r := range ledger {
		if r.Theirs == a.refs.Theirs {
			asks = append(asks, ApplyAsk{Family: r.Family, Path: r.Path, Digest: r.Digest})
		}
	}
	ships := applyShips(files)
	last, stay = map[string]ApplyDropped{}, map[string]bool{}
	for _, ask := range asks {
		if ask.Family != applyDropFamily && ask.Family != applyUnknownFamily {
			continue
		}
		at := ask.place()
		if ships[at] {
			continue
		}
		if goes, err := a.answers.says(ask, applyPullDelete); err != nil {
			return nil, nil, err
		} else if goes {
			last[at] = ApplyDropped{Path: at, Ask: ask}
			delete(stay, at)
			continue
		}
		if stays, err := a.answers.keeps(ask); err != nil {
			return nil, nil, err
		} else if stays {
			delete(last, at)
			stay[at] = true
		}
	}
	return last, stay, nil
}
