package record

import (
	"errors"
	"io/fs"
	"path/filepath"

	"ai-dlc/internal/base"
)

// TranscriptSubagentMeta reads the meta file of one teammate. A missing file is an error wrapping
// fs.ErrNotExist.
func TranscriptSubagentMeta(w base.World, transcript, agentID string) (TranscriptSubagent, error) {
	path := TranscriptSubagentMetaPath(transcript, agentID)
	data, err := w.FS.ReadFile(path)
	if err != nil {
		return TranscriptSubagent{AgentID: agentID}, err
	}
	s, ok := TranscriptSubagentParse(agentID, data)
	if !ok {
		return s, errors.New(base.ShownName(path) + ": not a JSON object")
	}
	return s, nil
}

// TranscriptSubagents reads the meta file of every teammate the session started, in name order. malformed
// names the meta files that are not a JSON object. A session that started none has no directory: an error
// wrapping fs.ErrNotExist. A meta file that cannot be read is an error.
func TranscriptSubagents(w base.World, transcript string) (all []TranscriptSubagent, malformed []string, err error) {
	dir := TranscriptSubagentDir(transcript)
	names, err := w.FS.ReadDir(dir)
	if err != nil {
		return nil, nil, err
	}
	for _, name := range names {
		id, ok := transcriptMetaAgentID(name)
		if !ok {
			continue
		}
		path := filepath.Join(dir, name)
		data, err := base.ReadPlain(w.FS, path)
		if errors.Is(err, fs.ErrNotExist) {
			continue // removed since the directory was read
		}
		if err != nil {
			return nil, nil, err
		}
		s, ok := TranscriptSubagentParse(id, data)
		if !ok {
			malformed = append(malformed, path)
			continue
		}
		all = append(all, s)
	}
	return all, malformed, nil
}
