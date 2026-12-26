package round

import (
	"bytes"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"ai-dlc/internal/record"
	"ai-dlc/internal/shard"
)

// What a set of review shards is a set of: the manifest, the directory's and the review file's names, the part map
// and the shards delivered.

func mergeReviewSetLead(format string, a ...any) *mergeReviewRefusal {
	return mergeReviewRefuse("lead", fmt.Sprintf(format, a...))
}

// mergeReviewSetManifest is the manifest of a shard directory as the merge reads it.
type mergeReviewSetManifest struct {
	Path                string
	Worktree, Base, Sha string
	MinFiles, MaxParts  string
	Parts               []string // the map lines, byte for byte
	Narrow              string   // the prior review file, under the shard directory's own worktree
	Narrowed            int      // how many lines name one
}

// mergeReviewSetField is the value of the first line of a key and how many lines carry the key. A line that holds
// the key and no tab has the key as its value.
func mergeReviewSetField(lines []string, key string) (value string, n int) {
	for _, l := range lines {
		k, v, tab := strings.Cut(l, "\t")
		if k != key {
			continue
		}
		if n++; n == 1 {
			if value = v; !tab {
				value = l
			}
		}
	}
	return value, n
}

// mergeReviewSetManifestRead reads a manifest and refuses one whose five fields or map are not there once.
func mergeReviewSetManifestRead(data []byte, path string) (m mergeReviewSetManifest, bad *mergeReviewRefusal) {
	m.Path = path
	if bytes.IndexByte(data, 0) >= 0 {
		return m, mergeReviewSetLead("%s holds a zero byte; a manifest is text", path)
	}
	lines := mergeAdvLines(data)
	for _, f := range []struct {
		key string
		to  *string
	}{{"worktree", &m.Worktree}, {"base", &m.Base}, {"sha", &m.Sha}, {"min-files", &m.MinFiles}, {"max-parts", &m.MaxParts}} {
		v, n := mergeReviewSetField(lines, f.key)
		if n != 1 {
			return m, mergeReviewSetLead("%s carries %d '%s' line(s); want exactly 1", path, n, f.key)
		}
		*f.to = v
	}
	if !mergeRecordHex(m.Sha) {
		return m, mergeReviewSetLead("%s sha '%s' is not a full hex object name", path, m.Sha)
	}
	if !record.PartDiffFullSha(m.Sha) {
		return m, mergeReviewSetLead("%s sha '%s' is not a FULL object name (40 or 64)", path, m.Sha)
	}
	some := false
	for _, l := range lines {
		k, v, tab := strings.Cut(l, "\t")
		if k != "part" {
			continue
		}
		if !tab {
			v = l
		}
		m.Parts = append(m.Parts, v)
		some = some || v != ""
	}
	if !some {
		return m, mergeReviewSetLead("%s lists no part", path)
	}
	m.Narrow, m.Narrowed = mergeReviewSetField(lines, "narrow-from")
	return m, nil
}

// mergeReviewSetNoManifest is the refusal of a directory with no manifest.
func mergeReviewSetNoManifest(path string) *mergeReviewRefusal {
	return mergeReviewSetLead("no manifest at %s (%s --shard-dir writes it)", path, mergeCommand(shard.PartDiffMapVerb, "..."))
}

// mergeReviewSetNarrowMany refuses a manifest narrowed from more than one file.
func mergeReviewSetNarrowMany(m mergeReviewSetManifest) *mergeReviewRefusal {
	if m.Narrowed > 1 {
		return mergeReviewSetLead("%s carries %d 'narrow-from' line(s); want at most 1", m.Path, m.Narrowed)
	}
	return nil
}

// mergeReviewSetNames is what a shard directory's name says: the story index and the pass, "" for the first.
type mergeReviewSetNames struct{ Dir, Index, Pass string }

