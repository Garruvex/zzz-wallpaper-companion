package companion

import (
	"fmt"
	"net"
	"net/http"
	"net/url"

	apiregistry "github.com/Garruvex/zzz-wallpaper-companion/internal/api"
)

// Wallpaper Engine loads the wallpaper from file://, so its requests carry "Origin: null". A sandboxed frame on any
// website sends the same, so null reaches only what released wallpapers call. Everything else, such as settings,
// key remapping and deleting games, belongs to the companion's own pages.
var wallpaperOperations = []string{
	"dates.list", "dates.save",
	"games.carts.file.get", "games.carts.file.save", "games.carts.list",
	"games.selection.get", "games.selection.save",
	"health.get", "heartbeat.renew", "heartbeat.renewLegacy", "holidays.list",
	"input.playMode.save", "input.stream",
	"lyrics.lookup", "maps.tile", "system.stats",
	"youtube.hls", "youtube.playlist", "youtube.resolve", "youtube.transcode",
}

// wallpaperRoutes returns the mux patterns a null origin may use.
func wallpaperRoutes() map[string]bool {
	patterns := map[string]string{}
	for _, op := range apiregistry.Operations() {
		patterns[op.ID] = op.Method + " " + op.Path
	}
	routes := map[string]bool{
		"":                            true, // no such route: wallpapers read the 404 or 405 to fall back for older companions
		"GET /":                       true, // 404, or a redirect to a page that checks again
		"GET /resource/svg/cross.svg": true, // the 1.5 wallpapers' probe
	}
	for _, id := range wallpaperOperations {
		if patterns[id] == "" {
			panic(fmt.Errorf("wallpaper operation %q is not in the API", id))
		}
		routes[patterns[id]] = true
	}
	return routes
}

// guard is the access policy for every companion listener. nullRoutes are the mux patterns open to a null origin.
func guard(mux *http.ServeMux, nullRoutes map[string]bool) http.Handler {
	return localOnly(localHost(noFraming(cors(mux, nullRoutes))))
}

func localOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil || net.ParseIP(host) == nil || !net.ParseIP(host).IsLoopback() {
			http.Error(w, "loopback access only", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func isLocalName(name string) bool { return name == "127.0.0.1" || name == "localhost" }

// localHost stops DNS rebinding: a website that points its own name at 127.0.0.1 counts as same-origin, so its reads
// carry no Origin, but the browser still sends the website's name as Host.
func localHost(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isLocalName((&url.URL{Host: r.Host}).Hostname()) {
			http.Error(w, "host not allowed", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// noFraming keeps websites from showing a companion page in a hidden frame and steering clicks onto it.
func noFraming(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}

func cors(mux *http.ServeMux, nullRoutes map[string]bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		allowed := origin == ""
		if origin == "null" {
			allowed = nullRoutes[requestedRoute(mux, r)]
		} else if !allowed {
			parsed, err := url.Parse(origin)
			allowed = err == nil && parsed.Scheme == "http" && parsed.User == nil && parsed.Path == "" && parsed.RawQuery == "" && parsed.Fragment == "" && parsed.Port() != "" && isLocalName(parsed.Hostname())
		}
		if !allowed {
			http.Error(w, "origin not allowed", http.StatusForbidden)
			return
		}
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-Cart-Rev")
		w.Header().Set("Cache-Control", "no-store")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

// requestedRoute is the pattern that will serve r or, for a preflight, the request it asks about.
func requestedRoute(mux *http.ServeMux, r *http.Request) string {
	if method := r.Header.Get("Access-Control-Request-Method"); r.Method == http.MethodOptions && method != "" {
		copied := *r
		copied.Method = method
		r = &copied
	}
	_, pattern := mux.Handler(r)
	return pattern
}
