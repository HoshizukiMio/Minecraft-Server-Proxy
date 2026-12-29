package bedrock

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/zhangyunhao116/fastrand"
)

// A single data-channel m-line uses a single relay socket for both peers.
// No DTLS termination: the two endpoints keep their own identity assertions,
// fingerprints, ICE credentials and encrypted data channels.
const iceBase = 30200
const icePorts = 512

var iceLimit = make(chan struct{}, 128)

type Exchange struct {
	relay       *Relay
	socket      *net.UDPConn
	advertised  netip.AddrPort
	clientUfrag string
	stats       *Counters
	once        sync.Once
}

func (x *Exchange) Close() {
	x.once.Do(func() {
		x.socket.Close()
		x.relay.mu.Lock()
		delete(x.relay.exchanges, x)
		x.relay.mu.Unlock()
		<-iceLimit
		x.relay.wg.Done()
	})
}

// BeginICE runs before the HTTPS request, so the server can start checking
// the candidate immediately. It never sends to an endpoint supplied by a client.
func (r *Relay) BeginICE(public netip.Addr, target string, offer []byte) (*Exchange, []byte, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || r.route == nil || r.route.Target != target {
		return nil, nil, net.ErrClosed
	}
	select {
	case iceLimit <- struct{}{}:
	default:
		return nil, nil, errors.New("ICE capacity reached")
	}
	var socket *net.UDPConn
	start := int(fastrand.Uint32() % icePorts)
	for i := 0; i < icePorts; i++ {
		c, err := listenConfig.ListenPacket(context.Background(), "udp4", ":"+strconv.Itoa(iceBase+(start+i)%icePorts))
		if err == nil {
			socket = c.(*net.UDPConn)
			break
		}
	}
	if socket == nil {
		<-iceLimit
		return nil, nil, errors.New("no free ICE port")
	}
	advertised := netip.AddrPortFrom(public, socket.LocalAddr().(*net.UDPAddr).AddrPort().Port())
	msg, info, err := rewriteICE(offer, advertised)
	if err != nil {
		socket.Close()
		<-iceLimit
		return nil, nil, err
	}
	x := &Exchange{relay: r, socket: socket, advertised: advertised, clientUfrag: info.ufrag, stats: r.route.Stats}
	if r.exchanges == nil {
		r.exchanges = make(map[*Exchange]struct{})
	}
	r.exchanges[x] = struct{}{}
	r.wg.Add(1)
	return x, msg, nil
}

type iceInfo struct {
	ufrag, pwd string
	peer       netip.AddrPort
	priority   uint64
}

func publicEndpoint(ip netip.Addr) bool {
	return ip.Is4() && ip.IsGlobalUnicast() && !ip.IsPrivate() && !ip.IsLoopback() &&
		!netip.MustParsePrefix("100.64.0.0/10").Contains(ip) && ip.As4()[0] != 0 && ip.As4()[0] < 224
}

