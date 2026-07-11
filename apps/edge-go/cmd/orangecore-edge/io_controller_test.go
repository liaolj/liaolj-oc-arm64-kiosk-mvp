package main

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"
)

func TestIOControllerStatusUsesCommandOnlyFeedback(t *testing.T) {
	adapter := newFakeIOAdapter()
	controller := newIOController(adapter, testControllerConfig(true))
	status := controller.Status(context.Background())

	if status.Feedback != "command_only" || status.Transport.Kind != "sysv-shm" || status.Transport.State != transportReady {
		t.Fatalf("unexpected status: %+v", status)
	}
	if status.Module.Name != "N2161" || status.Module.State != "work" || len(status.Outputs) != 16 {
		t.Fatalf("unexpected module/outputs: %+v", status)
	}
	if status.Outputs[0].ID != "do-01" || status.Outputs[0].Address != 1000 || !status.Outputs[0].Writable {
		t.Fatalf("unexpected first output: %+v", status.Outputs[0])
	}
}

func TestIOControllerRejectsWritesWhenDisabled(t *testing.T) {
	controller := newIOController(newFakeIOAdapter(), testControllerConfig(false))
	if err := controller.SetOutput(context.Background(), "do-01", true); !errors.Is(err, errIODisabled) {
		t.Fatalf("SetOutput error=%v", err)
	}
	if _, err := controller.StartChaser(chaserStartRequest{}); !errors.Is(err, errIODisabled) {
		t.Fatalf("StartChaser error=%v", err)
	}
}

func TestIOControllerInitializeFailureLatchesSafetyStop(t *testing.T) {
	adapter := newFakeIOAdapter()
	adapter.allOffErr = errIOWriteFailed
	controller := newIOController(adapter, testControllerConfig(true))
	if err := controller.Initialize(context.Background()); !errors.Is(err, errIOWriteFailed) {
		t.Fatalf("Initialize error=%v", err)
	}
	status := controller.Status(context.Background())
	if status.Chaser.State != chaserFaulted || status.Outputs[0].Writable {
		t.Fatalf("unsafe status after initialize failure: %+v", status)
	}
}

func TestIOControllerChaserInitialAllOffFailureLatchesSafetyStop(t *testing.T) {
	adapter := newFakeIOAdapter()
	adapter.allOffErr = errIOWriteFailed
	controller := newIOController(adapter, testControllerConfig(true))
	if _, err := controller.StartChaser(chaserStartRequest{Outputs: []string{"do-01"}, IntervalMs: 5, Cycles: 1}); !errors.Is(err, errIOWriteFailed) {
		t.Fatalf("StartChaser error=%v", err)
	}
	status := controller.Status(context.Background())
	if status.Chaser.State != chaserFaulted || status.Outputs[0].Writable {
		t.Fatalf("unsafe status after chaser start failure: %+v", status)
	}
}

func TestIOControllerRunsFiniteChaserAndTurnsEverythingOff(t *testing.T) {
	adapter := newFakeIOAdapter()
	controller := newIOController(adapter, testControllerConfig(true))
	request := chaserStartRequest{Outputs: []string{"do-01", "do-02", "do-03"}, IntervalMs: 5, Cycles: 1}
	if _, err := controller.StartChaser(request); err != nil {
		t.Fatal(err)
	}
	waitForChaserState(t, controller, chaserIdle, time.Second)

	operations := adapter.operationsCopy()
	want := []string{"all-off", "set:1000:true", "set:1000:false", "set:1001:true", "set:1001:false", "set:1002:true", "all-off"}
	if fmt.Sprint(operations) != fmt.Sprint(want) {
		t.Fatalf("operations=%v want=%v", operations, want)
	}
	status := controller.Status(context.Background())
	if status.Chaser.CompletedSteps != 3 || status.Chaser.TotalSteps != 3 || status.Chaser.State != chaserIdle {
		t.Fatalf("unexpected final chaser status: %+v", status.Chaser)
	}
}

