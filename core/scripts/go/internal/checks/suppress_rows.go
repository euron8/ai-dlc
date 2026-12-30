package checks

import (
	"errors"
	"io/fs"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// SuppressOptions names the files the suppression rule reads. A relative path is taken from where the caller
// stands. An empty GateMetrics or EnforcementMap is that file's place in the project.
type SuppressOptions struct {
	Escalations    string
	GateMetrics    string
	EnforcementMap string
}

const (
	suppressArchiveName = "pending-archive.md" // beside the escalation file
	suppressMetricsName = "gate-metrics.jsonl"
)

// SuppressInForce lists the suppressions of the escalation file that are in force, in file order. One that is
// malformed, has expired or is dated in the future is not in force and is left out: it excuses nothing. No file, or
// no such entry, is an empty list; an error means the question could not be answered. The heading of an OVERRIDDEN or
// SUPPRESSED entry that ends in a wide blank is such an error.
func SuppressInForce(w base.World, opts SuppressOptions) ([]SuppressInForceRow, error) {
	c, err := suppressQuery(w, opts)
	if err != nil {
		return nil, err
	}
	var out []SuppressInForceRow
	rows, elapsed := c.listed()
	for i, r := range rows {
		if r.Status == suppressStatus {
			out = append(out, SuppressInForceRow{Catalog: r.Catalog, Check: r.Check, Expires: r.Expires,
				Elapsed: strconv.Itoa(elapsed[i]), Auth: r.AuthLine, Short: r.Short, Key: r.Key, At: r.Auth})
		}
	}
	return out, nil
}

// SuppressWaivers lists the entries of the escalation file that may stand behind a waived failure, in file order:
// every OVERRIDDEN entry, and every suppression SuppressInForce lists. No file, or no such entry, is an empty list; an
// error means the question could not be answered, as it does there.
func SuppressWaivers(w base.World, opts SuppressOptions) ([]SuppressWaiverRow, error) {
	c, err := suppressQuery(w, opts)
	if err != nil {
		return nil, err
	}
	var out []SuppressWaiverRow
	rows, _ := c.listed()
	for _, r := range rows {
		row := SuppressWaiverRow{Status: r.Status, Auth: r.AuthLine, Key: r.Key}
		if r.Status == suppressStatus {
			row.Catalog, row.Check, row.Expires, row.At = r.Catalog, r.Check, r.Expires, r.Auth
		}
		out = append(out, row)
	}
	return out, nil
}

// suppressParseArchive reads the archive's text. A decision-time field above its first heading belongs to no
// entry, so the archive is refused.
func suppressParseArchive(text []byte) (record.SuppressEntryDoc, error) {
	d, err := record.SuppressEntriesParse(text)
	if err != nil {
		return d, err
	}
	if at := d.TimedPreamble(); at > 0 {
		return record.SuppressEntryDoc{}, checksErrorf("line %d: a decision time above the first heading belongs to no entry", at)
	}
	return d, nil
}

// suppressQuery reads what the two lists need. The archive is read only when an entry waits on a timed decision:
// its entries are never listed.
func suppressQuery(w base.World, opts SuppressOptions) (suppressCase, error) {
	at, text, there, err := suppressEscalations(w, opts.Escalations)
	if err != nil || !there {
		return suppressCase{}, err
	}
	doc, err := record.SuppressEntriesParse(text)
	if err != nil {
		return suppressCase{}, checksErrorf("%s: %w", opts.Escalations, err)
	}
	c := suppressCase{Table: suppressTable(doc, false), Limit: suppressLimit(w.Now())}
	if suppressUndated(c.Table) {
		old, there, err := suppressReadFile(w, suppressArchivePath(at))
		if err != nil {
			return suppressCase{}, checksErrorf("the escalation archive: %w", err)
		}
		var oldDoc record.SuppressEntryDoc
		if there {
			oldDoc, err = suppressParseArchive(old)
			if err != nil {
				return suppressCase{}, checksErrorf("the escalation archive: %w", err)
			}
		}
		suppressResolveTimed(c.Table, doc, oldDoc)
	}
	if c.Catalog, _, err = suppressReadCatalog(w, opts.EnforcementMap); err != nil {
		return suppressCase{}, err
	}
	if at := c.wideHead(); at > 0 {
		return suppressCase{}, checksErrorf("%s: line %d: the heading ends in a wide blank, so whether a waiver names its entry cannot be told", opts.Escalations, at)
	}
	if why := c.targetDoubt(); why != "" {
		return suppressCase{}, checksErrorf("%s: %s", opts.Escalations, why)
	}
	c.Timeline, err = suppressReadTimeline(w, opts.GateMetrics)
	return c, err
}

// suppressReadFile reads a plain file. No such name is there == false; a name that is there and is not a
// plain file, a link that leads nowhere included, or that cannot be read is an error.
func suppressReadFile(w base.World, path string) (text []byte, there bool, err error) {
	if _, err := w.FS.Lstat(path); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, false, nil
		}
		return nil, false, err
	}
	text, err = checksReadFile(w, path)
	return text, err == nil, err
}

