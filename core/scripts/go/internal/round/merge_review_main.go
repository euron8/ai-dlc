package round

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/shard"
)

func init() {
	base.Register(base.Verb{Name: MergeReviewVerb, Usage: mergeReviewArgsMerge, Run: MergeReview})
}

// mergeReviewMainWorld is the World with the repository variables a git hook exports dropped from every command: each
// git asked here is asked about the directory it is started in.
func mergeReviewMainWorld(w base.World) base.World {
	run := w.Run
	w.Run = func(c base.Cmd) base.Out {
		c.Unset = append(slices.Clone(c.Unset), mergeGitUnset...)
		return run(c)
	}
	return w
}

// mergeReviewMainPath is a path rule's refusal as the review merge prints it.
func mergeReviewMainPath(owner string, err error) *mergeReviewRefusal {
	return &mergeReviewRefusal{Reason: err.Error(), Owner: owner, Exit: mergePathExit(err)}
}

// mergeReviewMainSet is one shard directory and what its manifest and its partition say.
type mergeReviewMainSet struct {
	unread     error // why a shard beside the one checked could not be read
	w          base.World
	say        *mergeReviewShardSay
	lifts      mergeReviewLifts
	given, dir string         // the directory as given, and its physical path
	lead       mergeLeadPlace // where dir's lead records lie, once asked
	man        mergeReviewSetManifest
	names      mergeReviewSetNames
	ordinals   []string
	lines      []string // the part map
	table      []string // the group table's cross keys
	rows       map[string]string
}

// place finds the shard directory.
func (s *mergeReviewMainSet) place(given, gate string) *mergeReviewRefusal {
	s.given = strings.TrimSuffix(given, "/")
	missing := mergeReviewSetLead("shard directory %s does not exist", s.given)
	if s.given == "" {
		return missing
	}
	dir, err := mergePathDir(s.w, s.given)
	if mergePathExitOf(err) != 1 {
		return mergeReviewCannot("lead", "shard directory "+s.given+" cannot be read: "+err.Error())
	}
	if err != nil {
		return missing
	}
	s.dir = dir
	if gate == "qa" {
		if err := mergePathOneSprint(s.w, mergePathUp(mergePathSpelled(s.w.Cwd, s.given), 2)); err != nil {
			return mergeReviewMainPath("lead", err)
		}
	}
	return nil
}

// load reads the gate's rules, the manifest and the directory's name.
func (s *mergeReviewMainSet) load(gate string) (bad *mergeReviewRefusal) {
	if s.lifts, bad = mergeReviewLoad(s.w, gate, "lead"); bad != nil {
		return bad
	}
	if s.lifts.Legacy != "" {
		s.say.Line(s.lifts.Legacy)
	}
	path := record.PartDiffManifestPath(s.dir)
	is, err := mergeAdvPlaceIsFile(s.w, path)
	if err != nil {
		return mergeReviewCannot("lead", path+" cannot be read")
	}
	if !is {
		return mergeReviewSetNoManifest(path)
	}
	data, err := s.w.FS.ReadFile(path)
	if err != nil {
		return mergeReviewCannot("lead", path+" cannot be read")
	}
	if s.man, bad = mergeReviewSetManifestRead(data, path); bad != nil {
		return bad
	}
	s.names, bad = mergeReviewSetDirName(mergePathBase(s.dir), s.lifts.Gate, s.man.Sha)
	return bad
}

// remap makes the part map again from the manifest's inputs and reads the cross groups.
func (s *mergeReviewMainSet) remap() *mergeReviewRefusal {
	if bad := mergeReviewSetNarrowMany(s.man); bad != nil {
		return bad
	}
	o := shard.PartDiffOptions{Worktree: s.man.Worktree, Base: s.man.Base, Sha: s.man.Sha,
		MinFiles: s.man.MinFiles, MinFilesSet: true, MaxParts: s.man.MaxParts}
	if s.man.Narrowed == 1 {
		out := mergeGitPlain(s.w, s.dir, "rev-parse", "--show-toplevel")
		top := strings.TrimRight(string(out.Stdout), "\n")
		if out.Err != nil || out.Exit != 0 && convEraHasGit(s.w, s.dir) {
			return mergeReviewCannot("lead", mergeGitFailed(s.dir, out).Error())
		}
		if out.Exit != 0 {
			return mergeReviewSetLead("%s is narrowed from %s, but %s is not inside a git work tree to resolve it in", s.man.Path, s.man.Narrow, s.dir)
		}
		_, is, err := mergeAdvPlaceFile(s.w, top+"/"+s.man.Narrow)
		if err != nil {
			return mergeReviewCannot("lead", top+"/"+s.man.Narrow+" cannot be read: "+err.Error())
		}
		if !is {
			return mergeReviewSetLead("%s is narrowed from %s, which is not a file under %s", s.man.Path, s.man.Narrow, top)
		}
		o.NarrowFrom = top + "/" + s.man.Narrow
	}
	var bad *mergeReviewRefusal
	if s.ordinals, s.lines, bad = mergeReviewSetMap(shard.PartDiffMap(s.w, o), s.man); bad != nil {
		return bad
	}
	groups, err := shard.PartCrossGroups(len(s.lines))
	if err != nil || len(groups) == 0 {
		return mergeReviewSetLead("%s printed no group", mergeCommand(shard.PartCrossGroupsVerb, strconv.Itoa(len(s.lines))))
	}
	s.table, s.rows = mergeReviewSetGroups(groups)
	return nil
}