func TestIOControllerRejectsManualWriteAndDuplicateStartDuringChaser(t *testing.T) {
	adapter := newFakeIOAdapter()
	config := testControllerConfig(true)
	config.MinInterval = 20 * time.Millisecond
	controller := newIOController(adapter, config)
	if _, err := controller.StartChaser(chaserStartRequest{Outputs: []string{"do-01", "do-02"}, IntervalMs: 20, Cycles: 2}); err != nil {
		t.Fatal(err)
	}
	if err := controller.SetOutput(context.Background(), "do-03", true); !errors.Is(err, errChaserRunning) {
		t.Fatalf("SetOutput error=%v", err)
	}
	if _, err := controller.StartChaser(chaserStartRequest{}); !errors.Is(err, errChaserRunning) {
		t.Fatalf("second StartChaser error=%v", err)
	}
	if err := controller.StopChaser(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := controller.Status(context.Background()).Chaser.State; got != chaserIdle {
		t.Fatalf("state=%q", got)
	}
}

func TestIOControllerChaserFailureIsFaultedAndAllOff(t *testing.T) {
	adapter := newFakeIOAdapter()
	adapter.failAddress = 1001
	controller := newIOController(adapter, testControllerConfig(true))
	if _, err := controller.StartChaser(chaserStartRequest{Outputs: []string{"do-01", "do-02"}, IntervalMs: 5, Cycles: 1}); err != nil {
		t.Fatal(err)
	}
	waitForChaserState(t, controller, chaserFaulted, time.Second)
	status := controller.Status(context.Background())
	if status.Chaser.Error == "" {
		t.Fatalf("faulted status has no error: %+v", status.Chaser)
	}
	if status.Outputs[0].Writable {
		t.Fatal("faulted chaser left manual writes enabled")
	}
	if err := controller.SetOutput(context.Background(), "do-01", true); !errors.Is(err, errChaserRunning) {
		t.Fatalf("SetOutput while faulted error=%v", err)
	}
	if _, err := controller.StartChaser(chaserStartRequest{}); !errors.Is(err, errChaserRunning) {
		t.Fatalf("StartChaser while faulted error=%v", err)
	}
	if err := controller.StopChaser(context.Background()); !errors.Is(err, errChaserRunning) {
		t.Fatalf("StopChaser while faulted error=%v", err)
	}
	operations := adapter.operationsCopy()
	if operations[len(operations)-1] != "all-off" {
		t.Fatalf("last operation=%q want all-off", operations[len(operations)-1])
	}
	adapter.mu.Lock()
	adapter.failAddress = 0
	adapter.mu.Unlock()
	if err := controller.AllOff(context.Background()); err != nil {
		t.Fatalf("AllOff recovery: %v", err)
	}
	status = controller.Status(context.Background())
	if status.Chaser.State != chaserIdle || !status.Outputs[0].Writable {
		t.Fatalf("all-off did not recover faulted state: %+v", status)
	}
}

func TestIOControllerMonitorFaultsRunningChaserImmediately(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*fakeIOAdapter)
	}{
		{"transport unavailable", func(adapter *fakeIOAdapter) { adapter.transportState = transportUnavailable }},
		{"module not work", func(adapter *fakeIOAdapter) { adapter.moduleState = "registered" }},
		{"control epoch blocked", func(adapter *fakeIOAdapter) { adapter.writeBlocked = true }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			adapter := newFakeIOAdapter()
			config := testControllerConfig(true)
			config.MinInterval = time.Second
			controller := newIOController(adapter, config)
			if _, err := controller.StartChaser(chaserStartRequest{Outputs: []string{"do-01", "do-02"}, IntervalMs: 1000, Cycles: 2}); err != nil {
				t.Fatal(err)
			}
			waitForCurrentOutput(t, controller, time.Second)
			adapter.mu.Lock()
			tt.mutate(adapter)
			adapter.mu.Unlock()

			controller.monitorTick(context.Background())
			waitForChaserDone(t, controller, time.Second)
			status := controller.Status(context.Background())
			if status.Chaser.State != chaserFaulted || status.Chaser.Error == "" || status.Outputs[0].Writable {
				t.Fatalf("monitor did not latch fault: %+v", status)
			}

			adapter.mu.Lock()
			adapter.transportState = ""
			adapter.moduleState = ""
			adapter.writeBlocked = false
			adapter.mu.Unlock()
			if err := controller.AllOff(context.Background()); err != nil {
				t.Fatalf("AllOff recovery: %v", err)
			}
			if status := controller.Status(context.Background()); status.Chaser.State != chaserIdle || !status.Outputs[0].Writable {
				t.Fatalf("fault did not clear after all-off: %+v", status)
			}
		})
	}
}

