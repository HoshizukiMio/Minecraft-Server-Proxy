package bedrock

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestDiscovery(t *testing.T) {
	ping := append(append([]byte{1}, make([]byte, 8)...), magic...)
	ping = append(ping, make([]byte, 8)...)
	if !isPing(ping) || isPing(ping[:24]) {
		t.Fatal("invalid ping recognition")
	}
	ping[9]++
	if isPing(ping) {
		t.Fatal("accepted invalid RakNet magic")
	}
	pong := append(append([]byte{0x1c}, make([]byte, 16)...), magic...)
	pong = append(pong, 0, 0)
	pong = append(pong, "MCPE;hello;1;2;3;4;5;world;Survival;1;9;10;extra;"...)
	binary.BigEndian.PutUint16(pong[33:], uint16(len(pong)-35))
	orig := bytes.Clone(pong)
	for n := 0; n < len(pong); n++ {
		if !bytes.Equal(rewritePong(pong[:n], 19132), orig[:n]) {
			t.Fatal("rewrote truncated response")
		}
	}
	got := rewritePong(pong, 19132)
	if !bytes.Equal(got[:33], orig[:33]) || int(binary.BigEndian.Uint16(got[33:])) != len(got)-35 ||
		string(got[35:]) != "MCPE;hello;1;2;3;4;5;world;Survival;1;19132;19132;extra;" {
		t.Fatal("incorrect advertisement")
	}
}
