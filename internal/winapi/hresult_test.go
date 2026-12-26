package winapi

import "testing"

func TestHRESULTHelpers(t *testing.T) {
	if HRESULTFailed(0) {
		t.Fatal("S_OK should succeed")
	}
	if !HRESULTFailed(0x800704C7) {
		t.Fatal("cancelled HRESULT should fail")
	}
	if !HRESULTCancelled(0x800704C7) {
		t.Fatal("expected cancelled")
	}
	// Sign-extended 32-bit HRESULT as returned by some syscall paths.
	signExtended := uintptr(0xFFFFFFFF800704C7)
	if !HRESULTCancelled(signExtended) {
		t.Fatalf("sign-extended cancel not detected: %#x", signExtended)
	}
	if !HRESULTFailed(signExtended) {
		t.Fatal("sign-extended failure not detected")
	}
}
