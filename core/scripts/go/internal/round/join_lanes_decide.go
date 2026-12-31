package round

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// joinLaneMode is the kind of round whose serial work is cut into lanes.
type joinLaneMode int

const (
	joinLaneFiles    joinLaneMode = iota // each part edited files of its own
	joinLaneDocument                     // each part edited a section copy of one document
	joinLaneSubject                      // each part edited a file, or a section copy, of the requirements subject
)

// joinLaneNode maps a written file, as the write ledger spells it, to the file a serial writer edits after the
// join.
type joinLaneNode struct{ Written, Node string }

// joinLanePart is one repair part and the files its edits cite, as the ledger spells them. An escalated entry's
// file is no citation of its part.
type joinLanePart struct {
	Part   string // the part's file name
	Tokens []string
}

// joinLaneEscalation is one escalated entry and the files its edit lines name. No token: it names none.
type joinLaneEscalation struct {
	Entry  string // `<part> <heading>`, as after `ESCALATED: `
	Tokens []string
}

// joinLaneSpot is a line of a file.
type joinLaneSpot struct {
	File string
	Line int
}

// joinLaneHit is one replaced fragment: the worklist's `  text: <Text>` line, and under it one
// `    HIT <File>:<Line>` line for each place the fragment still stands.
type joinLaneHit struct {
	Text string
	At   []joinLaneSpot
}

// joinLaneMove is one `MOVED-CITE <At.File>:<At.Line>  <Target>:<From> -> <To>` line. Target is the cited path
// as the citing text spells it. To is 0 for `gone`.
type joinLaneMove struct {
	At       joinLaneSpot
	Target   string
	From, To int
}

// joinLaneWork is the serial worklist's answer over the joined files. In a files round there is none, and it is
// not read.
type joinLaneWork struct {
	// Ran: a list was made, whole or in part, and its rows are routed.
	Ran bool
	// Unassessed: some file could not be assessed (an UNASSESSABLE line). A list that did not run counts as
	// unassessed whatever this says.
	Unassessed bool
	// Fault is the text of the first UNASSESSABLE or ERROR line, that word included; its first line is printed, to its first tab.
	Fault string
	Hits  []joinLaneHit
	Moved []joinLaneMove
}

// joinLaneCopies is what re-spelling a document's lines in its section copies needs.
type joinLaneCopies struct {
	Tiles    []record.PartSectionTile // of the split's manifest, in order
	Lines    map[string]int           // each copy's number of lines, by ordinal; a copy that is gone has none
	Document []byte                   // the document as assembled
}

// joinLaneIn is everything the lanes are decided on.
type joinLaneIn struct {
	Mode joinLaneMode
	// KeepCopies: a document round whose section copies stay for the lanes to edit.
	KeepCopies bool
	// Artifact and Pass name the lane round; Artifact is "" when the record's name gives none.
	Artifact, Pass string
	// The place a lane round writes, by mode: Slot is the sprint's planning directory (files), DocumentPath the
	// document as the ledger spells it (document), CopiesPath the directory of the section copies (document,
	// kept), StateName the state directory's name (subject).
	Slot, DocumentPath, CopiesPath, StateName string
	// Stories is the sprint's declared stories directory from the project root (files). Read when an escalated
	// entry names a file.
	Stories string
	// DocumentRel is the document from the project root (document).
	DocumentRel string
	Nodes       []joinLaneNode
	Parts       []joinLanePart
	Escalations []joinLaneEscalation
	// Escalated is every open escalation, in order: the text after `ESCALATED: ` of each line.
	Escalated []string
	// OnDisk holds the tokens of joinLaneDiskAsk that are files (files).
	OnDisk map[string]bool
	// Routed: the round has a route file, and Route is its rows.
	Routed bool
	Route  []record.JoinPartitionRow
	Work   joinLaneWork
	Copies joinLaneCopies // read when KeepCopies
}

