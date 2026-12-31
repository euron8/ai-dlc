package update

import "ai-dlc/internal/base"

// shownError is an error whose text holds what another wrote, such as a path: printed on one line, and still the error it wraps.
type shownError struct{ err error }

func (e shownError) Error() string { return base.ShownName(e.err.Error()) }
func (e shownError) Unwrap() error { return e.err }

// shownErr is err as a message prints it. err must not be nil.
func shownErr(err error) error { return shownError{err} }
