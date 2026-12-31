package checks

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// SuppressVerb is the rule on permissions to go past a failing check: each has a lifetime, and a closed entry
// does not close a check that still fails.
const SuppressVerb = "check suppressions"

func init() {
	base.Register(base.Verb{
		Name:  SuppressVerb,
		Usage: "--escalations <file> [--gate-metrics <file>] [--enforcement-map <file>]",
		Run:   Suppress,
	})
}

// suppressParse reads the verb's arguments; why is what is wrong with them.
func suppressParse(args []string) (o SuppressOptions, why string) {
	into := map[string]*string{"--escalations": &o.Escalations, "--gate-metrics": &o.GateMetrics, "--enforcement-map": &o.EnforcementMap}
	for i := 0; i < len(args); i += 2 {
		p, ok := into[args[i]]
		switch {
		case !ok:
			return o, fmt.Sprintf("unknown argument %q", args[i])
		case i+1 == len(args) || args[i+1] == "":
			return o, args[i] + " needs a file"
		case *p != "":
			return o, args[i] + " is given twice"
		}
		*p = args[i+1]
	}
	if o.Escalations == "" {
		return o, "--escalations <file> is required"
	}
	return o, ""
}

// Suppress is the verb. Exit 0 nothing wrong; 0 with SKIP empty when there is no escalation file, or only a
// blank one, with no archive beside it and no gate row that needs an entry; 1 a finding; 2 an input could not
// be read. The clock is the World's.
func Suppress(w base.World, args []string) base.Result {
	res, _ := suppressRuleRun(w, args, nil, suppressOwn{})
	return res
}

// suppressRuleRun is one run of the rule. repaired is the core checks whose expired suppression is set aside.
func suppressRuleRun(w base.World, args, repaired []string, own suppressOwn) (base.Result, []SuppressAside) {
	if len(args) == 0 {
		return base.Usage(w, SuppressVerb), nil
	}
	refuse := func(why any) base.Result { return checksRefuse(w, "%s: %v; nothing was judged", SuppressVerb, why) }
	o, why := suppressParse(args)
	if why != "" {
		return refuse(why), nil
	}
	at, text, there, err := suppressEscalations(w, o.Escalations)
	if err != nil {
		return refuse(err), nil
	}
	places := suppressPlaces{Escalations: o.Escalations, Archive: suppressArchivePath(at)}
	oldText, archived, err := suppressReadFile(w, places.Archive)
	if err != nil {
		return refuse(checksErrorf("the escalation archive cannot be read: %w", err)), nil
	}
	c := suppressCase{Limit: suppressLimit(w.Now()), Repaired: repaired, Own: own}
	if c.Timeline, err = suppressReadTimeline(w, o.GateMetrics); err != nil {
		return refuse(err), nil
	}
	if o.GateMetrics != "" && !c.Timeline.Found {
		return refuse(checksErrorf("the gate metrics %s are not there", o.GateMetrics)), nil
	}
	places.Metrics = c.Timeline.Path

	if strings.Trim(string(text), suppressBlanks) == "" {
		state := "is blank"
		if !there {
			state = "is not there"
		}
		if !archived && len(c.Timeline.owing()) == 0 {
			checksSay(w.Stderr, "%s: EXAMINED NOTHING: %s %s, no archive is beside it and no gate row needs an entry\n", SuppressVerb, o.Escalations, state)
			return base.Result{Status: "SKIP", Reason: "empty", Values: suppressCounts{Gates: c.Timeline.Gates}.values()}, nil
		}
		checksSay(w.Stderr, "NOTE %s %s; the gate rows are still judged\n", o.Escalations, state)
	}

	if c.Catalog, places.Map, err = suppressReadCatalog(w, o.EnforcementMap); err != nil {
		return refuse(err), nil
	}
	doc, err := record.SuppressEntriesParse(text)
	if err != nil {
		return refuse(checksErrorf("%s: %w", o.Escalations, err)), nil
	}
	old, err := suppressParseArchive(oldText)
	if err != nil {
		return refuse(checksErrorf("%s: %w", places.Archive, err)), nil
	}
	c.Table = append(suppressTable(doc, false), suppressTable(old, true)...)
	suppressResolveTimed(c.Table, doc, old)
	if why := c.targetDoubt(); why != "" {
		return refuse(why), nil
	}

	rep := suppressJudgeAll(c, places)
	for _, n := range rep.Notes {
		checksSay(w.Stderr, "%s", n)
	}
	fmt.Fprintf(w.Stdout, "%s: %s\n", SuppressVerb, rep.Counts.line())
	res := base.Result{Findings: rep.Findings, Values: rep.Counts.values()}
	if len(rep.Findings) > 0 {
		res.Exit = 1
	}
	return res, rep.Aside
}
