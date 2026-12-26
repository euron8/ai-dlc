package shard

import (
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// partDocOut is a split that is out for repair, as an assembly reads it.
type partDocOut struct {
	sections, file string // dir/sections and its .manifest, as the refusals name them
	at             string // the sections directory's path with no link in it, which every file call uses
	raw            []byte
	man            record.PartSectionManifest
	doc            string // the document the manifest names, as the system opens it; every file call on it uses this
	mode           uint32
	disk           partDocOnDisk
}

// partDocOpenSplit reads the manifest, the document it names and everything beside the manifest.
func partDocOpenSplit(w base.World, dir string) (o partDocOut, bad *PartDocRefusal) {
	o.sections = dir + "/sections"
	o.file = o.sections + "/.manifest"
	at, err := partDocPhysicalDir(w, o.sections)
	is := false
	if err == nil {
		is, err = partDocIsFile(w, at+"/.manifest")
	}
	if o.at = at; err != nil || !is {
		return o, partDocCannot("no manifest at %s", o.file)
	}
	raw, err := w.FS.ReadFile(at + "/.manifest")
	if err != nil {
		return o, partDocNoManifest(o.file, err)
	}
	if o.man, err = record.PartSectionManifestParse(raw); err != nil {
		return o, partDocNoManifest(o.file, err)
	}
	o.raw = raw
	doc := o.man.Document
	switch {
	case doc == "" || o.man.SHA256 == "":
		return o, partDocCannot("%s carries no document or sha256 line", o.file)
	case !strings.HasPrefix(doc, "/"):
		return o, partDocCannot("%s names a relative document path (%s)", o.file, doc)
	}
	// The manifest's words are opened as the system opens them, never as text.
	if o.doc, is, err = partDocFileAt(w, doc); err != nil {
		return o, partDocCannot("cannot read %s: %v", doc, err)
	}
	if !is {
		return o, partDocCannot("the document %s is gone", doc)
	}
	st, err := w.FS.Stat(o.doc)
	if err == nil {
		o.disk.document, err = w.FS.ReadFile(o.doc)
	}
	if err != nil {
		return o, partDocCannot("cannot read %s", doc)
	}
	o.mode = st.Mode
	names, err := w.FS.ReadDir(at)
	if err != nil {
		return o, partDocCannot("cannot read %s", o.sections)
	}
	for _, n := range names {
		if strings.HasPrefix(n, ".") {
			continue
		}
		there, err := partDocThere(w, at+"/"+n)
		if err != nil {
			return o, partDocCannot("cannot look at %s/%s; nothing written or deleted", o.sections, n)
		}
		if there {
			o.disk.names = append(o.disk.names, n)
		}
	}
	if o.disk.copies, bad = partDocCopies(w, o); bad != nil {
		return o, bad
	}
	if is, err = partDocIsFile(w, at+"/.before"); err != nil {
		return o, partDocCannot("cannot read %s/.before", o.sections)
	}
	if is {
		if o.disk.before, err = w.FS.ReadFile(at + "/.before"); err != nil {
			return o, partDocCannot("cannot read %s/.before", o.sections)
		}
		o.disk.hasBefore = true
	}
	return o, nil
}

// partDocCopies reads the section copies that are there.
func partDocCopies(w base.World, o partDocOut) (map[string][]byte, *PartDocRefusal) {
	copies := map[string][]byte{}
	for _, p := range o.man.Parts() {
		name := "/" + p.Ordinal + ".md"
		is, err := partDocIsFile(w, o.at+name)
		if err == nil && !is {
			continue
		}
		var c []byte
		if err == nil {
			c, err = w.FS.ReadFile(o.at + name)
		}
		if err != nil {
			return nil, partDocCannot("cannot read the section copy %s; nothing written or deleted", o.sections+name)
		}
		copies[p.Ordinal] = c
	}
	return copies, nil
}

// partDocPut writes the document, unless it moved since it was read. Its mode stays.
func partDocPut(w base.World, o partDocOut, data []byte, doing string) *PartDocRefusal {
	moved, err := partDocAgain(w, o.doc, o.disk.document)
	if err != nil {
		return partDocCannot("cannot read %s again before it is written; nothing written", o.man.Document)
	}
	if moved {
		return partDocState("%s moved while it was being %s; nothing written", o.man.Document, doing)
	}
	if err := w.FS.WriteFile(o.doc, data, o.mode); err != nil {
		return partDocCannot("cannot write %s", o.man.Document)
	}
	return nil
}

// partDocDrop deletes the copies that are still the bytes read for the document, and refuses over the others.
func partDocDrop(w base.World, o partDocOut, read []record.PartSectionCopy, did, sha string) *PartDocRefusal {
	copies, bad := partDocCopies(w, o)
	if bad != nil {
		return bad
	}
	drop, late := partDocLeft(o.man, read, copies)
	for _, ord := range drop {
		w.FS.Remove(o.at + "/" + ord + ".md")
	}
	if len(late) > 0 {
		return partDocLate(did, o.man.Document, sha, o.sections, late)
	}
	return nil
}

// PartAssemble writes a split's sections back over the document it was cut from, records that, and deletes
// the section copies, or with keep leaves them for a later PartReassemble. A second run changes nothing.
func PartAssemble(w base.World, dir string, keep bool) (PartDocAssembly, error) {
	o, bad := partDocOpenSplit(w, dir)
	if bad != nil {
		return PartDocAssembly{}, bad
	}
	s := partDocAssemble(o.man, o.file, o.sections, o.disk)
	if s.refuse != nil {
		return PartDocAssembly{}, s.refuse
	}
	doc := o.man.Document
	if s.done {
		return PartDocAssembly{Word: "UNCHANGED", Document: doc, SHA256: s.now}, nil
	}
	if s.write != nil {
		if bad := partDocPut(w, o, s.write, "assembled"); bad != nil {
			return PartDocAssembly{}, bad
		}
	}
	if err := w.FS.Append(o.at+"/.manifest", record.PartSectionAssembledRow(s.now), 0o644); err != nil {
		return PartDocAssembly{}, partDocUnrecorded(doc, o.file, s.now)
	}
	if !keep {
		if bad := partDocDrop(w, o, partDocHashes(o.man, o.disk.copies), "assembled", s.now); bad != nil {
			return PartDocAssembly{}, bad
		}
	}
	return PartDocAssembly{Word: "ASSEMBLED", Document: doc, SHA256: s.now}, nil
}

// PartReassemble writes the copies a PartAssemble kept, edited since, over the document once more: the
// document, then the manifest, then the copies' deletion. A run that ended between two of those is finished
// by the next. A copy written after its bytes were read is kept, and refused over.
func PartReassemble(w base.World, dir string) (PartDocAssembly, error) {
	o, bad := partDocOpenSplit(w, dir)
	if bad != nil {
		return PartDocAssembly{}, bad
	}
	s := partDocReassemble(o.man, o.file, o.sections, o.disk)
	if s.refuse != nil {
		return PartDocAssembly{}, s.refuse
	}
	doc := o.man.Document
	if s.done {
		if bad := partDocDrop(w, o, o.man.Copies, "reassembled", s.now); bad != nil {
			return PartDocAssembly{}, bad
		}
		return PartDocAssembly{Word: "UNCHANGED", Document: doc, SHA256: s.now, From: o.man.ReassembledFrom}, nil
	}
	if s.write != nil {
		if bad := partDocPut(w, o, s.write, "reassembled"); bad != nil {
			return PartDocAssembly{}, bad
		}
	}
	read := partDocHashes(o.man, o.disk.copies)
	from := o.man.Assembled
	if err := w.FS.WriteFile(o.at+"/.manifest", record.PartSectionManifestReassembled(o.raw, read, from, s.now), 0o644); err != nil {
		return PartDocAssembly{}, partDocUnrecorded(doc, o.file, s.now)
	}
	if bad := partDocDrop(w, o, read, "reassembled", s.now); bad != nil {
		return PartDocAssembly{}, bad
	}
	return PartDocAssembly{Word: "REASSEMBLED", Document: doc, SHA256: s.now, From: from}, nil
}
