package update

import (
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// applyAsks is what became of the questions a pull put to the operator.
type applyAsks struct {
	Open, Short []ApplyAsk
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
	if err := a.history(); err != nil {
		return "", err
	}
	if a.has {
		if ok, err := ApplyAnswered(a.hist, ask.Digest, label); err != nil || ok {
			return applyByHistory, err
		}
	}
	return applyAnsweredBy(a.w, ask, label)
}

// all looks every ask up. An ask that comes twice is one question.
func (a *applyAnswers) all(asks []ApplyAsk) (applyAsks, error) {
	var out applyAsks
	seen := map[ApplyAsk]bool{}
	for _, ask := range asks {
		if seen[ask] {
			continue
		}
		seen[ask] = true
		by, err := a.by(ask, ApplyAnyAnswer)
		if err != nil {
			return applyAsks{}, err
		}
		if by != "" {
			out.Decisions = append(out.Decisions, applyAnsweredDecision(ask, by))
			continue
		}
		out.Open = append(out.Open, ask)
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

func (a *applyPull) dropped(open []applyMarkerOpen) (out []ApplyDropped, err error) {
	var was map[string]DistFile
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
	head := applyGit(a.w, "rev-parse", "-q", "--verify", "HEAD^{commit}")
	if head.Err == nil && head.Exit == 1 {
		return keyRowDigest(row, a.refs.Theirs, "-"), nil
	}
	return KeyDigest(a.refs.Dist, a.refs.Theirs, a.refs.Proj, rel, row)
}

// keeps says whether the operator answered the ask, and that the file stays.
func (a *applyAnswers) keeps(ask ApplyAsk) (bool, error) {
	if err := a.history(); err != nil {
		return false, err
	}
	if a.has {
		if verb, ok, err := applyAnswerVerb(a.hist, ask.Digest); err != nil || ok {
			return verb == applyPullKeep, err
		}
	}
	by, err := applyAnsweredBy(a.w, ask, ApplyAnyAnswer)
	return strings.HasSuffix(by, ": "+applyPullKeep), err
}
