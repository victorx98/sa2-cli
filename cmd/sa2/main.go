package main

import (
	"context"
	"os"
	"os/signal"
	"time"

	"golang.org/x/term"

	"github.com/victorx98/sa2-cli/cmd/sa2/commands"
	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/api"
	"github.com/victorx98/sa2-cli/internal/platform/config"
	"github.com/victorx98/sa2-cli/internal/platform/session"
	"github.com/victorx98/sa2-cli/internal/platform/update"
)

var version = "dev"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	runner := app.App{
		Registry:    commands.Registry(),
		In:          os.Stdin,
		Out:         os.Stdout,
		Err:         os.Stderr,
		Version:     version,
		LoadConfig:  config.Load,
		API:         api.Client{HTTP: api.NewHTTPClient()},
		OpenSession: session.Open,
	}
	code := runner.Run(ctx, os.Args[1:])
	if term.IsTerminal(int(os.Stderr.Fd())) {
		checkCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
		update.Check(checkCtx, version, os.Stderr)
		cancel()
	}
	stop()
	os.Exit(code)
}
