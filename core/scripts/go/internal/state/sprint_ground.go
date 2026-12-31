package state

import (
	"fmt"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
)

func init() {
	base.Register(base.Verb{Name: record.SprintSetVerb, Usage: record.SprintSetUsage, Run: SprintSet})
}

// SprintSet is the verb `sprint set`. It is registered here, where both readers are in reach that prove an id was listed
// in error.
func SprintSet(w base.World, args []string) base.Result {
	return record.SprintSet(w, args, sprintGround)
}

// sprintGround proves one of two grounds from the files of the tree that is written: the id is no acceptance
// criterion of the story, or the newest gate-2 verdict of the story records it as met.
func sprintGround(w base.World, a record.SprintSetGroundAsk) (g record.SprintSetGround, err error) {
	story := a.Tree + "/" + a.File
	data, err := base.ReadPlain(w.FS, story)
	if err != nil {
		return g, fmt.Errorf("cannot read %s: %w", base.ShownName(story), err)
	}
	read := []round.QARead{{Path: story, Data: data}}
	line, none, err := sprintGroundStory(a.File, data, a.ID)
	if err != nil {
		return g, err
	}
	var met round.QAMet
	if none != "" {
		if met, err = round.QAMetAt(w, a.Tree, a.Sprint, story, a.ID); err != nil {
			return g, err
		}
		read = append(read, met.Read...)
	}
	g = sprintGroundSay(a, line, none, met)
	for _, r := range read {
		g.Read = append(g.Read, record.SprintSetRead(r))
	}
	return g, nil
}
