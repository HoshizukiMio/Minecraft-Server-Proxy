// Package bedrock forwards RakNet datagrams without terminating game encryption.
package bedrock

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	maxDatagram   = 4096 // Larger than a full RakNet MTU, with room for discovery data.
	discoveryIdle = 6 * time.Second
	sessionIdle   = 90 * time.Second
)

var magic = []byte{0, 255, 255, 0, 254, 254, 254, 254, 253, 253, 253, 253, 18, 52, 86, 120}

// A route has one public socket and a separate connected socket for each
// client IP:port. The kernel filters replies by the selected upstream address.
type Relay struct {
	socket    *net.UDPConn
	port      uint16
	mu        sync.Mutex
	route     *Route
	peers     map[netip.AddrPort]*peer
	exchanges map[*Exchange]struct{}
	closed    bool
	wg        sync.WaitGroup
	window    int64
	attempts  int
}

type Counters struct {
	Up, Down atomic.Uint64
	Active   atomic.Int64
}

type Route struct {
	Target string
	Stats  *Counters
}

type peer struct {
	cancel  context.CancelFunc
	remote  net.Conn
	opening bool
	reply1  bool
	active  bool
}

// Bound pending DNS requests, sockets and read buffers across all listeners.
var slots = make(chan struct{}, 1024)

var listenConfig net.ListenConfig

func Bind(port uint16) (*Relay, error) {
	packet, err := listenConfig.ListenPacket(context.Background(), "udp", ":"+strconv.Itoa(int(port)))
	if err != nil {
		return nil, err
	}
	socket := packet.(*net.UDPConn)
	return &Relay{socket: socket, port: uint16(socket.LocalAddr().(*net.UDPAddr).Port), peers: map[netip.AddrPort]*peer{}}, nil
}

// Apply is called only after the new settings have been saved. Keep a stable
// socket when the upstream changes, discarding mappings to the old upstream.
func (r *Relay) Apply(route Route) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || (r.route != nil && *r.route == route) {
		return
	}
	if r.route == nil {
		r.wg.Add(1)
		go r.serve()
	} else {
		r.resetLocked()
	}
	r.route = &route
}

func (r *Relay) resetLocked() {
	for x := range r.exchanges {
		x.socket.Close()
	}
	for addr, p := range r.peers {
		p.cancel()
		if p.remote != nil {
			p.remote.Close()
		}
		delete(r.peers, addr)
	}
}

func (r *Relay) Close() {
	r.mu.Lock()
	r.closed = true
	r.socket.Close()
	r.resetLocked()
	r.mu.Unlock()
	r.wg.Wait()
}

func isPing(b []byte) bool {
	return len(b) == 33 && (b[0] == 1 || b[0] == 2) && bytes.Equal(b[9:25], magic)
}

func isOpen(b []byte) bool {
	return len(b) >= 18 && b[0] == 5 && bytes.Equal(b[1:17], magic)
}

func (r *Relay) serve() {
	defer r.wg.Done()
	var buf [maxDatagram + 1]byte
	for {
		n, addr, err := r.socket.ReadFromUDPAddrPort(buf[:])
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			continue
		}
		if n == 0 || n > maxDatagram {
			continue
		}
		r.handle(addr, buf[:n])
	}
}

func (r *Relay) handle(addr netip.AddrPort, b []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return
	}
	p := r.peers[addr]
	ping, open := isPing(b), isOpen(b)
	if ping || open {
		// Limit offline discovery and unverified handshakes, not game packets.
		if now := time.Now().Unix(); now != r.window {
			r.window = now
			r.attempts = 0
		}
		r.attempts++
		if r.attempts > 100 {
			return
		}
	}
	if p == nil {
		if (!ping && !open) || len(r.peers) >= 512 {
			return
		}
		select {
		case slots <- struct{}{}:
		default:
			return
		}
		ctx, cancel := context.WithCancel(context.Background())
		p = &peer{cancel: cancel}
		r.peers[addr] = p
		r.wg.Add(1)
		go r.forward(ctx, addr, p, *r.route, bytes.Clone(b))
		return
	}
	request2 := p.reply1 && len(b) >= 34 && b[0] == 7 && bytes.Equal(b[1:17], magic)
	if p.remote == nil || (!p.active && !ping && !open && !request2) {
		return
	}
	r.send(p, *r.route, b)
}

