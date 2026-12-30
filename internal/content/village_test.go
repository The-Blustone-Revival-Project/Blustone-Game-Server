// SPDX-License-Identifier: GPL-3.0-only
package content

import (
	"image"
	_ "image/jpeg"
	_ "image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestVillagePages(t *testing.T) {
	mux := http.NewServeMux()
	RegisterVillage(mux, nil, t.TempDir())
	get := func(path string, code int) string {
		t.Helper()
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", "/resources/village/"+path, nil))
		if w.Code != code {
			t.Fatalf("%s status %d", path, w.Code)
		}
		if code == 200 && (w.Header().Get("Content-Security-Policy") == "" || w.Header().Get("Set-Cookie") != "") {
			t.Fatal("unsafe bulletin")
		}
		return w.Body.String()
	}
	for _, p := range villagePages {
		body := get(p.Slug, 200)
		if !strings.Contains(body, "<h1>"+p.Title+"</h1>") || strings.Count(body, "<article>") != len(p.Entries) ||
			strings.Count(body, "href=\"/resources/village/") != 4 || strings.Contains(body, "://") || !strings.Contains(body, "</html>") {
			t.Fatal(p.Slug)
		}
		get(p.Slug+"?token=unsupported", 400)
	}
	get("unpublished", 404)
}

func TestNewsArchive(t *testing.T) {
	mux := http.NewServeMux()
	RegisterVillage(mux, nil, "../../.local/reference")
	get := func(slug string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", "/resources/village/"+slug, nil))
		return w
	}
	news := get("news")
	body := news.Body.String()
	if !strings.Contains(body, "<img ") && os.Getenv("FIXTURE_REQUIRE_REFERENCE") == "" {
		t.Skip("no staged news art")
	}
	if strings.Count(body, "<img ") != 8 || !strings.Contains(news.Header().Get("Content-Security-Policy"), "img-src 'self'") || strings.Contains(get("tips").Body.String(), "<img ") || get("news/GetCard.json").Code != 404 {
		t.Fatal("unexpected news exposure or missing posters")
	}
	for _, poster := range seasonalNews {
		w := get("news/" + poster.File)
		cfg, format, err := image.DecodeConfig(w.Body)
		if err != nil || w.Code != 200 || cfg.Width != 612 || cfg.Height != 560 || w.Header().Get("Content-Type") != "image/"+format || !strings.Contains(body, "/resources/village/news/"+poster.File) {
			t.Fatal(poster.File, w.Code, err)
		}
	}
}