// joinLaneOut is the plan's lane lines in order, and the counts a caller reads.
type joinLaneOut struct {
	Lines  []string
	Lanes  int
	Fanin  int
	Work   int               // hits by fragment, moved cites, and one for a list that is not clean
	Values map[string]string // lanes, fanin, worklist; lane_artifact, lane_pass, lane_artifact_path; cross
}

// joinLaneSpell is a cited path in the ledger's spelling: the state directory's parent dropped (each spelling
// of it, a slash at the end), and in a subject round the state directory's path from the root replaced by its
// name.
func joinLaneSpell(token string, parents []string, mode joinLaneMode, stateRel, stateName string) string {
	for _, p := range parents {
		token = strings.TrimPrefix(token, p)
	}
	if mode == joinLaneSubject {
		token = joinLaneStateSpelling(token, stateRel, stateName)
	}
	return token
}

func joinLaneStateSpelling(path, stateRel, stateName string) string {
	if rest, ok := strings.CutPrefix(path, stateRel+"/"); ok {
		return stateName + "/" + rest
	}
	return path
}

// joinLaneNodes is the map from written files to the files serial writers edit, for a files or a document
// round: a written file is its own node, except that every section of a document whose copies go away is the
// document.
func joinLaneNodes(mode joinLaneMode, keepCopies bool, written []string, documentRel string) (out []joinLaneNode) {
	for _, w := range written {
		n := joinLaneNode{w, w}
		if mode == joinLaneDocument && !keepCopies {
			n.Node = documentRel
		}
		out = append(out, n)
	}
	return out
}

// joinLaneSubjectNodes is that map for a subject round: a section copy is its file, and the spec's memlog is
// the spec.
func joinLaneSubjectNodes(parts []record.PartSubjectPart, stateRel, stateName string) (out []joinLaneNode) {
	add := func(written, node string) {
		out = append(out, joinLaneNode{joinLaneStateSpelling(written, stateRel, stateName), joinLaneStateSpelling(node, stateRel, stateName)})
	}
	for _, p := range parts {
		if p.Section != "-" {
			add(p.Section, p.File)
			continue
		}
		add(p.File, p.File)
		if dir, ok := strings.CutSuffix(p.File, "SPEC.md"); ok && p.Stem == "SPEC" {
			add(dir+"."+"memlog.md", p.File)
		}
	}
	return out
}

// joinLaneDiskAsk is the escalated files whose being on disk decides whether they can be a lane of their own:
// those under the sprint's stories and the slot's epics.
func joinLaneDiskAsk(slot, stories string, esc []joinLaneEscalation) (out []string) {
	seen := map[string]bool{}
	for _, e := range esc {
		for _, t := range e.Tokens {
			if joinLaneOwnFile(slot, stories, t) && !seen[t] {
				seen[t] = true
				out = append(out, t)
			}
		}
	}
	return out
}

// joinLaneOwnFile: the path is under the sprint's stories or the slot's epics, and no step below either is empty,
// `.` or `..`.
func joinLaneOwnFile(slot, stories, path string) bool {
	below, ok := strings.CutPrefix(path, stories+"/")
	if !ok {
		below, ok = strings.CutPrefix(path, slot+"/epics/")
	}
	return ok && record.PlainSteps(below)
}

const joinLaneOutside = "out" // what the plan prints for a file no lane owns

// joinLaneGraph joins files into lanes. A lane's root is its first file in byte order.
type joinLaneGraph struct {
	parent map[string]string // every node; a root is its own parent
	names  []string          // every node, once
	lane   map[string]int    // a lane's number, by root
}

func (g *joinLaneGraph) add(node string) {
	if _, ok := g.parent[node]; !ok {
		g.parent[node] = node
		g.names = append(g.names, node)
	}
}

func (g *joinLaneGraph) root(node string) string {
	for g.parent[node] != node {
		node = g.parent[node]
	}
	return node
}

