package httpapi

import (
	"bytes"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"path"
	"strings"
	"time"
)

const (
	indexFile = "index.html"
	// Vite puts content-hashed files here: a changed file gets a new name.
	assetsDir        = "assets/"
	cacheImmutable   = "public, max-age=31536000, immutable"
	cacheShort       = "public, max-age=3600"
	cacheRevalidate  = "no-cache"
	contentSecPolicy = "default-src 'self'; img-src 'self' data:; style-src 'self'; script-src 'self'; " +
		"connect-src 'self'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'"
)

// placeholderHTML is served when the binary was built without the frontend
// (npm --prefix web run build was not run before go build).
const placeholderHTML = `<!doctype html>
<html lang="id"><head><meta charset="utf-8"><title>Meja Bantu</title></head>
<body><h1>Frontend belum dibangun</h1>
<p>Jalankan <code>npm --prefix web ci &amp;&amp; npm --prefix web run build</code>, lalu bangun ulang server.</p>
</body></html>`

// isAPIPath reports whether p belongs to the JSON APIs, which never fall back
// to the single-page app.
func isAPIPath(p string) bool {
	for _, prefix := range []string{"/api", "/agent"} {
		if p == prefix || strings.HasPrefix(p, prefix+"/") {
			return true
		}
	}
	return false
}

// notFound answers JSON for unknown API routes and serves the single-page app
// for everything else.
func notFound(static fs.FS) http.HandlerFunc {
	spa := spaHandler(static)
	return func(w http.ResponseWriter, r *http.Request) {
		if isAPIPath(r.URL.Path) {
			writeJSONError(w, http.StatusNotFound, "Alamat API tidak ditemukan.")
			return
		}
		spa(w, r)
	}
}

// spaHandler serves the built files of web/dist. A path that is not a file gets
// index.html, so the browser router can handle it; a missing hashed asset is a
// real 404, so a stale page never receives HTML in place of a script.
func spaHandler(static fs.FS) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "Metode tidak diizinkan.", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if name != "" && name != indexFile {
			data, err := readFile(static, name)
			switch {
			case err == nil:
				cache := cacheShort
				if strings.HasPrefix(name, assetsDir) {
					cache = cacheImmutable
				}
				w.Header().Set("Cache-Control", cache)
				http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(data))
				return
			case strings.HasPrefix(name, assetsDir):
				http.NotFound(w, r)
				return
			}
		}
		serveIndex(w, r, static)
	}
}

func serveIndex(w http.ResponseWriter, r *http.Request, static fs.FS) {
	data, err := readFile(static, indexFile)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			log.Printf("spa: read %s: %v", indexFile, err)
		}
		data = []byte(placeholderHTML)
	}
	h := w.Header()
	h.Set("Cache-Control", cacheRevalidate)
	h.Set("Content-Security-Policy", contentSecPolicy)
	h.Set("X-Frame-Options", "DENY")
	h.Set("Referrer-Policy", "same-origin")
	h.Set("Content-Type", "text/html; charset=utf-8")
	http.ServeContent(w, r, indexFile, time.Time{}, bytes.NewReader(data))
}

// readFile returns the regular file name of static; directories and a nil
// file system count as missing.
func readFile(static fs.FS, name string) ([]byte, error) {
	if static == nil || !fs.ValidPath(name) {
		return nil, fs.ErrNotExist
	}
	info, err := fs.Stat(static, name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fs.ErrNotExist
	}
	return fs.ReadFile(static, name)
}
