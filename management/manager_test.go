package management

import (
	"context"
	"encoding/json"
	"net"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func newManager(t *testing.T) *Manager {
	t.Helper()
	m, err := Open(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	return m
}
func TestConcurrentCap(t *testing.T) {
	m := newManager(t)
	limit := 5
	if code, _ := m.change("set_max_users", change{Max: &limit}); code != 200 {
		t.Fatal(code)
	}
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			m.Reserve(Player{Name: "Bob"}, nil)
			m.query("get_traffic")
		}()
	}
	wg.Wait()
	if len(m.sessions) != limit {
		t.Fatalf("admitted %d", len(m.sessions))
	}
	for _, s := range m.sessions {
		m.End(s)
	}
	if len(m.sessions) != 0 {
		t.Fatal("reserved slots leaked")
	}
}

func TestSnapshotsAndDuplicateNames(t *testing.T) {
	m := newManager(t)
	c, d := net.Pipe()
	defer c.Close()
	defer d.Close()
	x, _, _ := m.Reserve(Player{Name: "Bob"}, c)
	y, _, _ := m.Reserve(Player{Name: "bob"}, c)
	m.Activate(x, d, "a", 10)
	m.Activate(y, d, "b", 15)
	y.down.Add(23)
	rows := m.onlineLocked()
	if len(rows) != 2 || rows[0].Total != 48 || rows[1].Total != 48 {
		t.Fatal(rows)
	}
	check := func(up uint64) {
		t.Helper()
		if err := m.Flush(); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(m.path)
		if err != nil {
			t.Fatal(err)
		}
		var s state
		if err := json.Unmarshal(data, &s); err != nil {
			t.Fatal(err)
		}
		if s.Totals["bob"] != (Traffic{up, 23}) {
			t.Fatal(s.Totals)
		}
	}
	check(25)
	check(25)
	m.End(x)
	m.End(x)
	y.up.Add(4)
	check(29)
	m.End(y)
	check(29)
}

func TestPolicyRollbackAndStateValidation(t *testing.T) {
	m := newManager(t)
	saved := m.path
	m.path = filepath.Join(t.TempDir(), "missing", "state.json")
	if code, _ := m.change("add_blacklist_user", change{Name: "Bob"}); code != 500 || m.state.Policy.Black["bob"] {
		t.Fatal("uncommitted change")
	}
	if err := os.WriteFile(saved, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(saved); err == nil {
		t.Fatal("invalid state accepted")
	}
}

func TestHTTP(t *testing.T) {
	m := newManager(t)
	a, err := NewAPI(m, "this-is-a-test-password")
	if err != nil {
		t.Fatal(err)
	}
	token := ""
	call := func(method, path, payload string, want int) object {
		t.Helper()
		w := httptest.NewRecorder()
		r := httptest.NewRequest(method, "/api/"+path, strings.NewReader(payload))
		r.Header.Set("Authorization", "Bearer "+token)
		a.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body.String())
		}
		var data object
		if err := json.Unmarshal(w.Body.Bytes(), &data); err != nil {
			t.Fatal(err)
		}
		return data
	}
	for path, method := range methods {
		if path != "login" {
			call(method, path, "{}", 401)
		}
	}
	call("GET", "login", "", 405)
	token = call("POST", "login", `{"password":"this-is-a-test-password"}`, 200)["token"].(string)
	call("POST", "set_max_users", `{}`, 400)
	call("POST", "set_max_users", `{"max_users":-2}`, 400)
	call("POST", "set_user_proxy", `{"username":"bob","proxy_port":65536}`, 400)
	call("POST", "kick_player", `{}`, 400)
	call("POST", "add_whitelist_user", `{"username":"a"}{}`, 400)
	call("POST", "set_motd", `{"motd":[]}`, 400)
	call("POST", "get_online_number_list", `{"granularity":"year"}`, 400)
	call("GET", "get_traffic", "", 200)
	a.tokens[token] = time.Now().Unix() - 1
	call("GET", "get_traffic", "", 401)
}
func TestOptIn(t *testing.T) {
	t.Setenv("MSP_ADMIN_PASSWORD", "")
	ctx := context.Background()
	c, stop, err := Start(ctx)
	if err != nil || FromContext(c) != nil {
		t.Fatal("unexpected enablement")
	}
	stop()
	t.Setenv("MSP_ADMIN_PASSWORD", "this-is-a-test-password")
	t.Setenv("MSP_ADMIN_LISTEN", "0.0.0.0:0")
	if _, _, err := Start(ctx); err == nil {
		t.Fatal("public listener accepted")
	}
	t.Setenv("MSP_ADMIN_LISTEN", "127.0.0.1:0")
	t.Setenv("MSP_ADMIN_STATE", filepath.Join(t.TempDir(), "state.json"))
	c, stop, err = Start(ctx)
	if err != nil || FromContext(c) == nil {
		t.Fatal(err)
	}
	stop()
}
