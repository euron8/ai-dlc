package record

import (
	"errors"
	"fmt"

	"ai-dlc/internal/base"
)

// ErrPartDiffManifestDiffers: the shard directory already records another partition.
var ErrPartDiffManifestDiffers = errors.New("already exists and differs from this partition; a manifest is never overwritten")

// PartDiffManifestPath is the manifest of one shard directory.
func PartDiffManifestPath(shardDir string) string { return shardDir + "/" + PartDiffManifestName }

// PartDiffManifestRead reads a shard directory's manifest. A missing one is an error wrapping fs.ErrNotExist.
func PartDiffManifestRead(w base.World, shardDir string) (PartDiffManifestText, error) {
	data, err := w.FS.ReadFile(PartDiffManifestPath(shardDir))
	if err != nil {
		return PartDiffManifestText{}, err
	}
	return PartDiffManifestParse(data), nil
}

// PartDiffManifestWrite records a partition, making the shard directory. A manifest with the same bytes is left
// alone; another one is ErrPartDiffManifestDiffers and stays as it is.
func PartDiffManifestWrite(w base.World, shardDir string, m PartDiffManifest) error {
	return PartDiffManifestWriteSaid(w, shardDir, shardDir, m)
}

// PartDiffManifestWriteSaid is PartDiffManifestWrite for a caller that names the shard directory otherwise than the
// path it is written under: every error names it as said.
func PartDiffManifestWriteSaid(w base.World, shardDir, said string, m PartDiffManifest) error {
	named := base.ShownName(PartDiffManifestPath(said))
	path, want := PartDiffManifestPath(shardDir), PartDiffManifestEncode(m)
	_, serr := w.FS.Stat(path)
	var have []byte
	if serr == nil {
		var err error
		if have, err = w.FS.ReadFile(path); err != nil {
			return fmt.Errorf("%s is there and cannot be read: %w", named, err)
		}
	}
	switch PartDiffManifestDecide(serr == nil, have, want) {
	case PartDiffManifestKeeps:
		return nil
	case PartDiffManifestRefuses:
		return fmt.Errorf("%s %w", named, ErrPartDiffManifestDiffers)
	}
	if err := w.FS.Mkdir(shardDir, 0o777); err != nil {
		return fmt.Errorf("cannot create %s", base.ShownName(said))
	}
	if err := w.FS.WriteFile(path, want, 0o644); err != nil {
		return fmt.Errorf("cannot write %s", named)
	}
	return nil
}
