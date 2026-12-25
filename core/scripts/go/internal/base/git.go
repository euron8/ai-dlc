package base

// Git runs git through the World. An empty dir runs it where the caller stands.
func Git(w World, dir string, args ...string) Out {
	return w.Run(Cmd{Dir: dir, Argv: append([]string{"git"}, args...)})
}
