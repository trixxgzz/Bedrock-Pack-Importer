package winapi

import (
	"path/filepath"
	"testing"
	"unicode/utf16"
)

func TestSplitOFNBufferSingleAndMulti(t *testing.T) {
	single := utf16.Encode([]rune(`C:\Packs\Cool Pack.mcpack` + "\x00"))
	got := SplitOFNBuffer(single)
	if len(got) != 1 || got[0] != `C:\Packs\Cool Pack.mcpack` {
		t.Fatalf("single = %#v", got)
	}

	multiRunes := []rune("C:\\Packs\x00Alpha.mcpack\x00Beta Pack.mcaddon\x00\x00")
	multi := utf16.Encode(multiRunes)
	got = SplitOFNBuffer(multi)
	if len(got) != 2 {
		t.Fatalf("multi = %#v", got)
	}
	if got[0] != filepath.Join(`C:\Packs`, "Alpha.mcpack") && got[0] != `C:\Packs\Alpha.mcpack` && got[0] != `C:\Packs/Alpha.mcpack` {
		// filepath.Join uses OS separator.
		want := filepath.Join(`C:\Packs`, "Alpha.mcpack")
		if got[0] != want {
			t.Fatalf("first = %q want %q", got[0], want)
		}
	}
}

func TestSplitOFNBufferUnicode(t *testing.T) {
	buf := utf16.Encode([]rune("D:\\パック\x00夜景.mcpack\x00\x00"))
	got := SplitOFNBuffer(buf)
	if len(got) != 1 {
		t.Fatalf("got %#v", got)
	}
	if filepath.Base(got[0]) != "夜景.mcpack" && got[0] != `D:\パック\夜景.mcpack` {
		// On Unix, backslash is not a separator, so Base may return the whole string.
		if got[0] != filepath.Join(`D:\パック`, "夜景.mcpack") && got[0] != `D:\パック\夜景.mcpack` {
			t.Fatalf("unicode path = %q", got[0])
		}
	}
}
