package tests

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// Keep old bookmarks, device selection and the preview's relative image URL
// working even when the API is mounted behind a reverse proxy.
func TestLegacyPreviews(t *testing.T) {
	base := service(t, fixture(t))
	wide := strings.ReplaceAll(url.QueryEscape(photo), "+", "%20")
	tall := "1%2Fphone.webp"
	for _, tc := range []struct{ path, ua, file string }{
		{"/", "Android", tall},
		{"/index.php", "desktop", wide},
		{"/pc", "Android", wide},
		{"/pc/", "Android", wide},
		{"/pc/index.php", "Android", wide},
		{"/mobile", "desktop", tall},
		{"/mobile/", "desktop", tall},
		{"/mobile/index.php", "desktop", tall},
		{"/mobile/?file=1%2Fphone.webp", "desktop", tall},
	} {
		t.Run(tc.path, func(t *testing.T) {
			r := request(t, base, tc.path, tc.ua, "text/html")
			src := `src="?type=img&file=` + tc.file + `"`
			if r.status != 200 || r.header.Get("Content-Type") != "text/html; charset=UTF-8" ||
				r.header.Get("Pragma") != "no-cache" || !strings.Contains(r.header.Get("Cache-Control"), "no-store") ||
				!strings.Contains(r.body, src) {
				t.Fatalf("expected uncached preview with %s, got %+v", src, r)
			}
		})
	}
}

func TestLegacyImageRequests(t *testing.T) {
	base := service(t, fixture(t))
	for _, tc := range []struct{ path, body, mime string }{
		{"/pc/?type=img", "wide", "image/jpeg"},
		{"/mobile/?type=html&type=img", "tall", "image/webp"},
		{"/mobile/?type=img&file=missing.jpg&file=1%2Fphone.webp", "tall", "image/webp"},
		{"/landscape/" + url.PathEscape("相册") + "/" + url.PathEscape("夏 日+1.JPG"), "wide", "image/jpeg"},
		{"/portrait/1/phone.webp", "tall", "image/webp"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			r := request(t, base, tc.path, "", "text/html")
			if r.status != 200 || r.body != tc.body || r.header.Get("Content-Type") != tc.mime {
				t.Fatalf("GET: %+v", r)
			}
			head, err := http.Head(base + tc.path)
			if err != nil {
				t.Fatal(err)
			}
			defer head.Body.Close()
			if head.StatusCode != 200 || head.ContentLength != int64(len(tc.body)) || head.Header.Get("Content-Type") != tc.mime {
				t.Errorf("HEAD: %s %v", head.Status, head.Header)
			}
		})
	}
}

func TestLegacyErrors(t *testing.T) {
	base := service(t, fixture(t))
	for _, path := range []string{"/pc/?file=missing.png", "/?file=", "/pc/?file%5B%5D=photo.png"} {
		r := request(t, base, path, "", "text/html")
		if r.status != 404 || r.body != "Image not found." || r.header.Get("Content-Type") != "text/plain; charset=UTF-8" ||
			!strings.Contains(r.header.Get("Cache-Control"), "no-store") {
			t.Errorf("%s: %+v", path, r)
		}
	}
}
