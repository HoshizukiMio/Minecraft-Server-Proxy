// Package management provides optional, instance-scoped Minecraft session management.
package management

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type contextKey struct{}

func WithManager(ctx context.Context, m *Manager) context.Context {
	return context.WithValue(ctx, contextKey{}, m)
}
func FromContext(ctx context.Context) *Manager { m, _ := ctx.Value(contextKey{}).(*Manager); return m }

type Target struct {
	Address string `json:"proxy_target_addr"`
	Port    uint16 `json:"proxy_target_port"`
}

func (t Target) String() string { return net.JoinHostPort(t.Address, strconv.Itoa(int(t.Port))) }

type Traffic struct {
	Up   uint64 `json:"upload_bytes"`
	Down uint64 `json:"download_bytes"`
}

func (t Traffic) add(v Traffic) Traffic { return Traffic{t.Up + v.Up, t.Down + v.Down} }
func (t Traffic) total() uint64         { return t.Up + t.Down }

type Player struct {
	ID       uint64 `json:"session_id"`
	Name     string `json:"username"`
	UUID     string `json:"uuid"`
	IP       string `json:"ip"`
	Service  string `json:"service"`
	Outbound string `json:"outbound"`
	Target   string `json:"proxy_target"`
	Since    int64  `json:"online_time_stamp"`
}
type Session struct {
	player        Player
	local, remote net.Conn
	up, down      atomic.Uint64
}

func (s *Session) traffic() Traffic { return Traffic{s.up.Load(), s.down.Load()} }

// Only expose net.Conn methods, so io.Copy optimizations cannot skip accounting.
type meter struct {
	net.Conn
	count *atomic.Uint64
}

func (c meter) Write(b []byte) (int, error) {
	n, err := c.Conn.Write(b)
	c.count.Add(uint64(n))
	return n, err
}
func (s *Session) Connections() (net.Conn, net.Conn) {
	return meter{s.remote, &s.up}, meter{s.local, &s.down}
}

type policy struct {
	MOTD    json.RawMessage   `json:"motd,omitempty"`
	Enabled bool              `json:"whitelist_enabled"`
	Max     int               `json:"max_users"`
	White   map[string]bool   `json:"whitelist"`
	Black   map[string]bool   `json:"blacklist"`
	Targets map[string]Target `json:"user_proxies"`
}
type sample struct {
	Time  int64 `json:"timestamp"`
	Count int   `json:"online_users"`
}
type event struct {
	Time    int64  `json:"timestamp"`
	Message string `json:"message"`
}
type state struct {
	Bedrock map[string]Traffic `json:"bedrock_traffic,omitempty"`
	Servers map[string]Server  `json:"servers,omitempty"`
	Version int                `json:"version"`
	Policy  policy             `json:"policy"`
	Totals  map[string]Traffic `json:"traffic"`
	History []sample           `json:"history"`
}
type Manager struct {
	udp      udpManager
	domain   string
	mu       sync.Mutex
	path     string
	state    state
	start    int64
	next     uint64
	sessions map[uint64]*Session
	events   []event
	dirty    bool
	closed   bool
}

func Open(path string) (*Manager, error) {
	m := &Manager{path: path, start: time.Now().Unix(), sessions: make(map[uint64]*Session), events: []event{}}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		m.state = state{Version: 1, Policy: policy{Max: -1, White: map[string]bool{}, Black: map[string]bool{}, Targets: map[string]Target{}}, Totals: map[string]Traffic{}, History: []sample{}}
	} else if err != nil {
		return nil, err
	} else if err = json.Unmarshal(b, &m.state); err != nil {
		return nil, err
	}
	p := m.state.Policy
	if m.state.Version != 1 || p.White == nil || p.Black == nil || p.Targets == nil || m.state.Totals == nil || p.Max < -1 {
		return nil, errors.New("invalid management state")
	}
	m.sampleLocked()
	if err := m.saveLocked(); err != nil {
		return nil, err
	}
	return m, nil
}

// MOTD returns an immutable JSON override, or nil to use the outbound configuration.
func (m *Manager) MOTD() json.RawMessage {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.state.Policy.MOTD
}

