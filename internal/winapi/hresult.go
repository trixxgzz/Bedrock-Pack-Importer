package winapi

// HRESULTFailed reports whether a COM HRESULT indicates failure.
// The low 32 bits are used so sign-extended syscall results still compare correctly.
func HRESULTFailed(hr uintptr) bool {
	return int32(hr) < 0
}

// HRESULTCancelled reports ERROR_CANCELLED / HRESULT_FROM_WIN32(ERROR_CANCELLED).
func HRESULTCancelled(hr uintptr) bool {
	return uint32(hr) == 0x800704C7
}
