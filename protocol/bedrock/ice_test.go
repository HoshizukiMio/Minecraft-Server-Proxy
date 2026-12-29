package bedrock

import (
	"bytes"
	"encoding/hex"
	"net/netip"
	"strings"
	"testing"
)

func TestICEAddressesAndIdentity(t *testing.T) {
	local := netip.MustParseAddrPort("203.0.113.20:30410")
	original := "v=0\r\na=identity:keep-this\r\na=fingerprint:sha-256 unchanged\r\nm=application 9 UDP/DTLS/SCTP webrtc-datachannel\r\nc=IN IP4 0.0.0.0\r\na=ice-ufrag:server\r\na=ice-pwd:12345678901234567890123\r\n"
	raw := original + "a=candidate:one 1 udp 100 10.0.0.1 14000 typ host\r\na=candidate:two 1 udp 45 192.0.2.8 14123 typ host\r\na=candidate:three 1 udp 55 192.0.2.9 19132 typ host\r\na=end-of-candidates\r\n"
	out, info, err := rewriteICE([]byte(raw), local)
	if err != nil || info.peer.String() != "192.0.2.9:19132" || info.ufrag != "server" {
		t.Fatal(err, info.peer)
	}
	got := string(out)
	if !strings.HasPrefix(got, strings.Replace(original, "0.0.0.0", "203.0.113.20", 1)) || strings.Count(got, "a=candidate:") != 1 || !strings.Contains(got, "203.0.113.20 30410 typ host") || strings.Contains(got, "192.0.2.") {
		t.Fatal(got)
	}
	for _, addr := range []string{"127.0.0.1", "10.0.0.5", "169.254.169.254", "::1", "100.64.0.8", "203.0.113.20"} {
		_, v, err := rewriteICE([]byte(original+"a=candidate:one 1 udp 100 "+addr+" 18080 typ host\r\n"), local)
		if err != nil || v.peer.IsValid() {
			t.Fatalf("accepted %s", addr)
		}
	}
}

func TestBindingRequest(t *testing.T) {
	// RFC 5769 section 2.1, sample short-term credential request.
	packet, err := hex.DecodeString("000100582112a442b7e7a701bc34d686fa87dfae802200105354554e207465737420636c69656e74002400046e0001ff80290008932ff9b151263b36000600096576746a3a68367659202020000800149aeaa70cbfd8cb56781ef2b5b2d3f249c1b571a280280004e57a3bcf")
	if err != nil {
		t.Fatal(err)
	}
	const user = "evtj:h6vY"
	const pwd = "VOkJxbRl1RmTxUk/WvJxBt"
	if !binding(packet, user, pwd) || binding(packet, "other", pwd) || binding(packet, user, "other") {
		t.Fatal("credential verification failed")
	}
	for i := 0; i < len(packet); i++ {
		if binding(packet[:i], user, pwd) {
			t.Fatal("accepted truncated request")
		}
	}
	altered := bytes.Clone(packet)
	altered[10] ^= 1
	if binding(altered, user, pwd) {
		t.Fatal("accepted damaged message")
	}
}