func (g *joinLaneGraph) join(a, b string) {
	a, b = g.root(a), g.root(b)
	if a < b {
		g.parent[b] = a
	} else {
		g.parent[a] = b
	}
}

// find is every node a path names: equal, or one of the two the tail of the other after a slash.
func (g *joinLaneGraph) find(path string) (out []string) {
	for _, n := range g.names {
		if joinRouteNames(n, path) || joinRouteNames(path, n) {
			out = append(out, n)
		}
	}
	return out
}

// one is the node a path names, when it names one.
func (g *joinLaneGraph) one(path string) (string, bool) {
	if path == "" {
		return "", false
	}
	if n := g.find(path); len(n) == 1 {
		return n[0], true
	}
	return "", false
}

// lanesOf is the lanes the files are in, in the files' order, each once: joinLaneOutside for a file no lane
// owns. only is the lane's number when that is all of them, else 0.
func (g *joinLaneGraph) lanesOf(files []string) (text string, only int) {
	var out []string
	seen := map[int]bool{}
	for _, f := range files {
		l := 0
		if n, ok := g.one(f); ok {
			l = g.lane[g.root(n)]
		}
		if seen[l] {
			continue
		}
		seen[l] = true
		only = l
		if l == 0 {
			out = append(out, joinLaneOutside)
		} else {
			out = append(out, strconv.Itoa(l))
		}
	}
	if len(out) != 1 {
		only = 0
	}
	return strings.Join(out, " "), only
}

// joinLaneItem is one piece of the worklist as the plan prints it, and the files it is routed by.
type joinLaneItem struct {
	text  string
	files []string
}

