package record

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"

	"ai-dlc/internal/base"
)

const (
	// DecRulingLookupVerb finds the operator's standing ruling for a question header.
	DecRulingLookupVerb = "ruling lookup"
	// DecRulingCheckVerb judges every row of the record of standing rulings.
	DecRulingCheckVerb = "ruling check"
)

const decRulingSchemaDist = "core/schemas/operator-standing-rulings.json"

func decRulingLoadGrammar(w base.World) (*decRulingGrammar, error) {
	p, ok := OursPath(w, decRulingSchemaDist)
	if !ok {
		return nil, errors.New("the layout places no " + decRulingSchemaDist)
	}
	data, err := w.FS.ReadFile(p)
	if err != nil {
		return nil, fmt.Errorf("cannot read the schema: %w", err)
	}
	g, err := decRulingParseGrammar(data)
	if err != nil {
		return nil, fmt.Errorf("the schema %s: %w", p, err)
	}
	return g, nil
}

// decRulingPath is where a path of the schema is in the project.
func decRulingPath(w base.World, rel string) string {
	return filepath.Join(w.Root, filepath.FromSlash(rel))
}

// decRulingRead reads one file the schema names. Only a file that is not there is absent; one that cannot be
// read is an error, so that it is never taken for one that says nothing.
func decRulingRead(w base.World, rel string) (data []byte, present bool, err error) {
	data, err = w.FS.ReadFile(decRulingPath(w, rel))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("cannot read %s: %w", rel, err)
	}
	return data, true, nil
}

func decRulingReadLines(w base.World, rel string) (decRulingFile, error) {
	data, present, err := decRulingRead(w, rel)
	return decRulingFile{Present: present, Lines: decRulingLines(data)}, err
}

// decRulingLoad reads the record and what its rows cite, and judges it: the one judge of both verbs.
func decRulingLoad(w base.World) (g *decRulingGrammar, rec decRulingRecord, findings []base.Finding, err error) {
	if g, err = decRulingLoadGrammar(w); err != nil {
		return nil, rec, nil, err
	}
	data, _, err := decRulingRead(w, g.Record)
	if err != nil {
		return nil, rec, nil, err
	}
	rec = decRulingParse(g, data)
	var src decRulingSources
	requests, answers := decRulingNeeds(g, rec)
	if answers {
		if src.Answers, err = decRulingReadLines(w, g.Answers); err != nil {
			return nil, rec, nil, err
		}
	}
	if requests {
		if src.Requests, err = decRulingReadLines(w, g.Requests); err != nil {
			return nil, rec, nil, err
		}
		for _, rel := range g.Decisions {
			f, err := decRulingReadLines(w, rel)
			if err != nil {
				return nil, rec, nil, err
			}
			src.Decisions = append(src.Decisions, f)
		}
	}
	return g, rec, decRulingJudge(g, rec, src), nil
}

// decRulingRefuse is exit 2 with the reason on one line.
func decRulingRefuse(w base.World, verb, what string, err error) base.Result {
	return base.Refuse(w, "%s: %s%s", verb, what, strings.ReplaceAll(err.Error(), "\n", " "))
}

// DecRulingLookup is the verb: exit 0 and the row for exactly this header that is active, sourced and not
// past its last sprint; exit 1 for none; exit 2 with the findings when any row of the record is malformed,
// and when a row matched but the current sprint, or the row's last one, cannot be read.
func DecRulingLookup(w base.World, args []string) base.Result {
	if len(args) != 1 {
		return base.Usage(w, DecRulingLookupVerb)
	}
	g, rec, findings, err := decRulingLoad(w)
	if err != nil {
		return decRulingRefuse(w, DecRulingLookupVerb, "", err)
	}
	if len(findings) > 0 {
		return base.Result{Exit: 2, Findings: findings}
	}
	rows := decRulingCandidates(rec, args[0])
	if len(rows) == 0 {
		return base.Result{Exit: 1}
	}
	tree, err := SprintTree(w, w.Root)
	sprint := 0
	if err == nil {
		sprint, err = SprintNext(w, tree)
	}
	if err != nil {
		return decRulingRefuse(w, DecRulingLookupVerb, "cannot resolve the current sprint, so a row's expires: cannot be judged: ", err)
	}
	r, err := decRulingLive(rows, sprint)
	if err != nil {
		return decRulingRefuse(w, DecRulingLookupVerb, "", err)
	}
	if r == nil {
		return base.Result{Exit: 1}
	}
	text := decRulingText(g, r)
	fmt.Fprintln(w.Stdout, text)
	return base.Result{Values: map[string]string{
		"id":     r.ID,
		"ruling": r.Value[decRulingRuling],
		"source": r.Value[decRulingSource],
		"row":    text,
	}}
}

// DecRulingCheck is the verb: exit 0 and the number of rows when every row conforms and is sourced, a record
// that is absent or empty having none; exit 1 with the findings otherwise.
func DecRulingCheck(w base.World, args []string) base.Result {
	if len(args) != 0 {
		return base.Usage(w, DecRulingCheckVerb)
	}
	g, rec, findings, err := decRulingLoad(w)
	if err != nil {
		return decRulingRefuse(w, DecRulingCheckVerb, "", err)
	}
	if len(findings) > 0 {
		return base.Result{Exit: 1, Findings: findings}
	}
	fmt.Fprintf(w.Stdout, "%s: ok (%d row(s)) in %s\n", DecRulingCheckVerb, len(rec.Rows), base.ShownName(decRulingPath(w, g.Record)))
	return base.Result{}
}

func init() {
	base.Register(base.Verb{Name: DecRulingLookupVerb, Usage: "<header>", Run: DecRulingLookup})
	base.Register(base.Verb{Name: DecRulingCheckVerb, Usage: "", Run: DecRulingCheck})
}
