package checks

// LayerField is the first value of a key in a layer entry's frontmatter; "" for none.
func LayerField(text, key string) string { return layerField(text, key) }

// LayerSameTitle says whether two titles name one thing.
func LayerSameTitle(a, b string) bool { return layerSameTitle(a, b) }
