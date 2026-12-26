//go:build windows

package winapi

import (
	"fmt"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	swShownormal = 1

	fosOverwritePrompt = 0x00000002
	fosStrictFileTypes = 0x00000004
	fosNoChangeDir     = 0x00000008
	fosPickFolders     = 0x00000020
	fosForceFileSystem = 0x00000040
	fosAllowMulti      = 0x00000200
	fosPathMustExist   = 0x00000800
	fosFileMustExist   = 0x00001000

	sigdnFileSysPath = 0x80058000

	clsctxInprocServer = 0x1

	coinitApartmentThreaded = 0x2

	ofnExplorer         = 0x00080000
	ofnAllowMultiSelect = 0x00000200
	ofnFileMustExist    = 0x00001000
	ofnPathMustExist    = 0x00000800
	ofnHideReadOnly     = 0x00000004
	ofnNoChangeDir      = 0x00000008
	ofnEnableSizing     = 0x00800000

	mbIconError = 0x00000010

	dwmwaUseImmersiveDarkMode = 20
)

var (
	ole32                = windows.NewLazySystemDLL("ole32.dll")
	shell32              = windows.NewLazySystemDLL("shell32.dll")
	user32               = windows.NewLazySystemDLL("user32.dll")
	comdlg32             = windows.NewLazySystemDLL("comdlg32.dll")
	dwmapi               = windows.NewLazySystemDLL("dwmapi.dll")
	procCoInitializeEx   = ole32.NewProc("CoInitializeEx")
	procCoCreateInstance = ole32.NewProc("CoCreateInstance")
	procCoTaskMemFree    = ole32.NewProc("CoTaskMemFree")
	procShellExecuteW    = shell32.NewProc("ShellExecuteW")
	procMessageBoxW      = user32.NewProc("MessageBoxW")
	procGetOpenFileNameW = comdlg32.NewProc("GetOpenFileNameW")
	procDwmSetWindowAttr = dwmapi.NewProc("DwmSetWindowAttribute")
)

var (
	clsidFileOpenDialog = windows.GUID{Data1: 0xDC1C5A9C, Data2: 0xE88A, Data3: 0x4DDE, Data4: [8]byte{0xA5, 0xA1, 0x60, 0xF8, 0x2A, 0x20, 0xAE, 0xF7}}
	iidIFileOpenDialog  = windows.GUID{Data1: 0xD57C7288, Data2: 0xD4AD, Data3: 0x4768, Data4: [8]byte{0xBE, 0x02, 0x9D, 0x96, 0x53, 0x2D, 0x96, 0x0}}
	iidIShellItem       = windows.GUID{Data1: 0x43826D1E, Data2: 0xE718, Data3: 0x42EE, Data4: [8]byte{0xBC, 0x55, 0xA1, 0xE2, 0x61, 0xC3, 0x7B, 0xFE}}
)

type iUnknownVtbl struct {
	QueryInterface uintptr
	AddRef         uintptr
	Release        uintptr
}

type iModalWindowVtbl struct {
	iUnknownVtbl
	Show uintptr
}

type iFileDialogVtbl struct {
	iModalWindowVtbl
	SetFileTypes        uintptr
	SetFileTypeIndex    uintptr
	GetFileTypeIndex    uintptr
	Advise              uintptr
	Unadvise            uintptr
	SetOptions          uintptr
	GetOptions          uintptr
	SetDefaultFolder    uintptr
	SetFolder           uintptr
	GetFolder           uintptr
	GetCurrentSelection uintptr
	SetFileName         uintptr
	GetFileName         uintptr
	SetTitle            uintptr
	SetOkButtonLabel    uintptr
	SetFileNameLabel    uintptr
	GetResult           uintptr
	AddPlace            uintptr
	SetDefaultExtension uintptr
	Close               uintptr
	SetClientGuid       uintptr
	ClearClientData     uintptr
	SetFilter           uintptr
}

