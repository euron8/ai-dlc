package shard

import "ai-dlc/internal/base"

// partDocExists says whether something is at a path, for a test that made the directory itself.
func partDocExists(w base.World, p string) bool {
	there, err := partDocThere(w, p)
	return there && err == nil
}
