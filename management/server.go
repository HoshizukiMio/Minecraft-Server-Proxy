package management

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"time"
)

// Start returns the original context unchanged when management is disabled.
func Start(ctx context.Context) (context.Context, func(), error) {
	password := os.Getenv("MSP_ADMIN_PASSWORD")
	if password == "" {
		return ctx, func() {}, nil
	}
	address := os.Getenv("MSP_ADMIN_LISTEN")
	if address == "" {
		address = "127.0.0.1:8080"
	}
	host, _, err := net.SplitHostPort(address)
	if err != nil || !net.ParseIP(host).IsLoopback() {
		return ctx, nil, errors.New("MSP_ADMIN_LISTEN requires a loopback IP and port")
	}
	path := os.Getenv("MSP_ADMIN_STATE")
	if path == "" {
		path = "Minecraft-Server-Proxy-management.json"
	}
	ln, err := net.Listen("tcp", address)
	if err != nil {
		return ctx, nil, err
	}
	m, err := Open(path)
	if err != nil {
		ln.Close()
		return ctx, nil, err
	}
	handler, err := NewAPI(m, password)
	if err != nil {
		ln.Close()
		return ctx, nil, err
	}
	stopSignaling, err := startSignaling(m, os.Getenv("MSP_BEDROCK_LISTEN"), os.Getenv("MSP_BEDROCK_PUBLIC_IP"))
	if err != nil {
		ln.Close()
		m.Close()
		return ctx, nil, err
	}
	srv := &http.Server{Handler: dashboard(handler), ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 8 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16384}
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("management HTTP: %v", err)
		}
	}()
	log.Printf("Management panel http://%s/", ln.Addr())
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		tick := time.NewTicker(15 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-stop:
				return
			case <-tick.C:
				if err := m.Flush(); err != nil {
					log.Printf("management snapshot: %v", err)
				}
			}
		}
	}()
	return WithManager(ctx, m), func() {
		close(stop)
		stopSignaling()
		srv.Close()
		<-done
		if err := m.Close(); err != nil {
			log.Printf("management close: %v", err)
		}
	}, nil
}
