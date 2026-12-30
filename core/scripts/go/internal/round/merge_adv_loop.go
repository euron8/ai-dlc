package round

import (
	"ai-dlc/internal/base"
	"ai-dlc/internal/shard"
)

// mergeAdvLoopRead reads the shards of the set in merge order.
func mergeAdvLoopRead(w base.World, m mergeAdvMapped, set mergeAdvSetFound) (out []mergeAdvLoopShard, stop *mergeAdvMainStop) {
	for _, key := range append(append([]string{}, m.Owed...), set.Cross...) {
		s := mergeAdvLoopShard{Key: key, Path: set.Path(key)}
		at, ok, err := mergeAdvPlaceFile(w, s.Path)
		if !ok && err == nil {
			return nil, mergeAdvMainCannot("%s is not a readable file", s.Path)
		}
		var info base.Info
		if err == nil {
			info, err = w.FS.Stat(at)
		}
		if err == nil {
			s.Data, err = w.FS.ReadFile(at)
		}
		if err != nil {
			return nil, mergeAdvMainCannot("%s cannot be read: %v", s.Path, err)
		}
		s.ModTime = info.ModTime
		s.Parsed = mergeAdvHdrParse(s.Data, m.Cite(), m.Other())
		if s.Twice, err = convTwice(w, mergeAdvHdrText(s.Data)); err != nil {
			return nil, mergeAdvMainCannot("%s gives a key twice, and which keys count cannot be told: %v", s.Path, err)
		}
		s.MarkerN, s.Marked = mergeAdvHdrMarkerN(s.Data)
		out = append(out, s)
	}
	return out, nil
}

// mergeAdvLoopRun judges every shard and sums them. It gives every refusal, or with all false the first. err is
// set when something a shard names could not be read.
func mergeAdvLoopRun(w base.World, m mergeAdvMapped, set mergeAdvSetFound, groups []shard.PartCrossGroup, shards []mergeAdvLoopShard, writes string, all bool) (sum *mergeAdvLoopSum, found []mergeAdvMainRefusal, err error) {
	sum = &mergeAdvLoopSum{}
	data := func(key string) []byte {
		for _, s := range shards {
			if s.Key == key {
				return s.Data
			}
		}
		return nil
	}
	for _, s := range shards {
		if len(found) > 0 && !all {
			break
		}
		no := func(text string) bool {
			if text != "" {
				found = append(found, mergeAdvMainRefusal{s.Key, text})
			}
			return text != ""
		}
		v, refusal := mergeAdvLoopHeader(sum, s, m.Axis(), writes)
		if no(refusal) {
			continue
		}
		if value, ask := mergeAdvLoopResolves(sum, s); ask {
			same, err := mergeAdvSubjSameRecord(w, value, sum.Resolves, m.Out)
			if err != nil {
				return sum, found, err
			}
			if !same {
				no(mergeAdvLoopResolvesText(s))
				continue
			}
		}
		if no(mergeAdvHdrWrongAxis(s.Parsed, s.Path, m.Other())) || no(mergeAdvHdrIDHeading(s.Parsed, s.Path)) {
			continue
		}
		got, refusal, err := mergeAdvLoopReviewed(w, m, s)
		if err != nil {
			return sum, found, err
		}
		if no(refusal) || no(mergeAdvLoopArtifact(sum, m, s, set.Cross[0], v.InvokedAt, got)) {
			continue
		}
		for _, f := range s.Parsed.Findings {
			no(mergeAdvLoopFinding(m, s, f, set, data))
		}
		for _, r := range mergeAdvLoopClose(s, v, m.Axis()) {
			no(r)
		}
		no(mergeAdvLoopAdd(sum, m, s, v, groups))
	}
	return sum, found, nil
}

// mergeAdvLoopReviewed holds what a shard says it reviewed against what is on disk.
func mergeAdvLoopReviewed(w base.World, m mergeAdvMapped, s mergeAdvLoopShard) (got mergeAdvSubjFound, refusal string, err error) {
	if m.Mode != mergeAdvDeriveDocument {
		return mergeAdvSubjCheck(w, s.Parsed, s.Path, s.Key, mergeAdvSetIsCross(s.Key),
			mergeAdvSubjWhere{SprintDir: m.At.SprintDir, Manifest: m.Mapped.Manifest, Stems: m.Stems, StoriesDir: m.Stories, Map: m.Units})
	}
	got.SHA256 = m.DocSHA
	at := ""
	if got.Artifact, _ = s.Parsed.Field("artifact"); got.Artifact != "" {
		if at, err = mergeAdvSubjArtifact(w, m.At.SprintDir, got.Artifact); err != nil {
			return got, "", mergeAdvSubjArtifactUnread(got.Artifact, s.Path, err)
		}
	}
	return got, mergeAdvLoopDocument(s, m.Document, m.DocSHA, at), nil
}
