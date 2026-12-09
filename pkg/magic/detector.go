package magic

import (
	"cmp"
	"errors"
	"slices"
)

// ErrUnknown is returned when the file type cannot be determined.
var ErrUnknown = errors.New("unknown file type")

// Detector matches data against a fixed set of file types.
// It is safe for concurrent use.
type Detector struct {
	types []FileType
}

// NewDetector builds a Detector. The most specific signatures are tried first;
// ties go to the higher offset, then to declaration order.
func NewDetector(types []FileType) *Detector {
	ordered := slices.Clone(types)
	slices.SortStableFunc(ordered, func(a, b FileType) int {
		return cmp.Or(
			cmp.Compare(b.specificity(), a.specificity()),
			cmp.Compare(b.Offset, a.Offset),
		)
	})
	return &Detector{types: ordered}
}

// Detect returns the file type of data, or ErrUnknown.
func (d *Detector) Detect(data []byte) (*FileType, error) {
	for i := range d.types {
		if d.types[i].matches(data) {
			found := d.types[i] // copy: callers cannot change the table
			return &found, nil
		}
	}
	return nil, ErrUnknown
}
