package release

import (
	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/round"
)

// repoMapRulesD is the rules on the enforcement map's own ids and words, and on two sets a program owns.
func repoMapRulesD() []repoMapRule {
	return []repoMapRule{
		{IDs: []string{"I1", "I2", "I6"}, Judge: func(t *repoTree) ([]base.Finding, error) {
			gate, err := t.text(repoGateFile)
			if err != nil {
				return nil, err
			}
			m, err := checks.AdjudReadMap(t.w, "")
			if err != nil {
				return nil, err
			}
			return repoCatalog(gate, m)
		}},
		{IDs: []string{"I93"}, Judge: repoVerdictReaders},
		{IDs: []string{"I46"}, Judge: func(t *repoTree) ([]base.Finding, error) {
			page, err := t.text(repoExtReadme)
			if err != nil {
				return nil, err
			}
			return repoKinds(page, checks.LayerKinds)
		}},
		{IDs: []string{"I72"}, Judge: func(t *repoTree) ([]base.Finding, error) {
			page, err := t.text(repoClassPage)
			if err != nil {
				return nil, err
			}
			return repoClassKeys(page, checks.CloseTrunkClassKeys())
		}},
		{IDs: []string{"I101"}, Judge: func(t *repoTree) ([]base.Finding, error) {
			role, err := t.text(repoAdversary)
			if err != nil {
				return nil, err
			}
			return repoMajorCeiling(role, round.ConvMajorExitCeiling)
		}},
	}
}

func repoVerdictReaders(t *repoTree) ([]base.Finding, error) {
	m, err := checks.AdjudReadMap(t.w, "")
	if err != nil {
		return nil, err
	}
	texts := map[string]*string{}
	for _, r := range m.EmptySubjectVerdict.Readers {
		there, err := t.has(r)
		if err != nil {
			return nil, err
		}
		if there {
			s, err := t.text(r)
			if err != nil {
				return nil, err
			}
			texts[r] = &s
		}
	}
	return repoEmptyVerdict(m.EmptySubjectVerdict, texts)
}
