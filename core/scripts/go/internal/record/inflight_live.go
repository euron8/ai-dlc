package record

import (
	"errors"
	"io/fs"

	"ai-dlc/internal/base"
)

// InflightLive reads which teammates of the session at transcript are live. A file that is not there gives
// InflightLiveUnknown and its name in Missing; one that cannot be read gives an error as well. Neither is ever
// an empty set that reads as "nobody". No stopped-teammate ledger means nobody has ended yet. That ledger is
// read last, so a teammate that ends during the read is seen to have ended.
func InflightLive(w base.World, transcript string) (InflightLiveSet, error) {
	var set InflightLiveSet
	if transcript == "" {
		set.Missing = []string{"the session transcript (no path was given)"}
		return set, nil
	}
	lines, skipped, err := TranscriptRead(w, transcript, TranscriptOptions{DropBlobs: true})
	if errors.Is(err, fs.ErrNotExist) {
		set.Missing = []string{transcript}
		return set, nil
	}
	if err != nil {
		return set, err
	}
	set.SkippedTranscript = skipped
	in := InflightLiveInput{Dispatched: TranscriptDispatches(lines)}
	if len(in.Dispatched) > 0 {
		metas, malformed, err := TranscriptSubagents(w, transcript)
		in.NoMetas = errors.Is(err, fs.ErrNotExist)
		if err != nil && !in.NoMetas {
			return set, err
		}
		in.Metas, set.SkippedMeta = metas, len(malformed)

		spawned, err := SpawnRead(w)
		if err != nil {
			return set, err
		}
		in.Spawned, in.NoSpawned, set.SkippedSpawn = spawned.Rows, spawned.Absent, spawned.Skipped

		stopped, err := SpawnStoppedRead(w)
		if err != nil {
			return set, err
		}
		in.Stopped, in.DamagedIDs, set.SkippedStopped = stopped.Rows, stopped.DamagedIDs, stopped.Skipped
	}
	in.SkippedSpawn, in.SkippedMeta = set.SkippedSpawn, set.SkippedMeta
	// The notification's tag comes from the harness-origin declaration; with no declaration that can be
	// read, no notification closes a dispatch.
	if origin, err := StatefileOriginRead(w); err == nil {
		if tag, ok := origin.NotificationTag(); ok {
			in.Completed = StatefileCompletedNotifications(lines, tag)
		}
	}
	set.Answer, set.IDs = InflightLiveDecide(in)
	set.BareAnswer = set.Answer
	if len(in.Completed) > 0 {
		// What the notifications alone took out: the answer with none, less the answer.
		bare := in
		bare.Completed = nil
		var all []string
		set.BareAnswer, all = InflightLiveDecide(bare)
		kept := map[string]bool{}
		for _, id := range set.IDs {
			kept[id] = true
		}
		for _, id := range all {
			if !kept[id] {
				set.Completed = append(set.Completed, id)
			}
		}
	}
	if set.Answer == InflightLiveUnknown || set.BareAnswer == InflightLiveUnknown {
		if in.NoMetas {
			set.Missing = append(set.Missing, TranscriptSubagentDir(transcript))
		}
		if in.NoSpawned {
			set.Missing = append(set.Missing, SpawnLedgerPath(w))
		}
	}
	return set, nil
}
