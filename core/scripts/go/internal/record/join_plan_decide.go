package record

import (
	"strconv"
	"strings"
)

// JoinPlanName is the plan's file name in a repair directory.
const JoinPlanName = "." + "join-plan"

// The words the plan's lines open with.
const (
	JoinPlanJoined       = "JOINED: "
	JoinPlanEscalated    = "ESCALATED-COUNT: "
	JoinPlanCross        = "CROSS-COUNT: "
	JoinPlanLanes        = "LANE-COUNT: "
	JoinPlanFanins       = "FANIN-COUNT: "
	JoinPlanWorklist     = "WORKLIST-COUNT: "
	JoinPlanArtifact     = "LANE-ARTIFACT: "
	JoinPlanArtifactPath = "LANE-ARTIFACT-PATH: "
	JoinPlanSections     = "LANE-SECTIONS: "
	JoinPlanEdges        = "LANE-EDGES: "
	JoinPlanLaneWord     = "LANE: "
	JoinPlanLaneItemWord = "LANE-ITEM: "
	JoinPlanFaninWord    = "FANIN: "
	JoinPlanCrossWord    = "CROSS: "
	JoinPlanFileWord     = "PLAN-FILE: "
)

// JoinPlanCount is one of the plan's counts. OK is false when the plan has no such line, or one that holds
// something other than a number.
type JoinPlanCount struct {
	N  int
	OK bool
}

// JoinPlanLane is one serial lane: its number, the files it owns and the parts that edited them.
type JoinPlanLane struct {
	N            int
	Files, Parts []string
}

// JoinPlanItem is one piece of serial work. Lane is the lane that owns it, 0 for the fan-in. Cross is true for
// a routed finding, and Token is then the finding's key as the route file spells it.
type JoinPlanItem struct {
	Lane  int
	Text  string // the line after its lane or fan-in word
	Cross bool
	Token string
}

// JoinPlan is what a join printed about the serial work that follows it.
type JoinPlan struct {
	Lines []string // from the JOINED: line on, as written; every line when there is none

	Record string // the joined record's path; "" with no JOINED: line
	Facts  string // the rest of that line

	Escalated, Cross, Lanes, Fanins, Worklist JoinPlanCount

	// Artifact and Pass name the lane round; both are "" when the plan opens none.
	Artifact, Pass string
	ArtifactPath   string
	Sections       string
	Edges          string

	Lane      []JoinPlanLane
	LaneItems []JoinPlanItem
	Fanin     []JoinPlanItem
	// Unread is each LANE: and LANE-ITEM: line whose number or form cannot be read. A caller that deals work from the
	// plan refuses a plan with one: the lane it names is not in Lane or LaneItems.
	Unread []string

	PlanFile string // only in a join's own output, which names the file; "" in the file itself
}

// JoinPlanBytes is the plan file's content, and what the join prints: one line end after each line.
func JoinPlanBytes(lines []string) []byte {
	if len(lines) == 0 {
		return nil
	}
	return []byte(strings.Join(lines, "\n") + "\n")
}

// JoinPlanFileLine is the line that names the plan file, printed after the plan and never in it.
func JoinPlanFileLine(dir string) string { return JoinPlanFileWord + dir + "/" + JoinPlanName }

// JoinPlanParse reads a plan file, or the whole output of a join. Of a line that may stand once, the first
// counts; of PLAN-FILE:, the last.
func JoinPlanParse(data []byte) (p JoinPlan) {
	p.Lines = partSectionLines(data)
	for i, l := range p.Lines {
		if strings.HasPrefix(l, JoinPlanJoined) {
			p.Lines = p.Lines[i:]
			p.Record, p.Facts = joinPlanRecord(l[len(JoinPlanJoined):])
			break
		}
	}
	seen := map[string]bool{}
	once := func(l, word string) (string, bool) {
		if seen[word] || !strings.HasPrefix(l, word) {
			return "", false
		}
		seen[word] = true
		return l[len(word):], true
	}
	counts := []struct {
		word string
		to   *JoinPlanCount
	}{{JoinPlanEscalated, &p.Escalated}, {JoinPlanCross, &p.Cross}, {JoinPlanLanes, &p.Lanes},
		{JoinPlanFanins, &p.Fanins}, {JoinPlanWorklist, &p.Worklist}}
	texts := []struct {
		word string
		to   *string
	}{{JoinPlanArtifactPath, &p.ArtifactPath}, {JoinPlanSections, &p.Sections}, {JoinPlanEdges, &p.Edges}}
	for _, l := range p.Lines {
		for _, c := range counts {
			if v, ok := once(l, c.word); ok {
				c.to.N, c.to.OK = joinPlanNumber(v)
			}
		}
		for _, t := range texts {
			if v, ok := once(l, t.word); ok {
				*t.to = v
			}
		}
		if p.Artifact == "" && strings.HasPrefix(l, JoinPlanArtifact) {
			f := strings.Split(l[len(JoinPlanArtifact):], " ")
			if len(f) == 3 && f[0] != "" && f[1] == "--pass" && f[2] != "" {
				p.Artifact, p.Pass = f[0], f[2]
			}
		}
		if v, ok := strings.CutPrefix(l, JoinPlanLaneWord); ok {
			had := len(p.Lane)
			if n, files, ok := strings.Cut(v, " files:"); ok {
				if num, ok := joinPlanNumber(n); ok {
					lane := JoinPlanLane{N: num}
					if at := strings.LastIndex(files, " parts:"); at >= 0 {
						lane.Parts = joinPlanWords(files[at+len(" parts:"):])
						files = files[:at]
					}
					lane.Files = joinPlanWords(files)
					p.Lane = append(p.Lane, lane)
				}
			}
			if len(p.Lane) == had {
				p.Unread = append(p.Unread, l)
			}
		}
		if v, ok := strings.CutPrefix(l, JoinPlanLaneItemWord); ok {
			had := len(p.LaneItems)
			if n, text, ok := strings.Cut(v, " "); ok {
				if num, ok := joinPlanNumber(n); ok {
					p.LaneItems = append(p.LaneItems, joinPlanItem(num, text))
				}
			}
			if len(p.LaneItems) == had {
				p.Unread = append(p.Unread, l)
			}
		}
		if v, ok := strings.CutPrefix(l, JoinPlanFaninWord); ok {
			p.Fanin = append(p.Fanin, joinPlanItem(0, v))
		}
		if v, ok := strings.CutPrefix(l, JoinPlanFileWord); ok {
			p.PlanFile = v
		}
	}
	return p
}

// joinPlanRecord splits a JOINED: line: a path holding a space ends where its extension meets the facts.
func joinPlanRecord(s string) (path, facts string) {
	at := strings.Index(s, ".md (")
	if at >= 0 {
		at += len(".md")
	} else if at = strings.Index(s, " "); at < 0 {
		return s, ""
	}
	return s[:at], s[at+1:]
}

func joinPlanItem(lane int, text string) JoinPlanItem {
	it := JoinPlanItem{Lane: lane, Text: text}
	if v, ok := strings.CutPrefix(text, JoinPlanCrossWord); ok {
		it.Token, _, _ = strings.Cut(v, " ")
		it.Cross = true
	}
	return it
}

func joinPlanNumber(s string) (int, bool) {
	if !PartDigits(s) {
		return 0, false
	}
	n, err := strconv.Atoi(s)
	return n, err == nil
}

func joinPlanWords(s string) (out []string) {
	for _, f := range strings.Split(s, " ") {
		if f != "" {
			out = append(out, f)
		}
	}
	return out
}
