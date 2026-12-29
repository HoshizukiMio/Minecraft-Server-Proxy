package config

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestServiceRequiresRoutedMinecraft(t *testing.T) {
	for _, key := range []string{"Minecraft", "minecraft", "TLSSniffing", "Outbound"} {
		var root _Root
		err := json.Unmarshal([]byte(`{"Services":[{"Name":"example","Listen":25565,"`+key+`":{"Type":"socks5"}}]}`), &root)
		if err == nil || !strings.Contains(err.Error(), "Router and Outbounds") {
			t.Fatalf("unexpected result for %s: %v", key, err)
		}
	}
	var root _Root
	err := json.Unmarshal([]byte(`{"Services":[{"Name":"entry","Listen":25565,"Outbound":{},"IPAccess":{"Mode":"deny"}}],"Outbounds":[{"Name":"out","Minecraft":{}}]}`), &root)
	if err != nil || root.Services[0].IPAccess.Mode != "deny" || root.Outbounds[0].Minecraft == nil {
		t.Fatalf("routed configuration failed: %v", err)
	}
}
