package pack

import (
	"archive/zip"
	"bytes"
	"fmt"
	"strings"

	"github.com/trix-bt287/bedrock-pack-importer/internal/sanitize"
)

// readNestedBytes walks InnerArchive, which is a slash-separated chain of nested
// archive names such as "Cool Pack.mcpack" or "outer.mcaddon/inner.mcpack".
func readNestedBytes(zr *zip.Reader, inner string) ([]byte, error) {
	inner = strings.Trim(inner, "/")
	if inner == "" {
		return nil, fmt.Errorf("empty nested archive path")
	}
	current := zr
	remaining := inner
	for {
		file, rest, err := findNestedFile(current, remaining)
		if err != nil {
			return nil, err
		}
		data, err := readLimited(file, maxNestedArchive)
		if err != nil {
			return nil, err
		}
		if rest == "" {
			return data, nil
		}
		next, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return nil, fmt.Errorf("nested archive %q: %w", remaining, err)
		}
		current = next
		remaining = rest
	}
}

func findNestedFile(zr *zip.Reader, remaining string) (*zip.File, string, error) {
	remaining = strings.ReplaceAll(remaining, "\\", "/")
	// Prefer the longest matching entry name so "folder/pack.mcpack" wins over "pack.mcpack".
	var best *zip.File
	bestNorm := ""
	for _, f := range zr.File {
		norm := sanitize.NormalizeZipPath(f.Name)
		if norm == "" {
			continue
		}
		if remaining == norm || strings.HasPrefix(remaining, norm+"/") {
			if len(norm) > len(bestNorm) {
				best = f
				bestNorm = norm
			}
		}
	}
	if best == nil {
		return nil, "", fmt.Errorf("nested archive %q not found", remaining)
	}
	rest := strings.TrimPrefix(remaining, bestNorm)
	rest = strings.TrimPrefix(rest, "/")
	return best, rest, nil
}