func (m *Manager) logLocked(message string) {
	m.events = append(m.events, event{time.Now().Unix(), message})
	if len(m.events) > 500 {
		m.events = m.events[1:]
	}
}
func (m *Manager) sampleLocked() {
	now := time.Now().Unix()
	h := m.state.History
	if len(h) > 0 && now/60 <= h[len(h)-1].Time/60 {
		return
	}
	n := 0
	for _, s := range m.sessions {
		if s.remote != nil {
			n++
		}
	}
	h = append(h, sample{now, n})
	for len(h) > 10080 || h[0].Time < now-7*86400 {
		h = h[1:]
	}
	m.state.History = h
	m.dirty = true
}
func (m *Manager) totalsLocked() map[string]Traffic {
	totals := clone(m.state.Totals)
	for _, s := range m.sessions {
		if s.remote == nil {
			continue
		}
		key := strings.ToLower(s.player.Name)
		totals[key] = totals[key].add(s.traffic())
	}
	return totals
}
func clone[T any](src map[string]T) map[string]T {
	out := make(map[string]T, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
}

// Snapshot active sessions without rolling them into the in-memory closed-session totals.
func (m *Manager) saveLocked() error {
	snap := m.state
	snap.Bedrock = m.udpTrafficLocked()
	snap.Totals = m.totalsLocked()
	f, err := os.CreateTemp(filepath.Dir(m.path), ".zb-state-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(snap)
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil {
		err = os.Rename(f.Name(), m.path)
	}
	if err == nil {
		m.udp.saved = snap.Bedrock
		m.dirty = false
	}
	return err
}
func (m *Manager) Flush() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sampleLocked()
	if m.dirty || len(m.sessions) > 0 || m.udpChangedLocked() {
		return m.saveLocked()
	}
	return nil
}
func (m *Manager) Close() error {
	m.mu.Lock()
	m.closed = true
	m.applyBedrock(udpPlan{})
	var conns []net.Conn
	for _, s := range m.sessions {
		conns = append(conns, s.local)
		if s.remote != nil {
			conns = append(conns, s.remote)
		}
	}
	m.mu.Unlock()
	for _, c := range conns {
		c.Close()
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		m.mu.Lock()
		if len(m.sessions) == 0 || time.Now().After(deadline) {
			defer m.mu.Unlock()
			return m.saveLocked()
		}
		m.mu.Unlock()
		time.Sleep(time.Millisecond * 10)
	}
}

func blocked(p policy, key string) bool { return p.Black[key] || (p.Enabled && !p.White[key]) }

// Reserve a slot before dialing so simultaneous logins cannot oversubscribe the global cap.
func (m *Manager) Reserve(player Player, local net.Conn) (*Session, Target, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p := m.state.Policy
	key := strings.ToLower(player.Name)
	if m.closed || key == "" || blocked(p, key) {
		return nil, Target{}, errors.New("Access denied")
	}
	if p.Max >= 0 && len(m.sessions) >= p.Max {
		return nil, Target{}, errors.New("Proxy is full")
	}
	m.next++
	player.ID = m.next
	s := &Session{player: player, local: local}
	m.sessions[player.ID] = s
	return s, p.Targets[key], nil
}
func (m *Manager) Activate(s *Session, remote net.Conn, target string, initial int64) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || blocked(m.state.Policy, strings.ToLower(s.player.Name)) {
		return false
	}
	s.player.Since = time.Now().Unix()
	s.player.Target = target
	s.remote = remote
	s.up.Store(uint64(initial))
	m.logLocked("connected " + s.player.Name + " -> " + target)
	return true
}
func (m *Manager) End(s *Session) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.sessions[s.player.ID]; !ok {
		return
	}
	delete(m.sessions, s.player.ID)
	if s.remote == nil {
		return
	}
	key := strings.ToLower(s.player.Name)
	t := s.traffic()
	m.state.Totals[key] = m.state.Totals[key].add(t)
	m.dirty = true
	m.logLocked(fmt.Sprintf("disconnected %s up=%d down=%d", s.player.Name, t.Up, t.Down))
}
func (m *Manager) kick(name string, id uint64) int {
	m.mu.Lock()
	var matches []*Session
	for _, s := range m.sessions {
		if s.remote != nil && (id == 0 || s.player.ID == id) && (name == "" || strings.EqualFold(name, s.player.Name)) {
			matches = append(matches, s)
		}
	}
	if len(matches) > 0 {
		m.logLocked(fmt.Sprintf("kick %s id=%d count=%d", name, id, len(matches)))
	}
	m.mu.Unlock()
	for _, s := range matches {
		s.local.Close()
		s.remote.Close()
	}
	return len(matches)
}

type online struct {
	Player
	Traffic
	Current uint64 `json:"current_proxy_flow"`
	Total   uint64 `json:"total_proxy_flow"`
}

func (m *Manager) onlineLocked() []online {
	totals := make(map[string]Traffic)
	rows := []online{}
	for _, s := range m.sessions {
		if s.remote == nil {
			continue
		}
		t := s.traffic()
		key := strings.ToLower(s.player.Name)
		totals[key] = totals[key].add(t)
		rows = append(rows, online{s.player, t, t.total(), 0})
	}
	for i, r := range rows {
		key := strings.ToLower(r.Name)
		rows[i].Total = m.state.Totals[key].add(totals[key]).total()
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].ID < rows[j].ID })
	return rows
}