func (s *mergeReviewMainSet) at() mergeReviewFrozen {
	return mergeReviewFrozen{Worktree: s.man.Worktree, Base: s.man.Base, Sha: s.man.Sha}
}

// run is the shard checker of this set, for the shape the set delivered.
func (s *mergeReviewMainSet) run(cross mergeReviewCross) *mergeReviewShardRun {
	k := len(s.lines)
	return &mergeReviewShardRun{w: s.w, say: s.say, marked: true, sealed: true, rules: mergeReviewShardRules{
		Lifts: s.lifts, At: s.at(), Ord: mergeReviewOrdinals{Parts: k, Width: len(strconv.Itoa(k))}, Cross: cross}}
}

// out finds where the merged review file goes: outside the shard directory, in a directory that is there.
func (s *mergeReviewMainSet) out(given string) (string, *mergeReviewRefusal) {
	if strings.HasSuffix(given, "/") {
		return "", mergeReviewSetLead("--out %s names a directory", given)
	}
	parent := mergePathDirname(given)
	dir, err := mergePathDir(s.w, parent)
	if mergePathExitOf(err) != 1 {
		return "", mergeReviewCannot("lead", fmt.Sprintf("the directory of --out (%s) cannot be read: %v", parent, err))
	}
	if err != nil {
		return "", mergeReviewSetLead("the directory of --out (%s) does not exist", parent)
	}
	out := dir + "/" + mergePathBase(given)
	inside, err := mergePathInside(s.w, dir, s.dir)
	if err != nil {
		return "", mergeReviewCannot("lead", err.Error())
	}
	if inside || strings.HasPrefix(out, s.dir+"/") {
		return "", mergeReviewSetLead("--out %s is inside the shard directory", out)
	}
	return out, nil
}

// partition reads the lead's record of a QA partition and holds the manifest to it.
func (s *mergeReviewMainSet) partition() (p mergeReviewSetPartition, runEra string, bad *mergeReviewRefusal) {
	const what = "the qa merge: the shard directory"
	var err error
	s.lead, err = mergePathLeadCheckout(s.w, s.dir, what)
	if err != nil {
		return p, "", mergeReviewMainPath("lead", err)
	}
	sprint, err := mergePathShardSlot(s.w, s.given, what)
	if err != nil {
		return p, "", mergeReviewMainPath("lead", err)
	}
	values := make([]string, 4)
	if name, ok := record.MergeLeadName(sprint, s.names.Index); ok {
		path, err := s.lead.path(s.w, name)
		if err != nil {
			return p, "", mergeReviewCannot("lead", "the lead record "+name+" cannot be found: "+err.Error())
		}
		for i, key := range []string{"partition-base.", "partition-sha.", "qa-era.", "run-era."} {
			if values[i], _, err = record.MergeLeadGet(s.w, path, key+s.names.Dir); err != nil {
				return p, "", mergeReviewCannot("lead", "the lead record cannot be read: "+err.Error())
			}
		}
	}
	p = mergeReviewSetPartitionOf("s"+sprint+"-"+s.names.Index, values[0], values[1], values[2])
	if p.Era == "" {
		s.say.Line(mergeReviewSetUnrecorded(p, s.names, s.man))
		return p, "", nil
	}
	return p, values[3], mergeReviewSetRecorded(p, s.man)
}

