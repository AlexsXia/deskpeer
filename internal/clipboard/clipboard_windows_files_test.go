//go:build windows

package clipboard

import (
	"encoding/binary"
	"testing"
	"unicode/utf16"
)

func TestEncodeDropFiles(t *testing.T) {
	paths := []string{`C:\Temp\one.txt`, `C:\Temp\two.txt`}
	data := encodeDropFiles(paths)
	if len(data) < dropFilesSize {
		t.Fatal("drop file buffer is too short")
	}
	if binary.LittleEndian.Uint32(data[0:4]) != dropFilesSize {
		t.Fatalf("pFiles = %d", binary.LittleEndian.Uint32(data[0:4]))
	}
	if binary.LittleEndian.Uint32(data[16:20]) != 1 {
		t.Fatal("drop file buffer is not UTF-16")
	}
	units := make([]uint16, (len(data)-dropFilesSize)/2)
	for i := range units {
		units[i] = binary.LittleEndian.Uint16(data[dropFilesSize+i*2:])
	}
	var got []string
	for len(units) > 0 {
		end := 0
		for end < len(units) && units[end] != 0 {
			end++
		}
		if end == 0 {
			break
		}
		got = append(got, string(utf16.Decode(units[:end])))
		units = units[end+1:]
	}
	if len(got) != len(paths) || got[0] != paths[0] || got[1] != paths[1] {
		t.Fatalf("drop paths = %#v, want %#v", got, paths)
	}
}
