package management

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// NetherNet's HTTPS discovery and SDP exchange are separate from RakNet.
// Keep this listener isolated from the management API and dashboard.
type signaling struct {
	manager   *Manager
	transport http.RoundTripper
	slots     chan struct{}
}

func startSignaling(m *Manager, address string) (func(), error) {
	if address == "" {
		return func() {}, nil
	}
	host, _, err := net.SplitHostPort(address)
	if err != nil || !net.ParseIP(host).IsLoopback() {
		return nil, errors.New("MSP_BEDROCK_LISTEN requires a loopback IP and port")
	}
	ln, err := net.Listen("tcp", address)
	if err != nil {
		return nil, err
	}
	transport := &http.Transport{
		DialContext:            (&net.Dialer{Timeout: 3 * time.Second}).DialContext,
		TLSHandshakeTimeout:    3 * time.Second,
		IdleConnTimeout:        30 * time.Second,
		MaxIdleConnsPerHost:    8,
		MaxConnsPerHost:        32,
		MaxResponseHeaderBytes: 16384,
	}
	srv := &http.Server{Handler: &signaling{m, transport, make(chan struct{}, 64)}, ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 6 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 20 * time.Second, MaxHeaderBytes: 16384}
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("NetherNet signaling: %v", err)
		}
	}()
	return func() { srv.Close(); transport.CloseIdleConnections() }, nil
}

var joinPath = regexp.MustCompile(`^/v1/join/[A-Za-z0-9_-]{1,128}$`)

func (h *signaling) route(authority string) (Server, bool) {
	host, port, err := net.SplitHostPort(authority)
	if err != nil {
		host = authority
		port = ""
	}
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	m := h.manager
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.state.Servers[host]
	if !ok || m.closed || m.domain == "" || host != s.Subdomain+"."+m.domain || s.Edition != "bedrock" || !s.Enabled || !s.valid(m.domain) {
		return Server{}, false
	}
	// Clients also try standard HTTPS when using the default game port.
	return s, port == strconv.Itoa(int(s.ListenPort)) || (s.ListenPort == 19132 && (port == "" || port == "443"))
}

func (h *signaling) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	get := r.Method == "GET" && r.URL.Path == "/v1/join"
	post := r.Method == "POST" && joinPath.MatchString(r.URL.Path)
	if (!get && !post) || r.URL.RawPath != "" || len(r.URL.RawQuery) > 4096 {
		http.NotFound(w, r)
		return
	}
	s, ok := h.route(r.Host)
	if !ok {
		http.NotFound(w, r)
		return
	}
	select {
	case h.slots <- struct{}{}:
		defer func() { <-h.slots }()
	default:
		w.WriteHeader(503)
		return
	}
	const limit = 256 << 10
	var body []byte
	if post {
		var err error
		body, err = io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
		if err != nil {
			w.WriteHeader(413)
			return
		}
		if len(body) == 0 {
			w.WriteHeader(400)
			return
		}
	}
	// Upstream is always the configured server, never an address from the
	// client's request. Do not log SDP, forward cookies or follow redirects.
	endpoint := url.URL{Scheme: "https", Host: net.JoinHostPort(s.Address, strconv.Itoa(int(s.Port))), Path: r.URL.Path, RawQuery: r.URL.RawQuery}
	timeout := 8 * time.Second
	attempts := 1
	if get {
		timeout = 5 * time.Second
		attempts = 3
	}
	ctx, cancel := context.WithTimeout(r.Context(), timeout)
	defer cancel()
	for i := 0; i < attempts; i++ {
		req, err := http.NewRequestWithContext(ctx, r.Method, endpoint.String(), bytes.NewReader(body))
		if err != nil {
			break
		}
		req.Header.Set("User-Agent", "libhttpclient/1.0.0.0")
		if post {
			req.Header.Set("Content-Type", "application/sdp")
		}
		res, err := h.transport.RoundTrip(req)
		if err != nil {
			if ctx.Err() != nil {
				break
			}
			continue
		}
		data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
		res.Body.Close()
		if err != nil || len(data) > limit {
			continue
		}
		if res.StatusCode < 200 || res.StatusCode >= 300 {
			if get && res.StatusCode >= 500 {
				continue
			}
			if res.StatusCode >= 400 {
				w.WriteHeader(res.StatusCode)
				return
			}
			break
		}
		if get {
			if !json.Valid(data) {
				continue
			}
			w.Header().Set("Content-Type", "application/json")
		} else {
			w.Header().Set("Content-Type", "application/sdp")
		}
		w.WriteHeader(res.StatusCode)
		w.Write(data)
		return
	}
	w.WriteHeader(http.StatusBadGateway)
}
