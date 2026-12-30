package round

import (
	"fmt"
	"slices"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/shard"
)

// The shard set: which files a shard directory must hold, and which it may.

// mergeAdvSetEntry is one name in the shard directory; File: it is a plain file, links followed.
type mergeAdvSetEntry struct {
	Name string
	File bool
}

// mergeAdvSetShard is one shard of the set: its key and its path.
type mergeAdvSetShard struct{ Key, Path string }

// mergeAdvSetCross is the key of a lone cross shard; a grouped one's is this, a hyphen and its group.
const mergeAdvSetCross = "cross"

// mergeAdvSetFound is what the walk came to. Cross is the keys of the cross shards the set owes in the shape
// it was delivered in: the one lone shard, or one for each group.
type mergeAdvSetFound struct {
	Shards   []mergeAdvSetShard // in name order
	Cross    []string
	Notes    []string
	Refusals []mergeAdvMainRefusal
}

// Path is the file of a key's shard.
func (f mergeAdvSetFound) Path(key string) string {
	for _, s := range f.Shards {
		if s.Key == key {
			return s.Path
		}
	}
	return ""
}

// mergeAdvSetTable is the keys of the cross shards over the groups: the lone key when there is one group.
func mergeAdvSetTable(groups []shard.PartCrossGroup) []string {
	if len(groups) == 1 {
		return []string{mergeAdvSetCross}
	}
	var out []string
	for _, g := range groups {
		out = append(out, fmt.Sprintf("%s-%d", mergeAdvSetCross, g.Number))
	}
	return out
}

// mergeAdvSetIsCross: the key is a cross shard's.
func mergeAdvSetIsCross(key string) bool {
	return key == mergeAdvSetCross || strings.HasPrefix(key, mergeAdvSetCross+"-")
}

// mergeAdvSetKey reads a shard name as its key, or says why it is none.
func mergeAdvSetKey(m mergeAdvMapped, path, name string) (key, refusal string) {
	stem, isMD := strings.CutSuffix(name, ".md")
	digits, grouped := strings.CutPrefix(stem, mergeAdvSetCross+"-")
	switch {
	case name == mergeAdvSetCross+".md":
		return mergeAdvSetCross, ""
	case !isMD || !convDigits(digits):
		return "", path + " is not a shard name (<ordinal>.md, cross.md or cross-<g>.md)"
	case grouped:
		return mergeAdvSetCross + "-" + mergeAdvNumber(digits), ""
	}
	if key = m.Ordinal(digits); key == "" {
		return "", fmt.Sprintf("%s names ordinal %s, outside 1..%d (the %s)", path, digits, len(m.Rows), m.What())
	}
	return key, ""
}

// mergeAdvSetWalk judges a shard directory's entries, in name order. Every refusal is given; the first is the
// one a merge that stops at once prints.
func mergeAdvSetWalk(m mergeAdvMapped, groups []shard.PartCrossGroup, entries []mergeAdvSetEntry) (f mergeAdvSetFound) {
	dir, table := m.At.ShardDir, mergeAdvSetTable(groups)
	owedText, tableText := strings.Join(m.Owed, " "), strings.Join(table, " ")
	groupsCommand := mergeCommand(shard.PartCrossGroupsVerb, fmt.Sprint(len(m.Rows)))
	no := func(owner, format string, a ...any) {
		f.Refusals = append(f.Refusals, mergeAdvMainRefusal{owner, fmt.Sprintf(format, a...)})
	}
	// What the map needs to derive the set of this merge: its mode and its shard directory.
	again := []string{"--derived"}
	switch m.Mode {
	case mergeAdvDeriveDocument:
		again = append(again, "--document", base.ShellWord(m.Document))
	case mergeAdvDeriveSubject:
		again = append(again, "--subject", m.Subject)
		if m.Base != "" {
			again = append(again, "--base", base.ShellWord(m.Base))
		}
	}
	again = append(again, base.ShellWord(dir))
	count := map[string]int{}
	for _, e := range entries {
		path := dir + "/" + e.Name
		if !e.File {
			no("", "%s is not a regular file; the shard directory holds only <ordinal>.md and the cross shards (%s)", path, tableText)
			continue
		}
		name, draft := e.Name, strings.HasSuffix(e.Name, ".md.draft")
		if draft {
			name = strings.TrimSuffix(name, ".draft")
		}
		key, refusal := mergeAdvSetKey(m, path, name)
		if refusal != "" {
			no("", "%s", refusal)
			continue
		}
		cross := mergeAdvSetIsCross(key)
		switch {
		case draft && (slices.Contains(m.Owed, key) || key == mergeAdvSetCross || slices.Contains(table, key)):
			f.Notes = append(f.Notes, "NOTE: ignored draft "+e.Name)
		case draft:
			no("", "%s is a draft of %s, which is no shard of this set (the shards are: %s and one cross.md or %s)", path, key, owedText, tableText)
		case !cross && m.From != "" && !slices.Contains(m.Owed, key):
			no(key, "%s is shard %s, outside the derived set {%s} this pass owes after %s (THE DERIVED SET: the parts the repair changed and the parts its CRITICAL and MAJOR findings cite); a pass after the first reviews the repair, not the whole subject -- remove the shard or re-derive with `%s`",
				path, key, owedText, m.From, mergeCommand(MergeMapVerb, again...))
		default:
			f.Shards = append(f.Shards, mergeAdvSetShard{key, path})
			count[key]++
		}
	}
	var twice []string
	for key, n := range count {
		if n > 1 {
			twice = append(twice, key)
		}
	}
	slices.Sort(twice)
	for _, key := range twice {
		no(key, "shard %s was delivered more than once in %s", key, dir)
	}
	lone, grouped := false, false
	for _, s := range f.Shards {
		if s.Key == mergeAdvSetCross {
			lone = true
		} else if mergeAdvSetIsCross(s.Key) {
			grouped = true
			if !slices.Contains(table, s.Key) {
				no(s.Key, "%s is %s, which %s does not print (the cross shards for K=%d are: %s, or one cross.md)", s.Path, s.Key, groupsCommand, len(m.Rows), tableText)
			}
		}
	}
	if lone && grouped {
		no("", "%s mixes cross.md with cross-<g>.md; a shard set is one cross shape or the other (for K=%d: one cross.md, or %s)", dir, len(m.Rows), tableText)
	}
	f.Cross = table
	if lone {
		f.Cross = []string{mergeAdvSetCross}
	}
	alt := ""
	if f.Cross[0] != mergeAdvSetCross {
		alt = ", or one cross.md in place of the groups"
	}
	for _, key := range slices.Concat(m.Owed, f.Cross) {
		if count[key] == 0 {
			no(key, "shard %s is missing from %s (expected: %s and %s%s)", key, dir, owedText, strings.Join(f.Cross, " "), alt)
		}
	}
	return f
}

// mergeAdvSetSessionText refuses a shard whose last tool write was the top-level session's.
func mergeAdvSetSessionText(path, tool, ts string) string {
	_, name := mergeAdvPlaceSplit(path)
	return fmt.Sprintf("%[1]s was last written by the top-level session (%[2]s at %[3]s), which carries no agent_id; only an adversary writes an adversary shard, so the lead's bytes would merge as the adversary's -- re-dispatch the adversary for %[4]s and merge with --rerun %[4]s@<the re-dispatch's ISO start>",
		path, mergeAdvHdrOr(tool, "tool"), mergeAdvHdrOr(ts, "<no ts>"), name)
}
