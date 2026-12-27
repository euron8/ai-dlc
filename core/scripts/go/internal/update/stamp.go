package update

import (
	"bytes"
	"errors"
	"fmt"

	"ai-dlc/internal/base"
)

// StampRead reads the project's stamp.
func StampRead(p Proj) (s Stamp, present bool, err error) {
	text, present, err := p.Read(StampRel)
	if err != nil || !present {
		return Stamp{}, false, err
	}
	s, err = StampParse(text)
	return s, err == nil, err
}

// StampWrite moves the pairs that are given, keeps every other line, and reads the result back. A pair not given stays
// where it was: when the rulebook moves and the stamp does not say where the tool is, the tool gets its lines. An error leaves
// the stamp as it was, unless it says otherwise.
func StampWrite(p Proj, rulebook, skill *StampPair) error {
	info, present, err := p.Lstat(StampRel)
	if err != nil {
		return err
	}
	if !present {
		return errors.New("the project has no stamp to move")
	}
	if !info.IsRegular {
		return fmt.Errorf("%s is not a plain file, and is not written through", StampRel)
	}
	text, _, err := p.Read(StampRel)
	if err != nil {
		return err
	}
	next, err := stampRewrite(text, rulebook, skill)
	if err != nil {
		return err
	}
	at, err := p.Path(StampRel)
	if err != nil {
		return err
	}
	if err := p.w.FS.WriteFile(at, next, info.Mode&0o777); err != nil {
		return err
	}
	back, present, err := p.Read(StampRel)
	if err != nil || !present || !bytes.Equal(back, next) {
		return fmt.Errorf("%s was written and does not read back as written: look at it before the next pull", base.ShownName(at))
	}
	return nil
}
