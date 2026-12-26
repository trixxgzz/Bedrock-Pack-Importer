package winapi

import (
	"path/filepath"
	"unicode/utf16"
)

// SplitOFNBuffer parses a GetOpenFileNameW multi-select buffer.
// A single selection is one full path. Multiple selections are
// directory, file1, file2, ..., terminated by an extra NUL.
func SplitOFNBuffer(buf []uint16) []string {
	var parts []string
	start := 0
	for i, c := range buf {
		if c == 0 {
			if i == start {
				break
			}
			parts = append(parts, string(utf16.Decode(buf[start:i])))
			start = i + 1
		}
	}
	if len(parts) == 0 {
		return nil
	}
	if len(parts) == 1 {
		return parts
	}
	dir := parts[0]
	out := make([]string, 0, len(parts)-1)
	for _, name := range parts[1:] {
		out = append(out, filepath.Join(dir, name))
	}
	return out
}
