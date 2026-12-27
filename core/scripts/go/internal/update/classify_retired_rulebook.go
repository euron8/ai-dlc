package update

import (
	"fmt"

	"ai-dlc/internal/base"
)

// classifyRulebook is the patterns of ref's rulebook files, as paths of the distribution.
func classifyRulebook(d *Dist, ref string) ([]string, error) {
	text, there, err := d.Show(ref, classifyRulebookManifest)
	if err == nil && !there {
		err = fmt.Errorf("%s does not hold it", base.ShownName(ref))
	}
	var globs []string
	if err == nil {
		globs, err = classifyRulebookParse(string(text))
	}
	if err != nil {
		return nil, fmt.Errorf("the list of rulebook files in %s could not be read: %w", classifyRulebookManifest, err)
	}
	return globs, nil
}