type iFileOpenDialogVtbl struct {
	iFileDialogVtbl
	GetResults       uintptr
	GetSelectedItems uintptr
}

type iFileOpenDialog struct {
	vtbl *iFileOpenDialogVtbl
}

type iShellItemVtbl struct {
	iUnknownVtbl
	BindToHandler  uintptr
	GetParent      uintptr
	GetDisplayName uintptr
	GetAttributes  uintptr
	Compare        uintptr
}

type iShellItem struct {
	vtbl *iShellItemVtbl
}

type iShellItemArrayVtbl struct {
	iUnknownVtbl
	BindToHandler              uintptr
	GetPropertyStore           uintptr
	GetPropertyDescriptionList uintptr
	GetAttributes              uintptr
	GetCount                   uintptr
	GetItemAt                  uintptr
	EnumItems                  uintptr
}

type iShellItemArray struct {
	vtbl *iShellItemArrayVtbl
}

type comdlgFilterSpec struct {
	pszName *uint16
	pszSpec *uint16
}

type openFileNameW struct {
	lStructSize       uint32
	hwndOwner         uintptr
	hInstance         uintptr
	lpstrFilter       *uint16
	lpstrCustomFilter *uint16
	nMaxCustFilter    uint32
	nFilterIndex      uint32
	lpstrFile         *uint16
	nMaxFile          uint32
	lpstrFileTitle    *uint16
	nMaxFileTitle     uint32
	lpstrInitialDir   *uint16
	lpstrTitle        *uint16
	flags             uint32
	nFileOffset       uint16
	nFileExtension    uint16
	lpstrDefExt       *uint16
	lCustData         uintptr
	lpfnHook          uintptr
	lpTemplateName    *uint16
	pvReserved        uintptr
	dwReserved        uint32
	flagsEx           uint32
}

func initCOM() {
	_, _, _ = procCoInitializeEx.Call(0, coinitApartmentThreaded)
}

func release(vtblRelease uintptr, obj unsafe.Pointer) {
	if obj == nil {
		return
	}
	_, _, _ = syscall.SyscallN(vtblRelease, uintptr(obj))
}

// EnableDarkTitleBar asks DWM to paint a dark title bar on Windows 10/11.
func EnableDarkTitleBar(hwnd uintptr) {
	var useDark int32 = 1
	_, _, _ = procDwmSetWindowAttr.Call(hwnd, dwmwaUseImmersiveDarkMode, uintptr(unsafe.Pointer(&useDark)), unsafe.Sizeof(useDark))
}

// MessageBox shows a native error dialog with no console window.
func MessageBox(hwnd uintptr, title, text string) {
	t, _ := windows.UTF16PtrFromString(title)
	m, _ := windows.UTF16PtrFromString(text)
	_, _, _ = procMessageBoxW.Call(hwnd, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), mbIconError)
}

// OpenFolder opens a directory in File Explorer in the foreground.
func OpenFolder(hwnd uintptr, path string) error {
	if path == "" {
		return fmt.Errorf("no folder to open")
	}
	initCOM()
	verb, _ := windows.UTF16PtrFromString("open")
	target, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	r, _, _ := procShellExecuteW.Call(
		hwnd,
		uintptr(unsafe.Pointer(verb)),
		uintptr(unsafe.Pointer(target)),
		0,
		0,
		swShownormal,
	)
	if r <= 32 {
		return fmt.Errorf("could not open folder (ShellExecute %d)", r)
	}
	return nil
}

// PickFolder shows the native folder picker.
func PickFolder(hwnd uintptr, title string) (string, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	initCOM()
	path, err := pickWithDialog(hwnd, title, true, false)
	if err == nil || err == errCancelled {
		return path, err
	}
	return "", err
}

// PickPackFiles shows a native multi-select picker for pack archives.
func PickPackFiles(hwnd uintptr) ([]string, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	initCOM()
	paths, err := pickFilesCOM(hwnd)
	if err == nil || err == errCancelled {
		return paths, err
	}
	return pickFilesGetOpenFileName(hwnd)
}

