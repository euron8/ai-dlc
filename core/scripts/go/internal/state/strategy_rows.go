package state

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// The strategy verbs.
const (
	StrategyRowsVerb         = "strategy rows"
	StrategyBindVerb         = "strategy bind"
	StrategyCheckVerb        = "strategy check"
	StrategySelfCheckVerb    = "strategy self-check"
	StrategyHandoffCheckVerb = "strategy handoff-check"
)

func init() {
	const std = "--sprint <N> --stories-dir <dir> [--letters <story id>:AC<label>=<k>]..."
	base.Register(base.Verb{Name: StrategyRowsVerb, Run: StrategyRows, Usage: std})
	base.Register(base.Verb{Name: StrategyBindVerb, Run: StrategyBind, Usage: std})
	base.Register(base.Verb{Name: StrategyCheckVerb, Run: StrategyCheck, Usage: std + " --strategy <file>"})
	base.Register(base.Verb{Name: StrategySelfCheckVerb, Run: StrategySelfCheck,
		Usage: "--sprint <N> --stories-dir <dir> [--spec <dir> --prd <file> [--spine <file>] [--spine-lint <file>] [--locked-requirements <file>]] [--series <prefix> [--transcript-dir <dir>] [--transcript <file>]]"})
	base.Register(base.Verb{Name: StrategyHandoffCheckVerb, Run: StrategyHandoffCheck, Usage: "--story <file>"})
}

// strategyArgs reads flags that each take a value. names holds each flag and whether it must be given; many
// is the one flag that may stand more than once, "" for none. An unknown word, a flag with no value or with an
// empty one, and one given twice are refused.
func strategyArgs(args []string, names map[string]bool, many string) (vals map[string]string, list []string, ok bool) {
	vals = map[string]string{}
	for ; len(args) > 0; args = args[2:] {
		if len(args) < 2 || args[1] == "" {
			return nil, nil, false
		}
		name, val := args[0], args[1]
		if _, known := names[name]; !known {
			return nil, nil, false
		}
		if name == many {
			list = append(list, val)
			continue
		}
		if _, twice := vals[name]; twice {
			return nil, nil, false
		}
		vals[name] = val
	}
	for name, must := range names {
		if must && vals[name] == "" {
			return nil, nil, false
		}
	}
	return vals, list, strategyDigits(vals["--sprint"])
}

// strategyListed reads every story file of a directory: the plain files, links followed, whose names end in
// `.md` and begin with no dot, in name order.
func strategyListed(w base.World, dir string) (files []strategyFile, err error) {
	names, err := w.FS.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	for _, n := range names {
		if !strings.HasSuffix(n, ".md") || strings.HasPrefix(n, ".") {
			continue
		}
		p := dir + "/" + n
		in, err := w.FS.Stat(p)
		if err != nil {
			return nil, err
		}
		if !in.IsRegular {
			continue
		}
		data, err := w.FS.ReadFile(p)
		if err != nil {
			return nil, err
		}
		files = append(files, strategyFile{Path: p, Data: data})
	}
	return files, nil
}

// strategySetup is what the three row verbs begin with.
type strategySetup struct {
	Vals    map[string]string
	Sprint  string
	Counts  strategyCounts
	Stories []strategyStory
	Files   map[string][]byte // by path
}

// strategyRefused answers exit 1 with findings.
func strategyRefused(outcome string, bad []base.Finding) *base.Result {
	r := base.Result{Exit: 1, Findings: bad, Values: map[string]string{"outcome": outcome}}
	if outcome == StrategyOutcomeRefused {
		r.Values["refused"] = strategyPaths(bad)
	}
	return &r
}

// strategyOpen reads the arguments and the stories. end is the answer when the verb stops here: on bad
// arguments, a directory that cannot be read, no story, or a file that cannot be read as one.
func strategyOpen(w base.World, verb string, args []string, extra string) (s strategySetup, end *base.Result) {
	names := map[string]bool{"--sprint": true, "--stories-dir": true, "--letters": false}
	if extra != "" {
		names[extra] = true
	}
	vals, letters, ok := strategyArgs(args, names, "--letters")
	if !ok {
		r := base.Usage(w, verb)
		return s, &r
	}
	counts, why := strategyReadCounts(letters)
	if why != "" {
		r := base.Refuse(w, "%s: %s", verb, why)
		return s, &r
	}
	dir := vals["--stories-dir"]
	files, err := strategyListed(w, dir)
	if err != nil {
		r := base.Refuse(w, "%s: %v", verb, base.ShownName(err.Error()))
		return s, &r
	}
	stories, bad := strategyStories(files)
	if len(bad) > 0 {
		for _, st := range stories {
			if st.Text.Open == 0 {
				bad = append(bad, strategyUnderived(st)...)
			}
		}
		return s, strategyRefused(StrategyOutcomeRefused, bad)
	}
	if len(stories) == 0 {
		return s, strategyRefused(StrategyOutcomeNoStory, []base.Finding{strategyRefusal(dir, 0, "no story file with a frontmatter id in this directory")})
	}
	for _, name := range strategyUnused(counts, stories) {
		fmt.Fprintf(w.Stderr, "%s: --letters %s: no story has this criterion; not used\n", verb, name)
	}
	s = strategySetup{Vals: vals, Sprint: vals["--sprint"], Counts: counts, Stories: stories, Files: map[string][]byte{}}
	for _, f := range files {
		s.Files[f.Path] = f.Data
	}
	return s, nil
}

// underived answers when the rows of any story cannot be derived.
func (s strategySetup) underived() *base.Result {
	var bad []base.Finding
	for _, st := range s.Stories {
		bad = append(bad, strategyUnderived(st)...)
	}
	if len(bad) == 0 {
		return nil
	}
	return strategyRefused(StrategyOutcomeRefused, bad)
}

// StrategyRows is the verb: it prints the mapping rows the stories' acceptance criteria give, in story order,
// and nothing else on Stdout. When any story is refused it prints no row.
func StrategyRows(w base.World, args []string) base.Result {
	s, end := strategyOpen(w, StrategyRowsVerb, args, "")
	if end == nil {
		end = s.underived()
	}
	if end != nil {
		return *end
	}
	for _, l := range strategyMapping(s.Sprint, s.Stories, s.Counts) {
		fmt.Fprintln(w.Stdout, l)
	}
	return base.Result{Values: map[string]string{"outcome": StrategyOutcomeListed}}
}
