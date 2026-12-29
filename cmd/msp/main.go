// Modified for the optional management API and shutdown snapshot.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"runtime"
	"syscall"

	"github.com/HoshizukiMio/Minecraft-Server-Proxy/v3"
	"github.com/HoshizukiMio/Minecraft-Server-Proxy/v3/common"
	"github.com/HoshizukiMio/Minecraft-Server-Proxy/v3/common/console"
	"github.com/HoshizukiMio/Minecraft-Server-Proxy/v3/common/console/color"
	"github.com/HoshizukiMio/Minecraft-Server-Proxy/v3/management"
	"github.com/HoshizukiMio/Minecraft-Server-Proxy/v3/version"
)

func main() {
	console.SetTitle(fmt.Sprintf("Minecraft-Server-Proxy %v | Running...", version.Version))
	fmt.Printf(color.Apply(color.FgHiGreen, "Welcome to Minecraft-Server-Proxy %s (%s)!\n"), version.Version, version.CommitHash)
	fmt.Printf(color.Apply(color.FgHiBlack, "Build Information: %s, %s/%s, CGO %s\n"),
		runtime.Version(), runtime.GOOS, runtime.GOARCH, common.CGOHint)
	// go version.CheckUpdate()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ctx, stopManagement, err := management.Start(ctx)
	if err != nil {
		panic(err)
	}
	defer stopManagement()
	instance, err := msp.NewInstance(ctx, msp.Options{
		ConfigFilePath: management.ConfigPath(),
		DisableReload:  false,
	})
	if err != nil {
		panic(err)
	}

	err = instance.Start()
	if err != nil {
		panic(err)
	}

	signalChan := make(chan os.Signal, 1)
	signal.Notify(signalChan, syscall.SIGHUP, os.Interrupt, syscall.SIGTERM)
	for {
		select {
		case s := <-signalChan:
			switch s {
			case syscall.SIGHUP:
				instance.Reload()
			case os.Interrupt, syscall.SIGTERM:
				cancel()
				return
			}
		}
	}
}
