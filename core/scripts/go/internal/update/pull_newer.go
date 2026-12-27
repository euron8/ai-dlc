package update

// pullNewerRead reads how a stamp's commit and theirs lie. The clone's HEAD is upstream's main.
func pullNewerRead(d *Dist, stamp, theirs string) (f pullNewerFacts, err error) {
	f.Stamp, f.Theirs = stamp, theirs
	if f.Main, err = d.Commit("HEAD"); err != nil {
		return f, err
	}
	for _, q := range []struct {
		older, newer string
		is           *bool
	}{
		{stamp, theirs, &f.Newer}, {theirs, stamp, &f.Older}, {stamp, f.Main, &f.StampOnMain}, {theirs, f.Main, &f.TheirsOnMain}, {f.Main, stamp, &f.MainOlder},
	} {
		if *q.is, err = d.IsAncestor(q.older, q.newer); err != nil {
			return f, err
		}
	}
	return f, nil
}
