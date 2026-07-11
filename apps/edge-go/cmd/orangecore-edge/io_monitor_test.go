package main

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestDefaultIOMonitorIntervalIsFasterThanMinimumFlowStep(t *testing.T) {
	if defaultIOMonitorInterval >= 250*time.Millisecond {
		t.Fatalf("monitor interval=%s must be shorter than the 250ms minimum flow step", defaultIOMonitorInterval)
	}
}

func TestIOMonitorReconcilesNewGenerationWithoutGUIRequest(t *testing.T) {
	first := syntheticN2161Segment(t, 1, 0)
	second := syntheticN2161Segment(t, 1, 0)
	secondTarget, _ := inspectN2161(second)
	_ = storeCommandWord(second, secondTarget.Outputs[4].ValueOffset, true)
	ops := newFakeSHMOps(81, first)
	adapter := newSysVIOAdapter(ops, ioAdapterConfig{Enabled: true, AllowedAddresses: allOutputAddresses()})
	controller := newIOController(adapter, testControllerConfig(true))
	if err := controller.Initialize(context.Background()); err != nil {
		t.Fatal(err)
	}
	monitor := startIOMonitor(controller, 5*time.Millisecond)
	t.Cleanup(func() {
		stopContext, cancel := context.WithTimeout(context.Background(), time.Second)
		_ = monitor.Stop(stopContext)
		cancel()
		closeContext, cancelClose := context.WithTimeout(context.Background(), time.Second)
		_ = controller.Close(closeContext)
		cancelClose()
	})

	ops.replace(82, second)
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		value, err := loadCommandWord(second, secondTarget.Outputs[4].ValueOffset)
		if err != nil {
			t.Fatal(err)
		}
		if !value {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("monitor did not reconcile the recovered segment to all-off")
}

func TestIOMonitorStopIsIdempotent(t *testing.T) {
	controller := newIOController(newFakeIOAdapter(), testControllerConfig(true))
	monitor := startIOMonitor(controller, time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := monitor.Stop(ctx); err != nil {
		t.Fatal(err)
	}
	if err := monitor.Stop(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestIOMonitorFaultsRunningChaserImmediatelyAfterGenerationRecovery(t *testing.T) {
	first := syntheticN2161Segment(t, 1, 0)
	second := syntheticN2161Segment(t, 1, 0)
	secondTarget, _ := inspectN2161(second)
	_ = storeCommandWord(second, secondTarget.Outputs[6].ValueOffset, true)
	ops := newFakeSHMOps(91, first)
	adapter := newSysVIOAdapter(ops, ioAdapterConfig{Enabled: true, AllowedAddresses: allOutputAddresses()})
	config := testControllerConfig(true)
	config.MinInterval = time.Second
	controller := newIOController(adapter, config)
	if err := controller.Initialize(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := controller.StartChaser(chaserStartRequest{Outputs: []string{"do-01", "do-02"}, IntervalMs: 1000, Cycles: 2}); err != nil {
		t.Fatal(err)
	}
	waitForCurrentOutput(t, controller, time.Second)
	monitor := startIOMonitor(controller, 5*time.Millisecond)
	t.Cleanup(func() {
		stopContext, cancel := context.WithTimeout(context.Background(), time.Second)
		_ = monitor.Stop(stopContext)
		cancel()
		closeContext, cancelClose := context.WithTimeout(context.Background(), time.Second)
		_ = controller.Close(closeContext)
		cancelClose()
	})

	started := time.Now()
	ops.replace(92, second)
	deadline := time.Now().Add(300 * time.Millisecond)
	for time.Now().Before(deadline) {
		controller.mu.Lock()
		state := controller.chaser.State
		controller.mu.Unlock()
		if state == chaserFaulted {
			break
		}
		time.Sleep(time.Millisecond)
	}
	controller.mu.Lock()
	state := controller.chaser.State
	controller.mu.Unlock()
	if state != chaserFaulted {
		t.Fatalf("monitor did not fault chaser before its next 1s step; state=%q", state)
	}
	if elapsed := time.Since(started); elapsed >= time.Second {
		t.Fatalf("monitor waited for next chaser step: %s", elapsed)
	}
	waitForChaserDone(t, controller, time.Second)
	value, err := loadCommandWord(second, secondTarget.Outputs[6].ValueOffset)
	if err != nil || value {
		t.Fatalf("recovered segment was not all-off: value=%v err=%v", value, err)
	}
	if err := controller.AllOff(context.Background()); err != nil {
		t.Fatalf("AllOff recovery: %v", err)
	}
}

func TestIOMonitorFaultsRunningChaserOnSharedMemoryFailure(t *testing.T) {
	tests := []struct {
		name          string
		mutate        func(*fakeSHMOps, []byte)
		wantTransport string
	}{
		{
			name: "peer disconnected",
			mutate: func(ops *fakeSHMOps, _ []byte) {
				ops.dropVendorPeer()
			},
			wantTransport: transportUnavailable,
		},
		{
			name: "segment unavailable",
			mutate: func(ops *fakeSHMOps, _ []byte) {
				ops.failGet(errors.New("segment removed"))
			},
			wantTransport: transportUnavailable,
		},
		{
			name: "ABI changed",
			mutate: func(_ *fakeSHMOps, segment []byte) {
				segment[nodeSize+nodeSubIOOffset+subChannelModeOffset] = doNPN
			},
			wantTransport: transportABIMismatch,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			segment := syntheticN2161Segment(t, 1, 0)
			ops := newFakeSHMOps(101, segment)
			adapter := newSysVIOAdapter(ops, ioAdapterConfig{Enabled: true, AllowedAddresses: allOutputAddresses()})
			config := testControllerConfig(true)
			config.MinInterval = time.Second
			controller := newIOController(adapter, config)
			if err := controller.Initialize(context.Background()); err != nil {
				t.Fatal(err)
			}
			if _, err := controller.StartChaser(chaserStartRequest{Outputs: []string{"do-01", "do-02"}, IntervalMs: 1000, Cycles: 2}); err != nil {
				t.Fatal(err)
			}
			waitForCurrentOutput(t, controller, time.Second)

			monitor := startIOMonitor(controller, 5*time.Millisecond)
			t.Cleanup(func() {
				stopContext, cancel := context.WithTimeout(context.Background(), time.Second)
				_ = monitor.Stop(stopContext)
				cancel()
				closeContext, cancelClose := context.WithTimeout(context.Background(), time.Second)
				_ = controller.Close(closeContext)
				cancelClose()
			})

			// Adapter reads and the synthetic ABI mutation share this lock in tests.
			adapter.mu.Lock()
			tt.mutate(ops, segment)
			adapter.mu.Unlock()
			started := time.Now()

			deadline := time.Now().Add(300 * time.Millisecond)
			for time.Now().Before(deadline) {
				controller.mu.Lock()
				state := controller.chaser.State
				controller.mu.Unlock()
				if state == chaserFaulted {
					break
				}
				time.Sleep(time.Millisecond)
			}
			controller.mu.Lock()
			state := controller.chaser.State
			reason := controller.chaser.Error
			current := controller.chaser.CurrentOutputID
			safetyStop := controller.safetyStop
			controller.mu.Unlock()
			if state != chaserFaulted || reason == "" || current != nil || !safetyStop {
				t.Fatalf("monitor did not latch shared-memory fault: state=%q reason=%q current=%v safetyStop=%v", state, reason, current, safetyStop)
			}
			if elapsed := time.Since(started); elapsed >= time.Second {
				t.Fatalf("monitor waited for the next flow step: %s", elapsed)
			}
			waitForChaserDone(t, controller, time.Second)

			status := controller.Status(context.Background())
			if status.Transport.State != tt.wantTransport || status.Chaser.State != chaserFaulted {
				t.Fatalf("status did not synchronize fault: transport=%+v chaser=%+v", status.Transport, status.Chaser)
			}
			for _, output := range status.Outputs {
				if output.CommandValue != nil || output.Writable {
					t.Fatalf("fault exposed stale output state: %+v", output)
				}
			}
		})
	}
}
