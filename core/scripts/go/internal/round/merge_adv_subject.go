package round

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// mergeAdvSubjWhere is what a shard's artifact lines are held against. Manifest set: the requirements
// subject, whose files are Stems. Manifest "": the stories in StoriesDir, numbered by Map.
type mergeAdvSubjWhere struct {
	SprintDir  string
	Manifest   string // its directory with no link in it
	Stems      []mergeAdvSubjStem
	StoriesDir string
	Map        []mergeAdvSubjUnit
}

// mergeAdvSubjFound is what a sound shard said: the artifact it names, and for a story's shard the story and
// its hash.
type mergeAdvSubjFound struct{ Artifact, SHA256, Story string }

// mergeAdvSubjManifest is where a sprint's subject manifest is, its directory with no link in it; ok is false
// when there is none.
func mergeAdvSubjManifest(w base.World, sprintDir string) (at string, ok bool, err error) {
	return mergeAdvPlaceFile(w, sprintDir+"/requirements-subject.md")
}

// mergeAdvSubjStems reads the subject's files off its manifest and hashes each on disk. root is the first
// directory above the manifest that holds the first file listed. err is set when one of them could not be read.
func mergeAdvSubjStems(w base.World, manifest string) (root string, stems []mergeAdvSubjStem, refusal string, err error) {
	raw, err := w.FS.ReadFile(manifest)
	if err != nil {
		return "", nil, "", fmt.Errorf("cannot read %s: %v", manifest, err)
	}
	data := mergeAdvHdrText(raw)
	first := mergeAdvSubjFirst(data)
	for d, _ := mergeAdvPlaceSplit(manifest); d != "/" && d != "."; d, _ = mergeAdvPlaceSplit(d) {
		_, ok, err := mergeAdvPlaceFile(w, d+"/"+first)
		if err != nil {
			return "", nil, "", fmt.Errorf("cannot read %s/%s: %v", d, first, err)
		}
		if ok {
			root = d
			break
		}
	}
	if root == "" {
		return "", nil, "no directory above " + manifest + " holds " + first, nil
	}
	for _, f := range mergeAdvSubjListed(data) {
		sha, ok, err := mergeAdvKeysSha(w, root+"/"+f[1])
		if err != nil {
			return root, nil, "", fmt.Errorf("cannot hash %s: %v", f[1], err)
		}
		if !ok {
			return root, nil, "cannot hash " + f[1], nil
		}
		stems = append(stems, mergeAdvSubjStem{Stem: f[0], SHA256: sha})
	}
	// Two files, or four in a series opened before the subject became two.
	if len(stems) != 2 && len(stems) != 4 {
		return root, nil, manifest + " does not list two subject files", nil
	}
	return root, stems, "", nil
}

// mergeAdvSubjFilesMap numbers the stories of a multi-file artifact: every `.md` in its directory, by name.
// err is set when the directory or a story could not be read, and for a story whose name no line of a list can hold.
func mergeAdvSubjFilesMap(w base.World, storiesDir string) (units []mergeAdvSubjUnit, refusal string, err error) {
	listed, err := mergeAdvPlaceNames(w, storiesDir)
	if err != nil {
		return nil, "", fmt.Errorf("cannot list %s: %v", storiesDir, err)
	}
	var names []string
	for _, n := range listed {
		if !strings.HasSuffix(n, ".md") {
			continue
		}
		_, there, err := mergeStat(w, storiesDir+"/"+n)
		if err != nil {
			return nil, "", mergeAdvSubjUnread(storiesDir+"/"+n, err)
		}
		if there {
			if strings.ContainsAny(n, "\t\n") {
				return nil, "", fmt.Errorf("story file %s has a tab or a line end in its name", base.ShownName(storiesDir+"/"+n))
			}
			names = append(names, n)
		}
	}
	if len(names) < 2 {
		return nil, fmt.Sprintf("%s holds %d story file(s); sharding applies to two or more", storiesDir, len(names)), nil
	}
	for _, n := range names {
		_, ok, err := mergeAdvPlaceRead(w, storiesDir+"/"+n)
		if err != nil {
			return nil, "", mergeAdvSubjUnread(storiesDir+"/"+n, err)
		}
		if !ok {
			return nil, "story file " + storiesDir + "/" + n + " is unreadable", nil
		}
	}
	return mergeAdvSubjNumber(names), "", nil
}