// files reads the shards the directory holds. A name that opens with a dot is no shard, and neither is a link that
// leads nowhere.
func (s *mergeReviewMainSet) files() (files []mergeReviewSetFile, bad *mergeReviewRefusal) {
	names, err := s.w.FS.ReadDir(s.dir)
	if err != nil {
		return nil, mergeReviewCannot("lead", "shard directory "+s.dir+" cannot be read")
	}
	ord := mergeReviewOrdinals{Parts: len(s.lines), Width: len(strconv.Itoa(len(s.lines)))}
	for _, name := range names {
		if strings.HasPrefix(name, ".") {
			continue
		}
		path := s.dir + "/" + name
		st, there, err := mergeStat(s.w, path)
		if err != nil {
			return nil, mergeReviewCannot("lead", path+" cannot be read: "+err.Error())
		}
		if !there {
			continue
		}
		if !st.IsRegular {
			return nil, mergeReviewSetIrregular(path, s.table)
		}
		key, why := mergeReviewKeyOf(name, ord)
		if why != mergeReviewKeyOK {
			return nil, mergeReviewKeyRefusal(why, path, ord)
		}
		files = append(files, mergeReviewSetFile{Key: key, Path: path})
	}
	return files, nil
}

// MergeReview merges a directory of review shards into one review file, whose verdict is the worst shard verdict.
//
// Exit 0: the file was written, or it was there with the same bytes. Exit 1: a refusal that names the shard whose
// file must change, or the lead. Exit 2: something the merge reads could not be read, with
// --transcript-dir a plan of the sprint among them. A refusal writes nothing.
func MergeReview(w base.World, args []string) base.Result {
	a, dir, ok := mergeReviewArgsReview(args)
	if !ok {
		return base.Usage(w, MergeReviewVerb)
	}
	w = mergeReviewMainWorld(w)
	say := &mergeReviewShardSay{w: w}
	if bad := mergeReviewArgsGate(a, "lead", MergeReviewVerb+" "+mergeReviewArgsMerge); bad != nil {
		return say.Refused(bad)
	}
	s := &mergeReviewMainSet{w: w, say: say}
	if bad := s.place(dir, a.Gate); bad != nil {
		return say.Refused(bad)
	}
	out, bad := s.out(a.Out)
	if bad != nil {
		return say.Refused(bad)
	}
	if bad := s.load(a.Gate); bad != nil {
		return say.Refused(bad)
	}
	if bad := mergeReviewSetOutName(mergePathBase(out), s.names, s.lifts.Gate); bad != nil {
		return say.Refused(bad)
	}
	var recorded mergeReviewSetPartition
	runEra := ""
	if a.Gate == "qa" {
		if recorded, runEra, bad = s.partition(); bad != nil {
			return say.Refused(bad)
		}
	}
	if bad := s.remap(); bad != nil {
		return say.Refused(bad)
	}
	files, bad := s.files()
	if bad != nil {
		return say.Refused(bad)
	}
	cross, bad := mergeReviewSetShape(files, s.dir, s.ordinals, s.table)
	if bad != nil {
		return say.Refused(bad)
	}
	byKey := map[string]mergeReviewShardFile{}
	var staged []mergeReviewShardFile
	for _, f := range files {
		data, err := w.FS.ReadFile(f.Path)
		if err != nil {
			return say.Refused(mergeReviewShardUnread(f.Key, f.Path))
		}
		byKey[f.Key] = mergeReviewShardFile{Key: f.Key, Path: f.Path, Data: data}
		staged = append(staged, byKey[f.Key])
	}
	if bad := mergeReviewSetUnfinished(staged, s.dir); bad != nil {
		return say.Refused(bad)
	}

	run := s.run(cross)
	run.owned = func(key string) ([]byte, bool) { f, there := byKey[key]; return f.Data, there }
	o := mergeReviewOut{Gate: s.lifts.Gate, Index: s.names.Index, At: s.at(), Cross: cross, Rows: s.rows, Map: s.lines}
	for _, key := range append(slices.Clone(s.ordinals), cross.Keys...) {
		f := byKey[key]
		if bad := run.Check(f, mergeReviewSetCount(f.Data)); bad != nil {
			return say.Refused(bad)
		}
		o.Shards = append(o.Shards, f)
	}
	if say.refs.Count() > 0 {
		return say.Result()
	}
	if bad := mergeReviewSetHandOvers(run.tally, cross.First); bad != nil {
		return say.Refused(bad)
	}
	o.Tally, o.Verdict = run.tally, mergeReviewSetVerdict(run.tally, s.lifts.Gate)
	if a.Gate == "qa" {
		if bad := s.validated(byKey[cross.First], o, recorded, runEra, a.Story); bad != nil {
			return say.Refused(bad)
		}
	}
	text := mergeReviewOutText(o)
	if bad := mergeReviewOutCheck(text, o, s.lifts); bad != nil {
		return say.Refused(bad)
	}
	values := map[string]string{"result": "merged", "record": out, "verdict": o.Verdict, "parts": strconv.Itoa(len(o.Map)),
		"findings": strconv.Itoa(o.Tally.Findings), "sha": s.man.Sha, "persist": "none", "gate3": "none"}
	if a.Transcript != "" {
		if bad := mergeGate3Ready(w, out); bad != nil {
			return say.Refused(bad)
		}
	}
	have, there, err := mergeReviewOutHeld(w, out)
	if err != nil {
		return say.Refused(mergeReviewCannot("lead", out+" cannot be read: "+err.Error()))
	}
	if there {
		if string(have) != string(text) {
			return say.Refused(mergeReviewOutExists(out))
		}
		values["result"] = "unchanged"
		say.Line(mergeReviewOutUnchanged(out, o))
		if a.Transcript != "" {
			values["persist"], values["gate3"] = mergeGate3PersistStart(w, out, a.Transcript)
		}
		return base.Result{Values: values}
	}
	if err := w.FS.WriteFile(out, text, 0o644); err != nil {
		return say.Refused(mergeReviewOutUnwritten(out))
	}
	say.Line(mergeReviewOutMerged(out, o))
	if a.Transcript != "" {
		values["persist"], values["gate3"] = mergeGate3PersistStart(w, out, a.Transcript)
	} else {
		mergeGate3NextLines(w, out)
	}
	return base.Result{Values: values}
}

