package upstream

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

// WatchTools refreshes catalogs when a connected stdio upstream changes its
// tools or restarts. Call the returned function before closing the upstreams.
func (r *StartupResult) WatchTools(ctx context.Context, apply func(ActiveUpstream) error, logger *slog.Logger) func() {
	ctx, cancel := context.WithCancel(ctx)
	var workers sync.WaitGroup
	for _, active := range r.ActiveUpstreams {
		child, ok := active.Upstream.(*supervisor)
		if !ok {
			continue
		}
		workers.Go(func() {
			for {
				select {
				case <-ctx.Done():
					return
				case <-child.toolChanges:
					refreshTools(ctx, child, apply, logger)
				}
			}
		})
	}
	return func() {
		cancel()
		workers.Wait()
	}
}

func refreshTools(ctx context.Context, child *supervisor, apply func(ActiveUpstream) error, logger *slog.Logger) {
	failed := false
	for ctx.Err() == nil {
		tools, err := child.ListTools(ctx)
		if err == nil {
			if err := apply(ActiveUpstream{Upstream: child, Tools: tools}); err != nil {
				logger.Warn("reject updated tool catalog", "upstream", child.Name(), "error", err)
			}
			return
		}
		if !failed && ctx.Err() == nil {
			logger.Warn("refresh upstream tools", "upstream", child.Name(), "error", err)
			failed = true
		}
		timer := time.NewTimer(time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}
