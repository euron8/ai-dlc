package hooks

import (
	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// The checks that guard what a tool may write and record what it wrote. Each is one function on a row of
// the table; the rows are the frame's.
func init() {
	Attach("protect", evPre, 1, writeProtect)
	Attach("core-guard", evPre, 1, writeCoreGuard)
	Attach("snapshot-edit-deny", evPre, 1, writeSnapshot)
	Attach("artifact-path-guard", evPre, 1, writeArtpathWrite)
	Attach("content-seal", evPost, 1, writeSeal)
	Attach("derivation-capture", evPost, 1, writeDeriv)
	Attach("artifact-path-guard", evPost, 1, writeArtpathBash)
}

// writeContext is a check's context text under the line that says which hook wrote it. The text is whole
// when the nonce could not be stored too.
func writeContext(w base.World, hook, event, body string) string {
	text, _ := record.ProvenanceWrap(w, hook, event, body)
	return text
}

// writeInstalled says whether the project is one AI/DLC is installed into: its skill directory or its version
// stamp is there. One that cannot be looked at counts as there.
func writeInstalled(w base.World) bool {
	if w.Layout != base.Installed {
		return false
	}
	for _, rel := range []string{"/.claude/skills/ai-dlc", "/.claude/.ai-dlc-version"} {
		if _, err := w.FS.Lstat(w.Root + rel); err == nil || !base.NothingThere(err) {
			return true
		}
	}
	return false
}

// writeSnapshot refuses a file tool's write of the pipeline snapshot. It reads the payload only.
func writeSnapshot(_ base.World, p Payload) Answer { return writeSnapshotAnswer(p) }