func TestIOControllerFaultsChaserWhenSharedMemoryControlEpochChanges(t *testing.T) {
	first := syntheticN2161Segment(t, 1, 0)
	second := syntheticN2161Segment(t, 1, 0)
	secondTarget, _ := inspectN2161(second)
	_ = storeCommandWord(second, secondTarget.Outputs[5].ValueOffset, true)
	ops := newFakeSHMOps(71, first)
	adapter := newSysVIOAdapter(ops, ioAdapterConfig{Enabled: true, AllowedAddresses: allOutputAddresses()})
	controller := newIOController(adapter, testControllerConfig(true))
	t.Cleanup(func() { _ = adapter.Close() })
	if _, err := controller.StartChaser(chaserStartRequest{Outputs: []string{"do-01", "do-02"}, IntervalMs: 50, Cycles: 2}); err != nil {
		t.Fatal(err)
	}
	waitForCurrentOutput(t, controller, time.Second)
	ops.replace(72, second)
	if status := controller.Status(context.Background()); status.Transport.State != transportReady {
		t.Fatalf("recovery status=%+v", status.Transport)
	}
	waitForChaserState(t, controller, chaserFaulted, time.Second)
	status := controller.Status(context.Background())
	if status.Chaser.Error == "" {
		t.Fatalf("missing chaser epoch error: %+v", status.Chaser)
	}
	for address, value := range adapter.Snapshot(context.Background()).Values {
		if value {
			t.Fatalf("address %d remained on after epoch change", address)
		}
	}
}

func TestIOControllerAllOffCancelsRunningChaser(t *testing.T) {
	adapter := newFakeIOAdapter()
	config := testControllerConfig(true)
	config.MinInterval = 50 * time.Millisecond
	controller := newIOController(adapter, config)
	if _, err := controller.StartChaser(chaserStartRequest{Outputs: []string{"do-01", "do-02"}, IntervalMs: 50, Cycles: 5}); err != nil {
		t.Fatal(err)
	}
	if err := controller.AllOff(context.Background()); err != nil {
		t.Fatal(err)
	}
	status := controller.Status(context.Background())
	if status.Chaser.State != chaserIdle {
		t.Fatalf("state=%q", status.Chaser.State)
	}
	for address, value := range adapter.valuesCopy() {
		if value {
			t.Fatalf("address %d remained on", address)
		}
	}
}

