package main

import (
	"context"
	"sync"
	"time"
)

// Keep the transport watchdog faster than the shortest supported flow-light
// step so a lost shared-memory peer cannot advance to another output first.
const defaultIOMonitorInterval = 100 * time.Millisecond

type ioMonitor struct {
	cancel   context.CancelFunc
	done     chan struct{}
	stopOnce sync.Once
}

func startIOMonitor(controller *ioController, interval time.Duration) *ioMonitor {
	if interval <= 0 {
		interval = defaultIOMonitorInterval
	}
	ctx, cancel := context.WithCancel(context.Background())
	monitor := &ioMonitor{cancel: cancel, done: make(chan struct{})}
	go func() {
		defer close(monitor.done)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				controller.monitorTick(ctx)
			}
		}
	}()
	return monitor
}

func (m *ioMonitor) Stop(ctx context.Context) error {
	if m == nil {
		return nil
	}
	m.stopOnce.Do(m.cancel)
	select {
	case <-m.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
