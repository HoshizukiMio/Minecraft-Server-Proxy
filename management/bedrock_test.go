package management

import (
	"net"
	"path/filepath"
	"testing"
)

func TestBedrockPortTransaction(t *testing.T) {
	const zone = "mc.example.net"
	m := newManager(t)
	defer m.Close()
	if err := m.SetServerDomain(zone); err != nil {
		t.Fatal(err)
	}
	occupied, err := net.ListenUDP("udp", &net.UDPAddr{})
	if err != nil {
		t.Fatal(err)
	}
	defer occupied.Close()
	port := uint16(occupied.LocalAddr().(*net.UDPAddr).Port)
	s := Server{Name: "Bedrock", Edition: "bedrock", Subdomain: "pe", Address: "example.org", Port: 19132, ListenPort: port, Enabled: true}
	if code, _ := m.changeServer("add_server", serverChange{Server: &s}); code != 409 {
		t.Fatal(code)
	}
	if len(m.state.Servers) != 0 {
		t.Fatal("unsaved route published")
	}
	m.state.Servers = map[string]Server{"pe." + zone: s}
	if err = m.SetServerDomain(zone); err != nil {
		t.Fatal(err)
	}
	if len(m.query("get_servers")["unavailable"].([]string)) != 1 {
		t.Fatal("missing bind error")
	}
	if _, ok := m.ResolveServer(zone, "pe."+zone); ok {
		t.Fatal("UDP route exposed over TCP")
	}
	occupied.Close()
	path := m.path
	m.path = filepath.Join(t.TempDir(), "missing", "state.json")
	if code, _ := m.changeServer("update_server", serverChange{Original: "pe", Server: &s}); code != 500 {
		t.Fatal(code)
	}
	m.path = path
	if err = m.SetServerDomain(zone); err != nil {
		t.Fatal(err)
	}
	if len(m.udp.listeners) != 1 {
		t.Fatal("UDP reservation leaked after failed persistence")
	}
	if err = m.SetServerDomain(""); err != nil || len(m.udp.listeners) != 0 {
		t.Fatal("listener not released")
	}
}
