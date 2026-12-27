package update

import (
	"bytes"
	"fmt"

	"ai-dlc/internal/base"
)

// ClassifyBlocks is the changed places of two texts, first to last; none when they are the same bytes. It
// runs outside every repository, so no setting and no attribute of the project's or the user's changes the
// answer. Two texts that differ and give no block are an error.
func ClassifyBlocks(w base.World, a, b []byte) ([]ClassifyBlock, error) {
	if bytes.Equal(a, b) {
		return nil, nil
	}
	t, err := classifyTempNew(w)
	if err != nil {
		return nil, err
	}
	defer t.end()
	if err := t.put("a", a); err != nil {
		return nil, err
	}
	if err := t.put("b", b); err != nil {
		return nil, err
	}
	out := w.Run(base.Cmd{Dir: t.dir, Argv: classifyBlocksArgs(), Unset: classifyBlocksUnset(), Env: classifyBlocksEnv()})
	if out.Err != nil {
		return nil, fmt.Errorf("the comparison did not run: %w", out.Err)
	}
	if out.Exit != 1 {
		return nil, fmt.Errorf("the comparison did not answer%s", distSaid(out))
	}
	return classifyBlocksParse(string(out.Stdout))
}
