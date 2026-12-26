package steer

import (
	"fmt"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// SessionKind reads what the transcript at path says about its session's kind. A transcript that cannot be
// read is an error, never "no marker". The whole file is read: the marker stands at the session's start.
func SessionKind(w base.World, path string) (SessionFacts, error) {
	data, err := w.FS.ReadFile(path)
	if err != nil {
		return SessionFacts{}, fmt.Errorf("the transcript %s cannot be read: %w", base.ShownName(path), err)
	}
	return SessionKindOf(data), nil
}

// OriginRead loads the harness-origin declaration as the operator-text rules need it.
func OriginRead(w base.World) (Origin, error) {
	o, err := record.StatefileOriginRead(w)
	if err != nil {
		return Origin{}, err
	}
	return OriginOf(o)
}

// LocalZone is the zone a time written with none is read in where the rule says "the runner's zone": the
// TZ variable when it is set (UTC when it names no zone the system knows), else the system's own.
func LocalZone(w base.World) *time.Location {
	tz := w.Env("TZ")
	if tz == "" {
		return time.Local
	}
	if len(tz) > 1 && tz[0] == ':' {
		tz = tz[1:]
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return time.UTC
	}
	return loc
}
