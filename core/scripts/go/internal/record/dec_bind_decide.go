package record

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// The binding: the literal a decision block's (Recommended) line must carry for the record it releases.

var (
	decSprintTokRe = regexp.MustCompile(`(?:^|[^A-Za-z0-9])([Ss][0-9]+)`)
	decStoryTokRe  = regexp.MustCompile(`story-[0-9]+[.0-9-]*[0-9]`)
	decLRRe        = regexp.MustCompile(`^LR-S[0-9].*-[0-9]`)
	decRouteRe     = regexp.MustCompile(`^S[0-9]`)
)

// decBound is what decBind answers: the literals, or a refusal line, or a usage message. Exactly one is set.
type decBound struct {
	Lits    []string
	Refusal string
	Usage   string
}

const decCutHeader = 80 // a caller that prints a header cut short is held to that prefix, from this length up

func decStripHeader(k string) string {
	return strings.TrimPrefix(strings.TrimPrefix(k, "## "), "### ")
}

func decHex(s string) bool {
	for _, c := range []byte(s) {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

// decSuppressToken is what a suppression's literal names: the sprint, else the story id, else the whole header.
func decSuppressToken(key string) string {
	if m := decSprintTokRe.FindStringSubmatch(key); m != nil {
		return m[1]
	}
	if m := decStoryTokRe.FindString(key); m != "" {
		return m
	}
	return key
}

// decBind computes the literals for a kind and its targets. literal is true at proceed, where no record
// names the decision yet and the caller gives the literal itself.
func decBind(kind string, targets []string, literal bool, id string, entries []DecEntry) decBound {
	all := strings.Join(targets, " ")
	n := len(targets)
	for _, t := range targets {
		if t == "" {
			return decBound{Refusal: "TIMED-UNBOUND an empty target; the (Recommended) line must carry: " + kind + " " + all}
		}
	}
	usage := func(text string) decBound { return decBound{Usage: text} }
	if literal {
		switch {
		case kind == "ENTRY":
			return usage("at proceed no record names the decision yet; --release takes the literal itself: RESOLVE <header>, WAIVE <header> or SUPPRESS <catalog> <check> <S<N>, story id or header>")
		case kind == "SUPPRESS" && n == 3:
			return decBound{Lits: []string{"SUPPRESS " + all}}
		case (kind == "RESOLVE" || kind == "WAIVE") && n == 1:
			key := decStripHeader(targets[0])
			for _, e := range entries {
				if e.Text[0] == "## "+key || e.Text[0] == "### "+key {
					return decBound{Lits: []string{kind + " " + key}}
				}
			}
			return decBound{Refusal: `TIMED-UNBOUND no entry is headed "` + key + `"; ` + kind + " takes the whole header line"}
		}
	}
	switch {
	case kind == "ENTRY" && n == 1:
		return decBindEntry(decStripHeader(targets[0]), id, entries)
	case kind == "CORE-EDIT":
		if n == 0 {
			return decBound{Refusal: "TIMED-UNBOUND the (Recommended) line must carry: CORE-EDIT <path>, one per path"}
		}
		var lits []string
		for _, t := range targets {
			lits = append(lits, "CORE-EDIT "+t)
		}
		return decBound{Lits: lits}
	case kind == "NONE" && n == 0:
		return usage("--release NONE belongs to proceed, for a decision no program reads")
	case kind == "WAIVE" && n == 2, kind == "AUTHORIZE" && n == 1, kind == "HOLD" && n == 1,
		kind == "AUDIT-PAST" && n == 1, kind == "DECLARE" && n == 2:
		return decBound{Lits: []string{kind + " " + all}}
	case kind == "RULING":
		if i := strings.Index(all, " in "); i > 0 && i+4 < len(all) {
			return decBound{Lits: []string{"RULING " + all}}
		}
		return usage("RULING takes <finding id> in <record>/<part>, or in <record>.md")
	case kind == "ROUTE" && n == 2:
		if (targets[0] == "retro" || targets[0] == "next") && decRouteRe.MatchString(targets[1]) {
			return decBound{Lits: []string{"ROUTE " + all}}
		}
		return usage("ROUTE takes retro|next and S<N>")
	case kind == "PULL" && n == 2:
		switch targets[0] {
		case "Keep", "Delete", "Theirs", "Ours", "Blend":
		default:
			return usage("PULL takes Keep, Delete, Theirs, Ours or Blend")
		}
		if !decHex(targets[1]) {
			return usage("PULL takes a 64-hex digest")
		}
		return decBound{Lits: []string{"PULL " + all}}
	case kind == "MERGE" && n == 2:
		if !decHex(targets[1]) || len(targets[1]) != 40 {
			return usage("MERGE takes a 40-hex head sha")
		}
		return decBound{Lits: []string{"MERGE #" + strings.TrimPrefix(targets[0], "#") + " " + targets[1]}}
	case (kind == "Confirm" || kind == "Strike" || kind == "Reword") && n == 1:
		if decLRRe.MatchString(targets[0]) {
			return decBound{Lits: []string{kind + " " + targets[0]}}
		}
		return usage(kind + " takes an LR-S<N>-<m> id")
	case kind == "Confirm" && n == 3:
		if targets[0] != "scope" {
			return usage("Confirm takes an LR id, or scope S<N> <hash>")
		}
		return decBound{Lits: []string{"Confirm " + all}}
	}
	return usage("--release " + kind + " takes other targets; the usage names each form")
}

// decBindEntry is the literal for the terminal entry that names the decision: it follows the entry's status.
func decBindEntry(key, id string, entries []DecEntry) decBound {
	var lit string
	for _, e := range entries {
		if e.Names != id {
			continue
		}
		if e.Key != key && !(utf8.RuneCountInString(key) >= decCutHeader && strings.HasPrefix(e.Key, key)) {
			continue
		}
		switch e.Status {
		case "SUPPRESSED":
			catalog := e.Catalog
			if catalog == "" {
				catalog = "core"
			}
			tok := decSuppressToken(e.Key)
			if e.Check == "" {
				return decBound{Refusal: "TIMED-UNBOUND the entry names no **Suppresses:** check; the (Recommended) line must carry: SUPPRESS " + catalog + " <check> " + tok}
			}
			lit = "SUPPRESS " + catalog + " " + e.Check + " " + tok
		case "OVERRIDDEN":
			lit = "WAIVE " + e.Key
		case "RESOLVED", "DECIDED_AUTONOMOUSLY":
			lit = "RESOLVE " + e.Key
		default:
			st := e.Status
			if st == "" {
				st = "without a status"
			}
			return decBound{Refusal: `TIMED-UNBOUND the entry "` + e.Key + `" is ` + st + ", not RESOLVED, OVERRIDDEN or SUPPRESSED"}
		}
	}
	if lit == "" {
		return decBound{Refusal: `TIMED-UNBOUND no entry headed "` + key + `" carries **Timed decision:** ` + id}
	}
	return decBound{Lits: []string{lit}}
}