func TestIOControllerCloseCancelsChaserTurnsOffAndClosesAdapter(t *testing.T) {
	adapter := newFakeIOAdapter()
	config := testControllerConfig(true)
	config.MinInterval = 50 * time.Millisecond
	controller := newIOController(adapter, config)
	if _, err := controller.StartChaser(chaserStartRequest{Outputs: []string{"do-01", "do-02"}, IntervalMs: 50, Cycles: 5}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := controller.Close(ctx); err != nil {
		t.Fatal(err)
	}
	adapter.mu.Lock()
	defer adapter.mu.Unlock()
	if !adapter.closed {
		t.Fatal("adapter was not closed")
	}
	for address, value := range adapter.values {
		if value {
			t.Fatalf("address %d remained on", address)
		}
	}
}

func TestIOControllerAllOffFailureKeepsWritesBlockedUntilRetry(t *testing.T) {
	adapter := newFakeIOAdapter()
	adapter.allOffErr = errIOWriteFailed
	controller := newIOController(adapter, testControllerConfig(true))
	if err := controller.AllOff(context.Background()); !errors.Is(err, errIOWriteFailed) {
		t.Fatalf("AllOff error=%v", err)
	}
	status := controller.Status(context.Background())
	if status.Chaser.State != chaserFaulted || status.Outputs[0].Writable {
		t.Fatalf("unsafe status after all-off failure: %+v", status)
	}
	if err := controller.SetOutput(context.Background(), "do-01", true); !errors.Is(err, errChaserRunning) {
		t.Fatalf("SetOutput error=%v", err)
	}
	adapter.mu.Lock()
	adapter.allOffErr = nil
	adapter.mu.Unlock()
	if err := controller.AllOff(context.Background()); err != nil {
		t.Fatalf("AllOff retry: %v", err)
	}
	if got := controller.Status(context.Background()).Chaser.State; got != chaserIdle {
		t.Fatalf("state after retry=%q", got)
	}
}

func TestIOControllerSetFailureAttemptsAllOffAndLatchesIfCleanupFails(t *testing.T) {
	adapter := newFakeIOAdapter()
	adapter.setErr = errIOWriteFailed
	adapter.allOffErr = errIOWriteFailed
	controller := newIOController(adapter, testControllerConfig(true))
	err := controller.SetOutput(context.Background(), "do-01", true)
	if !errors.Is(err, errIOWriteFailed) {
		t.Fatalf("SetOutput error=%v", err)
	}
	operations := adapter.operationsCopy()
	if fmt.Sprint(operations) != fmt.Sprint([]string{"set:1000:true", "all-off"}) {
		t.Fatalf("operations=%v", operations)
	}
	if controller.Status(context.Background()).Outputs[0].Writable {
		t.Fatal("write remained enabled after failed cleanup")
	}
	if _, err := controller.StartChaser(chaserStartRequest{}); !errors.Is(err, errChaserRunning) {
		t.Fatalf("StartChaser error=%v", err)
	}
	adapter.mu.Lock()
	adapter.allOffErr = nil
	adapter.setErr = nil
	adapter.mu.Unlock()
	if err := controller.AllOff(context.Background()); err != nil {
		t.Fatalf("AllOff retry: %v", err)
	}
}

func TestIOControllerCloseRejectsNewWritesWhileWaitingForInFlightSet(t *testing.T) {
	adapter := newFakeIOAdapter()
	adapter.setStarted = make(chan struct{})
	adapter.releaseSet = make(chan struct{})
	controller := newIOController(adapter, testControllerConfig(true))

	setDone := make(chan error, 1)
	go func() { setDone <- controller.SetOutput(context.Background(), "do-01", true) }()
	<-adapter.setStarted
	closeDone := make(chan error, 1)
	go func() { closeDone <- controller.Close(context.Background()) }()
	waitForControllerClosed(t, controller, time.Second)
	if _, err := controller.StartChaser(chaserStartRequest{}); !errors.Is(err, errIOUnavailable) {
		t.Fatalf("StartChaser during close error=%v", err)
	}
	close(adapter.releaseSet)
	if err := <-setDone; err != nil {
		t.Fatalf("in-flight SetOutput: %v", err)
	}
	if err := <-closeDone; err != nil {
		t.Fatalf("Close: %v", err)
	}
	for address, value := range adapter.valuesCopy() {
		if value {
			t.Fatalf("address %d remained on after close", address)
		}
	}
}

func TestIOControllerCloseDoesNotDetachWhileWorkerIsStillRunning(t *testing.T) {
	adapter := newFakeIOAdapter()
	adapter.setStarted = make(chan struct{})
	adapter.releaseSet = make(chan struct{})
	config := testControllerConfig(true)
	config.MinInterval = 20 * time.Millisecond
	controller := newIOController(adapter, config)
	if _, err := controller.StartChaser(chaserStartRequest{Outputs: []string{"do-01"}, IntervalMs: 20, Cycles: 1}); err != nil {
		t.Fatal(err)
	}
	<-adapter.setStarted
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Millisecond)
	err := controller.Close(ctx)
	cancel()
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Close error=%v", err)
	}
	adapter.mu.Lock()
	closed := adapter.closed
	adapter.mu.Unlock()
	if closed {
		t.Fatal("adapter detached while chaser worker was still running")
	}
	close(adapter.releaseSet)
	waitForChaserState(t, controller, chaserIdle, time.Second)
	if err := adapter.Close(); err != nil {
		t.Fatal(err)
	}
}

