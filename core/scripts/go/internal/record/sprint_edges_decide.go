package record

import (
	"fmt"
	"path"
	"strings"

	"ai-dlc/internal/base"
)

// SprintEdge is one declared edge: Key's story needs the tip of Pred's branch.
type SprintEdge struct {
	Key, Pred string
	Branch    string // dev/sprint-<N>/story-<index>, from the predecessor's FILE, never from its key
}

// SprintStory is one entry of the implementation view, for the list readers. Resolved is the story file's
// path from the root of the tree, "" when the entry resolves to none or to several, or when not asked for.
type SprintStory struct {
	Key, Status, File string
	Resolved          string
	Line              int
}

// sprintEdgeEntry is one entry as the edge decision reads it.
type sprintEdgeEntry struct {
	Key      string
	Declared string // the entry's file field
	Resolved string // the story file's path, "" when it resolves to none or several
	Text     string // the story file's text
}

// sprintEdgesDecide reads the declared edges, in entry order then list order. Each refusal names its
// offence: a list that cannot be read, a name that resolves to no story or to several, an entry that names
// itself, a predecessor whose file gives no branch, a cycle. A malformed list is refused, never read as no
// edge.
func sprintEdgesDecide(entries []sprintEdgeEntry, place StoriesPlace) (edges []SprintEdge, refusal string) {
	baseOf := func(e sprintEdgeEntry) string {
		switch {
		case e.Resolved != "":
			return path.Base(e.Resolved)
		case e.Declared != "" && e.Declared != "-":
			return path.Base(e.Declared)
		}
		return ""
	}
	// The names each entry answers to: its key, and from its file `story-<index>`, `s<N>-<index>` and, for an index
	// of several numbers, the dotted form.
	ids := make([]map[string]bool, len(entries))
	for i, e := range entries {
		ids[i] = map[string]bool{e.Key: true}
		if idx := StoryIndex(baseOf(e)); idx != "" {
			if dotted := StoryDotted(idx); dotted != "" {
				ids[i][dotted] = true
			}
			ids[i]["story-"+idx] = true
			if sprint := place.SprintOf(e.Resolved); sprint != "" {
				ids[i]["s"+sprint+"-"+idx] = true
			}
		}
	}
	type pair struct{ a, b int }
	var pairs []pair
	for ix, e := range entries {
		if e.Resolved == "" {
			continue
		}
		state, names, why := sprintNeedsTip(e.Text, path.Base(e.Resolved))
		if state == "malformed" {
			return nil, e.Key + ": " + why
		}
		for _, name := range names {
			var hit []int
			for j := range ids {
				if ids[j][name] {
					hit = append(hit, j)
				}
			}
			if len(hit) != 1 {
				n := "more than one"
				if len(hit) == 0 {
					n = "no"
				}
				return nil, fmt.Sprintf("%s: needs_tip names '%s', which resolves to %s story of the sprint", e.Key, name, n)
			}
			if hit[0] == ix {
				return nil, fmt.Sprintf("%s: needs_tip names itself ('%s')", e.Key, name)
			}
			p := pair{ix, hit[0]}
			dup := false
			for _, q := range pairs {
				dup = dup || q == p
			}
			if !dup {
				pairs = append(pairs, p)
			}
		}
	}
	for _, p := range pairs {
		pred := entries[p.b]
		name := baseOf(pred)
		idx := StoryIndex(name)
		sprint := place.SprintAt(pred.Resolved)
		// The file is story-<index>-<slug>.md: one with no slug is not the shape.
		if idx == "" || !strings.HasPrefix(name, "story-"+idx+"-") || sprint == "" {
			resolved := pred.Resolved
			if resolved == "" {
				resolved = "none"
			}
			return nil, fmt.Sprintf("%s: predecessor %s has no file shaped %s/story-<index>-*.md (resolved: %s)", entries[p.a].Key, pred.Key, base.ShownName(place.Tail("<N>")), base.ShownName(resolved))
		}
		edges = append(edges, SprintEdge{Key: entries[p.a].Key, Pred: pred.Key, Branch: "dev/sprint-" + sprint + "/story-" + idx})
	}
	// A cycle among the declared edges.
	adj := map[int][]int{}
	var order []int
	for _, p := range pairs {
		if _, ok := adj[p.a]; !ok {
			order = append(order, p.a)
		}
		adj[p.a] = append(adj[p.a], p.b)
	}
	color := map[int]int{}
	var dfs func(u int, trail []int) []int
	dfs = func(u int, trail []int) []int {
		color[u] = 1
		for _, n := range adj[u] {
			if color[n] == 1 {
				return append(append(append([]int(nil), trail...), u), n)
			}
			if color[n] == 0 {
				if c := dfs(n, append(append([]int(nil), trail...), u)); c != nil {
					return c
				}
			}
		}
		color[u] = 2
		return nil
	}
	for _, u := range order {
		if color[u] != 0 {
			continue
		}
		if c := dfs(u, nil); c != nil {
			last := c[len(c)-1]
			start := 0
			for i, x := range c {
				if x == last {
					start = i
					break
				}
			}
			var keys []string
			for _, x := range c[start:] {
				keys = append(keys, entries[x].Key)
			}
			return nil, "needs_tip edges form a cycle: " + strings.Join(keys, " -> ")
		}
	}
	return edges, ""
}

// sprintHoldLine is the command the lead runs, as printed, to record one held story: the snapshot verb of
// the installed program with one open item. The story key and branch are quoted for a shell.
func sprintHoldLine(e SprintEdge, epoch int64) string {
	program := strings.Join([]string{"scripts", "ai-dlc", "go", "ai-dlc"}, "/")
	item := fmt.Sprintf("held: %s until %s since %d", e.Key, e.Branch, epoch)
	if base.ShownName(item) != item {
		return program + " " + "snapshot" + " " + "update" + " --open-item " + base.ShellControlWord(item)
	}
	return program + " " + "snapshot" + " " + "update" + " --open-item '" + strings.ReplaceAll(item, "'", `'\''`) + "'"
}

// sprintCell is one tab-separated cell: a dash for nothing, tabs flattened.
func sprintCell(v string) string {
	if v == "" {
		return "-"
	}
	return strings.ReplaceAll(v, "\t", " ")
}
