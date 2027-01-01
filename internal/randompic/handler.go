package randompic

import (
	"crypto/sha256"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

//go:embed preview.html
var preview string

var mobile = regexp.MustCompile(`(?i)android|iphone|ipad|ipod|blackberry|windows phone`)

const noCache = "no-store, no-cache, must-revalidate, max-age=0"

// NewHandler serves galleries below base, never the application directory.
func NewHandler(base string) http.Handler {
	if abs, err := filepath.Abs(base); err == nil {
		base = abs
	}
	if resolved, err := filepath.EvalSymlinks(base); err == nil {
		base = resolved
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" && r.Method != "HEAD" {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "Method not allowed.", http.StatusMethodNotAllowed)
			return
		}
		var dir string
		var static bool
		switch r.URL.Path {
		case "/healthz":
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(http.StatusOK)
			if r.Method == "GET" {
				io.WriteString(w, "ok\n")
			}
			return
		case "/", "/index.php":
			w.Header().Set("Vary", "User-Agent, Accept")
			dir = "landscape"
			if mobile.MatchString(r.UserAgent()) {
				dir = "portrait"
			}
		case "/pc", "/pc/", "/pc/index.php":
			w.Header().Set("Vary", "Accept")
			dir = "landscape"
		case "/mobile", "/mobile/", "/mobile/index.php":
			w.Header().Set("Vary", "Accept")
			dir = "portrait"
		default:
			// Existing links to images served directly by the PHP web root.
			dir, _, static = strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
			if !static || (dir != "landscape" && dir != "portrait") || mimeType(r.URL.Path) == "" {
				http.NotFound(w, r)
				return
			}
		}
		serveGallery(w, r, base, dir, static)
	})
}

func fail(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "text/plain; charset=UTF-8")
	w.Header().Set("Cache-Control", noCache)
	w.WriteHeader(status)
	io.WriteString(w, body)
}

// PHP uses the last value of repeated query parameters. An array value
// cannot name a file and must not silently turn into a random request.
func imageParams(raw string) (file string, specific, forceImage bool) {
	for part := range strings.SplitSeq(raw, "&") {
		key, value, _ := strings.Cut(part, "=")
		key, _ = url.QueryUnescape(key)
		key, _, array := strings.Cut(key, "[")
		if key != "file" && key != "type" {
			continue
		}
		decoded, err := url.QueryUnescape(value)
		if array || err != nil {
			decoded = ""
		}
		if key == "file" {
			file, specific = decoded, true
		} else {
			forceImage = decoded == "img"
		}
	}
	return
}

func serveGallery(w http.ResponseWriter, r *http.Request, base, dir string, static bool) {
	root, err := os.OpenRoot(filepath.Join(base, dir))
	if err != nil {
		if static {
			http.NotFound(w, r)
			return
		}
		fail(w, 503, "No images available.")
		return
	}
	defer root.Close()
	requested, specific, forceImage := imageParams(r.URL.RawQuery)
	if static {
		requested = strings.TrimPrefix(r.URL.Path, "/"+dir+"/")
		specific, forceImage = true, true
	}
	name := requested
	var f *os.File
	if specific {
		f, err = lookup(root, name)
		if err != nil {
			// A missing file in an empty gallery has historically returned 503.
			// Only on a miss, stop at the first available image to distinguish it.
			if !static && errors.Is(err, fs.ErrNotExist) {
				_, sample, scanErr := pick(r.Context(), root, true)
				if sample == nil && scanErr == nil {
					fail(w, 503, "No images available.")
					return
				}
				if sample != nil {
					sample.Close()
				}
			}
			fail(w, 404, "Image not found.")
			return
		}
	} else {
		name, f, _ = pick(r.Context(), root, false)
		if f == nil {
			fail(w, 503, "No images available.")
			return
		}
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		fail(w, 404, "Image not found.")
		return
	}
	if !forceImage && strings.Contains(r.Header.Get("Accept"), "text/html") {
		w.Header().Set("Content-Type", "text/html; charset=UTF-8")
		w.Header().Set("Cache-Control", noCache)
		w.Header().Set("Pragma", "no-cache")
		encoded := strings.ReplaceAll(url.QueryEscape(name), "+", "%20")
		io.WriteString(w, strings.Replace(preview, "{{file}}", encoded, 1))
		return
	}
	w.Header().Set("Content-Type", mimeType(name))
	if !static {
		// The contents may change without a size or timestamp change.
		digest := sha256.New()
		if _, err := io.Copy(digest, io.NewSectionReader(f, 0, info.Size())); err != nil {
			fail(w, 500, "Failed to read image.")
			return
		}
		w.Header().Set("ETag", fmt.Sprintf(`"%x"`, digest.Sum(nil)))
		w.Header().Set("Cache-Control", "public, max-age=3600")
		// ServeContent applies If-None-Match before If-Modified-Since.
		http.ServeContent(w, r, name, info.ModTime(), f)
		return
	}
	w.Header().Set("Content-Length", fmt.Sprint(info.Size()))
	if r.Method == http.MethodGet {
		io.Copy(w, f)
	}
}
