package sanitize

import "testing"

func TestStripFormatting(t *testing.T) {
	if got := StripFormatting("§aHello §lWorld"); got != "Hello World" {
		t.Fatalf("got %q", got)
	}
}

func TestFolderNameSanitizesWindowsReservedAndInvalidChars(t *testing.T) {
	got := FolderName(`Cool:Pack*?<>|`)
	if got != "Cool_Pack_____" {
		t.Fatalf("got %q", got)
	}
	if FolderName("CON") != "_CON" {
		t.Fatalf("reserved name not prefixed: %q", FolderName("CON"))
	}
	if FolderName("trailing. ") != "trailing" {
		t.Fatalf("got %q", FolderName("trailing. "))
	}
	if FolderName("   ") != "Imported Pack" {
		t.Fatalf("empty name fallback failed")
	}
}

func TestZipSlipRejected(t *testing.T) {
	bad := []string{"../evil.txt", "..\\evil.txt", "/abs/path", "C:/Windows/notepad.exe", "foo/../../etc/passwd", `\\server\share\evil.txt`, "//server/share/evil.txt"}
	for _, n := range bad {
		if ZipEntrySafe(n) {
			t.Fatalf("expected %q to be rejected", n)
		}
	}
	good := []string{"manifest.json", "textures/blocks/stone.png", "folder/pack_icon.png"}
	for _, n := range good {
		if !ZipEntrySafe(n) {
			t.Fatalf("expected %q to be allowed", n)
		}
	}
}