// joinLaneReport cuts the serial work after a join into lanes and prints them. Lanes are sets of files joined by
// one part's edits and by moved cites, and nothing else joins them. A worklist that is not clean makes every
// file one lane. Every escalation, worklist item and routed finding is one lane's when every file it names is
// that lane's, and the fan-in's otherwise.
func joinLaneReport(in joinLaneIn) (out joinLaneOut) {
	kept := in.Mode == joinLaneDocument && in.KeepCopies
	path := map[joinLaneMode]string{joinLaneFiles: in.Slot, joinLaneDocument: in.DocumentPath, joinLaneSubject: in.StateName}[in.Mode]
	if kept {
		path = in.CopiesPath
	}
	out.Values = map[string]string{}
	if in.Artifact != "" {
		out.Lines = append(out.Lines, record.JoinPlanArtifact+in.Artifact+" --pass "+in.Pass, record.JoinPlanArtifactPath+path)
		out.Values["lane_artifact"], out.Values["lane_pass"], out.Values["lane_artifact_path"] = in.Artifact, in.Pass, path
	}

	fault := ""
	var hits, moves []joinLaneItem
	if in.Mode != joinLaneFiles {
		why, _, _ := strings.Cut(in.Work.Fault, "\n")
		why, _, _ = strings.Cut(why, "\t")
		if !in.Work.Ran {
			fault = "exit 2: " + why
		} else if in.Work.Unassessed {
			fault = "exit 1: " + why
		}
		if in.Work.Ran {
			var respell *joinLaneSections
			if kept && fault == "" {
				respell = joinLaneSectionsOf(in)
				out.Lines = append(out.Lines, fmt.Sprintf("%skept -- lanes edit %s/<n>.md, section-local lines; the lane join (--artifact %s --pass %s --artifact-path %s) reassembles the document once",
					record.JoinPlanSections, in.CopiesPath, in.Artifact, in.Pass, in.CopiesPath))
			}
			hits, moves = joinLaneItems(in.Work, respell)
		}
	}

	g := &joinLaneGraph{parent: map[string]string{}, lane: map[string]int{}}
	node := map[string]string{}
	var written []string
	for _, n := range in.Nodes {
		if n.Written == "" || n.Node == "" {
			continue
		}
		g.add(n.Node)
		node[n.Written] = n.Node
		written = append(written, n.Written)
	}
	// One part's files are one lane.
	owner := map[string]string{} // part -> one of its nodes
	var parts []string
	for _, p := range in.Parts {
		for _, t := range p.Tokens {
			w, ok := joinRouteResolveOne(written, t)
			if !ok {
				continue
			}
			if first, ok := owner[p.Part]; ok {
				g.join(first, node[w])
			} else {
				owner[p.Part] = node[w]
				parts = append(parts, p.Part)
			}
		}
	}

	edges := "files, by edit set (files mode keeps no pre-repair copy: no worklist, so no MOVED-CITE edge)"
	if fault != "" {
		edges = "UNASSESSED -- the worklist did not run clean (" + fault + "); every file is ONE lane"
		for _, n := range g.names {
			g.join(g.names[0], n)
		}
	} else if in.Mode != joinLaneFiles {
		n := 0
		for _, m := range moves {
			from, ok := g.one(m.files[0])
			to := g.find(m.files[1])
			if !ok || len(to) == 0 {
				continue
			}
			for _, t := range to {
				g.join(from, t)
			}
			n++
		}
		edges = fmt.Sprintf("files, by edit set and %d MOVED-CITE edge(s) from %s", n, JoinWorklistVerb)
	}

	named := map[string][]string{} // an escalated entry's files; "" for an entry that names none
	for _, e := range in.Escalations {
		if len(e.Tokens) == 0 {
			named[e.Entry] = append(named[e.Entry], "")
		}
		named[e.Entry] = append(named[e.Entry], e.Tokens...)
	}
	var made []string
	if in.Mode == joinLaneFiles {
		made = joinLaneUnedited(g, in, named, owner)
	}

	// Lanes are numbered by their first file; a file no part cites, and no escalation brought in, is in none.
	cited := map[string]bool{}
	for _, n := range owner {
		cited[g.root(n)] = true
	}
	for _, n := range made {
		cited[g.root(n)] = true
	}
	sort.Strings(g.names)
	laneFiles, laneParts, items := map[int][]string{}, map[int][]string{}, map[int][]string{}
	for _, n := range g.names {
		r := g.root(n)
		if !cited[r] {
			continue
		}
		if g.lane[r] == 0 {
			out.Lanes++
			g.lane[r] = out.Lanes
		}
		laneFiles[g.lane[r]] = append(laneFiles[g.lane[r]], n)
	}
	sort.Strings(parts)
	for _, p := range parts {
		l := g.lane[g.root(owner[p])]
		laneParts[l] = append(laneParts[l], p)
	}

	var fanin []string
	give := func(text string, files []string) {
		lanes, only := g.lanesOf(files)
		if only > 0 {
			items[only] = append(items[only], text)
		} else {
			fanin = append(fanin, text+" (lanes "+lanes+")")
		}
	}
	for _, i := range append(hits, moves...) {
		out.Work++
		give(i.text, i.files)
	}
	if fault != "" {
		out.Work++
		text := "WORKLIST UNASSESSED: " + fault + " -- grep each replaced text and walk every cite into an edited file by hand"
		if out.Lanes == 1 {
			items[1] = append(items[1], text)
		} else {
			fanin = append(fanin, text)
		}
	}
	for _, e := range in.Escalated {
		files := named[e]
		if len(files) == 0 {
			files = []string{""}
		}
		give("ESCALATED: "+e, files)
	}
	for _, r := range in.Route {
		files := r.FileList()
		if len(files) == 0 {
			files = []string{""}
		}
		give(record.JoinPlanCrossWord+r.Key+" files: "+r.Files, files)
	}
	if out.Lanes >= 2 && len(items) > 0 {
		fanin = append(fanin, "sweep -- after every lane, grep -rn -F the text each lane replaced over the assembled files; a lane edit can leave a hit in another lane")
	}

	out.Lines = append(out.Lines, record.JoinPlanEdges+edges)
	for l := 1; l <= out.Lanes; l++ {
		n := strconv.Itoa(l)
		out.Lines = append(out.Lines, record.JoinPlanLaneWord+n+" files:"+joinLaneWords(laneFiles[l])+" parts:"+joinLaneWords(laneParts[l]))
		for _, i := range items[l] {
			out.Lines = append(out.Lines, record.JoinPlanLaneItemWord+n+" "+i)
		}
	}
	for _, f := range fanin {
		out.Lines = append(out.Lines, record.JoinPlanFaninWord+f)
	}
	out.Fanin = len(fanin)
	out.Lines = append(out.Lines, record.JoinPlanLanes+strconv.Itoa(out.Lanes), record.JoinPlanFanins+strconv.Itoa(out.Fanin),
		record.JoinPlanWorklist+strconv.Itoa(out.Work))
	out.Values["lanes"], out.Values["fanin"], out.Values["worklist"] = strconv.Itoa(out.Lanes), strconv.Itoa(out.Fanin), strconv.Itoa(out.Work)
	if in.Routed {
		out.Values["cross"] = strconv.Itoa(len(in.Route))
	}
	return out
}

