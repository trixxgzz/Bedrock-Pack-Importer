package manifest

import (
	"strings"
	"testing"
)

func TestParseBOMCommentsTrailingCommasAndFormatting(t *testing.T) {
	raw := append([]byte{0xEF, 0xBB, 0xBF}, []byte(`
{
  // community pack comment
  "format_version": 2,
  "header": {
    "name": "§aEmerald §lPack",
    "description": "§7A shiny pack",
    "uuid": "11111111-1111-1111-1111-111111111111",
    "version": [1, 2, 3], /* block comment */
  },
  "modules": [
    {
      "type": "resources",
      "uuid": "22222222-2222-2222-2222-222222222222",
      "version": [1, 2, 3],
    },
  ],
}
`)...)
	m, err := Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if m.Header.Name != "Emerald Pack" {
		t.Fatalf("name = %q", m.Header.Name)
	}
	if m.Header.Description != "A shiny pack" {
		t.Fatalf("description = %q", m.Header.Description)
	}
	if m.Header.UUID != "11111111-1111-1111-1111-111111111111" {
		t.Fatalf("uuid = %q", m.Header.UUID)
	}
	if m.Header.Version.String() != "1.2.3" {
		t.Fatalf("version = %q", m.Header.Version.String())
	}
	if PackTypeFolder(m.Modules) != "resource_packs" {
		t.Fatalf("folder = %s", PackTypeFolder(m.Modules))
	}
}

func TestCommentsInsideStringsArePreserved(t *testing.T) {
	raw := []byte(`{"header":{"name":"Keep // this","description":"http://example.com","uuid":"x","version":[1,0,0]},"modules":[{"type":"data"}]}`)
	m, err := Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if m.Header.Name != "Keep // this" {
		t.Fatalf("name = %q", m.Header.Name)
	}
	if !strings.Contains(m.Header.Description, "http://example.com") {
		t.Fatalf("description = %q", m.Header.Description)
	}
	if PackTypeFolder(m.Modules) != "behavior_packs" {
		t.Fatalf("expected behavior_packs, got %s", PackTypeFolder(m.Modules))
	}
}

func TestParseUTF16AndHTTPSAndFloatVersion(t *testing.T) {
	jsonText := `{"format_version":1,"header":{"name":"URL Pack","description":"See https://example.com/pack","uuid":"u","version":[1.0,2.0,3.0]},"modules":[{"type":"skin_pack"}]}`
	u16 := utf16LEBOM(jsonText)
	m, err := Parse(u16)
	if err != nil {
		t.Fatal(err)
	}
	if m.Header.Description != "See https://example.com/pack" {
		t.Fatalf("description = %q", m.Header.Description)
	}
	if m.Header.Version.String() != "1.2.3" {
		t.Fatalf("version = %q", m.Header.Version.String())
	}
	if PackTypeFolder(m.Modules) != "skin_packs" {
		t.Fatalf("folder = %s", PackTypeFolder(m.Modules))
	}
}

func utf16LEBOM(s string) []byte {
	out := []byte{0xFF, 0xFE}
	for _, r := range s {
		out = append(out, byte(r), 0)
	}
	return out
}

func TestSkinPackModule(t *testing.T) {
	if PackTypeFolder([]Module{{Type: "skin_pack"}}) != "skin_packs" {
		t.Fatal("skin_pack should map to skin_packs")
	}
	if PackTypeFolder(nil) != "resource_packs" {
		t.Fatal("default should be resource_packs")
	}
}
