package config

import (
	"encoding/json"
	"fmt"

	"github.com/HoshizukiMio/Minecraft-Server-Proxy/v3/common/network"
)

type Service struct {
	Name          string
	TargetAddress string `json:",omitempty"`
	TargetPort    uint16 `json:",omitempty"`
	Listen        uint16

	EnableProxyProtocol bool                          `json:",omitempty"`
	IPAccess            access                        `json:",omitempty"`
	SocketOptions       *network.InboundSocketOptions `json:",omitempty"`
}

// Reject inline outbounds instead of silently routing their traffic as plain TCP.
func (s *Service) UnmarshalJSON(data []byte) error {
	type inbound Service
	var v struct {
		inbound
		Minecraft, TLSSniffing json.RawMessage
		Outbound               map[string]json.RawMessage
	}
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	if v.Minecraft != nil || v.TLSSniffing != nil || len(v.Outbound) != 0 {
		return fmt.Errorf("service %q: inline Minecraft, TLSSniffing and Outbound fields are unsupported; configure Router and Outbounds", v.Name)
	}
	*s = Service(v.inbound)
	return nil
}

type access struct {
	Mode      string   // 'accept' or 'deny' or empty
	ListTags  []string `json:",omitempty"`
	LowerCase bool     `json:",omitempty"`
}

type MinecraftService struct {
	ManagedDomain         string `json:",omitempty"`
	EnableHostnameRewrite bool   `json:",omitempty"`
	RewrittenHostname     string `json:",omitempty"`

	OnlineCount onlineCount

	IgnoreFMLSuffix   bool `json:",omitempty"`
	IgnoreSRVRedirect bool `json:",omitempty"`

	HostnameAccess access `json:",omitempty"`
	NameAccess     access `json:",omitempty"`

	PingMode        string
	MotdFavicon     string
	MotdDescription string
}

type onlineCount struct {
	Max            int32
	Online         int32
	EnableMaxLimit bool
	Sample         any `json:",omitempty"`
}

type proxyOptions struct {
	Type    string `json:",omitempty"`
	Network string `json:",omitempty"`
	Address string `json:",omitempty"`
}
