package hooks

import (
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// remedCall is one call as the check reads it.
type remedCall struct {
	Tool, File, Agent, Session, Transcript, ToolUse string
	Now                                             string // the call's time, in every row and entry it leaves
}

// ownTranscript says whether the teammate's own transcript is there at this moment.
func (c remedCall) ownTranscript(w base.World) bool {
	return c.Transcript != "" && c.Agent != "" && remedRegular(w, record.TranscriptSubagentPath(c.Transcript, c.Agent))
}

// remedRecordAgent leaves the row of a teammate's write: a verdict file's in one ledger, an artifact's, a part's
// or a split document's in the other. The row says the write was asked for. One that cannot be left changes nothing
// of what is allowed or refused, and is noted on log for the operator.
func remedRecordAgent(w base.World, log *remedLog, c remedCall) {
	if !remedIsEdit(c.Tool) {
		return
	}
	if stem := remedVerdictStemOf(c.File); stem != "" {
		log.unwritten("verdict-write ledger", record.StatefileVerdictAppend(w, record.StatefileVerdictWrite{V: 1, TS: c.Now,
			Stem: stem, AgentID: c.Agent, Session: c.Session, Tool: c.Tool, ToolUseID: c.ToolUse,
			TranscriptPath: c.Transcript, AgentHasOwn: c.ownTranscript(w)}))
	}
	s, ok := remedSubjectOf(c.File, w.Root, true)
	if !ok {
		s.Root = w.Root
		if s.Path, ok = remedSplitDocument(w, c.File); !ok {
			return
		}
	}
	remedRecordArtifact(w, log, c, s)
}

// remedRecordLead leaves the row of the lead's own write of an artifact or a spec, with no agent id.
func remedRecordLead(w base.World, log *remedLog, c remedCall) {
	if !remedIsEdit(c.Tool) || !remedLeadRecorded(c.File) {
		return
	}
	if s, ok := remedSubjectOf(c.File, w.Root, false); ok {
		remedRecordArtifact(w, log, c, s)
	}
}

func remedRecordArtifact(w base.World, log *remedLog, c remedCall, s remedSubject) {
	root := s.Root
	if root == "" {
		root = "/"
	}
	if form, ok := remedDirForm(w, root); ok {
		root = form.Asked
	}
	log.unwritten("artifact-write ledger", record.ArtifactWriteAppend(w, record.ArtifactWrite{TS: c.Now, Path: s.Path,
		AgentID: c.Agent, Session: c.Session, Tool: c.Tool, ToolUseID: c.ToolUse, TranscriptPath: c.Transcript,
		AgentTranscript: c.ownTranscript(w), Root: root}))
}

// remedSplitDocument is the ledger's name for a file that a sections split of this project was cut from. The split
// names it as its directory was asked for, and so is the edit's path compared: another spelling is no match.
func remedSplitDocument(w base.World, file string) (string, bool) {
	name := file[strings.LastIndexByte(file, '/')+1:]
	if name == "" {
		return "", false
	}
	docs := remedSplitDocuments(w, name)
	if len(docs) == 0 {
		return "", false
	}
	if !strings.HasPrefix(file, "/") {
		file = w.Root + "/" + file
	}
	dir, ok := remedDirForm(w, file[:strings.LastIndexByte(file, '/')+1])
	if !ok {
		return "", false
	}
	at := dir.under("/" + name).Asked
	for _, d := range docs {
		if d == at {
			state, ok1 := remedDirForm(w, record.OutputDir(w))
			root, ok2 := remedDirForm(w, w.Root)
			if !ok1 || !ok2 {
				return "", false
			}
			return remedDocumentPath(at, state.Asked, root.Asked)
		}
	}
	return "", false
}

// remedSplitDocuments is the documents of the project's sections splits whose own name is name.
func remedSplitDocuments(w base.World, name string) []string {
	var docs []string
	top := record.OutputPath(w, "planning-artifacts")
	sprints, _ := w.FS.ReadDir(top)
	for _, s := range sprints {
		if !strings.HasPrefix(s, "s") {
			continue
		}
		shards, _ := w.FS.ReadDir(top + "/" + s + "/shards")
		for _, d := range shards {
			file := top + "/" + s + "/shards/" + d + "/sections/.manifest"
			if strings.HasPrefix(d, ".") || !remedRegular(w, file) {
				continue
			}
			data, err := w.FS.ReadFile(file)
			if err != nil {
				continue
			}
			// A row further down that is not one spoils no document already named above it.
			m, _ := record.PartSectionManifestParse(data)
			if m.Document != "" && m.Document[strings.LastIndexByte(m.Document, '/')+1:] == name {
				docs = append(docs, m.Document)
			}
		}
	}
	return docs
}
