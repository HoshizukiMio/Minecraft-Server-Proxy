package management

import (
	"fmt"
	"log"
	"net"
	"strconv"

	"github.com/HoshizukiMio/Minecraft-Server-Proxy/v3/protocol/bedrock"
)

// All changes to the listener set run under Manager.mu. Relay goroutines
// only touch their own counters and never acquire the manager lock.
type udpManager struct {
	listeners map[uint16]*bedrock.Relay
	counters  map[string]*bedrock.Counters
	saved     map[string]Traffic
}

type udpPlan struct {
	listeners map[uint16]*bedrock.Relay
	routes    map[uint16]bedrock.Route
	counters  map[string]*bedrock.Counters
	fresh     []*bedrock.Relay
}

func (p udpPlan) abort() {
	for _, relay := range p.fresh {
		relay.Close()
	}
}

// Reserve new ports before writing state. A failed bind or save leaves all
// existing routes and their active clients untouched.
func (m *Manager) prepareBedrock(domain string, servers map[string]Server, startup bool) (udpPlan, error) {
	p := udpPlan{listeners: map[uint16]*bedrock.Relay{}, routes: map[uint16]bedrock.Route{}, counters: clone(m.udp.counters)}
	used := map[uint16]bool{}
	for host, s := range servers {
		if domain == "" || s.Edition != "bedrock" || host != s.Subdomain+"."+domain {
			continue
		}
		port := s.ListenPort
		if !s.valid(domain) || used[port] {
			p.abort()
			return udpPlan{}, fmt.Errorf("invalid Bedrock server or duplicate UDP port %d", port)
		}
		used[port] = true
		if !s.Enabled {
			continue
		}
		relay := m.udp.listeners[port]
		if relay == nil {
			var err error
			relay, err = bedrock.Bind(port)
			if err != nil {
				// An occupied port after reboot must not lock the operator out of
				// the dashboard or interrupt unrelated Java and UDP routes.
				if startup || m.state.Servers[host] == s {
					log.Printf("Bedrock %s: %v", host, err)
					continue
				}
				p.abort()
				return udpPlan{}, err
			}
			p.fresh = append(p.fresh, relay)
		}
		if p.counters[host] == nil {
			p.counters[host] = &bedrock.Counters{}
		}
		p.listeners[port] = relay
		p.routes[port] = bedrock.Route{Target: net.JoinHostPort(s.Address, strconv.Itoa(int(s.Port))), Stats: p.counters[host]}
	}
	return p, nil
}

func (m *Manager) applyBedrock(p udpPlan) {
	for port, relay := range m.udp.listeners {
		if p.listeners[port] == nil {
			relay.Close()
		}
	}
	for port, relay := range p.listeners {
		relay.Apply(p.routes[port])
	}
	m.udp.listeners = p.listeners
	if p.counters != nil {
		m.udp.counters = p.counters
	}
}

func (m *Manager) udpTrafficLocked() map[string]Traffic {
	t := clone(m.state.Bedrock)
	for host, c := range m.udp.counters {
		t[host] = t[host].add(Traffic{Up: c.Up.Load(), Down: c.Down.Load()})
	}
	return t
}

func (m *Manager) udpChangedLocked() bool {
	for host, c := range m.udp.counters {
		if m.state.Bedrock[host].add(Traffic{Up: c.Up.Load(), Down: c.Down.Load()}) != m.udp.saved[host] {
			return true
		}
	}
	return false
}

func (m *Manager) udpSessionsLocked() map[string]int64 {
	sessions := map[string]int64{}
	for host, c := range m.udp.counters {
		s := m.state.Servers[host]
		if s.Edition == "bedrock" && s.Enabled && host == s.Subdomain+"."+m.domain {
			sessions[host] = c.Active.Load()
		}
	}
	return sessions
}
