package tests

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCacheRevalidation(t *testing.T) {
	root := t.TempDir()
	base := service(t, root)
	const path = "/pc/?file=item.jpg&type=img"
	stamp := time.Unix(1767398400, 0)
	replace := func(data string) {
		t.Helper()
		write(t, root, "landscape/item.jpg", data)
		if err := os.Chtimes(filepath.Join(root, "landscape/item.jpg"), stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	replace("first")
	initial := request(t, base, path, "", "")
	etag, modified := initial.header.Get("ETag"), initial.header.Get("Last-Modified")
	if etag == "" || modified == "" {
		t.Fatal(initial)
	}
	for _, v := range []string{etag, "W/" + etag, `"other", ` + etag, "*"} {
		if r := request(t, base, path, "", "", "If-None-Match", v); r.status != 304 || r.body != "" {
			t.Errorf("matching %s: %+v", v, r)
		}
	}
	for _, data := range []string{"other", "longer"} {
		replace(data)
		r := request(t, base, path, "", "", "If-None-Match", etag, "If-Modified-Since", modified)
		if r.status != 200 || r.body != data || r.header.Get("ETag") == etag {
			t.Errorf("changed to %q: %+v", data, r)
		}
	}
}

func TestCacheVariants(t *testing.T) {
	base := service(t, fixture(t))
	for _, path := range []string{"/", "/index.php", "/pc/", "/mobile/", "/?type=img"} {
		t.Run(path, func(t *testing.T) {
			pic := request(t, base, path, "Android", "image/*")
			preview := request(t, base, path, "Android", "text/html")
			cached := request(t, base, path, "Android", "image/*", "If-None-Match", pic.header.Get("ETag"))
			if pic.status != 200 || preview.status != 200 || cached.status != 304 {
				t.Fatalf("unexpected statuses %d %d %d", pic.status, preview.status, cached.status)
			}
			for _, r := range []response{pic, preview, cached} {
				vary := strings.Join(r.header.Values("Vary"), ",")
				auto := path == "/" || path == "/index.php" || path == "/?type=img"
				if strings.Contains(vary, "User-Agent") != auto || (!strings.Contains(path, "type=img") && !strings.Contains(vary, "Accept")) {
					t.Errorf("status %d Vary=%q", r.status, vary)
				}
			}
		})
	}
}

func TestUnreadableGallery(t *testing.T) {
	root := t.TempDir()
	write(t, root, "landscape/bad.jpg", "bad")
	base := service(t, root)
	dir := filepath.Join(root, "landscape")
	name := filepath.Join(dir, "bad.jpg")
	if err := os.Chmod(name, 0); err != nil {
		t.Fatal(err)
	}
	if f, err := os.Open(name); err == nil {
		f.Close()
		t.Skip("user can read mode 000 files")
	}
	for _, accept := range []string{"text/html", "image/*"} {
		if r := request(t, base, "/pc/", "", accept); r.status != 503 {
			t.Errorf("unreadable random: %d", r.status)
		}
		if r := request(t, base, "/pc/?file=bad.jpg", "", accept); r.status != 404 {
			t.Errorf("unreadable file: %d", r.status)
		}
	}
	write(t, root, "landscape/good.jpg", "good")
	for range 16 {
		if r := request(t, base, "/pc/", "", ""); r.status != 200 || r.body != "good" {
			t.Fatal(r)
		}
		if r := request(t, base, "/pc/", "", "text/html"); !strings.Contains(r.body, "file=good.jpg") {
			t.Fatal(r)
		}
	}
	if err := os.Chmod(dir, 0); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(dir, 0755)
	if r := request(t, base, "/pc/", "", ""); r.status != 503 {
		t.Error(r)
	}
	if err := os.Chmod(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if r := request(t, base, "/pc/", "", ""); r.status != 200 {
		t.Error(r)
	}
}

func TestHealthcheckPort(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "api")
	if out, err := exec.Command("go", "build", "-o", bin, "..").CombinedOutput(); err != nil {
		t.Fatalf("build: %s %v", out, err)
	}
	root := t.TempDir()
	write(t, root, "portrait/item.jpg", "ok")
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/healthz" {
			t.Errorf("probe path %s", r.URL.Path)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer s.Close()
	addr := s.Listener.Addr().String()
	t.Setenv("RANDOM_PIC_LISTEN", addr)
	if out, err := exec.Command(bin, "-root", root, "-healthcheck").CombinedOutput(); err != nil {
		t.Errorf("env: %s %v", out, err)
	}
	t.Setenv("RANDOM_PIC_LISTEN", "127.0.0.1:0")
	if out, err := exec.Command(bin, "-root", root, "-listen", addr, "-healthcheck").CombinedOutput(); err != nil {
		t.Errorf("flag: %s %v", out, err)
	}
	if err := os.Remove(filepath.Join(root, "portrait/item.jpg")); err != nil {
		t.Fatal(err)
	}
	if err := exec.Command(bin, "-root", root, "-listen", addr, "-healthcheck").Run(); err == nil {
		t.Error("accepted unready gallery")
	}
}
