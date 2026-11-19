package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/tedla-brandsema/mcplug/lib/cli"
	"github.com/tedla-brandsema/mcplug/lib/cli/definitions"
)

func runCLIWorker(args []string, logger *slog.Logger) int {
	if len(args) != 1 || args[0] == "" {
		logger.Error("CLI worker requires a definitions file")
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := cli.Run(ctx, definitions.NewStore(args[0]), logger); err != nil && !errors.Is(err, context.Canceled) {
		logger.Error("run CLI worker", "error", err)
		return 1
	}
	return 0
}
