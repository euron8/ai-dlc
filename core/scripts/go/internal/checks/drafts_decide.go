package checks

import (
	"bytes"
	"strconv"

	"ai-dlc/internal/record"
)

// The decisions of `check draft-stamps`: which planning artifacts are written once a sprint, and which
// lines of a consumer layer name one without its sprint's directory.

// DraftsVerb is the verb's name after the program.
const DraftsVerb = "check draft-stamps"

// DraftsNames is the closed list of planning artifacts written once a sprint with nothing archiving them:
// each belongs in its sprint's own directory.
func DraftsNames() []string {
	return []string{"carry-over-evaluation", "discovery-context", "research-notes", "requirements-context", "architecture-context", "test-strategy"}
}

// draftsArea is the planning directory as a path names it from the project's root.
func draftsArea() string { return record.OutputName + "/" + "planning-artifacts" }

// DraftsUnstamped is the path of a draft written with no sprint directory, from the project's root.
func DraftsUnstamped(name string) string { return draftsArea() + "/" + name + ".md" }

// DraftsStamped is how a message writes the path a draft belongs at.
func DraftsStamped(name string) string { return draftsArea() + "/s<N>/" + name + ".md" }

// DraftsHits gives the lines of a file that name a draft's unstamped path, each as `<n>:<line>` with n
// counted from 1.
func DraftsHits(data []byte, name string) []string {
	needle := []byte(DraftsUnstamped(name))
	var hits []string
	for i, line := range bytes.Split(data, []byte{'\n'}) {
		if bytes.Contains(line, needle) {
			hits = append(hits, strconv.Itoa(i+1)+":"+string(line))
		}
	}
	return hits
}

// DraftsDiskLines is what is printed for a draft found on disk with no sprint directory.
func DraftsDiskLines(name string) []string {
	return []string{
		"ERROR: unstamped per-sprint planning artifact on disk:",
		"         " + DraftsUnstamped(name),
		"       The sprint-stamped path is required:",
		"         " + DraftsStamped(name),
		"       (<N> = sprint_id from the pipeline snapshot, route.md Step 6)",
		"       THE STAMP IS THE DIRECTORY, not the basename — see",
		"       artifact-path-grammar.md. An unstamped write destroys the",
		"       prior sprint's copy.",
		"       Remedy: git mv it into the slot of the sprint that WROTE it",
		"       (read the file's own H1 / Sprint field), never into the",
		"       current one — the file is that sprint's record, not this",
		"       sprint's.",
	}
}

// DraftsLayerLines is what is printed for a consumer layer whose files name a draft's unstamped path. hits
// are `<file>:<n>:<line>`.
func DraftsLayerLines(name string, hits []string) []string {
	lines := []string{"ERROR: consumer layer declares an UNSTAMPED per-sprint write path:"}
	for _, h := range hits {
		lines = append(lines, "         "+h)
	}
	return append(lines,
		"       Required: "+DraftsStamped(name),
		"       A step-domain layer restates its step's Section 0 verbatim, so",
		"       an unstamped path here reverts the stamp in the rendered",
		"       pipeline even when core is correct.")
}
