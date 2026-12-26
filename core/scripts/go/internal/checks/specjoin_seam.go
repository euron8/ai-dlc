package checks

// specJoinLocked reads the bodies of a file's LOCKED_REQUIREMENTS blocks, one string a block, in order: the
// reader `check locked-anchor` reads them with. An opener with no closer is an error, never a file with no
// block. path is taken against w.Cwd.
var specJoinLocked = AnchorBlocks
