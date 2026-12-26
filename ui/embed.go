package ui

import "embed"

// FS holds the desktop UI assets.
//
//go:embed index.html app.css app.js
var FS embed.FS
