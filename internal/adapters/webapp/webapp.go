package webapp

import (
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

//go:embed all:dist
var dist embed.FS

const notBuilt = `<!doctype html><meta charset="utf-8"><title>Cadenza</title>
<body style="font-family:system-ui;max-width:40rem;margin:4rem auto;padding:0 1rem">
<h1>Cadenza is running</h1><p>The API is up, but this server was built without the web app.
Build it with <code>make web build</code>, or use a release binary.</p></body>`

// Handler serves the app. Hashed assets are cached for a year; other files,
// index.html among them, are revalidated (no-cache, with an ETag) so a new
// release shows up at once. Files the build compressed are sent as their .br
// or .gz copy when the client accepts it (see catalog.go).
func Handler() http.Handler {
	sub, _ := fs.Sub(dist, "dist")
	return handler(sub)
}

// How the app's files are cached, here and on Cloudflare Pages (pages.go):
// hashed assets for a year, everything else revalidated on every load.
const (
	cacheImmutable  = "public, max-age=31536000, immutable"
	cacheRevalidate = "no-cache"
)

func handler(files fs.FS) http.Handler {
	catalog, err := buildCatalog(files)
	if err != nil {
		return brokenBuild(err)
	}
	index := catalog["index.html"]
	if index == nil {
		return notBuiltHandler()
	}
	assets := static{files: files}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		p := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if e := catalog[p]; e != nil && p != "index.html" {
			if revalidated(p) {
				w.Header().Set("Cache-Control", cacheRevalidate)
			} else {
				w.Header().Set("Cache-Control", cacheImmutable)
			}
			assets.serve(w, r, p, e)
			return
		}
		// A missing asset is a 404, not the app; so are the assets folder
		// itself and compressed copies (app.js.br), only sent as app.js.
		if p != "index.html" && (p == "assets" || strings.HasPrefix(p, "assets/") || path.Ext(p) != "") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", cacheRevalidate)
		assets.serve(w, r, "index.html", index)
	})
}

// notBuiltHandler answers every request with a page saying how to build.
func notBuiltHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(notBuilt))
	})
}

// brokenBuild answers every request with the reason the embedded build
// can't be served; it only happens with a damaged build.
func brokenBuild(err error) http.Handler {
	msg := "the embedded web app is damaged: " + err.Error()
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, msg, http.StatusInternalServerError)
	})
}
