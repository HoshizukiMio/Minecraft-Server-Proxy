package management

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/HoshizukiMio/Minecraft-Server-Proxy/v3/version"
)

type object map[string]any
type API struct {
	manager  *Manager
	password [32]byte
	mu       sync.Mutex
	tokens   map[string]int64
	window   int64
	failures int
}

func NewAPI(m *Manager, password string) (*API, error) {
	if len(strings.TrimSpace(password)) < 16 {
		return nil, errors.New("MSP_ADMIN_PASSWORD requires at least 16 bytes")
	}
	return &API{manager: m, password: sha256.Sum256([]byte(password)), tokens: map[string]int64{}}, nil
}
func reply(w http.ResponseWriter, status int, message string, data object) {
	if data == nil {
		data = object{}
	}
	data["status"] = status
	data["message"] = message
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	limit := int64(8192)
	if r.URL.Path == "/api/set_motd" {
		limit = 65536
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	d.DisallowUnknownFields()
	if d.Decode(v) != nil || d.Decode(new(any)) != io.EOF {
		reply(w, 400, "expected one JSON object", nil)
		return false
	}
	return true
}
func (a *API) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Password string `json:"password"`
	}
	if !decode(w, r, &in) {
		return
	}
	hash := sha256.Sum256([]byte(in.Password))
	now := time.Now().Unix()
	a.mu.Lock()
	if now >= a.window+60 {
		a.window = now
		a.failures = 0
	}
	for key, expiry := range a.tokens {
		if expiry <= now {
			delete(a.tokens, key)
		}
	}
	if a.failures >= 10 || len(a.tokens) >= 128 {
		a.mu.Unlock()
		reply(w, 429, "try later", nil)
		return
	}
	if subtle.ConstantTimeCompare(hash[:], a.password[:]) != 1 {
		a.failures++
		a.mu.Unlock()
		reply(w, 401, "invalid credentials", nil)
		return
	}
	var key [32]byte
	if _, err := rand.Read(key[:]); err != nil {
		a.mu.Unlock()
		reply(w, 500, "token error", nil)
		return
	}
	token := hex.EncodeToString(key[:])
	a.tokens[token] = now + 3600
	a.mu.Unlock()
	reply(w, 200, "OK", object{"token": token, "token_expiry_time": now + 3600})
}
func (a *API) authorized(r *http.Request, logout bool) bool {
	token := r.Header.Get("Authorize")
	if token == "" {
		token, _ = strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.tokens[token] <= time.Now().Unix() {
		return false
	}
	if logout {
		delete(a.tokens, token)
	}
	return true
}

var methods = map[string]string{
	"get_servers": "GET", "add_server": "POST", "update_server": "POST", "remove_server": "POST",
	"get_motd": "GET", "set_motd": "POST",
	"login": "POST", "logout": "GET", "get_online_users": "GET", "get_traffic": "GET", "get_start_time": "GET",
	"get_whitelist": "GET", "get_blacklist": "GET", "get_user_proxies": "GET", "get_logs": "GET",
	"enable_whitelist": "GET", "disable_whitelist": "GET", "get_online_number_list": "POST",
	"add_whitelist_user": "POST", "remove_whitelist_user": "POST", "add_blacklist_user": "POST", "remove_blacklist_user": "POST",
	"set_user_proxy": "POST", "remove_user_proxy": "POST", "set_max_users": "POST", "kick_player": "POST",
}

func (a *API) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	op, ok := strings.CutPrefix(r.URL.Path, "/api/")
	method := methods[op]
	if !ok || method == "" {
		reply(w, 404, "unknown endpoint", nil)
		return
	}
	if method != r.Method {
		w.Header().Set("Allow", method)
		reply(w, 405, "wrong method", nil)
		return
	}
	if op == "login" {
		a.login(w, r)
		return
	}
	if !a.authorized(r, op == "logout") {
		reply(w, 401, "login required", nil)
		return
	}
	m := a.manager
	switch op {
	case "add_server", "update_server", "remove_server":
		var in serverChange
		if !decode(w, r, &in) {
			return
		}
		status, message := m.changeServer(op, in)
		reply(w, status, message, nil)
	case "logout":
		reply(w, 200, "OK", nil)
	case "get_online_number_list":
		var q struct {
			Start int64  `json:"start_time"`
			End   int64  `json:"end_time"`
			Unit  string `json:"granularity"`
		}
		if !decode(w, r, &q) {
			return
		}
		if q.End == 0 {
			q.End = time.Now().Unix()
		}
		width := map[string]int64{"": 60, "minute": 60, "hour": 3600, "day": 86400, "week": 604800, "month": 2592000}[q.Unit]
		if width == 0 || q.Start < 0 || q.End < q.Start {
			reply(w, 400, "invalid time range or granularity", nil)
			return
		}
		result := []sample{}
		m.mu.Lock()
		for _, s := range m.state.History {
			if s.Time < q.Start || s.Time > q.End {
				continue
			}
			i := len(result) - 1
			if i < 0 || result[i].Time/width != s.Time/width {
				result = append(result, s)
			} else if s.Count > result[i].Count {
				result[i] = s
			}
		}
		m.mu.Unlock()
		reply(w, 200, "OK", object{"user_numbers": result})
	case "kick_player":
		var q struct {
			Name string `json:"username"`
			ID   uint64 `json:"session_id"`
		}
		if !decode(w, r, &q) {
			return
		}
		if q.Name == "" && q.ID == 0 {
			reply(w, 400, "username or session_id required", nil)
			return
		}
		n := m.kick(q.Name, q.ID)
		if n == 0 {
			reply(w, 404, "player not connected", nil)
			return
		}
		reply(w, 200, "OK", object{"kicked": n})
	default:
		if strings.HasPrefix(op, "get_") {
			reply(w, 200, "OK", m.query(op))
			return
		}
		var in change
		if method == "POST" && !decode(w, r, &in) {
			return
		}
		status, message := m.change(op, in)
		reply(w, status, message, nil)
	}
}