func joinLaneWords(s []string) string {
	t := ""
	for _, w := range s {
		t += " " + w
	}
	return t
}

// joinLaneUnedited makes a lane of a file no part edited, in a files round: every file an escalation names is a
// lane's or is on disk under the sprint's stories or the slot's epics, and at most one of the lanes a part made is among
// them. The new files join that lane, or are a lane of their own. It answers the files it added.
func joinLaneUnedited(g *joinLaneGraph, in joinLaneIn, named map[string][]string, owner map[string]string) (made []string) {
	partLane := func(root string) bool {
		for _, n := range owner {
			if g.root(n) == root {
				return true
			}
		}
		return false
	}
	for _, e := range in.Escalated {
		files := named[e]
		ok := len(files) > 0
		var add, roots []string
		ofParts := map[string]bool{}
		for _, f := range files {
			at := g.find(f)
			switch {
			case f == "" || len(at) > 1:
				ok = false
			case len(at) == 1:
				r := g.root(at[0])
				roots = append(roots, r)
				if partLane(r) {
					ofParts[r] = true
				}
			case joinLaneOwnFile(in.Slot, in.Stories, f) && in.OnDisk[f]:
				add = append(add, f)
			default:
				ok = false
			}
		}
		if !ok || len(ofParts) > 1 {
			continue
		}
		for _, f := range add {
			g.add(f)
		}
		made = append(made, add...)
		all := append(add, roots...)
		for _, n := range all {
			g.join(all[0], n)
		}
	}
	return made
}

// joinLaneQuoted is a text of a document between double quotes; one that would not print on one line is written in
// its quoted form, which has its own.
func joinLaneQuoted(text string) string {
	if shown := base.ShownName(text); shown != text {
		return shown
	}
	return "\"" + text + "\""
}

// joinLaneItems is the worklist as the plan prints it, one item for each fragment that still stands somewhere
// and one for each moved cite. With sections, each line of the document is spelled in the copy that holds it.
func joinLaneItems(w joinLaneWork, sections *joinLaneSections) (hits, moves []joinLaneItem) {
	for _, h := range w.Hits {
		if len(h.At) == 0 {
			continue
		}
		var i joinLaneItem
		var at []string
		for _, s := range h.At {
			if sections != nil {
				s = sections.after(s)
			}
			i.files = append(i.files, s.File)
			at = append(at, s.File+":"+strconv.Itoa(s.Line))
		}
		text, _, _ := strings.Cut(h.Text, "\t") // the plan's item ends where the fragment's first tab stands
		i.text = "HIT " + joinLaneQuoted(text) + " at " + strings.Join(at, ", ")
		hits = append(hits, i)
	}
	for _, m := range w.Moved {
		to := "gone"
		if m.To > 0 {
			to = strconv.Itoa(m.To)
		}
		quote := ""
		if sections != nil {
			m, to, quote = sections.move(m, to)
		}
		moves = append(moves, joinLaneItem{
			text:  fmt.Sprintf("MOVED-CITE %s:%d  %s:%d -> %s%s", m.At.File, m.At.Line, m.Target, m.From, to, quote),
			files: []string{m.At.File, m.Target},
		})
	}
	return hits, moves
}

