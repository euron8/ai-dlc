package state

import "ai-dlc/internal/base"

// storyShown is the values of a message as it prints them: a text or an error that holds a control character, a
// character that ends a line or bytes that are not UTF-8 is quoted, as base.ShownName quotes a name. An error of
// another package can hold a file's name as the file system has it, and printed raw it would write lines of its own.
func storyShown(a []any) []any {
	out := make([]any, len(a))
	for i, v := range a {
		switch v := v.(type) {
		case string:
			out[i] = base.ShownName(v)
		case error:
			out[i] = base.ShownName(v.Error())
		default:
			out[i] = v
		}
	}
	return out
}
