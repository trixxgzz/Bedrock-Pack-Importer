//go:build windows

package main

import (
	"os"
	"path/filepath"
	"runtime"

	"github.com/jchv/go-webview2"
	"github.com/trix-bt287/bedrock-pack-importer/internal/detect"
	"github.com/trix-bt287/bedrock-pack-importer/internal/server"
	"github.com/trix-bt287/bedrock-pack-importer/internal/session"
	"github.com/trix-bt287/bedrock-pack-importer/internal/winapi"
)

type nativeDialogs struct {
	hwnd     uintptr
	dispatch func(func())
}

func (d *nativeDialogs) run(fn func()) {
	if d.dispatch == nil {
		fn()
		return
	}
	done := make(chan struct{})
	d.dispatch(func() {
		defer close(done)
		fn()
	})
	<-done
}

func (d *nativeDialogs) PickPackFiles() ([]string, error) {
	var paths []string
	var err error
	d.run(func() { paths, err = winapi.PickPackFiles(d.hwnd) })
	return paths, err
}

func (d *nativeDialogs) PickFolder(title string) (string, error) {
	var path string
	var err error
	d.run(func() { path, err = winapi.PickFolder(d.hwnd, title) })
	return path, err
}

func (d *nativeDialogs) OpenFolder(path string) error {
	var err error
	d.run(func() { err = winapi.OpenFolder(d.hwnd, path) })
	return err
}

func main() {
	runtime.LockOSThread()

	dataPath := filepath.Join(os.Getenv("LOCALAPPDATA"), "BedrockPackImporter", "WebView2")
	_ = os.MkdirAll(dataPath, 0o755)

	w := webview2.NewWithOptions(webview2.WebViewOptions{
		Debug:     false,
		AutoFocus: true,
		DataPath:  dataPath,
		WindowOptions: webview2.WindowOptions{
			Title:  "Bedrock Pack Importer",
			Width:  1180,
			Height: 800,
			IconId: 1,
			Center: true,
		},
	})
	if w == nil {
		winapi.MessageBox(0, "Bedrock Pack Importer", "Microsoft Edge WebView2 Runtime is required. Install it from Microsoft and try again.")
		os.Exit(1)
	}
	defer w.Destroy()

	hwnd := uintptr(w.Window())
	winapi.EnableDarkTitleBar(hwnd)
	w.SetSize(980, 680, webview2.HintMin)

	dialogs := &nativeDialogs{hwnd: hwnd, dispatch: w.Dispatch}
	sess, err := session.New(dialogs, detect.DefaultRoots())
	if err != nil {
		winapi.MessageBox(hwnd, "Bedrock Pack Importer", err.Error())
		os.Exit(1)
	}
	defer sess.Close()

	srv, err := server.Start(sess)
	if err != nil {
		winapi.MessageBox(hwnd, "Bedrock Pack Importer", err.Error())
		os.Exit(1)
	}
	defer srv.Close()

	w.Navigate(srv.URL())
	w.Run()
}