// suppressEscalations reads the escalation file; at is its path as the system resolves it, its last name kept.
func suppressEscalations(w base.World, path string) (at string, text []byte, there bool, err error) {
	if path == "" {
		return "", nil, false, errors.New("no escalation file is named")
	}
	if at, err = base.PhysicalFile(w.FS, w.Cwd, path); err == nil {
		text, there, err = suppressReadFile(w, at)
	}
	if err != nil {
		return at, nil, false, checksErrorf("the escalation file %s cannot be read: %w", path, err)
	}
	return at, text, there, nil
}

func suppressArchivePath(escalations string) string {
	return escalations[:strings.LastIndexByte(escalations, '/')+1] + suppressArchiveName
}

// suppressReadCatalog is the check ids of the enforcement map and the map's path.
func suppressReadCatalog(w base.World, path string) (map[string]bool, string, error) {
	if path != "" {
		at, err := base.PhysicalFile(w.FS, w.Cwd, path)
		if err != nil {
			return nil, "", checksErrorf("the enforcement map %s cannot be read: %w", path, err)
		}
		path = at
	}
	m, err := AdjudReadMap(w, path)
	if err != nil {
		return nil, "", err
	}
	ids := map[string]bool{}
	for _, c := range m.Checks {
		ids[c.ID] = true
	}
	for _, u := range m.NonCatalogUnits {
		ids[u.ID] = true
	}
	if len(ids) < 2 {
		return nil, "", checksErrorf("the enforcement map %s names only %d check: that is not the catalog", m.Path, len(ids))
	}
	return ids, m.Path, nil
}

// suppressReadTimeline reads the gate metrics: the file named, or the first there of the project's places for
// it. No file is Found == false. A line that is no metrics row, or that can be read two ways, is an error: a gate
// left out of the count would lengthen a lifetime, and the row left out could be the failing one.
func suppressReadTimeline(w base.World, path string) (suppressTimeline, error) {
	places := []string{path}
	if path == "" {
		root := strings.TrimRight(w.Root, "/")
		places = []string{
			record.GatelogMetricsPath(w),
			root + "/docs/" + record.OutputName + "/" + record.GatelogMetricsRel,
			root + "/" + record.OutputName + "/" + suppressMetricsName,
		}
	}
	for _, p := range places {
		at, err := base.PhysicalFile(w.FS, w.Cwd, p)
		var text []byte
		there := false
		if err == nil {
			text, there, err = suppressReadFile(w, at)
		}
		if err != nil {
			return suppressTimeline{}, checksErrorf("the gate metrics %s cannot be read: %w", p, err)
		}
		if !there {
			continue
		}
		rows, skipped := record.GatelogMetricsParse(text)
		if skipped > 0 {
			return suppressTimeline{}, checksErrorf("the gate metrics %s hold %d line(s) that are no metrics row", p, skipped)
		}
		if why := suppressMetricsDoubt(string(text), rows); why != "" {
			return suppressTimeline{}, checksErrorf("the gate metrics %s: %s", p, why)
		}
		return suppressTimelineOf(p, rows), nil
	}
	return suppressTimeline{Path: path}, nil
}
