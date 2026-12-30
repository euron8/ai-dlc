package record

import (
	"bytes"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// GitBatchBlobs reads what `git cat-file --batch` wrote for these ids, in their order. Every one must be there, be a blob
// and be whole, and nothing may be left over. With an error the blobs read before it are returned, so that their number is
// the place of the id that failed.
func GitBatchBlobs(out []byte, ids []string) ([][]byte, error) {
	var blobs [][]byte
	for _, id := range ids {
		head, rest, ok := bytes.Cut(out, []byte("\n"))
		size, isBlob := strings.CutPrefix(string(head), id+" blob ")
		n, err := strconv.Atoi(size)
		if !ok || !isBlob || err != nil || n < 0 || len(rest) <= n || rest[n] != '\n' {
			return blobs, fmt.Errorf("the object %s could not be read", id)
		}
		blobs = append(blobs, rest[:n])
		out = rest[n+1:]
	}
	if len(out) != 0 {
		return blobs, errors.New("git wrote more objects than were asked for")
	}
	return blobs, nil
}