// mergeReviewSetDirName reads a shard directory's name: <idx>-<suffix>-<sha12>, a later pass with -p<M> after it.
func mergeReviewSetDirName(name string, g mergeReviewGate, sha string) (d mergeReviewSetNames, bad *mergeReviewRefusal) {
	d.Dir = name
	tail := "-" + g.Suffix + "-" + mergeReviewShort(sha)
	if idx, ok := strings.CutSuffix(name, tail); ok {
		d.Index = idx
	} else if i := strings.LastIndex(name, tail+"-p"); i >= 0 {
		d.Index, d.Pass = name[:i], name[i+len(tail+"-p"):]
	} else {
		return d, mergeReviewSetLead("shard directory %s is not <idx>-%s-<sha12> for the manifest's sha %s (a later pass appends -p<M>)", name, g.Suffix, sha)
	}
	if d.Index == "" {
		return d, mergeReviewSetLead("shard directory %s names no story index", name)
	}
	if d.Pass != "" && !mergeReviewPassOK(d.Pass) || d.Pass == "" && strings.HasSuffix(name, tail+"-p") {
		return d, mergeReviewSetLead("shard directory %s carries pass marker -p%s; a pass marker is -p<M> with M an integer >= 2 (pass 1 carries none)", name, d.Pass)
	}
	return d, nil
}

// mergeReviewSetOutName holds the review file's name to the shard directory's index and pass.
func mergeReviewSetOutName(name string, d mergeReviewSetNames, g mergeReviewGate) *mergeReviewRefusal {
	stem, pass := d.Index+"-"+g.Suffix, ""
	if name != stem+".md" {
		rest, ok := strings.CutPrefix(name, stem+"-p")
		if pass, ok = mergeReviewSetCut(rest, ok); !ok {
			return mergeReviewSetLead("--out %[1]s is not %[2]s.md or %[2]s-p<M>.md, the --gate %[3]s review file for shard directory %[4]s", name, stem, g.Name, d.Dir)
		}
		if !mergeReviewPassOK(pass) {
			return mergeReviewSetLead("--out %s carries pass marker -p%s; a pass marker is -p<M> with M an integer >= 2 (pass 1 carries none)", name, pass)
		}
	}
	if pass != d.Pass {
		return mergeReviewSetLead("pass marker mismatch: shard directory %s is %s and --out %s is %s; a shard directory is merged only into its own pass's review file",
			d.Dir, mergeReviewPassName(d.Pass), name, mergeReviewPassName(pass))
	}
	return nil
}

func mergeReviewSetCut(rest string, ok bool) (string, bool) {
	if !ok {
		return "", false
	}
	return strings.CutSuffix(rest, ".md")
}

// mergeReviewSetPartition is the lead's record of a QA partition. Era is held or legacy; "" when the record lacks
// any of the three values.
type mergeReviewSetPartition struct {
	Name, Base, Sha, Era string
}

// mergeReviewSetPartitionOf is the record's values, or none of them when one is missing. Any era but legacy holds.
func mergeReviewSetPartitionOf(name, base, sha, era string) mergeReviewSetPartition {
	if base == "" || sha == "" || era == "" {
		return mergeReviewSetPartition{Name: name}
	}
	if era != mergeEraLegacy {
		era = mergeEraHeld
	}
	return mergeReviewSetPartition{Name: name, Base: base, Sha: sha, Era: era}
}

// mergeReviewSetUnrecorded is the line for a partition the lead did not record.
func mergeReviewSetUnrecorded(p mergeReviewSetPartition, d mergeReviewSetNames, m mergeReviewSetManifest) string {
	return fmt.Sprintf("LEGACY-UNRECORDED: story %s (%s) has no partition record for %s (%s, at the gate-2 partition); base, sha and the canonical-run era are read from %s and the frozen tree as before 0.995.0",
		d.Index, p.Name, d.Dir, mergeCommand(MergeRecordPartitionVerb), m.Path)
}

