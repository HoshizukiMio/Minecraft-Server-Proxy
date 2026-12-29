package management

import (
	"embed"
	"errors"
	"io/fs"
	"net/http"
	"os"
)

//go:embed web/*
var web embed.FS

func adminEnv(key string) string {
	if v, ok := os.LookupEnv("MSP_ADMIN_" + key); ok {
		return v
	}
	return os.Getenv("ZB_ADMIN_" + key)
}
func preferNew(current, legacy string) string {
	if _, err := os.Stat(current); errors.Is(err, os.ErrNotExist) {
		if _, err = os.Stat(legacy); err == nil {
			return legacy
		}
	}
	return current
}

// ConfigPath is the only routing configuration used at startup and on reload.
func ConfigPath() string { return "Minecraft-Server-Proxy.json" }

func dashboard(api http.Handler) http.Handler {
	root, err := fs.Sub(web, "web")
	if err != nil {
		panic(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/api/", api)
	mux.Handle("/", http.FileServer(http.FS(root)))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'; connect-src 'self'")
		mux.ServeHTTP(w, r)
	})
}
