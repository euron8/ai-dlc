package round

import (
	"slices"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// The files the `edit:` lines of a repair part cite. A cited token is a run of path letters that ends in a
// document extension; a line number, prose and backticks around it are no part of it.

// joinCiteTokenRE takes the longest extension: `a.jsonl` is one token.
var joinCiteTokenRE = func() *regexp.Regexp {
	re := regexp.MustCompile(`[A-Za-z0-9_./-]+[.](md|json|jsonl|yaml|yml|txt|csv)`)
	re.Longest()
	return re
}()

// joinCitePlace is how a cited path is turned into the spelling the write ledger uses.
type joinCitePlace struct {
	Parent         string // the state directory's parent with a slash at its end, as the caller spells it
	ParentPhysical string // the same with no link in it
	Subject        bool   // a subject round: a path from the project root is taken too
	SubjectRel     string // the state directory from the project root
	StateName      string // the state directory's own name
}

// joinCiteLedger is a cited token in the ledger's spelling.
func joinCiteLedger(at joinCitePlace, token string) string {
	t := strings.TrimPrefix(strings.TrimPrefix(token, at.Parent), at.ParentPhysical)
	if at.Subject && at.SubjectRel != "" {
		if rest, ok := strings.CutPrefix(t, at.SubjectRel+"/"); ok {
			t = at.StateName + "/" + rest
		}
	}
	return t
}

// joinCiteTokens is every token an `edit:` line names, in order, as written less doubled slashes.
func joinCiteTokens(line string) []string {
	found := joinCiteTokenRE.FindAllString(joinAfterColon(line), -1)
	for i, t := range found {
		found[i] = joinSrcSqueeze(t)
	}
	return found
}

// joinCiteEscalatedKey says whether a disposition line escalates its entry.
func joinCiteEscalatedKey(line string) bool {
	return strings.HasPrefix(strings.TrimLeft(joinStrip(joinAfterColon(base.LowerASCII(line)), "*_`"), base.Blanks), "escalat")
}

// joinCitePart is one part's cited tokens in the ledger's spelling, ordered by the spelling the part uses.
type joinCitePart struct {
	Part   string
	Tokens []string
}

// joinCiteParts reads the tokens each part's `edit:` lines cite. An escalated entry cites nothing, and neither
// does a value that names no write.
func joinCiteParts(parts []joinFile, at joinCitePlace) []joinCitePart {
	var out []joinCitePart
	for _, p := range parts {
		var all, held []string
		escalated := false
		flush := func() {
			if !escalated {
				all = append(all, held...)
			}
			held, escalated = nil, false
		}
		for _, l := range joinFieldLines(p.Data) {
			switch {
			case joinFieldHeadingRE.MatchString(l):
				flush()
			case JoinDispositionKey(l):
				escalated = joinCiteEscalatedKey(l)
			case joinFieldEditRE.MatchString(l) && !joinFieldNoedit(joinFieldVal(l)):
				held = append(held, joinCiteTokens(l)...)
			}
		}
		flush()
		slices.Sort(all)
		all = slices.Compact(all)
		for i, t := range all {
			all[i] = joinCiteLedger(at, t)
		}
		out = append(out, joinCitePart{Part: p.Name, Tokens: all})
	}
	return out
}

// joinCiteEsc is one file an escalated entry's `edit:` names. Key is the part's base name, a space and the
// entry's heading; Token is as the part spells it, "-" for an entry that names none.
type joinCiteEsc struct{ Key, Token string }

// joinCiteEscalated reads the files one part's escalated entries name, outside code fences.
func joinCiteEscalated(name string, data []byte) []joinCiteEsc {
	var (
		out              []joinCiteEsc
		held             []string
		heading          string
		escalated, fence bool
	)
	flush := func() {
		if escalated {
			if len(held) == 0 {
				held = []string{"-"}
			}
			for _, t := range held {
				out = append(out, joinCiteEsc{Key: joinBase(name) + " " + heading, Token: t})
			}
		}
		held, escalated = nil, false
	}
	for _, l := range joinFieldLines(data) {
		if t := strings.TrimLeft(l, base.Blanks); strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			fence = !fence
			continue
		}
		switch {
		case fence:
		case joinFieldHeadingRE.MatchString(l):
			flush()
			heading = strings.NewReplacer("\t", " ", "\r", " ").Replace(joinFieldHashesRE.ReplaceAllString(l, ""))
			heading = strings.Trim(heading, " \t`")
		case JoinDispositionKey(l):
			escalated = joinCiteEscalatedKey(l)
		case joinFieldEditRE.MatchString(l):
			held = append(held, joinCiteTokens(l)...)
		}
	}
	flush()
	return out
}
