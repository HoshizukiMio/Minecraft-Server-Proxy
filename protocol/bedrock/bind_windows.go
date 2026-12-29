package bedrock

import "syscall"

// Winsock otherwise permits a wildcard UDP bind to overlap a listener
// bound to a specific interface, leaving part of the traffic misrouted.
func init() {
	listenConfig.Control = func(_, _ string, raw syscall.RawConn) error {
		const exclusiveAddrUse = ^syscall.SO_REUSEADDR
		var sockErr error
		if err := raw.Control(func(fd uintptr) {
			sockErr = syscall.SetsockoptInt(syscall.Handle(fd), syscall.SOL_SOCKET, exclusiveAddrUse, 1)
		}); err != nil {
			return err
		}
		return sockErr
	}
}
