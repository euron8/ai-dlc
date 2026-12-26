package hooks

import "ai-dlc/internal/base"

// operSessionSeen is the transcript a call names: whether it could be read, whether it holds anything, and what
// it says.
type operSessionSeen struct {
	Read, Empty bool
	Facts       operSessionFacts
}

// operSessionRead reads a session's transcript once. A path that is no plain file is not opened: a pipe would
// hold the check past its time. A transcript that cannot be read says nothing about its session.
func operSessionRead(w base.World, path string) operSessionSeen {
	if path == "" {
		return operSessionSeen{}
	}
	if st, err := w.FS.Stat(path); err != nil || !st.IsRegular {
		return operSessionSeen{}
	}
	data, err := w.FS.ReadFile(path)
	if err != nil {
		return operSessionSeen{}
	}
	return operSessionSeen{Read: true, Empty: len(data) == 0, Facts: operSessionScan(data)}
}