var errCancelled = fmt.Errorf("cancelled")

// IsCancelled reports whether the user closed a dialog without choosing anything.
func IsCancelled(err error) bool {
	return err == errCancelled
}

func pickFilesCOM(hwnd uintptr) ([]string, error) {
	dlg, err := createFileOpenDialog()
	if err != nil {
		return nil, err
	}
	defer release(dlg.vtbl.Release, unsafe.Pointer(dlg))

	opts := uint32(fosAllowMulti | fosFileMustExist | fosPathMustExist | fosForceFileSystem | fosNoChangeDir)
	if hr := call(dlg.vtbl.SetOptions, uintptr(unsafe.Pointer(dlg)), uintptr(opts)); HRESULTFailed(hr) {
		return nil, fmt.Errorf("SetOptions failed: 0x%x", uint32(hr))
	}
	title, _ := windows.UTF16PtrFromString("Add Minecraft Bedrock packs")
	_ = call(dlg.vtbl.SetTitle, uintptr(unsafe.Pointer(dlg)), uintptr(unsafe.Pointer(title)))

	name, _ := windows.UTF16PtrFromString("Bedrock packs")
	spec, _ := windows.UTF16PtrFromString("*.mcpack;*.mcaddon;*.zip")
	allName, _ := windows.UTF16PtrFromString("All files")
	allSpec, _ := windows.UTF16PtrFromString("*.*")
	filters := []comdlgFilterSpec{
		{pszName: name, pszSpec: spec},
		{pszName: allName, pszSpec: allSpec},
	}
	_ = call(dlg.vtbl.SetFileTypes, uintptr(unsafe.Pointer(dlg)), uintptr(len(filters)), uintptr(unsafe.Pointer(&filters[0])))
	_ = call(dlg.vtbl.SetFileTypeIndex, uintptr(unsafe.Pointer(dlg)), 1)

	hr := call(dlg.vtbl.Show, uintptr(unsafe.Pointer(dlg)), hwnd)
	if HRESULTCancelled(hr) {
		return nil, errCancelled
	}
	if HRESULTFailed(hr) {
		return nil, fmt.Errorf("file dialog failed: 0x%x", uint32(hr))
	}

	var results *iShellItemArray
	hr = call(dlg.vtbl.GetResults, uintptr(unsafe.Pointer(dlg)), uintptr(unsafe.Pointer(&results)))
	if HRESULTFailed(hr) || results == nil {
		return nil, fmt.Errorf("GetResults failed: 0x%x", uint32(hr))
	}
	defer release(results.vtbl.Release, unsafe.Pointer(results))

	var count uint32
	hr = call(results.vtbl.GetCount, uintptr(unsafe.Pointer(results)), uintptr(unsafe.Pointer(&count)))
	if HRESULTFailed(hr) {
		return nil, fmt.Errorf("GetCount failed: 0x%x", uint32(hr))
	}
	paths := make([]string, 0, count)
	for i := uint32(0); i < count; i++ {
		var item *iShellItem
		hr = call(results.vtbl.GetItemAt, uintptr(unsafe.Pointer(results)), uintptr(i), uintptr(unsafe.Pointer(&item)))
		if HRESULTFailed(hr) || item == nil {
			continue
		}
		p, err := shellItemPath(item)
		release(item.vtbl.Release, unsafe.Pointer(item))
		if err == nil && p != "" {
			paths = append(paths, p)
		}
	}
	return paths, nil
}

