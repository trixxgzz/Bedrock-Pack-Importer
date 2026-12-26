package manifest

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/trix-bt287/bedrock-pack-importer/internal/sanitize"
)

// Manifest is a tolerant view of a Bedrock pack manifest.json.
type Manifest struct {
	FormatVersion any      `json:"format_version"`
	Header        Header   `json:"header"`
	Modules       []Module `json:"modules"`
}

// Header holds the pack identity fields.
type Header struct {
	Name        string  `json:"name"`
	Description string  `json:"description"`
	UUID        string  `json:"uuid"`
	Version     Version `json:"version"`
}

// Module describes a pack module (resources, data, skin_pack, ...).
type Module struct {
	Type        string  `json:"type"`
	UUID        string  `json:"uuid"`
	Description string  `json:"description"`
	Version     Version `json:"version"`
}

// Version is a Bedrock [major, minor, patch] version that also accepts strings.
type Version struct {
	Major int
	Minor int
	Patch int
	Raw   string
}

func (v Version) String() string {
	if v.Raw != "" {
		return v.Raw
	}
	return fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch)
}

func (v *Version) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if len(data) == 0 || string(data) == "null" {
		return nil
	}
	if data[0] == '"' {
		var s string
		if err := json.Unmarshal(data, &s); err != nil {
			return err
		}
		v.Raw = s
		parts := strings.Split(s, ".")
		if len(parts) > 0 {
			v.Major, _ = strconv.Atoi(parts[0])
		}
		if len(parts) > 1 {
			v.Minor, _ = strconv.Atoi(parts[1])
		}
		if len(parts) > 2 {
			v.Patch, _ = strconv.Atoi(parts[2])
		}
		return nil
	}
	if data[0] == '[' {
		var nums []json.Number
		if err := json.Unmarshal(data, &nums); err != nil {
			var ints []int
			if err2 := json.Unmarshal(data, &ints); err2 != nil {
				return err
			}
			if len(ints) > 0 {
				v.Major = ints[0]
			}
			if len(ints) > 1 {
				v.Minor = ints[1]
			}
			if len(ints) > 2 {
				v.Patch = ints[2]
			}
			v.Raw = v.dotted()
			return nil
		}
		if len(nums) > 0 {
			v.Major = atoiLoose(nums[0].String())
		}
		if len(nums) > 1 {
			v.Minor = atoiLoose(nums[1].String())
		}
		if len(nums) > 2 {
			v.Patch = atoiLoose(nums[2].String())
		}
		v.Raw = v.dotted()
		return nil
	}
	if data[0] == '{' {
		var obj struct {
			Major int `json:"major"`
			Minor int `json:"minor"`
			Patch int `json:"patch"`
		}
		if err := json.Unmarshal(data, &obj); err != nil {
			return err
		}
		v.Major, v.Minor, v.Patch = obj.Major, obj.Minor, obj.Patch
		v.Raw = v.dotted()
		return nil
	}
	var n json.Number
	if err := json.Unmarshal(data, &n); err == nil {
		v.Major, _ = strconv.Atoi(n.String())
		v.Raw = v.dotted()
		return nil
	}
	return fmt.Errorf("unsupported version value: %s", string(data))
}

func (v Version) dotted() string {
	return fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch)
}

func atoiLoose(s string) int {
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}
	return int(f)
}

// Parse reads a Bedrock manifest.json payload, tolerating UTF-8 BOMs, comments,
// and trailing commas that community packs often include.
func Parse(raw []byte) (*Manifest, error) {
	cleaned := CleanJSON(raw)
	var m Manifest
	if err := json.Unmarshal(cleaned, &m); err != nil {
		return nil, fmt.Errorf("manifest.json: %w", err)
	}
	m.Header.Name = sanitize.StripFormatting(m.Header.Name)
	m.Header.Description = sanitize.StripFormatting(m.Header.Description)
	m.Header.UUID = strings.TrimSpace(m.Header.UUID)
	return &m, nil
}

// CleanJSON strips UTF-8/UTF-16 BOMs, // and /* */ comments, and trailing commas.
func CleanJSON(raw []byte) []byte {
	raw = decodeManifestBytes(raw)
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	raw = stripComments(raw)
	raw = stripTrailingCommas(raw)
	return bytes.TrimSpace(raw)
}

