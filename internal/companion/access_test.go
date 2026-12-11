package companion

import (
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	apiregistry "github.com/Garruvex/zzz-wallpaper-companion/internal/api"
)

func accessRequest(h http.Handler, method, target, origin, preflight string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, target, strings.NewReader("{}"))
	r.RemoteAddr = "127.0.0.1:1234"
	if origin != "" {
		r.Header.Set("Origin", origin)
	}
	if preflight != "" {
		r.Header.Set("Access-Control-Request-Method", preflight)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

// A website that points its own name at 127.0.0.1 sends no Origin on reads; only Host gives it away.
func TestOnlyLocalHostNamesAreServed(t *testing.T) {
	h := testServer(t).http.Handler
	for host, want := range map[string]int{
		"127.0.0.1:8765": 200, "localhost:8765": 200, "127.0.0.1": 200,
		"evil.example:8765": 403, "127.0.0.1.evil.example:8765": 403, "localhost.evil.example": 403, "192.168.1.5:8765": 403,
	} {
		if got := accessRequest(h, "GET", "http://"+host+"/api/v1/dates", "", "").Code; got != want {
			t.Errorf("%s: %d, want %d", host, got, want)
		}
	}
}

// A sandboxed frame on any website sends the wallpaper's "Origin: null", so it must not reach companion-only routes.
func TestNullOriginReachesOnlyWallpaperRoutes(t *testing.T) {
	h := testServer(t).http.Handler
	const base = "http://127.0.0.1:8765"
	companionOnly := []string{
		"GET /settings", "GET /games", "GET /dates", "GET /holidays", "GET /ui/api.js", "GET /ui/shell.js",
		"POST /ui/language", "POST /games/rename", "GET /games/cache", "POST /games/cache/clear",
		"GET /controller/state", "GET /controller/keys", "POST /controller/keys",
	}
	wallpaper := map[string]bool{}
	for _, id := range wallpaperOperations {
		wallpaper[id] = true
	}
	fill := strings.NewReplacer("{id}", "missing", "{file}", "rom", "{action}", "remove", "{z}", "1", "{x}", "1", "{y}", "1")
	for _, op := range apiregistry.Operations() {
		path := fill.Replace(op.Path)
		if !wallpaper[op.ID] {
			companionOnly = append(companionOnly, op.Method+" "+path)
			continue
		}
		// The preflight runs the same check without calling YouTube or the map server.
		w := accessRequest(h, "OPTIONS", base+path, "null", op.Method)
		if w.Code != http.StatusNoContent || w.Header().Get("Access-Control-Allow-Origin") != "null" {
			t.Errorf("%s: wallpaper refused: %d", op.ID, w.Code)
		}
	}
	for _, route := range companionOnly {
		method, path, _ := strings.Cut(route, " ")
		for _, w := range []*httptest.ResponseRecorder{
			accessRequest(h, method, base+path, "null", ""),
			accessRequest(h, "OPTIONS", base+path, "null", method),
		} {
			if w.Code != http.StatusForbidden || w.Header().Get("Access-Control-Allow-Origin") != "" {
				t.Errorf("%s: null origin got %d", route, w.Code)
			}
		}
		if w := accessRequest(h, "OPTIONS", base+path, base, method); w.Code != http.StatusNoContent {
			t.Errorf("%s: companion page refused: %d", route, w.Code)
		}
	}
	for _, path := range []string{"/api/health", "/api/v1/dates", "/api/v1/carts", "/resource/svg/cross.svg"} {
		if w := accessRequest(h, "GET", base+path, "null", ""); w.Code != 200 || w.Header().Get("Access-Control-Allow-Origin") != "null" {
			t.Errorf("%s: wallpaper got %d", path, w.Code)
		}
	}
	// Wallpapers read these statuses to fall back for older companions.
	if w := accessRequest(h, "GET", base+"/api/v9/new", "null", ""); w.Code != 404 || w.Header().Get("Access-Control-Allow-Origin") != "null" {
		t.Errorf("unknown route: %d", w.Code)
	}
}

func TestPagesCannotBeFramed(t *testing.T) {
	w := accessRequest(testServer(t).http.Handler, "GET", "http://127.0.0.1:8765/settings", "", "")
	if w.Code != 200 || w.Header().Get("X-Frame-Options") != "DENY" || !strings.Contains(w.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") {
		t.Fatalf("%d %v", w.Code, w.Header())
	}
}

func TestRecoverySettingsUseTheSameChecks(t *testing.T) {
	s := testServer(t)
	taken, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer taken.Close()
	settings := s.config.Get()
	settings.Port = taken.Addr().(*net.TCPAddr).Port
	if err := s.config.Save(settings); err != nil {
		t.Fatal(err)
	}
	listener, warning, err := s.prepareListener()
	if err != nil || warning == "" {
		t.Fatal(warning, err)
	}
	defer listener.Close()
	for _, tc := range []struct {
		host, origin string
		want         int
	}{{"127.0.0.1:9", "", 200}, {"127.0.0.1:9", "http://127.0.0.1:9", 200}, {"127.0.0.1:9", "null", 403}, {"evil.example:9", "", 403}} {
		if got := accessRequest(s.http.Handler, "GET", "http://"+tc.host+"/api/settings", tc.origin, "").Code; got != tc.want {
			t.Errorf("%+v: %d", tc, got)
		}
	}
}
