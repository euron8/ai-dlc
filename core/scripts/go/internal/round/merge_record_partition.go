package round

import (
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/shard"
)

func init() {
	base.Register(base.Verb{Name: MergeRecordPartitionVerb, Usage: "<qa shard-dir>", Run: MergeRecordPartition})
}

// mergeRecordShardDir is a QA shard directory as the record verbs read it.
type mergeRecordShardDir struct {
	at, name string         // its physical path, and that path's last name
	lead     mergeLeadPlace // where its records lie
	sprint   string
	manifest record.PartDiffManifestText
	file     string // the manifest's path
}

// mergeRecordOpen enters a shard directory and reads its manifest. It refuses a directory another checkout's
// records are kept for, one reached through a link, and one with no manifest.
func mergeRecordOpen(w base.World, arg, verb, noManifest string) (d mergeRecordShardDir, err error) {
	given := strings.TrimSuffix(arg, "/")
	if d.at, err = mergePathDir(w, given); err != nil {
		return d, mergePathRefuse(mergePathExitOf(err), "shard directory %s is not enterable", arg)
	}
	what := verb + ": the shard directory"
	if d.lead, err = mergePathLeadCheckout(w, d.at, what); err != nil {
		return d, err
	}
	if d.sprint, err = mergePathShardSlot(w, given, what); err != nil {
		return d, err
	}
	d.name, d.file = mergePathBase(d.at), record.PartDiffManifestPath(d.at)
	is, err := mergeAdvPlaceIsFile(w, d.file)
	if err != nil {
		return d, mergePathRefuse(2, "%s cannot be read (%v)", d.file, err)
	}
	if !is {
		return d, mergePathRefuse(1, "no manifest at %s; %s", d.file, noManifest)
	}
	if d.manifest, err = record.PartDiffManifestRead(w, d.at); err != nil {
		return d, mergePathRefuse(2, "%s cannot be read (%v)", d.file, err)
	}
	return d, nil
}

// fields are the manifest's values for the keys, each of which it must carry once.
func (d mergeRecordShardDir) fields(keys ...string) ([]string, error) {
	var out []string
	for _, k := range keys {
		v, n := d.manifest.Field(k)
		if n != 1 || k == "worktree" && v == "" {
			return nil, mergePathRefuse(1, "%s carries no single '%s' line", d.file, k)
		}
		out = append(out, v)
	}
	return out, nil
}

// index is the story index the directory's name carries for the manifest's sha.
func (d mergeRecordShardDir) index(sha string) (string, error) {
	idx, ok := mergeRecordShardIndex(d.name, sha)
	if !ok {
		return "", mergePathRefuse(1, "shard directory %s is not <idx>-qa-validation-<sha12>[-p<M>] for the manifest's sha %s", d.name, sha)
	}
	return idx, nil
}

// MergeRecordPartition writes what a gate-2 partition was made from into the story's lead record, under keys that
// carry the shard directory's name: the manifest's base and sha, and whether the QA role file at the base
// prescribes the canonical-run lines and the run record. No role file counts as prescribing them; one that is there
// and cannot be read is a refusal.
// The lead runs it right after the partition and before any QA is dispatched.
func MergeRecordPartition(w base.World, args []string) base.Result {
	if len(args) != 1 || args[0] == "" {
		return base.Usage(w, MergeRecordPartitionVerb)
	}
	if s, broken := mergeRecordBreak(args...); broken {
		return mergeRecordRefuseBreak(w, MergeRecordPartitionVerb, s)
	}
	given := strings.TrimSuffix(args[0], "/")
	is, err := mergeAdvPlaceIsDir(w, given)
	if err != nil {
		return mergeRecordRefuse(w, 2, "shard directory %s cannot be read: %v", given, err)
	}
	if !is {
		return mergeRecordRefuse(w, 1, "shard directory %s does not exist; run %s first", given,
			mergeCommand(shard.PartDiffMapVerb, "...", "--shard-dir", "<it>"))
	}
	d, err := mergeRecordOpen(w, args[0], MergeRecordPartitionVerb, MergeRecordPartitionVerb+" runs right after the partition writes it")
	if err != nil {
		return mergeRecordRefuseErr(w, err)
	}
	f, err := d.fields("worktree", "base", "sha")
	if err != nil {
		return mergeRecordRefuseErr(w, err)
	}
	worktree, from, sha := f[0], f[1], f[2]
	for _, x := range []string{from, sha} {
		if !mergeRecordHex(x) {
			return mergeRecordRefuse(w, 1, "%s names '%s', not a full hex object name", d.file, x)
		}
		there, err := mergeGitCommit(w, worktree, x)
		if err != nil {
			return mergeRecordRefuse(w, 2, "the manifest's worktree %s cannot be asked: %v", worktree, err)
		}
		if there == "" {
			return mergeRecordRefuse(w, 1, "%s is not a commit in the manifest's worktree %s", x, worktree)
		}
	}
	idx, err := d.index(sha)
	if err != nil {
		return mergeRecordRefuseErr(w, err)
	}
	name, ok := record.MergeLeadName(d.sprint, idx)
	if !ok {
		return mergeRecordRefuse(w, 1, "shard directory %s names no story index", d.name)
	}
	eras, err := mergeErasAt(w, worktree, from, []string{mergeEraCanonSentinel}, mergeEraRunSentinels)
	if err != nil {
		return mergeRecordRefuse(w, 2, "the QA role file at %s in %s cannot be read: %v; nothing was recorded", from, worktree, err)
	}
	for i := range eras {
		if eras[i] == mergeEraNone { // no role file holds the review
			eras[i] = mergeEraHeld
		}
	}
	qa, run := eras[0], eras[1]
	path, err := d.lead.path(w, name)
	if err == nil {
		err = record.MergeLeadPutMany(w, path, []record.MergeLeadLine{
			{Key: "partition-base." + d.name, Value: from},
			{Key: "partition-sha." + d.name, Value: sha},
			{Key: "qa-era." + d.name, Value: qa},
			{Key: "run-era." + d.name, Value: run},
		})
	}
	if err != nil {
		return mergeRecordRefuse(w, 2, "cannot write the partition record %s under the git common dir of %s: %v", name, d.at, err)
	}
	mergeSay(w.Stdout, "RECORDED: %s partition-base=%s partition-sha=%s qa-era=%s run-era=%s", path, from, sha, qa, run)
	return base.Result{Values: map[string]string{"record": path, "base": from, "sha": sha, "qa-era": qa, "run-era": run}}
}
