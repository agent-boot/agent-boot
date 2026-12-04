package main

import (
	"context"
	"os"
	"os/signal"

	"github.com/agent-boot/agent-boot/internal/boot"
)

var version = "dev"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	os.Exit(boot.Run(ctx, os.Args[1:], os.Stdout, os.Stderr, version))
}
