// Package magic infers file types from their magic bytes.
//
// References:
//   - https://en.wikipedia.org/wiki/List_of_file_signatures
//   - https://developer.mozilla.org/pt-BR/docs/Web/HTTP/MIME_types
package magic

import "bytes"

// FileType describes a file format and the signature that identifies it.
type FileType struct {
	Description string
	MIME        string
	Extension   string
	Magic       []byte
	Offset      int
	also        []signature // extra signatures that must match too
}

type signature struct {
	offset int
	magic  []byte
}

func (ft *FileType) matches(data []byte) bool {
	if !hasAt(data, ft.Offset, ft.Magic) {
		return false
	}
	for _, s := range ft.also {
		if !hasAt(data, s.offset, s.magic) {
			return false
		}
	}
	return true
}

// specificity is the number of bytes checked; more bytes mean a stronger match.
func (ft *FileType) specificity() int {
	total := weight(ft.Magic)
	for _, s := range ft.also {
		total += weight(s.magic)
	}
	return total
}

func hasAt(data []byte, offset int, magic []byte) bool {
	return offset >= 0 && offset <= len(data) && bytes.HasPrefix(data[offset:], magic)
}

// weight ignores all-zero signatures, which match padding in many formats.
func weight(magic []byte) int {
	if bytes.Count(magic, []byte{0}) == len(magic) {
		return 0
	}
	return len(magic)
}
