// Modified to send all incoming connections through the configured router.
package service

import (
	"context"
	"net"
	"net/netip"
	"os"
	"strconv"

	"github.com/HoshizukiMio/Minecraft-Server-Proxy/v3/adapter"
	"github.com/HoshizukiMio/Minecraft-Server-Proxy/v3/common"
	"github.com/HoshizukiMio/Minecraft-Server-Proxy/v3/common/access"
	"github.com/HoshizukiMio/Minecraft-Server-Proxy/v3/common/bufio"
	"github.com/HoshizukiMio/Minecraft-Server-Proxy/v3/common/network"
	"github.com/HoshizukiMio/Minecraft-Server-Proxy/v3/common/proxyprotocol"
	"github.com/HoshizukiMio/Minecraft-Server-Proxy/v3/common/set"
	"github.com/HoshizukiMio/Minecraft-Server-Proxy/v3/config"

	"github.com/phuslu/log"
)

type Service struct {
	tcpListener   *net.TCPListener
	router        adapter.Router
	logger        *log.Logger
	config        *config.Service
	listenAddress string
	ipAccessLists []set.StringSet

	// TODO: udp service
}

var _ adapter.Service = (*Service)(nil)

func NewService(logger *log.Logger, newConfig *config.Service) *Service {
	return &Service{
		listenAddress: ":" + strconv.Itoa(int(newConfig.Listen)),
		logger:        logger,
		config:        newConfig,
	}
}

func (s *Service) listenLoop() {
	for {
		conn, err := s.tcpListener.AcceptTCP()
		var netConn net.Conn = conn
		if err != nil {
			return
		}
		go func() {
			tcpAddress := conn.RemoteAddr().(*net.TCPAddr)
			ipString := tcpAddress.IP.String()
			if s.ipAccessLists != nil &&
				!access.Check(s.ipAccessLists, s.config.IPAccess.Mode, ipString) {
				conn.SetLinger(0)
				conn.Close()
				s.logger.Warn().Str("service", s.config.Name).Str("ip", ipString).Msg("Rejected by access control")
				return
			}
			metadata := &adapter.Metadata{
				ServiceName:         s.config.Name,
				DestinationHostname: s.config.TargetAddress,
				DestinationPort:     s.config.TargetPort,
				SourceAddress:       netip.AddrPortFrom(common.MustOK(netip.AddrFromSlice(tcpAddress.IP)).Unmap(), uint16(tcpAddress.Port)),
			}
			metadata.GenerateID()
			if s.config.EnableProxyProtocol {
				bufConn := bufio.NewCachedConn(conn)
				netConn = bufConn
				changed, err := proxyprotocol.HandleConnection(bufConn, metadata)
				if err != nil {
					bufConn.Close()
					s.logger.Warn().Str("id", metadata.ConnectionID).Str("service", s.config.Name).
						Str("ip", ipString).Err(err).Msg("Error when reading PROXY protocol header")
					return
				}
				if changed {
					ipString = metadata.SourceAddress.Addr().String()
				}
			}
			s.logger.Info().Str("id", metadata.ConnectionID).Str("service", s.config.Name).
				Str("ip", ipString).Msg("New inbound connection")
			s.router.HandleConnection(netConn, metadata)
		}()
	}
}

func (s *Service) Start(ctx context.Context) error {
	var err error
	if s.config.IPAccess.Mode != access.DefaultMode {
		s.ipAccessLists, err = s.router.FindListsByTag(s.config.IPAccess.ListTags)
		if err != nil {
			return common.Cause("load access control lists: ", err)
		}
	}

	listenConfig := &net.ListenConfig{
		Control: network.NewListenerControlFromOptions(s.config.SocketOptions),
	}
	if s.config.SocketOptions != nil {
		network.SetListenerTCPKeepAlive(listenConfig, s.config.SocketOptions.KeepAliveConfig())
		if s.config.SocketOptions.MultiPathTCP {
			network.SetListenerMultiPathTCP(listenConfig, true)
		}
	}
	listener, err := listenConfig.Listen(ctx, "tcp", s.listenAddress)
	if err != nil {
		return common.Cause("start listening: ", err)
	}
	s.tcpListener = listener.(*net.TCPListener)
	s.logger.Info().Str("service", s.config.Name).Msg("Listening on " + s.listenAddress)

	go s.listenLoop()
	return nil
}

func (s *Service) Reload(ctx context.Context, newConfig *config.Service) error {
	if s.tcpListener == nil {
		return os.ErrClosed
	}
	s.Close()
	s.listenAddress = ":" + strconv.Itoa(int(newConfig.Listen))
	s.config = newConfig
	s.ipAccessLists = nil
	return s.Start(ctx)
}

func (s *Service) UpdateRouter(router adapter.Router) {
	s.router = router
}

func (s *Service) Close() error {
	if s.tcpListener == nil {
		return os.ErrClosed
	}
	err := s.tcpListener.Close()
	s.tcpListener = nil
	return err
}
