package derive

import (
	"errors"
	"strings"
	"time"

	"ai-dlc/internal/base"
)

// explain reads a command for its words and decides no verdict: every segment is walked whatever an
// earlier one decided, and a command refused as a chain still gives the words of each segment that would
// have been safe on its own. Nothing of the command runs.
func (s *starter) explain(command string) ([]segWalk, string) {
	_, class := scanCommand(command)
	switch class {
	case scanClean:
		a := s.admit(command, true)
		return a.Walks, a.Unrun
	case scanChain:
		if strings.ContainsAny(command, "\n\x00") {
			return nil, ""
		}
		return s.explainChain(command)
	}
	return nil, ""
}

// explainChain walks the segments of a chain. Every segment is gated again before bash is given it,
// because bash builds its words: its text carries none of < > $( ${ &, quoted or not; the chain reading
// recorded it clean; and the safety scan over the segment alone accepts it. A segment failing any of the
// three gives nothing; it is not guessed at.
//
// A literal `cd <dir>` is carried: the operands of the segments after it are given as they read from the
// root. The prefix crosses && only, and only from an all-&& start, because bash runs the next segment in
// the cd's directory only when the cd succeeded and the two share a shell. Under a prefix only a command
// whose every operand is a path is explained (the closed list cdListed), with no glob or tilde, and every
// stage of the segment must pass the walk. Any other directory change ends the explanation: stopping early
// only drops words, and a word never asked opens no row.
func (s *starter) explainChain(c string) ([]segWalk, string) {
	chain, ok := scanChains(c)
	if !ok || len(chain) < 2 {
		return nil, ""
	}
	var walks []segWalk
	prefix, stop, andok := "", false, true
	for _, cs := range chain {
		if stop {
			break
		}
		trimmed := strings.Trim(cs.Text, spaceSet)
		if trimmed == "" {
			continue
		}
		if prefix != "" {
			if cs.Glob {
				break
			}
			if cs.Op != "&&" && cs.Op != "" {
				stop = true
			}
		}
		fw := firstWord(trimmed)
		if !plainWordRE.MatchString(fw) || inList(chainStops, fw) {
			stop = true
		}
		if strings.ContainsAny(cs.Text, "<>&") || strings.Contains(cs.Text, "$(") || strings.Contains(cs.Text, "${") || cs.Status != scanClean {
			andok = andOr(andok, cs.Op)
			continue
		}
		stages, class := scanPipes(cs.Text)
		if class != scanClean {
			andok = andOr(andok, cs.Op)
			continue
		}
		words, _, why := s.words(stages)
		if why != "" {
			return nil, why
		}
		if prefix != "" && fw != "cd" {
			var under []segWalk
			for i, st := range stages {
				if words[i].Parse || len(words[i].Argv) == 0 {
					under = nil
					break
				}
				wk := walkSegment(st, words[i].Argv, true, s.sameRepo)
				if wk.Kind != "" || !inList(cdListed, wk.Argv[0]) {
					under = nil
					break
				}
				prefixOperands(&wk, prefix)
				under = append(under, wk)
			}
			if under == nil {
				break
			}
			walks = append(walks, under...)
		} else {
			for i, st := range stages {
				if !words[i].Parse {
					walks = append(walks, walkSegment(st, words[i].Argv, true, s.sameRepo))
				}
			}
		}
		if s.late {
			return nil, lateWhy
		}
		if fw == "cd" && len(stages) == 1 && !words[0].Parse && cs.Op == "&&" && andok {
			if d, ok := carriedDir(prefix, trimmed, words[0].Argv); ok {
				prefix, stop = d, false
			}
		}
		andok = andOr(andok, cs.Op)
	}
	return walks, ""
}

// Operands reads a command for the words that may name files: each segment's words as bash built them and
// what the checker read each as, with the operands of a segment that runs under a carried `cd` given as
// they read from the root. It runs nothing of the command and decides no verdict; a refused command still
// gives the words of every segment that could be walked. An error means bash could not be asked. An empty
// root is the World's.
func Operands(w base.World, root, command string) ([]Segment, error) {
	walks, why := newStarter(w, root, time.Time{}).explain(command)
	if why != "" {
		return nil, errors.New(why)
	}
	return segments(walks), nil
}
