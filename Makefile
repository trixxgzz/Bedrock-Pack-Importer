APP := Bedrock-Pack-Importer.exe
WINDRES := x86_64-w64-mingw32-windres

.PHONY: test windows preview syso

test:
	go test ./...

syso:
	$(WINDRES) -I cmd/importer -i cmd/importer/app.rc -O coff -o cmd/importer/rsrc_windows_amd64.syso

windows: syso
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -ldflags="-H windowsgui -s -w" -o $(APP) ./cmd/importer

preview:
	go run ./cmd/preview
