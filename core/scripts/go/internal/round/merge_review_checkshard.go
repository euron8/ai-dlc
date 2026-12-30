package round

import (
	"fmt"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

func init() {
	base.Register(base.Verb{Name: MergeCheckShardVerb, Usage: mergeReviewArgsCheck, Run: MergeCheckShard})
}

// MergeCheckShard holds one review shard to every rule the merge holds it to, before the merge. The rules a whole set
// is held to stay the merge's.
func MergeCheckShard(w base.World, args []string) base.Result {
	a, dir, file, ok := mergeReviewArgsShard(args)
	if !ok {
		return base.Usage(w, MergeCheckShardVerb)
	}
	say := &mergeReviewShardSay{w: w}
	n, bad := mergeReviewArgsCount(a)
	if bad != nil {
		return say.Refused(bad)
	}
	return mergeReviewShardOne(w, dir, a.Gate, file, nil, n)
}

// MergeReviewCheckShard is the merge's own check of one shard on the bytes a caller gives. dir is the shard directory
// and path the shard's file: its base name is its key. The path may lie outside the directory, for a copy taken
// before the shard was written; the content seal is then the caller's to ask. findings is the count the caller is
// about to write into the completion marker, and stands in the marker's place; a negative one is none, and the
// marker the bytes end in is judged.
//
// Exit 0: the line `SHARD-OK: <path> findings=<n>`, Values["findings"]. Exit 1: a refusal, Values["owners"].
// Exit 2: something the check reads could not be read.
func MergeReviewCheckShard(w base.World, dir, gate, path string, data []byte, findings int) base.Result {
	if data == nil {
		data = []byte{}
	}
	return mergeReviewShardOne(w, dir, gate, path, data, findings)
}

// mergeReviewShardOne checks one target. data nil reads the target.
func mergeReviewShardOne(w base.World, dir, gate, file string, data []byte, findings int) base.Result {
	w = mergeReviewMainWorld(w)
	say := &mergeReviewShardSay{w: w}
	if _, ok := mergeReviewGateOf(gate); !ok {
		return say.Refused(mergeReviewNoGate(gate, "lead"))
	}
	s := &mergeReviewMainSet{w: w, say: say}
	if bad := s.place(dir, gate); bad != nil {
		return say.Refused(bad)
	}
	parent, err := mergePathDir(w, mergePathDirname(file))
	if mergePathExitOf(err) != 1 {
		return say.Refused(mergeReviewCannot("lead", fmt.Sprintf("the directory of --check-shard %s cannot be read: %v", file, err)))
	}
	if err != nil {
		return say.Refused(mergeReviewSetLead("the directory of --check-shard %s is not enterable", file))
	}
	target := parent + "/" + mergePathBase(file)
	if bad := s.load(gate); bad != nil {
		return say.Refused(bad)
	}
	if bad := s.remap(); bad != nil {
		return say.Refused(bad)
	}
	cross := mergeReviewCrossShape(false, s.table)
	run := s.run(cross)
	key, why := mergeReviewKeyOf(mergePathBase(file), run.rules.Ord)
	if why != mergeReviewKeyOK {
		return say.Refused(mergeReviewKeyRefusal(why, target, run.rules.Ord))
	}
	if key == "cross" { // one cross shard, whatever the group table says
		run.rules.Cross = mergeReviewCrossShape(true, s.table)
	}
	if data == nil {
		is, err := mergeAdvPlaceIsFile(w, target)
		if err != nil {
			return say.Refused(mergeReviewShardUnread(key, target))
		}
		if !is || strings.HasSuffix(file, "/") {
			return say.Refused(mergeReviewShardAbsent(key, target))
		}
		if data, err = w.FS.ReadFile(target); err != nil {
			return say.Refused(mergeReviewShardUnread(key, target))
		}
	}
	count := mergeReviewSetCount(data)
	run.owned = s.sibling
	run.sealed = parent == s.dir || mergePathLeadsTo(w, parent, s.dir)
	if findings >= 0 {
		count, run.marked, run.sealed = strconv.Itoa(findings), false, false
	}
	bad := run.Check(mergeReviewShardFile{Key: key, Path: target, Data: data}, count)
	if s.unread != nil {
		return say.Refused(mergeReviewCannot("lead", "a shard beside "+target+" cannot be read: "+s.unread.Error()))
	}
	if bad != nil || say.refs.Count() > 0 {
		return say.Refused(bad)
	}
	say.Line(mergeReviewShardOK(target, run.tally.Findings))
	return base.Result{Values: map[string]string{"result": "ok", "record": target, "verdict": run.tally.Worst,
		"findings": strconv.Itoa(run.tally.Findings), "sha": s.man.Sha}}
}

// sibling is the cross shard of a key beside the target, once it is finished and sealed: one still being written is
// not compared with yet. One that cannot be read is kept in unread, which refuses the check.
func (s *mergeReviewMainSet) sibling(key string) ([]byte, bool) {
	names, err := s.w.FS.ReadDir(s.dir)
	if err != nil {
		s.unread = err
		return nil, false
	}
	ord := mergeReviewOrdinals{Parts: len(s.lines), Width: 1}
	for _, name := range names {
		if !strings.HasPrefix(name, "cross") {
			continue
		}
		path := s.dir + "/" + name
		if k, why := mergeReviewKeyOf(name, ord); why != mergeReviewKeyOK || k != key {
			continue
		}
		is, err := mergeAdvPlaceIsFile(s.w, path)
		if err == nil && !is {
			continue
		}
		var data []byte
		if err == nil {
			data, err = s.w.FS.ReadFile(path)
		}
		if err != nil {
			s.unread = err
		}
		_, marked := record.MergeMarkerLast(data)
		return data, err == nil && marked && mergeReviewSealOf(data) == mergeReviewSealed
	}
	return nil, false
}
