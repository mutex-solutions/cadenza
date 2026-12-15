// Package prepare turns a local file into bytes Cadenza can store, before
// anything is uploaded. Images become WebP with a preview, MP4 videos are
// checked and made fast-start, HTML pages must be one self-contained file,
// and files that look like secrets are refused. All work is local and pure
// Go: no cgo, no system libraries, and ffmpeg only when the caller allows it.
package prepare
