package record

import "ai-dlc/internal/base"

// StoriesDeclared reads where the sprint status schema declares the stories to lie. A schema that cannot be read is
// an error.
func StoriesDeclared(w base.World) (StoriesPlace, error) {
	s, err := SprintLoadSchema(w)
	if err != nil {
		return StoriesPlace{}, err
	}
	return s.StoriesPlace()
}
