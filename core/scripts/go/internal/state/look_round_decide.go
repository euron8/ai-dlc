package state

import (
	"bytes"
	"fmt"
	"slices"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
)

// lookRoundRows is what one shard directory gives: its counts, and the detail that stands after the counts of
// every directory, so that a cut answer loses detail and never a count.
type lookRoundRows struct {
	Head      lookRows // the directory, its plan's counts, its record, its status, its findings by severity
	Escalated lookRows
	Found     lookRows // the findings or entries of a record, or of a round whose every seat is marked
	Lanes     lookRows
	Waiting   lookRows
	Unmarked  lookRows
	Early     lookRows // the findings or entries of shards while a seat is still writing
	Marked    lookRows

	Dispositions string // the text of the dispositions row, "" for a round with none
}

// lookRoundJoin puts the counts of every directory first, then each kind of detail.
func lookRoundJoin(dirs []lookRoundRows) (rows lookRows) {
	for _, part := range []func(d lookRoundRows) lookRows{
		func(d lookRoundRows) lookRows { return d.Head },
		func(d lookRoundRows) lookRows { return d.Escalated },
		func(d lookRoundRows) lookRows { return d.Found },
		func(d lookRoundRows) lookRows { return d.Lanes },
		func(d lookRoundRows) lookRows { return d.Waiting },
		func(d lookRoundRows) lookRows { return d.Unmarked },
		func(d lookRoundRows) lookRows { return d.Early },
		func(d lookRoundRows) lookRows { return d.Marked },
	} {
		for _, d := range dirs {
			rows = append(rows, part(d)...)
		}
	}
	return rows
}

// lookRoundPass is the pass a shard directory's name gives for a step: `<step>-p<K>` or `<step>-<more>-p<K>`.
func lookRoundPass(name, step string) (pass int, ok bool) {
	rest, is := strings.CutPrefix(name, step+"-")
	i := strings.LastIndex(rest, "p")
	if !is || i < 0 || i > 0 && rest[i-1] != '-' {
		return 0, false
	}
	return lookNumber(rest[i+1:])
}

// lookRoundOddPass says whether a directory of the step ends as a pass does, in a number that is not read as one: it
// is too long, or opens with a zero.
func lookRoundOddPass(name, step string) bool {
	at := strings.LastIndex(name, "-p")
	if !strings.HasPrefix(name, step+"-") || at+2 == len(name) || strings.Trim(name[at+2:], "0123456789") != "" {
		return false
	}
	_, ok := lookNumber(name[at+2:])
	return !ok
}

// lookPlanUnassessed says whether a line of a join's plan holds an item nobody could assess. It is never read as
// one that is done.
func lookPlanUnassessed(line string) bool {
	return lookOpens(record.JoinPlanEdges, record.JoinPlanFaninWord, record.JoinPlanLaneItemWord)(line) && strings.Contains(line, "UNASSESSED")
}

// lookPlanRows adds a join plan's rows. A row's number is the line's in the file.
func (d *lookRoundRows) lookPlanRows(path string, lines []string, joined bool) {
	n := 0
	for _, word := range []string{record.JoinPlanJoined, record.JoinPlanEscalated, record.JoinPlanCross, record.JoinPlanLanes,
		record.JoinPlanFanins, record.JoinPlanWorklist} {
		for _, h := range lookTail(lookHits(lines, lookOpens(word)), 1) {
			d.Head.quote("%s:%s", path, h)
			n++
		}
	}
	if n == 0 {
		d.Head.unresolved("%s: no JOINED or COUNT line", path)
	}
	unread := record.JoinPlanParse(record.JoinPlanBytes(lines)).Unread
	for i, line := range lines {
		h := lookHit{i + 1, line}
		switch {
		case slices.Contains(unread, line):
			d.Lanes.unresolved("%s:%s (its lane cannot be read)", path, lookCut(h.String(), lookRowCut))
		case lookPlanUnassessed(line):
			d.Lanes.unresolved("%s:%s", path, lookCut(h.String(), lookRowCut))
		case lookOpens(record.JoinPlanCrossWord, "CROSS-OPEN: ")(line), !joined && lookOpens("ESCALATED: ")(line):
			d.Escalated.quote("%s:%s", path, h)
		case lookOpens(record.JoinPlanLaneWord, record.JoinPlanLaneItemWord, record.JoinPlanFaninWord)(line):
			d.Lanes.quote("%s:%s", path, h)
		}
	}
}

