//go:build !windows

package winapi

import "fmt"

func EnableDarkTitleBar(hwnd uintptr) {}

func MessageBox(hwnd uintptr, title, text string) {}

func OpenFolder(hwnd uintptr, path string) error {
	return fmt.Errorf("opening folders is only supported on Windows")
}

func PickFolder(hwnd uintptr, title string) (string, error) {
	return "", fmt.Errorf("folder picker is only supported on Windows")
}

func PickPackFiles(hwnd uintptr) ([]string, error) {
	return nil, fmt.Errorf("file picker is only supported on Windows")
}

func IsCancelled(err error) bool { return false }
