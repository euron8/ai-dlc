package release

import (
	"bytes"
	"errors"
	"io"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/record"
)

// The values these rules take from the units that own them. Each is a variable so that a test can put its own
// in place; nothing else sets one.

// repoCut is how much of a skill file is attached again after a compaction: a window in tokens and the bytes a
// token stands for.
type repoCut struct{ Window, Divisor int }

var repoSeamC5 = func() repoCut {
	return repoCut{Window: checks.ReattachWindowDefault, Divisor: checks.ReattachDivisorDefault}
}

// repoLayer is the consumer layer as its audits know it: the rule files they read, where the band of ids kept
// for a consumer starts (a number, and the letter that opens a word), and the reading of the layer contract.
type repoLayer struct {
	Corpus          func(w base.World) ([]string, error)
	BandFloor       int
	BandAlphaPrefix string
	Clauses         func(text string) ([]checks.LayerClause, error)
	TopLevel        func(text string) (map[string]string, error)
}

var repoSeamC6 = func() repoLayer {
	return repoLayer{Corpus: checks.RulefileCorpus, BandFloor: checks.LayerBandFloor, BandAlphaPrefix: checks.LayerBandAlphaPrefix,
		Clauses: checks.LayerClauses, TopLevel: checks.LayerTopLevel}
}

// repoSeamC4 is whether a commit subject is the one the anchors schema licenses, and what is wrong with an
// anchors file.
var repoSeamC4 = func(w base.World) (licensed func(subject string) bool, problems func(rel string) ([]string, error), err error) {
	schema, err := record.CloseAnchorsLoadSchema(w)
	if err != nil {
		return nil, nil, err
	}
	if !schema.HasBackfill {
		return nil, nil, errors.New("the anchors schema licenses no backfill commit")
	}
	subject, err := record.CloseAnchorsCompile(schema.BackfillSubject)
	if err != nil {
		return nil, nil, err
	}
	return subject.Match, func(rel string) ([]string, error) {
		quiet, said := w, &bytes.Buffer{}
		quiet.Stdout, quiet.Stderr = io.Discard, said
		r := checks.CloseAuditAnchors(quiet, []string{repoAt(w, rel)})
		if r.Exit > 1 || r.Exit == 1 && len(r.Findings) == 0 {
			return nil, errors.New("the anchors file is not judged: " + base.TrimSpaceC(said.String()))
		}
		var out []string
		for _, f := range r.Findings {
			out = append(out, f.Text)
		}
		return out, nil
	}, nil
}
