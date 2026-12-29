package management

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type signalTransport func(*http.Request) (*http.Response, error)

func TestUpstreamQuery(t *testing.T) {
	s := Server{Address: "source.example.net", Port: 19133, ListenPort: 19132}
	if got := upstreamQuery("platform=7&address=pe.example.org%3A19132&id=123&other=pe.example.org", "pe.example.org:19132", s); got != "platform=7&address=source.example.net%3A19133&id=123&other=pe.example.org" {
		t.Fatal(got)
	}
}

func (f signalTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestNetherNet(t *testing.T) {
	m := newManager(t)
	defer m.Close()
	if _, err := startSignaling(m, "0.0.0.0:0", ""); err == nil {
		t.Fatal("public listener")
	}
	if err := m.SetServerDomain("mc.example.org"); err != nil {
		t.Fatal(err)
	}
	const host = "pe.mc.example.org"
	s := Server{Name: "Example", Subdomain: "pe", Edition: "bedrock", ListenPort: 19132, Address: "origin.example.org", Port: 19222, Enabled: true}
	m.state.Servers = map[string]Server{host: s}
	calls := 0
	h := signaling{manager: m, slots: make(chan struct{}, 1), transport: signalTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Scheme != "https" || r.URL.Host != "origin.example.org:19222" || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
			t.Fatal("unexpected outbound request")
		}
		body := "{\"protocol\":2259}"
		if r.Method == "GET" {
			if r.URL.RequestURI() != "/v1/join?version=1.26.71&platform=7" {
				t.Fatal(r.URL.RequestURI())
			}
			if calls == 1 {
				return nil, io.ErrUnexpectedEOF
			}
		} else {
			raw, _ := io.ReadAll(r.Body)
			if string(raw) != "offer" || r.Header.Get("Content-Type") != "application/sdp" || r.URL.Path != "/v1/join/123" {
				t.Fatal("bad SDP request")
			}
			body = "answer"
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	request := func(method, authority, path string, code int, body string) {
		t.Helper()
		r := httptest.NewRequest(method, "https://"+authority+path, strings.NewReader("offer"))
		r.Header.Set("Authorization", "test-only")
		r.Header.Set("Cookie", "x=test")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != code || (code == 200 && w.Body.String() != body) {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body.String())
		}
	}
	request("GET", host, "/v1/join?version=1.26.71&platform=7", 200, "{\"protocol\":2259}")
	request("POST", host+":19132", "/v1/join/123", 200, "answer")
	request("GET", host, "/api/get_servers", 404, "")
	request("GET", host+":19133", "/v1/join", 404, "")
	request("GET", "unknown.mc.example.org", "/v1/join", 404, "")
	request("POST", host, "/v1/join/../api", 404, "")
	s.Enabled = false
	m.state.Servers[host] = s
	request("GET", host, "/v1/join", 404, "")
	s.Enabled = true
	s.Edition = "java"
	s.ListenPort = 0
	m.state.Servers[host] = s
	request("GET", host, "/v1/join", 404, "")
	if calls != 3 {
		t.Fatal(calls)
	}
}
