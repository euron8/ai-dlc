package checks

import (
	"embed"
	"io/fs"
	"strings"

	"ai-dlc/internal/base"
)

//go:embed attest_seeds
var attestEmbedded embed.FS

// attestSeeds is every file the program carries for the self-test, by its name under the seeds' directory.
// It is a variable so that a test can take a seed away.
var attestSeeds = func() (map[string][]byte, error) {
	out := map[string][]byte{}
	err := fs.WalkDir(attestEmbedded, "attest_seeds", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := attestEmbedded.ReadFile(p)
		out[strings.TrimPrefix(p, "attest_seeds/")] = data
		return err
	})
	return out, err
}

// attestPin is the embedded seeds and the digest over them and the installed version.
func attestPin(w base.World) (seeds map[string][]byte, digest string, err error) {
	if seeds, err = attestSeeds(); err != nil {
		return nil, "", err
	}
	version, err := base.ReadVersion(w)
	if err != nil {
		return nil, "", err
	}
	digest, err = attestDigest(seeds, version)
	return seeds, digest, err
}