// validated holds a QA set to its FAIL rows and to its canonical run, both read from the shard that runs the suite.
func (s *mergeReviewMainSet) validated(first mergeReviewShardFile, o mergeReviewOut, p mergeReviewSetPartition, runEra, story string) *mergeReviewRefusal {
	var all [][]byte
	for _, f := range o.Shards {
		all = append(all, f.Data)
	}
	if bad := mergeReviewFailGate(first.Data, first.Path, first.Key, o.Verdict, s.lifts.Critical, s.lifts.Important, all); bad != nil {
		return bad
	}
	role, err := mergeEraQAAt(s.w, s.man.Worktree, s.man.Sha, mergeEraQA)
	if err != nil {
		return mergeReviewCannot("lead", err.Error())
	}
	if mergeReviewCanonAcquits(role, p.Era) {
		s.say.Line(mergeReviewCanonLegacy(role.At))
		return nil
	}
	runAt := "the partition record " + p.Name + " (run-era." + s.names.Dir + ")"
	if p.Era == "" || runEra == "" {
		era, err := mergeEraAt(s.w, s.man.Worktree, s.man.Base, mergeEraRunSentinels...)
		if err != nil {
			return mergeReviewCannot("lead", err.Error())
		}
		runEra, runAt = mergeReviewCanonRunEra(era, s.man.Worktree, s.man.Base)
	}
	sprint := ""
	if parent := mergePathUp(s.dir, 1); mergePathBase(parent) == "shards" {
		sprint, _ = mergeReviewSprintOf(mergePathUp(parent, 1))
	}
	conv, path, err := mergeReviewCanonConventions(s.w, s.man.Worktree)
	if err != nil {
		return mergeReviewCannot("lead", err.Error())
	}
	return mergeReviewCanonGate(s.w, s.say, mergeReviewCanonAsk{
		File: first.Path, Owner: first.Key, Data: first.Data, Verdict: o.Verdict, Suffix: s.lifts.Gate.Suffix,
		Repo: s.man.Worktree, Base: s.man.Base, Frozen: s.man.Sha,
		Conv: conv, ConvPath: path, Index: s.names.Index, Sprint: sprint, LeadBase: p.Era != "", Story: story,
		Note: mergeReviewCanonHeldNote(role, s.man),
		Run: mergeReviewBindRun{Era: runEra, At: runAt, Repo: s.dir, Lead: s.lead, Name: p.Name, Key: mergeRecordRunKey(s.names.Dir),
			Sha: s.man.Sha, Worktree: s.man.Worktree, Arg: s.given},
	})
}

// mergeReviewOutHeld is what stands where the review file goes: there is false when nothing does. A link that leads
// nowhere and a directory are there and have no text.
func mergeReviewOutHeld(w base.World, out string) (have []byte, there bool, err error) {
	if _, err := w.FS.Lstat(out); errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	} else if err != nil {
		return nil, false, err
	}
	st, err := w.FS.Stat(out)
	if mergePathGone(err) || err == nil && st.IsDir {
		return nil, true, nil
	}
	if err == nil {
		have, err = w.FS.ReadFile(out)
	}
	return have, true, err
}