func testControllerConfig(enabled bool) ioControllerConfig {
	return ioControllerConfig{
		Enabled:          enabled,
		AllowedAddresses: allOutputAddresses(),
		MinInterval:      5 * time.Millisecond,
		MaxInterval:      2 * time.Second,
		MaxCycles:        20,
	}
}

func waitForChaserState(t *testing.T, controller *ioController, state string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if controller.Status(context.Background()).Chaser.State == state {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("chaser did not reach state %q: %+v", state, controller.Status(context.Background()).Chaser)
}

func waitForControllerClosed(t *testing.T, controller *ioController, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		controller.mu.Lock()
		closed := controller.closed
		controller.mu.Unlock()
		if closed {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("controller did not enter closing state")
}

func waitForCurrentOutput(t *testing.T, controller *ioController, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		controller.mu.Lock()
		current := controller.chaser.CurrentOutputID
		controller.mu.Unlock()
		if current != nil {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("chaser did not activate an output")
}

func waitForChaserDone(t *testing.T, controller *ioController, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		controller.mu.Lock()
		done := controller.done == nil
		controller.mu.Unlock()
		if done {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("chaser worker did not stop")
}

type fakeIOAdapter struct {
	mu              sync.Mutex
	values          map[int]bool
	operations      []string
	failAddress     int
	setErr          error
	allOffErr       error
	transportState  string
	snapshotMessage string
	moduleState     string
	writeBlocked    bool
	setStarted      chan struct{}
	releaseSet      chan struct{}
	setStartOnce    sync.Once
	closed          bool
}

func newFakeIOAdapter() *fakeIOAdapter {
	return &fakeIOAdapter{values: make(map[int]bool)}
}

func (a *fakeIOAdapter) Snapshot(context.Context) adapterSnapshot {
	a.mu.Lock()
	defer a.mu.Unlock()
	moduleState := a.moduleState
	if moduleState == "" {
		moduleState = "work"
	}
	target := hardwareTarget{Name: "N2161", Slot: 1, Registered: true, Started: true, State: moduleState, Outputs: make([]hardwareOutput, outputCount)}
	values := make(map[int]bool, outputCount)
	for i := 0; i < outputCount; i++ {
		address := firstOutputAddress + i
		target.Outputs[i] = hardwareOutput{Channel: i + 1, Address: address}
		values[address] = a.values[address]
	}
	state := a.transportState
	if state == "" {
		state = transportReady
	}
	return adapterSnapshot{TransportState: state, Message: a.snapshotMessage, Target: target, Values: values, WriteBlocked: a.writeBlocked}
}

func (a *fakeIOAdapter) Set(_ context.Context, address int, value bool) error {
	a.mu.Lock()
	a.operations = append(a.operations, fmt.Sprintf("set:%d:%v", address, value))
	setErr := a.setErr
	failAddress := a.failAddress
	setStarted := a.setStarted
	releaseSet := a.releaseSet
	if setStarted != nil {
		a.setStartOnce.Do(func() { close(setStarted) })
	}
	a.mu.Unlock()
	if releaseSet != nil {
		<-releaseSet
	}
	if setErr != nil {
		return setErr
	}
	if address == failAddress {
		return errIOWriteFailed
	}
	a.mu.Lock()
	a.values[address] = value
	a.mu.Unlock()
	return nil
}

func (a *fakeIOAdapter) AllOff(context.Context) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.operations = append(a.operations, "all-off")
	if a.allOffErr != nil {
		return a.allOffErr
	}
	for address := firstOutputAddress; address < firstOutputAddress+outputCount; address++ {
		a.values[address] = false
	}
	return nil
}

func (a *fakeIOAdapter) Close() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.closed = true
	return nil
}

func (a *fakeIOAdapter) operationsCopy() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string(nil), a.operations...)
}

func (a *fakeIOAdapter) valuesCopy() map[int]bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	values := make(map[int]bool, len(a.values))
	for address, value := range a.values {
		values[address] = value
	}
	return values
}