// lookRoundEntries adds a repair round's rows. prefix stands before a file's name; marks says of each part file
// whether it ends in a marker.
func (d *lookRoundRows) lookRoundEntries(prefix string, files []round.LookFile, isRecord bool, order []string, marks map[string]bool, detail *lookRows) {
	got := round.LookEntriesOf(files, isRecord)
	var words []string
	total := map[string]int{}
	byPart := map[string]map[string]int{}
	count := map[string]int{}
	info := map[string]round.LookPart{}
	var parts []string
	see := func(name string) {
		if _, ok := count[name]; !ok {
			count[name], byPart[name] = 0, map[string]int{}
			parts = append(parts, name)
		}
	}
	for _, name := range order {
		see(name)
	}
	for _, p := range got.Parts {
		see(p.Name)
		info[p.Name] = p
	}
	for _, e := range got.Entries {
		word := e.Disposition
		if word == "" {
			word = "(none)"
		}
		if total[word] == 0 {
			words = append(words, word)
		}
		total[word]++
		count[e.Part]++
		byPart[e.Part][word]++
		file := base.ShownName(prefix + e.File)
		at := fmt.Sprintf("%s:%d", file, e.Line)
		about := " part=" + base.ShownName(e.Part) + " " + round.JoinEntryShown(e.Heading)
		if e.Source != "" {
			about += " source=" + base.ShownLine(lookCut(e.Source, 60))
		}
		if len(e.Closes) > 0 {
			about += " closes=" + base.ShownLine(e.Closes[0])
		}
		switch {
		case e.Escalated():
			if e.ClosedBy > 0 {
				about = fmt.Sprintf(" closed-by=%s:%d", file, e.ClosedBy) + about
			}
			d.Escalated.quote("%s escalated%s", at, about)
		case !e.Repaired():
			detail.quote("%s %s%s", at, word, about)
		}
	}
	tally := func(n int, of map[string]int) string {
		s := fmt.Sprintf("entries=%d", n)
		for _, word := range words {
			if of[word] > 0 {
				s += fmt.Sprintf(" %s=%d", word, of[word])
			}
		}
		return s
	}
	d.Dispositions = tally(len(got.Entries), total)
	d.Head.add("dispositions %s", d.Dispositions)
	for _, name := range parts {
		row := "part " + base.ShownName(name) + " " + tally(count[name], byPart[name])
		if p := info[name]; p.Before != "" || p.After != "" || p.Befores > 0 {
			row += " artifact_sha=" + lookOr(p.Before) + ".." + lookOr(p.After)
			if p.Befores > 1 {
				row += fmt.Sprintf(" (first of %d)", p.Befores)
			}
		}
		mark, known := marks[name]
		switch {
		case !known:
			row += " marker=no-part-file"
		case mark:
			row += " marker=complete"
		default:
			row += " marker=none"
		}
		d.Head.add("%s", row)
	}
	for _, f := range got.OpenFences {
		d.lookFence(prefix+f.File, f.Line)
	}
}

func (d *lookRoundRows) lookFence(file string, line int) {
	d.Head.unresolved("%s:%d a code fence opened here never closes; what stands below it was not read", base.ShownName(file), line)
}

// lookCiteLabel is the label a findings file cites its parts by.
func lookCiteLabel(data []byte) string {
	if bytes.HasPrefix(data, []byte("sections:")) || bytes.Contains(data, []byte("\nsections:")) {
		return "sections"
	}
	return "stories"
}

// lookRoundFindings adds a review round's rows: the header of its record, its findings by severity, and each
// CRITICAL and MAJOR one.
func (d *lookRoundRows) lookRoundFindings(prefix string, files []round.LookFile, isRecord bool, detail *lookRows) {
	count := map[string]int{}
	header := ""
	for _, f := range files {
		label := lookCiteLabel(f.Data)
		p := round.MergeAdvFindings(f.Data, label, "")
		lines := lookLines(f.Data)
		for _, field := range p.Fields {
			key := field.Key
			switch {
			case key == "findings_critical_paired":
				if key = "paired"; strings.Trim(field.Value, "0") == "" {
					continue
				}
			case key != "verdict" && key != "resolves_divergence" && !strings.HasPrefix(key, "findings_"):
				continue
			}
			header += " " + key + "=" + field.Value
		}
		for _, x := range p.Findings {
			count[x.Severity]++
			if x.Severity != "CRITICAL" && x.Severity != "MAJOR" {
				continue
			}
			from := ""
			for _, s := range p.Shards {
				if s.Line < x.Line {
					from = " shard=" + s.File
				}
			}
			head := strings.TrimLeft(strings.TrimLeft(lines[x.Line-1], "#"), " \t")
			detail.quote("%s:%d%s %s=%s %s", base.ShownName(prefix+f.Name), x.Line, from, label, lookOr(lookCut(x.Cited, 40)), head)
		}
		if p.OpenFence > 0 {
			d.lookFence(prefix+f.Name, p.OpenFence)
		}
	}
	if isRecord {
		if header == "" {
			d.Head.unresolved("header (no provenance counts)")
		} else {
			d.Head.add("header%s", header)
		}
	}
	d.Head.add("body CRITICAL=%d MAJOR=%d MINOR=%d NIT=%d", count["CRITICAL"], count["MAJOR"], count["MINOR"], count["NIT"])
}

// lookOr is a value, or a hyphen for none.
func lookOr(v string) string {
	if v == "" {
		return "-"
	}
	return v
}
