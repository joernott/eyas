// Package web contains the embedded browser frontend of eyas.
package web

import "embed"

// FS holds index.html and all static assets. The upstream LCARS files
// (css/lcars.min.css, js/lcars_audio.js, audio/) are kept unmodified; eyas
// specific styling lives in css/eyas.css and the application code in js/eyas.js.
//
//go:embed index.html css js fonts audio
var FS embed.FS