func decodeManifestBytes(raw []byte) []byte {
	if len(raw) >= 2 {
		switch {
		case raw[0] == 0xFF && raw[1] == 0xFE:
			return utf16BytesToUTF8(raw[2:], binary.LittleEndian)
		case raw[0] == 0xFE && raw[1] == 0xFF:
			return utf16BytesToUTF8(raw[2:], binary.BigEndian)
		}
	}
	// UTF-16 without BOM: JSON starting with '{' or whitespace then '{' and NULs.
	if looksLikeUTF16LE(raw) {
		return utf16BytesToUTF8(raw, binary.LittleEndian)
	}
	return raw
}

func looksLikeUTF16LE(raw []byte) bool {
	if len(raw) < 4 || len(raw)%2 != 0 {
		return false
	}
	// ASCII '{' in UTF-16 LE is 7B 00.
	nuls := 0
	limit := len(raw)
	if limit > 64 {
		limit = 64
	}
	for i := 1; i < limit; i += 2 {
		if raw[i] == 0 {
			nuls++
		}
	}
	return nuls >= 8 && raw[0] != 0 && raw[1] == 0
}

func utf16BytesToUTF8(raw []byte, order binary.ByteOrder) []byte {
	if len(raw)%2 == 1 {
		raw = raw[:len(raw)-1]
	}
	u16 := make([]uint16, len(raw)/2)
	for i := 0; i < len(u16); i++ {
		u16[i] = order.Uint16(raw[i*2:])
	}
	return []byte(string(utf16.Decode(u16)))
}

func stripComments(src []byte) []byte {
	var out bytes.Buffer
	out.Grow(len(src))
	inString := false
	escaped := false
	for i := 0; i < len(src); i++ {
		c := src[i]
		if inString {
			out.WriteByte(c)
			if escaped {
				escaped = false
				continue
			}
			if c == '\\' {
				escaped = true
				continue
			}
			if c == '"' {
				inString = false
			}
			continue
		}
		if c == '"' {
			inString = true
			out.WriteByte(c)
			continue
		}
		if c == '/' && i+1 < len(src) {
			next := src[i+1]
			if next == '/' {
				i += 2
				for i < len(src) && src[i] != '\n' {
					i++
				}
				if i < len(src) {
					out.WriteByte('\n')
				}
				continue
			}
			if next == '*' {
				i += 2
				for i+1 < len(src) && !(src[i] == '*' && src[i+1] == '/') {
					if src[i] == '\n' {
						out.WriteByte('\n')
					}
					i++
				}
				i++ // skip '/'
				continue
			}
		}
		out.WriteByte(c)
	}
	return out.Bytes()
}

func stripTrailingCommas(src []byte) []byte {
	var out bytes.Buffer
	out.Grow(len(src))
	inString := false
	escaped := false
	for i := 0; i < len(src); i++ {
		c := src[i]
		if inString {
			out.WriteByte(c)
			if escaped {
				escaped = false
				continue
			}
			if c == '\\' {
				escaped = true
				continue
			}
			if c == '"' {
				inString = false
			}
			continue
		}
		if c == '"' {
			inString = true
			out.WriteByte(c)
			continue
		}
		if c == ',' {
			j := i + 1
			for j < len(src) && unicode.IsSpace(rune(src[j])) {
				j++
			}
			if j < len(src) && (src[j] == '}' || src[j] == ']') {
				continue
			}
		}
		out.WriteByte(c)
	}
	return out.Bytes()
}

// PackTypeFolder maps a module type to the Bedrock destination folder.
func PackTypeFolder(modules []Module) string {
	priority := []string{"resources", "client_data", "data", "javascript", "script", "skin_pack"}
	found := map[string]bool{}
	for _, m := range modules {
		found[strings.ToLower(strings.TrimSpace(m.Type))] = true
	}
	for _, t := range priority {
		if found[t] {
			return folderForModule(t)
		}
	}
	if len(modules) > 0 {
		return folderForModule(strings.ToLower(modules[0].Type))
	}
	return "resource_packs"
}

func folderForModule(t string) string {
	switch t {
	case "resources", "client_data":
		return "resource_packs"
	case "data", "javascript", "script":
		return "behavior_packs"
	case "skin_pack":
		return "skin_packs"
	default:
		return "resource_packs"
	}
}

// PrimaryModuleType returns the first recognized module type, or "resources".
func PrimaryModuleType(modules []Module) string {
	for _, m := range modules {
		t := strings.ToLower(strings.TrimSpace(m.Type))
		if t != "" {
			return t
		}
	}
	return "resources"
}
