package media

import (
	"path"
	"strings"
)

// shownTypes are the types of files stored as plain bytes, by the ending of
// their name. None is a type Cadenza stores, so Stored can tell them apart.
var shownTypes = map[string]string{
	".md":         "text/markdown",
	".markdown":   "text/markdown",
	".txt":        "text/plain",
	".text":       "text/plain",
	".log":        "text/plain",
	".csv":        "text/csv",
	".tsv":        "text/tab-separated-values",
	".excalidraw": "application/vnd.excalidraw+json",
	".json":       "application/json",
	".yaml":       "application/yaml",
	".yml":        "application/yaml",
	".xml":        "application/xml",
	".zip":        "application/zip",
	".gz":         "application/gzip",
	".gif":        "image/gif",
	".svg":        "image/svg+xml",
	".heic":       "image/heic",
	".mov":        "video/quicktime",
	".mp3":        "audio/mpeg",
	".wav":        "audio/wav",
	".docx":       "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	".xlsx":       "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
	".pptx":       "application/vnd.openxmlformats-officedocument.presentationml.presentation",
}

// Shown is the reference as an agent reads it: a file stored as plain bytes
// gets the type its name says. The stored type stays what decides how a file
// is served and drawn.
func (f FileRef) Shown() FileRef {
	if t := shownTypes[strings.ToLower(path.Ext(f.Name))]; t != "" && f.Type == TypeOctetStream {
		f.Type = t
	}
	return f
}

// Stored undoes Shown, for a reference an agent gives back.
func (f FileRef) Stored() FileRef {
	if t := shownTypes[strings.ToLower(path.Ext(f.Name))]; t != "" && f.Type == t {
		f.Type = TypeOctetStream
	}
	return f
}
