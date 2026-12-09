package magic

import (
	"errors"
	"testing"
)

func sample(size int, parts map[int]string) []byte {
	data := make([]byte, size)
	for offset, s := range parts {
		copy(data[offset:], s)
	}
	return data
}

func TestLookup(t *testing.T) {
	cases := map[string]map[int]string{
		"gif":  {0: "GIF89a"},
		"cr2":  {0: "II\x2a\x00\x10\x00\x00\x00CR"},
		"3gp":  {4: "ftyp3gp"},
		"epub": {0: "PK\x03\x04", 50: "epub"},
		"tar":  {0: "a.txt", 0x101: "ustar\x0000"},
		"iso":  {0x8001: "CD001"},
		"wav":  {0: "RIFF", 8: "WAVE"},
		"webp": {0: "RIFF", 8: "WEBP"},
		"mkv":  {0: "\x1a\x45\xdf\xa3"},
		"webm": {0: "\x1a\x45\xdf\xa3", 31: "webm"},
		"rtf":  {0: `{\rtf1`},
	}
	for want, parts := range cases {
		got, err := Lookup(sample(0x9000, parts))
		if err != nil || got.Extension != want {
			t.Errorf("want %q, got %+v (%v)", want, got, err)
		}
	}
}

func TestLookupUnknown(t *testing.T) {
	for _, data := range [][]byte{nil, []byte("??"), []byte("RIFF")} {
		if _, err := Lookup(data); !errors.Is(err, ErrUnknown) {
			t.Errorf("%q: want ErrUnknown, got %v", data, err)
		}
	}
}
