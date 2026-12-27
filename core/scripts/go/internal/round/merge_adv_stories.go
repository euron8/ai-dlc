package round

import (
	"fmt"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// mergeAdvStories is the artifact whose files are a sprint's stories.
const mergeAdvStories = "stories"

// mergeAdvStoriesDir is the directory whose files are the artifact under review: for the stories the one the schema
// declares, for any other artifact the one of its name in the sprint's directory. A schema that cannot be read is
// an error, for the stories alone.
func mergeAdvStoriesDir(w base.World, sprintDir, artifact string) (string, error) {
	if artifact != mergeAdvStories {
		return sprintDir + "/" + artifact, nil
	}
	place, err := record.StoriesDeclared(w)
	if err != nil {
		return "", fmt.Errorf("the declared stories directory: %v", err)
	}
	// What follows the `s` is taken as it stands: such a directory need not be named by a plain number.
	declared := place.Dir(convBase(sprintDir)[1:])
	if dir := convElicStoriesAt(sprintDir, declared); dir != "" {
		return dir, nil
	}
	root, err := convElicProject(w, sprintDir, func() (string, error) { return convKRoot(w, sprintDir+"/") })
	if err != nil {
		return "", err
	}
	return root + "/" + declared, nil
}
