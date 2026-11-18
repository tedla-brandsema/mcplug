package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/tedla-brandsema/mcplug/internal/clitools"
	"github.com/tedla-brandsema/mcplug/internal/clitools/definitions"
)

func main() {
	path := flag.String("config", "", "path to the CLI tool definitions file")
	flag.Parse()
	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	if *path == "" {
		logger.Error("-config is required")
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := clitools.Run(ctx, definitions.NewStore(*path), logger); err != nil && !errors.Is(err, context.Canceled) {
		logger.Error("run plug-cli", "error", err)
		os.Exit(1)
	}
}
