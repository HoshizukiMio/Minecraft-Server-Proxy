package management

import (
	"log"
	"net"
	"strings"
)

// Servers are keyed by the full hostname so a change of ManagedDomain never
// publishes entries from another zone.
type Server struct {
	Name      string `json:"name"`
	Subdomain string `json:"subdomain"`
	Address   string `json:"address"`
	Port      uint16 `json:"port"`
	Enabled   bool   `json:"enabled"`
	SRV       bool   `json:"srv"`
}

type serverChange struct {
	Domain   string  `json:"domain"`
	Previous *Server `json:"previous"`
	Original string  `json:"original"`
	Server   *Server `json:"server"`
}

func validLabel(s string) bool {
	return len(s) <= 63 && hostPattern.MatchString(s) && !strings.Contains(s, ".") && !strings.HasSuffix(s, "-")
}

func validDNS(host string) bool {
	if len(host) > 253 {
		return false
	}
	for _, part := range strings.Split(host, ".") {
		if !validLabel(part) {
			return false
		}
	}
	return true
}

func ValidServerDomain(domain string) bool {
	return strings.ToLower(domain) == domain && strings.Contains(domain, ".") && len(domain) <= 251 && validDNS(domain) && net.ParseIP(domain) == nil
}

func (m *Manager) SetServerDomain(domain string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.domain = domain
}

func (s Server) valid(domain string) bool {
	return s.Name != "" && len([]rune(s.Name)) <= 48 && validLabel(s.Subdomain) && s.Subdomain != "admin" &&
		len(s.Subdomain)+1+len(domain) <= 253 && s.Port != 0 &&
		(validDNS(s.Address) || net.ParseIP(s.Address) != nil) &&
		s.Address != domain && !strings.HasSuffix(s.Address, "."+domain)
}

func (m *Manager) ResolveServer(domain, hostname string) (Server, bool) {
	if m == nil {
		return Server{}, false
	}
	hostname = strings.ToLower(strings.TrimSuffix(hostname, "."))
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.state.Servers[hostname]
	return s, ok && !m.closed && domain != "" && domain == m.domain && s.Enabled && hostname == s.Subdomain+"."+domain && s.valid(domain)
}

func (m *Manager) serversLocked() object {
	rows := []Server{}
	for _, host := range keys(m.state.Servers) {
		s := m.state.Servers[host]
		if m.domain != "" && host == s.Subdomain+"."+m.domain {
			rows = append(rows, s)
		}
	}
	return object{"domain": m.domain, "servers": rows}
}

func (m *Manager) changeServer(op string, in serverChange) (int, string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return 503, "shutting down"
	}
	if m.domain == "" || (in.Domain != "" && in.Domain != m.domain) {
		return 409, "managed domain disabled or changed"
	}
	old := m.state.Servers
	original := strings.ToLower(strings.TrimSpace(in.Original))
	if op != "add_server" {
		if !validLabel(original) {
			return 400, "invalid original"
		}
		original += "." + m.domain
		if _, ok := old[original]; !ok {
			return 404, "server not found"
		}
		if in.Previous != nil && old[original] != *in.Previous {
			return 409, "server changed"
		}
	} else if original != "" {
		return 400, "unexpected original"
	}
	next := clone(old)
	delete(next, original)
	eventHost := original
	if op != "remove_server" {
		if in.Server == nil {
			return 400, "missing server"
		}
		s := *in.Server
		s.Name = strings.TrimSpace(s.Name)
		s.Subdomain = strings.ToLower(strings.TrimSpace(s.Subdomain))
		s.Address = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(s.Address), "."))
		if !s.valid(m.domain) {
			return 400, "invalid server"
		}
		host := s.Subdomain + "." + m.domain
		if _, exists := next[host]; exists {
			return 409, "duplicate subdomain"
		}
		next[host] = s
		eventHost = host
	}
	m.state.Servers = next
	if err := m.saveLocked(); err != nil {
		m.state.Servers = old
		log.Printf("management: %v", err)
		return 500, "failed to persist server"
	}
	m.logLocked(op + " " + eventHost)
	return 200, "OK"
}