func mergeAdvSubjUnread(story string, err error) error {
	return fmt.Errorf("story file %s is unreadable: %v", story, err)
}

// mergeAdvSubjArtifact is the file a shard's `artifact` value names, its directory with no link in it, "" for
// none. A relative value is looked for from the sprint directory and each directory above it, the nearest
// first: a shard writes it from the project root.
func mergeAdvSubjArtifact(w base.World, sprintDir, value string) (string, error) {
	if strings.HasPrefix(value, "/") {
		at, ok, err := mergeAdvPlaceFile(w, value)
		if ok {
			return at, nil
		}
		return "", err
	}
	for d := sprintDir; ; d, _ = mergeAdvPlaceSplit(d) {
		at, ok, err := mergeAdvPlaceFile(w, d+"/"+value)
		if err != nil {
			return "", err
		}
		if ok {
			return at, nil
		}
		if d == "/" || d == "." {
			return "", nil
		}
	}
}

// mergeAdvSubjSameRecord says whether two shards' `resolves_divergence` values name one record, each read as
// the record of the pass file out. err is set when a record's directory could not be resolved.
func mergeAdvSubjSameRecord(w base.World, a, b, out string) (same bool, err error) {
	var closed error
	where := func(record string) string {
		at := base.ResolveRecord(w, record, out)
		dir, name := mergeAdvPlaceSplit(at)
		d, err := mergePhysical(w, dir+"/.")
		if err == nil {
			return strings.TrimSuffix(d, "/") + "/" + name
		}
		if closed == nil && !mergePathGone(err) {
			closed = fmt.Errorf("cannot resolve %s: %v", at, err)
		}
		return at
	}
	same = where(a) == where(b)
	return same && closed == nil, closed
}

// mergeAdvSubjCheck holds what a shard says it reviewed against what is on disk. key is the shard's ordinal
// as the map spells it; it is not read for a cross shard or for the subject. A document's shards are not
// checked here: the document is the merge's own argument. err is set when what is on disk could not be read.
func mergeAdvSubjCheck(w base.World, p MergeAdvParsed, file, key string, cross bool, on mergeAdvSubjWhere) (got mergeAdvSubjFound, refusal string, err error) {
	got.Artifact, _ = p.Field("artifact")
	got.SHA256, _ = p.Field("artifact_sha")
	if on.Manifest != "" {
		if refusal = mergeAdvSubjPairs(file, got.SHA256, on.Stems); refusal != "" {
			return got, refusal, nil
		}
		at := ""
		if got.Artifact != "" {
			if at, err = mergeAdvSubjArtifact(w, on.SprintDir, got.Artifact); err != nil {
				return got, "", mergeAdvSubjArtifactUnread(got.Artifact, file, err)
			}
		}
		return got, mergeAdvSubjNamed(file, got.Artifact, at, on.Manifest), nil
	}
	if cross {
		return got, mergeAdvSubjCross(file, got.Artifact), nil
	}
	if refusal = mergeAdvSubjOneSHA(file, got.SHA256); refusal != "" {
		return got, refusal, nil
	}
	for _, u := range on.Map {
		if u.Ordinal == key {
			got.Story = u.Name
			break
		}
	}
	disk, ok, err := mergeAdvKeysSha(w, on.StoriesDir+"/"+got.Story)
	if err != nil {
		return got, "", mergeAdvSubjUnread(on.StoriesDir+"/"+got.Story, err)
	}
	if !ok {
		return got, "story file " + on.StoriesDir + "/" + got.Story + " is unreadable", nil
	}
	return got, mergeAdvSubjStory(file, got.SHA256, got.Story, disk), nil
}

func mergeAdvSubjArtifactUnread(artifact, file string, err error) error {
	return fmt.Errorf("cannot read the artifact %s that %s names: %v", artifact, file, err)
}
