# Bedrock Pack Importer

Batch `.mcpack` importer for Minecraft Bedrock on Windows 10/11.

![Bedrock Pack Importer](docs/preview.png)

## Download

Get the latest Windows build from [GitHub Releases](https://github.com/trixxgzz/Bedrock-Pack-Importer/releases/latest).

1. Download `Bedrock-Pack-Importer.exe`.
2. Double-click the file to launch it.

The download is a single standalone `.exe`. It needs no installer and no administrator or UAC prompt. The window uses the built-in Windows Edge WebView2 runtime.

## Features

- Auto-detects Minecraft Bedrock GDK pack folders under `Users\Shared\games\com.mojang` and legacy UWP pack folders
- Batch-imports an unlimited number of `.mcpack` files at once
- Supports resource packs, behavior packs, and skin packs
- Smart UUID and folder duplicate handling, with skip or overwrite
- Drag-and-drop or the native file picker
- Custom folder override when auto-detect needs a manual path
- One-click **Open Folder** for the active pack directory

## Build from Source

Install [Go](https://go.dev/dl/) 1.22 or later, then from the repository root:

```bash
go test ./...
GOOS=windows GOARCH=amd64 go build -ldflags="-H windowsgui -s -w" -o Bedrock-Pack-Importer.exe ./cmd/importer
```

`CGO_ENABLED=0` is optional for this cross-compile. To embed the Windows icon and application manifest, install `x86_64-w64-mingw32-windres` and run `make windows`.

## License

This project is licensed under the [MIT License](LICENSE).
