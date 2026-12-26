package round

import (
	"strings"

	"ai-dlc/internal/base"
)

func init() {
	base.Register(base.Verb{Name: MergeCheckKeysVerb, Usage: "<pass-file>", Run: MergeCheckKeys})
}

// MergeCheckKeys holds a pass file its adversary wrote itself, which no merge has checked, to the rules on
// finding headings and finding ids. A merged pass, and one whose series opened before these rules, are not
// judged and say so. Values["keys"] is ok, skip-merged or skip-pre-era; a refusal is Exit 1.
func MergeCheckKeys(w base.World, args []string) base.Result {
	if len(args) != 1 {
		return base.Usage(w, MergeCheckKeysVerb)
	}
	file := args[0]
	data, ok, err := mergeAdvPlaceRead(w, file)
	if !ok || err != nil {
		return mergeNo(w, "%s", mergeAdvHdrUnreadable(file))
	}
	done := func(keys, line string) base.Result {
		mergeSay(w.Stdout, "%s", line)
		return base.Result{Values: map[string]string{"keys": keys}}
	}
	if mergeAdvKeysIsMerged(data) {
		return done("skip-merged", "KEYS-SKIP: "+file+" is a merged pass (the merge checked each shard)")
	}
	held, err := mergeAdvKeysEra(w, file, data)
	if err != nil {
		return mergeNo(w, "the era of the series of %s could not be read: %v", file, err)
	}
	if !held {
		return done("skip-pre-era", "KEYS-SKIP: "+file+" pre-era (its series carries no era token)")
	}
	p := mergeAdvHdrParse(data, "stories", "")
	refusal := mergeAdvKeysReserved(p, file)
	if refusal == "" {
		refusal = mergeAdvKeysIDs(p, file, MergeAdvAxisConvergence)
	}
	if refusal != "" {
		mergeSay(w.Stdout, "REFUSED: %s", refusal)
		return base.Result{Exit: 1, Values: map[string]string{"refused": refusal}}
	}
	return done("ok", "KEYS-OK: "+file)
}

// mergeAdvKeysEra says whether the pass is held to these rules: its series opened under them, or, for a file
// that has no series or whose series has nothing of a first pass, the file itself carries the token.
func mergeAdvKeysEra(w base.World, file string, data []byte) (bool, error) {
	at, _, err := mergeAdvPlaceFile(w, file)
	if err != nil {
		return false, err
	}
	i := strings.LastIndex(at, "/")
	dir, name := at[:i], at[i+1:]
	stem, pass := mergeAdvKeysSeries(name)
	if stem != "" {
		if _, open, err := base.EraOpenRead(w, dir, stem, pass); open || err != nil {
			return open, err
		}
		sharded, err := mergeAdvPlaceIsDir(w, dir+"/shards/"+stem+"-p1")
		if err != nil {
			return false, err
		}
		alone, err := mergeAdvPlaceIsFile(w, dir+"/"+stem+"-adversarial-p1.md")
		if err != nil || sharded || alone {
			return false, err
		}
	}
	return mergeAdvKeysCarries(data, base.EraToken), nil
}

// mergeAdvKeysSha is the sha256 of a file's bytes; ok is false when none is there, and err is set when it could
// not be read.
func mergeAdvKeysSha(w base.World, file string) (sha string, ok bool, err error) {
	data, ok, err := mergeAdvPlaceRead(w, file)
	if !ok || err != nil {
		return "", false, err
	}
	return mergeAdvKeysShaOf(data), true, nil
}