// mergeReviewSetRecorded holds the manifest to the lead's record.
func mergeReviewSetRecorded(p mergeReviewSetPartition, m mergeReviewSetManifest) *mergeReviewRefusal {
	for _, f := range []struct{ word, recorded, ours string }{{"base", p.Base, m.Base}, {"sha", p.Sha, m.Sha}} {
		if f.recorded != f.ours {
			return mergeReviewSetLead("the lead's partition record %[1]s names %[2]s %[3]s, and %[4]s names %[2]s %[5]s: this shard directory is not the partition the lead recorded. Remove it, re-partition (implementation.md Gate-2 dispatch: %[6]s, then %[7]s) and re-dispatch every QA seat of the story",
				p.Name, f.word, f.recorded, m.Path, f.ours, mergeCommand(shard.PartDiffMapVerb), mergeCommand(MergeRecordPartitionVerb))
		}
	}
	return nil
}

// mergeReviewSetMap holds the re-derived part map to the one the manifest records, byte for byte, and gives the
// ordinals.
func mergeReviewSetMap(ans shard.PartDiffAnswer, m mergeReviewSetManifest) (ordinals, lines []string, bad *mergeReviewRefusal) {
	again := mergeCommand(shard.PartDiffMapVerb) + " re-run exited "
	if ans.Refused != "" {
		r := mergeReviewSetLead("%s2:  partition-review-diff: REFUSED — %s", again, ans.Refused)
		r.Exit = max(ans.Exit, 1)
		return nil, nil, r
	}
	if ans.Serial != "" || len(ans.Rows) == 0 {
		return nil, nil, mergeReviewSetLead("%s3: SERIAL: %s ", again, ans.Serial)
	}
	for _, r := range ans.Rows {
		lines, ordinals = append(lines, r.Line()), append(ordinals, r.Ordinal)
	}
	if !slices.Equal(lines, m.Parts) {
		return nil, nil, mergeReviewSetLead("the part map re-derived from %s's inputs differs from the map it records; the shards were briefed on another partition", m.Path)
	}
	if len(lines) < 2 {
		return nil, nil, mergeReviewSetLead("the part map has %d part(s); a merge needs two or more", len(lines))
	}
	return ordinals, lines, nil
}

// mergeReviewSetGroups is the cross keys of a group table, and each key's ordinals as the table prints them.
func mergeReviewSetGroups(groups []shard.PartCrossGroup) (keys []string, rows map[string]string) {
	rows = map[string]string{}
	for _, g := range groups {
		key := "cross"
		if len(groups) > 1 {
			key = "cross-" + strconv.Itoa(g.Number)
		}
		_, rows[key], _ = strings.Cut(g.Line(), "\t")
		keys = append(keys, key)
	}
	return keys, rows
}

// mergeReviewSetFile is one file of a shard directory, by its key.
type mergeReviewSetFile struct{ Key, Path string }

// mergeReviewSetIrregular refuses what is no plain file in a shard directory.
func mergeReviewSetIrregular(path string, table []string) *mergeReviewRefusal {
	return mergeReviewSetLead("%s is not a regular file; the shard directory holds only <ordinal>.md and the cross shards (%s)", path, strings.Join(table, " "))
}

// mergeReviewSetShape holds the shards delivered to one of the two sets there are: every ordinal and either one
// cross shard or every key of the group table. files are in directory order.
func mergeReviewSetShape(files []mergeReviewSetFile, dir string, ordinals, table []string) (mergeReviewCross, *mergeReviewRefusal) {
	none := mergeReviewCross{}
	k := len(ordinals)
	named := map[string][]string{}
	var keys []string
	for _, f := range files {
		if named[f.Key] == nil {
			keys = append(keys, f.Key)
		}
		named[f.Key] = append(named[f.Key], f.Path[strings.LastIndexByte(f.Path, '/')+1:])
	}
	slices.Sort(keys)
	for _, key := range keys {
		if len(named[key]) > 1 {
			return none, mergeReviewRefuse(strings.Join(named[key], " "), "shard "+key+" was delivered more than once in "+dir)
		}
	}
	lone, grouped := false, false
	for _, f := range files {
		if f.Key == "cross" {
			lone = true
		} else if mergeReviewIsCross(f.Key) {
			grouped = true
			if !slices.Contains(table, f.Key) {
				return none, mergeReviewSetLead("%s is %s, which %s does not print (the cross shards for K=%d are: %s, or one cross.md)",
					f.Path, f.Key, mergeCommand(shard.PartCrossGroupsVerb, strconv.Itoa(k)), k, strings.Join(table, " "))
			}
		}
	}
	if lone && grouped {
		return none, mergeReviewSetLead("%s mixes cross.md with cross-<g>.md; a shard set is one cross shape or the other (for K=%d: one cross.md, or %s)", dir, k, strings.Join(table, " "))
	}
	cross := mergeReviewCrossShape(lone, table)
	alt := ""
	if !lone && len(table) > 1 {
		alt = ", or one cross.md in place of the groups"
	}
	for _, key := range append(slices.Clone(ordinals), cross.Keys...) {
		if named[key] == nil {
			return none, mergeReviewRefuse(key, fmt.Sprintf("shard %s is missing from %s (expected: %s and %s%s)", key, dir, strings.Join(ordinals, " "), strings.Join(cross.Keys, " "), alt))
		}
	}
	return cross, nil
}

