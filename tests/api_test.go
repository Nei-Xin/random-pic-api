package tests

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Nei-Xin/random-pic-api/internal/randompic"
)

const photo = "相册/夏 日+1.JPG"

func write(t *testing.T, root, name, body string) {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
}

func fixture(t *testing.T) string {
	root := t.TempDir()
	write(t, root, "landscape/"+photo, "wide")
	write(t, root, "portrait/1/phone.webp", "tall")
	write(t, root, "landscape/notes.txt", "ignored")
	return root
}

type response struct {
	status int
	header http.Header
	body   string
}

func request(t *testing.T, base, path, ua, accept string, extra ...string) response {
	t.Helper()
	req, err := http.NewRequest("GET", base+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Accept", accept)
	for i := 0; i < len(extra); i += 2 {
		req.Header.Set(extra[i], extra[i+1])
	}
	res, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response{res.StatusCode, res.Header, string(b)}
}

func service(t *testing.T, root string) string {
	s := httptest.NewServer(randompic.NewHandler(root))
	t.Cleanup(s.Close)
	return s.URL
}

func TestRoutes(t *testing.T) {
	base := service(t, fixture(t))
	for _, tc := range []struct{ path, ua, want, mime string }{
		{"/", "", "wide", "image/jpeg"},
		{"/index.php", "Android", "tall", "image/webp"},
		{"/", "iPhone", "tall", "image/webp"},
		{"/", "iPad", "tall", "image/webp"},
		{"/", "IPOD", "tall", "image/webp"},
		{"/", "BlackBerry", "tall", "image/webp"},
		{"/", "Windows Phone", "tall", "image/webp"},
		{"/pc", "Android", "wide", "image/jpeg"},
		{"/pc/", "Android", "wide", "image/jpeg"},
		{"/pc/index.php", "", "wide", "image/jpeg"},
		{"/mobile", "", "tall", "image/webp"},
		{"/mobile/", "", "tall", "image/webp"},
		{"/mobile/index.php", "", "tall", "image/webp"},
	} {
		r := request(t, base, tc.path, tc.ua, "*/*")
		if r.status != 200 || r.body != tc.want || r.header.Get("Content-Type") != tc.mime {
			t.Errorf("%+v got %+v", tc, r)
		}
	}
}

func TestPreviewAndCaching(t *testing.T) {
	base := service(t, fixture(t))
	r := request(t, base, "/pc/", "", "text/html,application/xhtml+xml")
	img := "?type=img&file=" + strings.ReplaceAll(url.QueryEscape(photo), "+", "%20")
	if r.status != 200 || !strings.Contains(r.body, `src="`+img+`"`) || !strings.Contains(r.header.Get("Cache-Control"), "no-store") {
		t.Fatalf("preview: %+v", r)
	}
	r = request(t, base, "/pc/"+img, "", "text/html")
	if r.body != "wide" || r.header.Get("Cache-Control") != "public, max-age=3600" {
		t.Fatalf("image: %+v", r)
	}
	for cond, header := range map[string]string{"If-None-Match": "ETag", "If-Modified-Since": "Last-Modified"} {
		v := r.header.Get(header)
		cached := request(t, base, "/pc/"+img, "", "", cond, v)
		if v == "" || cached.status != 304 || cached.body != "" {
			t.Errorf("%s: %+v", cond, cached)
		}
	}
}

func TestGalleryChanges(t *testing.T) {
	root := t.TempDir()
	base := service(t, root)
	check := func(path string, status int, body string) {
		t.Helper()
		r := request(t, base, path, "", "")
		if r.status != status || r.body != body {
			t.Fatalf("%s: got %+v", path, r)
		}
	}
	check("/pc/?file=unknown.jpg", 503, "No images available.")
	write(t, root, "landscape/a/one.png", "one")
	check("/pc", 200, "one")
	write(t, root, "landscape/b/one.png", "two")
	check("/pc/?file=b%2Fone.png", 200, "two")
	check("/pc/?file=a%2Fone.png", 200, "one")
	check("/mobile/", 503, "No images available.")
	if err := os.Remove(filepath.Join(root, "landscape/a/one.png")); err != nil {
		t.Fatal(err)
	}
	check("/pc/?file=a%2Fone.png", 404, "Image not found.")
	check("/pc", 200, "two")
	if err := os.Symlink("b", filepath.Join(root, "landscape/link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("b/one.png", filepath.Join(root, "landscape/link.png")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"link/one.png", "link.png", "b/ONE.png", "", "missing.jpg"} {
		check("/pc/?file="+url.QueryEscape(name), 404, "Image not found.")
	}
}

func TestFormatsAndConcurrency(t *testing.T) {
	root := t.TempDir()
	types := map[string]string{"JPG": "jpeg", "jpeg": "jpeg", "PNG": "png", "gif": "gif", "webP": "webp"}
	for ext := range types {
		write(t, root, "landscape/image."+ext, ext)
	}
	handler := randompic.NewHandler(root)
	for ext, mime := range types {
		t.Run(ext, func(t *testing.T) {
			t.Parallel()
			for i := 0; i < 12; i++ {
				w := httptest.NewRecorder()
				handler.ServeHTTP(w, httptest.NewRequest("GET", "/pc/?file=image."+ext, nil))
				if w.Code != 200 || w.Body.String() != ext || w.Header().Get("Content-Type") != "image/"+mime {
					t.Fatal(w)
				}
			}
		})
	}
}

func TestHealthAndMethods(t *testing.T) {
	h := randompic.NewHandler(t.TempDir())
	for _, tc := range []struct {
		method, path string
		status       int
	}{
		{"GET", "/healthz", 200}, {"HEAD", "/healthz", 200}, {"POST", "/pc/", 405}, {"GET", "/no-such-route", 404},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
		if w.Code != tc.status {
			t.Errorf("%+v got %d", tc, w.Code)
		}
	}
}