func keys[T any](values map[string]T) []string {
	result := make([]string, 0, len(values))
	for name := range values {
		result = append(result, name)
	}
	sort.Strings(result)
	return result
}
func (m *Manager) query(op string) object {
	m.mu.Lock()
	defer m.mu.Unlock()
	p := m.state.Policy
	switch op {
	case "get_servers":
		return m.serversLocked()
	case "get_online_users":
		return object{"online_users": m.onlineLocked(), "max_users": p.Max}
	case "get_whitelist":
		return object{"whitelist_status": p.Enabled, "white_list": keys(p.White)}
	case "get_blacklist":
		return object{"black_list": keys(p.Black)}
	case "get_motd":
		return object{"motd": p.MOTD}
	case "get_logs":
		return object{"logs": append([]event{}, m.events...)}
	case "get_start_time":
		return object{"start_time": m.start, "now_time": time.Now().Unix(), "version": version.Version}
	case "get_user_proxies":
		rows := []object{}
		for _, name := range keys(p.Targets) {
			t := p.Targets[name]
			rows = append(rows, object{"username": name, "proxy_target_addr": t.Address, "proxy_target_port": t.Port})
		}
		return object{"default_proxy": "", "user_proxies": rows}
	case "get_traffic":
		totals := m.totalsLocked()
		var all Traffic
		for _, v := range totals {
			all = all.add(v)
		}
		bedrock := m.udpTrafficLocked()
		for _, v := range bedrock {
			all = all.add(v)
		}
		return object{"players": totals, "bedrock": bedrock, "total": all}
	}
	return nil
}

type change struct {
	MOTD    json.RawMessage `json:"motd"`
	Name    string          `json:"username"`
	Max     *int            `json:"max_users"`
	Address string          `json:"proxy_address"`
	Port    uint16          `json:"proxy_port"`
}

var hostPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9.-]{0,252}$`)

func (m *Manager) change(op string, in change) (int, string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return 503, "shutting down"
	}
	old := m.state.Policy
	p := old
	name := strings.ToLower(in.Name)
	switch op {
	case "enable_whitelist", "disable_whitelist":
		p.Enabled = op == "enable_whitelist"
	case "set_motd":
		if string(in.MOTD) == "null" {
			p.MOTD = nil
		} else {
			var fields map[string]json.RawMessage
			if json.Unmarshal(in.MOTD, &fields) != nil || len(fields) == 0 || len(in.MOTD) > 30000 {
				return 400, "expected motd object up to 30000 bytes, or null"
			}
			p.MOTD = in.MOTD
		}
	case "set_max_users":
		if in.Max == nil || *in.Max < -1 {
			return 400, "max_users must be -1 or higher"
		}
		p.Max = *in.Max
	default:
		if strings.TrimSpace(name) == "" || len(name) > 16 || strings.ContainsAny(name, "\x00\r\n") {
			return 400, "invalid username"
		}
		switch op {
		case "add_whitelist_user", "remove_whitelist_user":
			p.White = clone(old.White)
			if op == "add_whitelist_user" {
				p.White[name] = true
			} else {
				delete(p.White, name)
			}
		case "add_blacklist_user", "remove_blacklist_user":
			p.Black = clone(old.Black)
			if op == "add_blacklist_user" {
				p.Black[name] = true
			} else {
				delete(p.Black, name)
			}
		case "set_user_proxy", "remove_user_proxy":
			p.Targets = clone(old.Targets)
			if op == "set_user_proxy" {
				if in.Port == 0 || (net.ParseIP(in.Address) == nil && !hostPattern.MatchString(in.Address)) {
					return 400, "invalid proxy target"
				}
				p.Targets[name] = Target{in.Address, in.Port}
			} else {
				delete(p.Targets, name)
			}
		default:
			return 404, "unknown action"
		}
	}
	m.state.Policy = p
	if err := m.saveLocked(); err != nil {
		m.state.Policy = old
		log.Printf("management: %v", err)
		return 500, "failed to persist policy"
	}
	m.logLocked(op + " " + name)
	return 200, "OK"
}
