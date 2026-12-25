package base

// ResolveRecord is where the record a pass names is. Every reader of a pass's record asks here. A relative
// record is looked for from where the caller stands.
func ResolveRecord(w World, record, passFile string) string {
	st, err := w.FS.Stat(record)
	return recordPath(record, passFile, err == nil && !st.IsDir)
}
