package record

import "ai-dlc/internal/base"

// PartMapName is the map record's file name in a pass directory. Like .era, it is not content of the pass.
const PartMapName = ".map"

// PartMapWrite writes a pass directory's map record.
func PartMapWrite(w base.World, dir string, r PartMapRecord) error {
	return w.FS.WriteFile(dir+"/"+PartMapName, PartMapEncode(r), 0o644)
}

// PartMapRead reads it. A pass opened without one answers an error wrapping fs.ErrNotExist.
func PartMapRead(w base.World, dir string) (PartMapRecord, error) {
	data, err := w.FS.ReadFile(dir + "/" + PartMapName)
	if err != nil {
		return PartMapRecord{}, err
	}
	return PartMapParse(data)
}
