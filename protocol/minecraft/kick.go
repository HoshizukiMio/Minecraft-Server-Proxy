package minecraft

import (
	"fmt"
	"time"

	"github.com/HoshizukiMio/Minecraft-Server-Proxy/v3/common/mcprotocol"
	"github.com/HoshizukiMio/Minecraft-Server-Proxy/v3/config"
)

func generateKickMessage(s *config.Outbound, name string) mcprotocol.Message {
	return mcprotocol.Message{
		Color: mcprotocol.White,
		Extra: []mcprotocol.Message{
			{Bold: true, Color: mcprotocol.Red, Text: "Minecraft-Server-"},
			{Bold: true, Text: "Proxy"},
			{Text: " - "},
			{Bold: true, Color: mcprotocol.Gold, Text: "Connection Rejected\n"},

			{Text: "Your connection request is refused by Minecraft-Server-Proxy.\n"},
			{Text: "Reason: "},
			{Color: mcprotocol.LightPurple, Text: "You don't have permission to access this service.\n"},
			{Text: "Please contact the Administrators for help.\n\n"},

			{
				Color: mcprotocol.Gray,
				Text: fmt.Sprintf("Timestamp: %d | Player Name: %s | Outbound: %s\n",
					time.Now().UnixMilli(), name, s.Name),
			},
			{Text: "GitHub: "},
			{
				Color: mcprotocol.Aqua, UnderLined: true,
				Text: "https://github.com/HoshizukiMio/Minecraft-Server-Proxy",
				// ClickEvent: chat.OpenURL("https://github.com/HoshizukiMio/Minecraft-Server-Proxy"),
			},
		},
	}
}

func generatePlayerNumberLimitExceededMessage(s *config.Outbound, name string) mcprotocol.Message {
	return mcprotocol.Message{
		Color: mcprotocol.White,
		Extra: []mcprotocol.Message{
			{Bold: true, Color: mcprotocol.Red, Text: "Minecraft-Server-"},
			{Bold: true, Text: "Proxy"},
			{Text: " - "},
			{Bold: true, Color: mcprotocol.Gold, Text: "Connection Rejected\n"},

			{Text: "Your connection request is refused by Minecraft-Server-Proxy.\n"},
			{Text: "Reason: "},
			{Color: mcprotocol.LightPurple, Text: "Service online player number limitation exceeded.\n"},
			{Text: "Please contact the Administrators for help.\n\n"},

			{
				Color: mcprotocol.Gray,
				Text: fmt.Sprintf("Timestamp: %d | Player Name: %s | Outbound: %s\n",
					time.Now().UnixMilli(), name, s.Name),
			},
			{Text: "GitHub: "},
			{
				Color: mcprotocol.Aqua, UnderLined: true,
				Text: "https://github.com/HoshizukiMio/Minecraft-Server-Proxy",
				// ClickEvent: chat.OpenURL("https://github.com/HoshizukiMio/Minecraft-Server-Proxy"),
			},
		},
	}
}