// Only the HTTPS answer can supply a relay destination. Ignore private,
// multicast and link-local candidates, and prefer the highest-priority UDP pair.
func rewriteICE(raw []byte, local netip.AddrPort) ([]byte, iceInfo, error) {
	var info iceInfo
	lines := strings.Split(string(raw), "\n")
	var out []string
	media, inserted := 0, false
	insert := func() {
		if !inserted {
			out = append(out, fmt.Sprintf("a=candidate:1 1 UDP 2130706431 %s %d typ host", local.Addr(), local.Port()))
			inserted = true
		}
	}
	for _, line := range lines {
		line = strings.TrimSuffix(line, "\r")
		switch {
		case line == "":
			continue
		case strings.HasPrefix(line, "m="):
			media++
			if !strings.HasPrefix(line, "m=application ") {
				return nil, info, errors.New("unexpected SDP media")
			}
		case strings.HasPrefix(line, "a=ice-ufrag:"):
			info.ufrag = strings.TrimPrefix(line, "a=ice-ufrag:")
		case strings.HasPrefix(line, "a=ice-pwd:"):
			info.pwd = strings.TrimPrefix(line, "a=ice-pwd:")
		case strings.HasPrefix(line, "a=candidate:"):
			f := strings.Fields(line)
			if len(f) >= 8 && f[1] == "1" && strings.EqualFold(f[2], "udp") {
				ip, e1 := netip.ParseAddr(f[4])
				port, e2 := strconv.ParseUint(f[5], 10, 16)
				priority, e3 := strconv.ParseUint(f[3], 10, 32)
				if e1 == nil && e2 == nil && e3 == nil && port >= 1024 && publicEndpoint(ip.Unmap()) && ip.Unmap() != local.Addr() && (!info.peer.IsValid() || priority > info.priority) {
					info.peer = netip.AddrPortFrom(ip.Unmap(), uint16(port))
					info.priority = priority
				}
			}
			insert()
			continue
		case line == "a=end-of-candidates":
			insert()
		case strings.HasPrefix(line, "a=remote-candidates:"):
			continue
		case strings.HasPrefix(line, "c=IN IP"):
			line = "c=IN IP4 " + local.Addr().String()
		}
		out = append(out, line)
	}
	if media != 1 || len(info.ufrag) < 4 || len(info.ufrag) > 256 || len(info.pwd) < 22 || len(info.pwd) > 256 {
		return nil, info, errors.New("invalid data-channel SDP")
	}
	insert()
	return []byte(strings.Join(out, "\r\n") + "\r\n"), info, nil
}

func (x *Exchange) Answer(raw []byte) ([]byte, error) {
	msg, info, err := rewriteICE(raw, x.advertised)
	if err != nil {
		return nil, err
	}
	if !info.peer.IsValid() {
		return nil, errors.New("no public upstream UDP candidate")
	}
	go x.pump(info.peer, info.ufrag+":"+x.clientUfrag, info.pwd)
	return msg, nil
}

// Verify the STUN Binding request with the short-term password from the
// answer before accepting a client mapping (RFC 8489, section 14.5).
func binding(b []byte, username, password string) bool {
	if len(b) < 20 || binary.BigEndian.Uint16(b) != 1 || binary.BigEndian.Uint32(b[4:]) != 0x2112a442 || int(binary.BigEndian.Uint16(b[2:])) != len(b)-20 {
		return false
	}
	matched := false
	for pos := 20; pos+4 <= len(b); {
		typ := binary.BigEndian.Uint16(b[pos:])
		size := int(binary.BigEndian.Uint16(b[pos+2:]))
		if pos+4+size > len(b) {
			return false
		}
		val := b[pos+4 : pos+4+size]
		switch typ {
		case 6:
			matched = bytes.Equal(val, []byte(username))
		case 8:
			if !matched || size != sha1.Size {
				return false
			}
			mac := hmac.New(sha1.New, []byte(password))
			mac.Write(b[:2])
			var length [2]byte
			binary.BigEndian.PutUint16(length[:], uint16(pos+4+size-20))
			mac.Write(length[:])
			mac.Write(b[4:pos])
			return hmac.Equal(val, mac.Sum(nil))
		}
		pos += 4 + ((size + 3) &^ 3)
	}
	return false
}

func (x *Exchange) pump(server netip.AddrPort, username, password string) {
	defer x.Close()
	var client netip.AddrPort
	var buf [maxDatagram + 1]byte
	deadline := time.Now().Add(22 * time.Second)
	for {
		x.socket.SetReadDeadline(deadline)
		n, src, err := x.socket.ReadFromUDPAddrPort(buf[:])
		if err != nil {
			return
		}
		if n == 0 || n > maxDatagram {
			continue
		}
		pkt := buf[:n]
		if src == server {
			if client.IsValid() {
				if sent, err := x.socket.WriteToUDPAddrPort(pkt, client); err == nil {
					x.stats.Down.Add(uint64(sent))
				}
			}
			continue
		}
		if src != client {
			if !binding(pkt, username, password) {
				continue
			}
			if !client.IsValid() {
				x.stats.Active.Add(1)
				defer x.stats.Active.Add(-1)
			}
			client = src
		}
		deadline = time.Now().Add(sessionIdle)
		if sent, err := x.socket.WriteToUDPAddrPort(pkt, server); err == nil {
			x.stats.Up.Add(uint64(sent))
		}
	}
}
