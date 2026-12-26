package hooks

import (
	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// agentPollWaitEnv is how many seconds to wait for the call's own transcript line.
const agentPollWaitEnv = "AI_DLC_LISTAGENTS_WAIT"

// agentPollRow refuses a roster call that directly follows another with nothing arrived between them: the roster
// cannot have changed. A teammate is judged on its own transcript. A call whose transcript cannot be read
// goes through; a line of it that is not a JSON object is left out. What is on disk is judged first; only a call that would be refused waits for its own line, and is then
// judged again.
func agentPollRow(w base.World, p Payload) Answer {
	id, path, agent := agentPollFields(p.Raw)
	if p.ToolName != agentPollTool || id == "" || path == "" {
		return Answer{}
	}
	if agent != "" {
		path = record.TranscriptSubagentPath(path, agent)
	}
	most := agentPollSteps(w.Env(agentPollWaitEnv))
	size := -1
	for taken := 0; ; taken++ {
		data, err := w.FS.ReadFile(path)
		if err != nil {
			return Answer{}
		}
		if len(data) != size {
			size = len(data)
			lines, _ := record.TranscriptParse(data, record.TranscriptOptions{DropBlobs: true})
			repeat, own := agentPollJudge(lines, data, id)
			switch {
			case own && repeat:
				return Answer{Deny: agentPollReason}
			case own, taken == 0 && !repeat:
				return Answer{}
			}
		}
		if !agentPollAgain(taken, most, w.Now(), p.Deadline) {
			return Answer{}
		}
		w.Sleep(agentPollStep)
	}
}
