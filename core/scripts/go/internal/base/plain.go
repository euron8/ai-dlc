package base

import "fmt"

// ReadPlain reads a file whose name came out of a listing. What is there and is neither a plain file nor a
// directory (a pipe, a socket, a device), links followed, is an error and is never opened: reading it can wait
// for ever.
func ReadPlain(fsys FS, path string) ([]byte, error) {
	st, err := fsys.Stat(path)
	if err != nil {
		return nil, err
	}
	if !st.IsDir && !st.IsRegular {
		return nil, fmt.Errorf("%s is neither a plain file nor a directory", ShownName(path))
	}
	return fsys.ReadFile(path)
}