func pickWithDialog(hwnd uintptr, title string, folders, multi bool) (string, error) {
	dlg, err := createFileOpenDialog()
	if err != nil {
		return "", err
	}
	defer release(dlg.vtbl.Release, unsafe.Pointer(dlg))

	opts := uint32(fosForceFileSystem | fosPathMustExist | fosNoChangeDir)
	if folders {
		opts |= fosPickFolders
	} else if multi {
		opts |= fosAllowMulti | fosFileMustExist
	} else {
		opts |= fosFileMustExist
	}
	if hr := call(dlg.vtbl.SetOptions, uintptr(unsafe.Pointer(dlg)), uintptr(opts)); HRESULTFailed(hr) {
		return "", fmt.Errorf("SetOptions failed: 0x%x", uint32(hr))
	}
	if title != "" {
		t, _ := windows.UTF16PtrFromString(title)
		_ = call(dlg.vtbl.SetTitle, uintptr(unsafe.Pointer(dlg)), uintptr(unsafe.Pointer(t)))
	}
	hr := call(dlg.vtbl.Show, uintptr(unsafe.Pointer(dlg)), hwnd)
	if HRESULTCancelled(hr) {
		return "", errCancelled
	}
	if HRESULTFailed(hr) {
		return "", fmt.Errorf("folder dialog failed: 0x%x", uint32(hr))
	}
	var item *iShellItem
	hr = call(dlg.vtbl.GetResult, uintptr(unsafe.Pointer(dlg)), uintptr(unsafe.Pointer(&item)))
	if HRESULTFailed(hr) || item == nil {
		return "", fmt.Errorf("GetResult failed: 0x%x", uint32(hr))
	}
	defer release(item.vtbl.Release, unsafe.Pointer(item))
	return shellItemPath(item)
}

func createFileOpenDialog() (*iFileOpenDialog, error) {
	var dlg *iFileOpenDialog
	hr, _, _ := procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidFileOpenDialog)),
		0,
		clsctxInprocServer,
		uintptr(unsafe.Pointer(&iidIFileOpenDialog)),
		uintptr(unsafe.Pointer(&dlg)),
	)
	if HRESULTFailed(hr) || dlg == nil {
		return nil, fmt.Errorf("CoCreateInstance(FileOpenDialog) failed: 0x%x", uint32(hr))
	}
	return dlg, nil
}

func shellItemPath(item *iShellItem) (string, error) {
	var psz *uint16
	hr := call(item.vtbl.GetDisplayName, uintptr(unsafe.Pointer(item)), sigdnFileSysPath, uintptr(unsafe.Pointer(&psz)))
	if HRESULTFailed(hr) || psz == nil {
		return "", fmt.Errorf("GetDisplayName failed: 0x%x", uint32(hr))
	}
	defer procCoTaskMemFree.Call(uintptr(unsafe.Pointer(psz)))
	return windows.UTF16PtrToString(psz), nil
}

func pickFilesGetOpenFileName(hwnd uintptr) ([]string, error) {
	const bufChars = 1 << 20 // 1M UTF-16 chars, enough for 100+ long paths
	buf := make([]uint16, bufChars)
	filter := utf16Filter([]string{
		"Bedrock packs", "*.mcpack;*.mcaddon;*.zip",
		"All files", "*.*",
	})
	title, _ := windows.UTF16PtrFromString("Add Minecraft Bedrock packs")
	ofn := openFileNameW{
		hwndOwner:    hwnd,
		lpstrFilter:  &filter[0],
		nFilterIndex: 1,
		lpstrFile:    &buf[0],
		nMaxFile:     uint32(len(buf)),
		lpstrTitle:   title,
		flags:        ofnExplorer | ofnAllowMultiSelect | ofnFileMustExist | ofnPathMustExist | ofnHideReadOnly | ofnNoChangeDir | ofnEnableSizing,
	}
	ofn.lStructSize = uint32(unsafe.Sizeof(ofn))
	r, _, _ := procGetOpenFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	if r == 0 {
		return nil, errCancelled
	}
	return SplitOFNBuffer(buf), nil
}

func utf16Filter(parts []string) []uint16 {
	var out []uint16
	for _, p := range parts {
		u, _ := windows.UTF16FromString(p)
		out = append(out, u...)
	}
	out = append(out, 0)
	return out
}

func call(fn uintptr, args ...uintptr) uintptr {
	r, _, _ := syscall.SyscallN(fn, args...)
	return r
}