// mergeReviewSetUnfinished refuses a set in which some shards end in the completion marker and one does not.
func mergeReviewSetUnfinished(files []mergeReviewShardFile, dir string) *mergeReviewRefusal {
	some, first := false, -1
	for i, f := range files {
		if mergeReviewMarkRead(f.Data).There {
			some = true
		} else if first < 0 {
			first = i
		}
	}
	if !some || first < 0 {
		return nil
	}
	return mergeReviewRefuse(files[first].Key, fmt.Sprintf("%s does not end in '%s' while another shard in %s does; that shard is unfinished (its last non-blank line must be '%s<step> <seat> <shard>')",
		files[first].Path, mergeReviewMarkLabel, dir, mergeReviewMarkLabel))
}

// mergeReviewSetCount is the finding count a shard's marker ends in; "" for a shard with no marker.
func mergeReviewSetCount(data []byte) string {
	if m := mergeReviewMarkRead(data); m.There {
		return m.Findings
	}
	return ""
}

// mergeReviewSetHandOvers joins the hand-overs with the replays: each hand-over is replayed exactly once, and each
// replay is of one. The two halves lie in two files, so a broken pair names both shards.
func mergeReviewSetHandOvers(t mergeReviewShardTally, first string) *mergeReviewRefusal {
	twice := func(list []string) string {
		s := slices.Clone(list)
		slices.Sort(s)
		for i := 1; i < len(s); i++ {
			if s[i] == s[i-1] {
				return s[i]
			}
		}
		return ""
	}
	only := func(a, b []string) string {
		for _, x := range mergeReviewShardSorted(a) {
			if !slices.Contains(b, x) {
				return x
			}
		}
		return ""
	}
	part := func(pair string) string { p, _, _ := strings.Cut(pair, " "); return p }
	if d := twice(t.Hands); d != "" {
		return mergeReviewRefuse(part(d), "hand-over '"+d+"' (<ordinal> <AC-id>) is handed over more than once")
	}
	if d := twice(t.Runs); d != "" {
		return mergeReviewRefuse(first, "hand-over '"+d+"' has more than one 'handover-run:' line in "+first+".md; each hand-over is run exactly once")
	}
	if d := only(t.Hands, t.Runs); d != "" {
		return mergeReviewRefuse(part(d)+" "+first, fmt.Sprintf("hand-over '%s' (part shard %s) has no 'handover-run:' line in %s.md; the cross shard runs every handed-over replay before the merge", d, part(d), first))
	}
	if d := only(t.Runs, t.Hands); d != "" {
		return mergeReviewRefuse(part(d)+" "+first, fmt.Sprintf("%s.md carries 'handover-run: %s' but part shard %s handed over no such AC", first, d, part(d)))
	}
	return nil
}

// mergeReviewSetVerdict is the merged verdict: the worst shard verdict, raised by a replay that is an unmet gate and
// never lowered by one.
func mergeReviewSetVerdict(t mergeReviewShardTally, g mergeReviewGate) string {
	const rework = "NEEDS_REWORK"
	if t.Force != "" && g.Rank(t.Worst) < g.Rank(rework) {
		return rework
	}
	return t.Worst
}
