package base

import "bytes"

// tailFromWholeLine takes the bytes read for a tail with ONE extra byte in front. When that byte ends a
// line the tail starts on a line boundary and is returned whole; otherwise the tail starts inside a line
// and everything up to and including the first newline is dropped. A tail holding no newline at all is
// part of one line and nothing of it is whole.
func tailFromWholeLine(withOneBefore []byte) []byte {
	if len(withOneBefore) == 0 {
		return nil
	}
	tail := withOneBefore[1:]
	if withOneBefore[0] == '\n' {
		return tail
	}
	i := bytes.IndexByte(tail, '\n')
	if i < 0 {
		return []byte{}
	}
	return tail[i+1:]
}
