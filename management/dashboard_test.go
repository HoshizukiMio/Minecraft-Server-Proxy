package management

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEmbeddedDashboard(t *testing.T) {
	api, err := NewAPI(newManager(t), "test-dashboard-password")
	if err != nil {
		t.Fatal(err)
	}
	handler := dashboard(api)
	for path, want := range map[string]int{"/": 200, "/theme.js": 200, "/app.js": 200, "/sky.js": 200, "/controls.js": 200, "/panel.css": 200, "/cube.svg": 200, "/api/get_traffic": 401, "/api/get_online_users": 401, "/server.go": 404, "/Minecraft-Server-Proxy.json": 404} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != want || w.Header().Get("Cache-Control") != "no-store" && want == 200 {
			t.Errorf("%s returned %d", path, w.Code)
		}
		if path == "/" && (!strings.Contains(w.Body.String(), "Minecraft-Server-Proxy") || w.Header().Get("Content-Security-Policy") == "") {
			t.Error("incomplete dashboard")
		}
	}
}

func TestConfigPathIgnoresLegacyFile(t *testing.T) {
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(cwd); err != nil {
			t.Error(err)
		}
	})
	if err := os.WriteFile("ZBProxy.json", []byte("invalid legacy config"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := ConfigPath(); got != "Minecraft-Server-Proxy.json" {
		t.Fatalf("unexpected routing config path: %s", got)
	}
}

func TestLegacyManagementPreference(t *testing.T) {
	dir := t.TempDir()
	old, current := filepath.Join(dir, "old"), filepath.Join(dir, "new")
	if preferNew(current, old) != current {
		t.Fatal("wrong initial path")
	}
	if err := os.WriteFile(old, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if preferNew(current, old) != old {
		t.Fatal("legacy config not found")
	}
	if err := os.WriteFile(current, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if preferNew(current, old) != current {
		t.Fatal("new config must have priority")
	}
	t.Setenv("ZB_ADMIN_LISTEN", "127.0.0.1:80")
	t.Setenv("MSP_ADMIN_LISTEN", "127.0.0.1:81")
	if adminEnv("LISTEN") != "127.0.0.1:81" {
		t.Fatal("new env name must have priority")
	}
}
