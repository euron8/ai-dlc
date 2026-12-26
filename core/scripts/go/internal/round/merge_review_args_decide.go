package round

import (
	"strconv"
	"strings"
)

// What the three review verbs take after their name.
const (
	mergeReviewArgsMerge  = "<shard-dir> --gate code-review|qa --out <review-file> [--story <f>] [--transcript-dir <dir>]"
	mergeReviewArgsCheck  = "<shard-dir> --gate code-review|qa <file>.md [--findings <n>]"
	mergeReviewArgsSerial = "<file> --gate code-review|qa [--story <f>] [--range <base> <frozen> | --lead-range <seat base> <go-signal sha>] [--transcript-dir <dir>]"
)

// mergeReviewArgs is the words of one review verb, read.
type mergeReviewArgs struct {
	Words       []string // the words that belong to no flag
	Gate, Out   string
	Story       string // the story file, a leading "./" dropped
	Transcript  string
	Findings    string // the count as it was written
	HasFindings bool
	Base        string // --range: the base as given; under Lead the seat's own, "" or "-" for none
	Frozen      string // the range's end, or the go-signal sha
	Lead        bool   // --lead-range was given
}

// mergeReviewArgsParse reads the words. flags is what the verb takes; ok is false for any other flag, a flag with
// a word missing, and a second range.
func mergeReviewArgsParse(args []string, flags string) (a mergeReviewArgs, ok bool) {
	taken := map[string]bool{}
	for _, f := range strings.Split(flags, " ") {
		taken[f] = true
	}
	ranged := false
	for len(args) > 0 {
		word := args[0]
		if word == "-h" || strings.HasPrefix(word, "--") {
			if !taken[word] {
				return a, false
			}
		} else {
			a.Words = append(a.Words, word)
			args = args[1:]
			continue
		}
		need := 1
		if word == "--range" || word == "--lead-range" {
			need = 2
		}
		if len(args) <= need {
			return a, false
		}
		v, last := args[1], args[need]
		args = args[need+1:]
		switch word {
		case "--gate":
			a.Gate = v
		case "--out":
			a.Out = v
		case "--findings":
			a.Findings, a.HasFindings = v, true
		case "--story":
			a.Story = strings.TrimPrefix(v, "./")
		case "--transcript-dir":
			a.Transcript = v
		case "--range", "--lead-range":
			if ranged {
				return a, false
			}
			ranged, a.Base, a.Frozen, a.Lead = true, v, last, word == "--lead-range"
		}
		// The gate, the review file and the count are judged by name later; a lead range may carry no seat base.
		if last == "" && word != "--gate" && word != "--out" && word != "--findings" || v == "" && word == "--range" {
			return a, false
		}
	}
	return a, true
}

// mergeReviewArgsReview reads the merge's words; ok is false when they are not its usage.
func mergeReviewArgsReview(args []string) (a mergeReviewArgs, dir string, ok bool) {
	a, ok = mergeReviewArgsParse(args, "--gate --out --story --transcript-dir")
	if !ok || len(a.Words) != 1 || a.Words[0] == "" || a.Gate == "" || a.Out == "" {
		return a, "", false
	}
	return a, a.Words[0], true
}

// mergeReviewArgsShard reads the shard check's words; ok is false when they are not its usage.
func mergeReviewArgsShard(args []string) (a mergeReviewArgs, dir, file string, ok bool) {
	a, ok = mergeReviewArgsParse(args, "--gate --findings")
	if !ok || len(a.Words) != 2 || a.Words[0] == "" || a.Words[1] == "" || a.Gate == "" {
		return a, "", "", false
	}
	return a, a.Words[0], a.Words[1], true
}

// mergeReviewArgsOneFile reads the serial check's words; ok is false when they are not its usage.
func mergeReviewArgsOneFile(args []string) (a mergeReviewArgs, file string, ok bool) {
	a, ok = mergeReviewArgsParse(args, "--gate --story --range --lead-range --transcript-dir")
	if !ok || len(a.Words) != 1 || a.Words[0] == "" || a.Gate == "" {
		return a, "", false
	}
	return a, a.Words[0], true
}

// mergeReviewArgsCount is the count a caller gives in the marker's place; -1 when it gave none.
func mergeReviewArgsCount(a mergeReviewArgs) (int, *mergeReviewRefusal) {
	if !a.HasFindings {
		return -1, nil
	}
	n, err := strconv.Atoi(a.Findings)
	if err != nil || !mergeReviewDigits(a.Findings) || len(a.Findings) > 9 {
		return 0, mergeReviewRefuse("lead", "--findings '"+a.Findings+"' is not a non-negative integer")
	}
	return n, nil
}

// mergeReviewArgsGate refuses a gate there is none of, and the qa gate's own flags under the other gate.
func mergeReviewArgsGate(a mergeReviewArgs, owner, usage string) *mergeReviewRefusal {
	if a.Lead && a.Gate != "qa" {
		return mergeReviewRefuse(owner, "--lead-range is read only under --gate qa; usage: "+usage)
	}
	if _, ok := mergeReviewGateOf(a.Gate); !ok {
		return mergeReviewNoGate(a.Gate, owner)
	}
	if a.Gate != "qa" && a.Story+a.Base != "" {
		return mergeReviewRefuse(owner, "--story and --range are read only under --gate qa; usage: "+usage)
	}
	return nil
}