// joinLaneSections knows where each section copy stands in the document, before the repair and after it.
type joinLaneSections struct {
	document, copies string
	lines            []string
	parts            []joinLaneSection
}

// joinLaneSection is one part's range in the document as split and as assembled. An empty copy has no line.
type joinLaneSection struct {
	ordinal                       string
	first, last, afterOne, afterZ int
}

func joinLaneSectionsOf(in joinLaneIn) *joinLaneSections {
	s := &joinLaneSections{document: in.DocumentRel, copies: in.CopiesPath, lines: joinLines(in.Copies.Document)}
	at := 1
	for _, t := range in.Copies.Tiles {
		if t.Gap {
			at += t.Last - t.First + 1
			continue
		}
		p := joinLaneSection{t.Ordinal, t.First, t.Last, at, at + in.Copies.Lines[t.Ordinal] - 1}
		at = p.afterZ + 1
		s.parts = append(s.parts, p)
	}
	return s
}

func (s *joinLaneSections) isDocument(path string) bool {
	return joinRouteNames(path, s.document) || joinRouteNames(s.document, path)
}

func (s *joinLaneSections) copyOf(p joinLaneSection) string {
	return s.copies + "/" + p.ordinal + ".md"
}

// holds is the part holding a line of the assembled document, or, with before, of the document as split.
func (s *joinLaneSections) holds(line int, before bool) (joinLaneSection, bool) {
	for _, p := range s.parts {
		if a, z := p.afterOne, p.afterZ; !before && line >= a && line <= z || before && line >= p.first && line <= p.last {
			return p, true
		}
	}
	return joinLaneSection{}, false
}

// after spells a line of the assembled document in its copy. A line no copy holds stays as it is.
func (s *joinLaneSections) after(at joinLaneSpot) joinLaneSpot {
	if s.isDocument(at.File) {
		if p, ok := s.holds(at.Line, false); ok {
			return joinLaneSpot{s.copyOf(p), at.Line - p.afterOne + 1}
		}
	}
	return at
}

// move spells a moved cite in the copies: the citing line in the one that holds it now, the cited line in the
// one that held it before, the new line in that same copy or, when it left the copy, as a line of the document.
// quote is the citing line's text. A cite with an end in no copy keeps the document's lines.
func (s *joinLaneSections) move(m joinLaneMove, to string) (moved joinLaneMove, newTo, quote string) {
	if !s.isDocument(m.At.File) {
		return m, to, ""
	}
	if m.At.Line >= 1 && m.At.Line <= len(s.lines) {
		quote = " " + joinLaneQuoted(strings.ReplaceAll(strings.TrimSuffix(s.lines[m.At.Line-1], "\r"), "\t", " "))
	}
	by, ok := s.holds(m.At.Line, false)
	into, had := s.holds(m.From, true)
	if !ok || !had || !s.isDocument(m.Target) {
		return m, to, quote
	}
	if m.To > 0 {
		if now, ok := s.holds(m.To, false); ok && now.ordinal == into.ordinal {
			to = strconv.Itoa(m.To - into.afterOne + 1)
		} else {
			to = "doc:" + to
		}
	}
	return joinLaneMove{At: joinLaneSpot{s.copyOf(by), m.At.Line - by.afterOne + 1},
		Target: s.copyOf(into), From: m.From - into.first + 1, To: m.To}, to, quote
}