func (r *Relay) send(p *peer, route Route, b []byte) {
	if isOpen(b) {
		p.opening = true
	}
	ttl := discoveryIdle
	if p.active {
		ttl = sessionIdle
	}
	p.remote.SetReadDeadline(time.Now().Add(ttl))
	p.remote.SetWriteDeadline(time.Now().Add(250 * time.Millisecond))
	if n, err := p.remote.Write(b); err == nil {
		route.Stats.Up.Add(uint64(n))
	}
}

func (r *Relay) forward(ctx context.Context, addr netip.AddrPort, p *peer, route Route, first []byte) {
	defer r.wg.Done()
	defer func() {
		r.mu.Lock()
		if r.peers[addr] == p {
			delete(r.peers, addr)
		}
		if p.active {
			route.Stats.Active.Add(-1)
		}
		r.mu.Unlock()
		p.cancel()
		<-slots
	}()
	d := net.Dialer{Timeout: 4 * time.Second}
	conn, err := d.DialContext(ctx, "udp", route.Target)
	if err != nil {
		return
	}
	defer conn.Close()
	dst := conn.RemoteAddr().(*net.UDPAddr)
	if dst.IP.IsMulticast() || dst.IP.IsUnspecified() || dst.IP.Equal(net.IPv4bcast) ||
		(dst.Port == int(r.port) && (dst.IP.IsLoopback() || dst.IP.Equal(conn.LocalAddr().(*net.UDPAddr).IP))) {
		return
	}
	r.mu.Lock()
	if r.peers[addr] != p {
		r.mu.Unlock()
		return
	}
	p.remote = conn
	r.send(p, route, first)
	r.mu.Unlock()
	var buf [maxDatagram + 1]byte
	for {
		n, err := conn.Read(buf[:])
		if err != nil {
			return
		}
		if n == 0 || n > maxDatagram {
			continue
		}
		b := rewritePong(buf[:n], r.port)
		r.mu.Lock()
		if r.peers[addr] != p {
			r.mu.Unlock()
			return
		}
		if p.opening && !p.active && len(b) >= 26 && b[0] == 6 && bytes.Equal(b[1:17], magic) {
			p.reply1 = true
		}
		if p.opening && !p.active && len(b) >= 26 && b[0] == 8 && bytes.Equal(b[1:17], magic) {
			p.active = true
			route.Stats.Active.Add(1)
			conn.SetReadDeadline(time.Now().Add(sessionIdle))
		}
		if p.opening || b[0] == 0x1c {
			r.socket.SetWriteDeadline(time.Now().Add(250 * time.Millisecond))
			if sent, err := r.socket.WriteToUDPAddrPort(b, addr); err == nil {
				route.Stats.Down.Add(uint64(sent))
			}
		}
		r.mu.Unlock()
	}
}

// The discovery string may advertise the origin's IPv4 and IPv6 ports.
// Preserve all other fields and the original timestamp and server GUID.
func rewritePong(b []byte, port uint16) []byte {
	if len(b) < 35 || b[0] != 0x1c || !bytes.Equal(b[17:33], magic) || int(binary.BigEndian.Uint16(b[33:])) != len(b)-35 {
		return b
	}
	fields := strings.Split(string(b[35:]), ";")
	if len(fields) < 12 || fields[0] != "MCPE" {
		return b
	}
	advertised := strconv.Itoa(int(port))
	fields[10], fields[11] = advertised, advertised
	out := append(b[:35], strings.Join(fields, ";")...)
	binary.BigEndian.PutUint16(out[33:], uint16(len(out)-35))
	return out
}
