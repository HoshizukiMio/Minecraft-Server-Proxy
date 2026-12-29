package management

import (
	"path/filepath"
	"testing"
)

func TestManagedServers(t *testing.T) {
	const domain = "mc.example.org"
	m := newManager(t)
	check := func(op string, q serverChange, want int) {
		t.Helper()
		if got, msg := m.changeServer(op, q); got != want {
			t.Fatalf("%s: got %d %s, want %d", op, got, msg, want)
		}
	}
	s := Server{Name: "Example", Subdomain: "Play", Address: "example.net", Port: 25565, Enabled: true}
	add := serverChange{Server: &s}
	check("add_server", add, 409)
	m.SetServerDomain(domain)
	for _, label := range []string{"", "a.b", "Admin", "-start", "end-", "*", "a b"} {
		bad := s
		bad.Subdomain = label
		check("add_server", serverChange{Server: &bad}, 400)
	}
	for _, address := range []string{"", "a..b", "example.net:123", "https://example.org", domain, "play." + domain + "."} {
		bad := s
		bad.Address = address
		check("add_server", serverChange{Server: &bad}, 400)
	}
	check("add_server", add, 200)
	check("add_server", add, 409)
	s.Subdomain = "play"
	host := "PLAY." + domain + "."
	if got, ok := m.ResolveServer(domain, host); !ok || got != s {
		t.Fatal(got, ok)
	}
	stale := s
	stale.Port++
	check("remove_server", serverChange{Original: "play", Previous: &stale}, 409)
	check("remove_server", serverChange{Original: "play", Domain: "unrelated.example"}, 409)
	m.SetServerDomain("other.example")
	if _, ok := m.ResolveServer(domain, host); ok || len(m.query("get_servers")["servers"].([]Server)) != 0 {
		t.Fatal("leaked route between domains")
	}
	m.SetServerDomain(domain)
	m.path = filepath.Join(t.TempDir(), "missing", "state.json")
	check("remove_server", serverChange{Original: "play"}, 500)
	if _, ok := m.ResolveServer(domain, host); !ok {
		t.Fatal("failed write changed routing")
	}
}
