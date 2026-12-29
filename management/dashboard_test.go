package management

import (
	"context"
	"net/http/httptest"
	"os"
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

func useTempDir(t *testing.T) {
	t.Helper()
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
}

func TestConfigPathIgnoresLegacyFile(t *testing.T) {
	useTempDir(t)
	if err := os.WriteFile("ZBProxy.json", []byte("invalid legacy config"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := ConfigPath(); got != "Minecraft-Server-Proxy.json" {
		t.Fatalf("unexpected routing config path: %s", got)
	}
}

func TestIgnoreOldManagementSettings(t *testing.T) {
	useTempDir(t)
	for _, key := range []string{"MSP_ADMIN_PASSWORD", "MSP_ADMIN_LISTEN", "MSP_ADMIN_STATE"} {
		// Restore the caller's environment at cleanup, testing absent rather than empty values.
		t.Setenv(key, "")
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("ZB_ADMIN_PASSWORD", "ignored-test-password")
	t.Setenv("ZB_ADMIN_LISTEN", "invalid-address")
	t.Setenv("ZB_ADMIN_STATE", "ignored.json")
	ctx := context.Background()
	c, stop, err := Start(ctx)
	if err != nil {
		t.Fatal(err)
	}
	stop()
	if FromContext(c) != nil {
		t.Fatal("old password enabled management")
	}

	const old = "ZBProxy-management.json"
	const sentinel = "invalid old state"
	if err := os.WriteFile(old, []byte(sentinel), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MSP_ADMIN_PASSWORD", "current-test-password")
	t.Setenv("MSP_ADMIN_LISTEN", "127.0.0.1:0")
	for _, path := range []string{"ignored.json", ""} {
		t.Setenv("ZB_ADMIN_STATE", path)
		c, stop, err = Start(ctx)
		if err != nil {
			t.Fatal(err)
		}
		stop()
		if m := FromContext(c); m == nil || m.path != "Minecraft-Server-Proxy-management.json" {
			t.Fatal("unexpected management state path")
		}
		if err := os.Remove("Minecraft-Server-Proxy-management.json"); err != nil {
			t.Fatal(err)
		}
	}
	if b, err := os.ReadFile(old); err != nil || string(b) != sentinel {
		t.Fatal("old state was modified")
	}
}
