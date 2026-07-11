package main

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"
)

const (
	chaserIdle     = "idle"
	chaserRunning  = "running"
	chaserStopping = "stopping"
	chaserFaulted  = "faulted"
)

type ioControllerConfig struct {
	Enabled          bool
	AllowedAddresses map[int]bool
	ExpectedModule   string
	KeyPath          string
	ProjectID        uint8
	MinInterval      time.Duration
	MaxInterval      time.Duration
	MaxCycles        int
}

type ioTransportStatus struct {
	Kind       string `json:"kind"`
	State      string `json:"state"`
	ObservedAt string `json:"observedAt"`
	Message    string `json:"message,omitempty"`
}

type ioModuleStatus struct {
	Name       string `json:"name"`
	State      string `json:"state"`
	Registered bool   `json:"registered"`
	Started    bool   `json:"started"`
}

type ioOutputStatus struct {
	ID           string `json:"id"`
	Slot         int    `json:"slot"`
	Channel      int    `json:"channel"`
	Address      int    `json:"address"`
	CommandValue *bool  `json:"commandValue"`
	Writable     bool   `json:"writable"`
}

type ioChaserStatus struct {
	State           string  `json:"state"`
	CurrentOutputID *string `json:"currentOutputId"`
	CompletedSteps  int     `json:"completedSteps"`
	TotalSteps      int     `json:"totalSteps"`
	IntervalMs      int     `json:"intervalMs"`
	Cycles          int     `json:"cycles"`
	Error           string  `json:"error,omitempty"`
}

type ioStatusResponse struct {
	Enabled   bool              `json:"enabled"`
	Transport ioTransportStatus `json:"transport"`
	Module    ioModuleStatus    `json:"module"`
	Feedback  string            `json:"feedback"`
	Outputs   []ioOutputStatus  `json:"outputs"`
	Chaser    ioChaserStatus    `json:"chaser"`
}

type chaserStartRequest struct {
	Outputs    []string `json:"outputs"`
	IntervalMs int      `json:"intervalMs"`
	Cycles     int      `json:"cycles"`
}

type ioController struct {
	adapter ioHardwareAdapter
	config  ioControllerConfig

	opMu sync.Mutex
	mu   sync.Mutex

	chaser     ioChaserStatus
	cancel     context.CancelFunc
	done       chan struct{}
	safetyStop bool
	closed     bool
}

func newIOController(adapter ioHardwareAdapter, config ioControllerConfig) *ioController {
	if config.AllowedAddresses == nil {
		config.AllowedAddresses = map[int]bool{}
	}
	if config.MinInterval <= 0 {
		config.MinInterval = 250 * time.Millisecond
	}
	if config.MaxInterval <= 0 {
		config.MaxInterval = 2 * time.Second
	}
	if config.MaxCycles <= 0 {
		config.MaxCycles = 20
	}
	return &ioController{
		adapter: adapter,
		config:  config,
		chaser: ioChaserStatus{
			State: chaserIdle,
		},
	}
}

func (c *ioController) Initialize(ctx context.Context) error {
	if !c.config.Enabled {
		return nil
	}
	c.opMu.Lock()
	defer c.opMu.Unlock()
	if err := c.adapter.AllOff(ctx); err != nil {
		c.latchSafetyFailure(err)
		return err
	}
	return nil
}

func (c *ioController) Status(ctx context.Context) ioStatusResponse {
	snapshot := c.adapter.Snapshot(ctx)
	c.mu.Lock()
	chaser := c.chaser
	active := chaser.State == chaserRunning || chaser.State == chaserStopping || chaser.State == chaserFaulted || c.safetyStop || c.closed
	c.mu.Unlock()

	module := ioModuleStatus{State: "unknown"}
	if snapshot.Target.Name != "" {
		module = ioModuleStatus{
			Name:       snapshot.Target.Name,
			State:      snapshot.Target.State,
			Registered: snapshot.Target.Registered,
			Started:    snapshot.Target.Started,
		}
	}

	byAddress := make(map[int]hardwareOutput, len(snapshot.Target.Outputs))
	for _, output := range snapshot.Target.Outputs {
		byAddress[output.Address] = output
	}
	outputs := make([]ioOutputStatus, outputCount)
	for index := 0; index < outputCount; index++ {
		address := firstOutputAddress + index
		hardware, found := byAddress[address]
		slot := 0
		channel := index + 1
		if found {
			slot = snapshot.Target.Slot
			channel = hardware.Channel
		}
		var commandValue *bool
		if snapshot.TransportState == transportReady {
			if value, available := snapshot.Values[address]; available {
				commandValue = &value
			}
		}
		outputs[index] = ioOutputStatus{
			ID:           outputID(index + 1),
			Slot:         slot,
			Channel:      channel,
			Address:      address,
			CommandValue: commandValue,
			Writable:     c.config.Enabled && c.config.AllowedAddresses[address] && snapshot.TransportState == transportReady && snapshot.Target.State == "work" && !snapshot.WriteBlocked && !active,
		}
	}

	return ioStatusResponse{
		Enabled: c.config.Enabled,
		Transport: ioTransportStatus{
			Kind:       "sysv-shm",
			State:      snapshot.TransportState,
			ObservedAt: time.Now().UTC().Format(time.RFC3339Nano),
			Message:    snapshot.Message,
		},
		Module:   module,
		Feedback: "command_only",
		Outputs:  outputs,
		Chaser:   chaser,
	}
}

func (c *ioController) SetOutput(ctx context.Context, id string, value bool) error {
	if !c.config.Enabled {
		return errIODisabled
	}
	address, err := c.outputAddress(id)
	if err != nil {
		return err
	}
	c.mu.Lock()
	closed := c.closed
	c.mu.Unlock()
	if closed {
		return errIOUnavailable
	}

	c.opMu.Lock()
	defer c.opMu.Unlock()
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return errIOUnavailable
	}
	faulted := c.chaser.State == chaserFaulted
	active := c.chaser.State == chaserRunning || c.chaser.State == chaserStopping || faulted || c.safetyStop
	c.mu.Unlock()
	if active {
		if faulted {
			return fmt.Errorf("%w: chaser is faulted; all-off is required", errChaserRunning)
		}
		return errChaserRunning
	}
	if err := c.adapter.Set(ctx, address, value); err != nil {
		offErr := c.adapter.AllOff(context.Background())
		if offErr != nil {
			combined := errors.Join(err, fmt.Errorf("all-off after write failure: %w", offErr))
			c.latchSafetyFailure(combined)
			return combined
		}
		return err
	}
	return nil
}

func (c *ioController) StartChaser(request chaserStartRequest) (ioChaserStatus, error) {
	if !c.config.Enabled {
		return ioChaserStatus{}, errIODisabled
	}
	addresses, interval, cycles, err := c.normalizeChaserRequest(request)
	if err != nil {
		return ioChaserStatus{}, err
	}
	c.mu.Lock()
	closed := c.closed
	c.mu.Unlock()
	if closed {
		return ioChaserStatus{}, errIOUnavailable
	}

	c.opMu.Lock()
	c.mu.Lock()
	if c.closed {
		status := c.chaser
		c.mu.Unlock()
		c.opMu.Unlock()
		return status, errIOUnavailable
	}
	if c.chaser.State == chaserRunning || c.chaser.State == chaserStopping || c.chaser.State == chaserFaulted || c.safetyStop {
		status := c.chaser
		faulted := c.chaser.State == chaserFaulted
		c.mu.Unlock()
		c.opMu.Unlock()
		if faulted {
			return status, fmt.Errorf("%w: chaser is faulted; all-off is required", errChaserRunning)
		}
		return status, errChaserRunning
	}
	workerContext, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	c.cancel = cancel
	c.done = done
	c.chaser = ioChaserStatus{
		State:      chaserRunning,
		TotalSteps: len(addresses) * cycles,
		IntervalMs: int(interval / time.Millisecond),
		Cycles:     cycles,
	}
	status := c.chaser
	c.mu.Unlock()

	if err := c.adapter.AllOff(context.Background()); err != nil {
		cancel()
		c.mu.Lock()
		c.chaser.State = chaserFaulted
		c.chaser.Error = err.Error()
		c.safetyStop = true
		c.cancel = nil
		c.done = nil
		c.mu.Unlock()
		close(done)
		c.opMu.Unlock()
		return c.currentChaser(), err
	}
	c.opMu.Unlock()

	go c.runChaser(workerContext, done, addresses, interval, cycles)
	return status, nil
}

func (c *ioController) StopChaser(ctx context.Context) error {
	if !c.config.Enabled {
		return errIODisabled
	}
	if err := c.cancelAndWait(ctx, false); err != nil {
		return err
	}
	return c.forceAllOff(ctx)
}

func (c *ioController) AllOff(ctx context.Context) error {
	if !c.config.Enabled {
		return errIODisabled
	}
	if err := c.cancelAndWait(ctx, true); err != nil {
		return err
	}
	return c.forceAllOff(ctx)
}

func (c *ioController) Close(ctx context.Context) error {
	c.mu.Lock()
	c.closed = true
	c.mu.Unlock()
	var offErr error
	if c.config.Enabled {
		offErr = c.AllOff(ctx)
	}
	c.mu.Lock()
	workerActive := c.done != nil
	c.mu.Unlock()
	if workerActive {
		return offErr
	}
	return errors.Join(offErr, c.adapter.Close())
}

func (c *ioController) runChaser(ctx context.Context, done chan struct{}, addresses []int, interval time.Duration, cycles int) {
	var runErr error
	previous := 0
	for cycle := 0; cycle < cycles && runErr == nil; cycle++ {
		for _, address := range addresses {
			if ctx.Err() != nil {
				break
			}
			c.opMu.Lock()
			if previous != 0 {
				runErr = c.adapter.Set(ctx, previous, false)
			}
			if runErr == nil {
				runErr = c.adapter.Set(ctx, address, true)
			}
			c.opMu.Unlock()
			if runErr != nil {
				break
			}
			previous = address
			c.mu.Lock()
			currentOutputID := outputID(address - firstOutputAddress + 1)
			c.chaser.CurrentOutputID = &currentOutputID
			c.mu.Unlock()

			timer := time.NewTimer(interval)
			select {
			case <-ctx.Done():
				if !timer.Stop() {
					<-timer.C
				}
			case <-timer.C:
				c.mu.Lock()
				c.chaser.CompletedSteps++
				c.mu.Unlock()
			}
		}
	}

	c.opMu.Lock()
	offErr := c.adapter.AllOff(context.Background())
	c.opMu.Unlock()
	if runErr != nil && !errors.Is(runErr, context.Canceled) {
		runErr = fmt.Errorf("chaser step failed: %w", runErr)
	} else {
		runErr = nil
	}
	if offErr != nil {
		runErr = errors.Join(runErr, fmt.Errorf("chaser cleanup failed: %w", offErr))
	}

	c.mu.Lock()
	latchedFault := c.chaser.State == chaserFaulted && c.safetyStop
	if latchedFault {
		if runErr != nil {
			c.chaser.Error = errors.Join(errors.New(c.chaser.Error), runErr).Error()
		}
	} else if runErr != nil {
		c.chaser.State = chaserFaulted
		c.chaser.Error = runErr.Error()
		if offErr != nil {
			c.safetyStop = true
		}
	} else {
		c.chaser.State = chaserIdle
		c.chaser.Error = ""
	}
	c.chaser.CurrentOutputID = nil
	c.cancel = nil
	c.done = nil
	c.mu.Unlock()
	close(done)
}

func (c *ioController) cancelAndWait(ctx context.Context, allowFaulted bool) error {
	c.mu.Lock()
	if c.chaser.State == chaserFaulted && !allowFaulted {
		c.mu.Unlock()
		return fmt.Errorf("%w: chaser is faulted; all-off is required", errChaserRunning)
	}
	c.safetyStop = true
	cancel := c.cancel
	done := c.done
	if cancel != nil {
		c.chaser.State = chaserStopping
		cancel()
	}
	c.mu.Unlock()
	if done == nil {
		return nil
	}
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (c *ioController) monitorTick(ctx context.Context) {
	snapshot := c.adapter.Snapshot(ctx)
	reason := ""
	switch {
	case snapshot.TransportState != transportReady:
		reason = fmt.Sprintf("IO monitor detected transport state %s", snapshot.TransportState)
	case snapshot.Target.State != "work":
		reason = fmt.Sprintf("IO monitor detected module state %s", snapshot.Target.State)
	case snapshot.WriteBlocked:
		reason = "IO monitor detected a changed control epoch; all-off is required"
	}
	if reason == "" {
		return
	}

	c.mu.Lock()
	if c.chaser.State == chaserRunning {
		c.chaser.State = chaserFaulted
		c.chaser.Error = reason
		c.chaser.CurrentOutputID = nil
		c.safetyStop = true
		if c.cancel != nil {
			c.cancel()
		}
	}
	c.mu.Unlock()
}

func (c *ioController) forceAllOff(ctx context.Context) error {
	c.opMu.Lock()
	err := c.adapter.AllOff(ctx)
	c.opMu.Unlock()
	c.mu.Lock()
	if err != nil {
		c.chaser.State = chaserFaulted
		c.chaser.Error = err.Error()
	} else {
		c.chaser.State = chaserIdle
		c.chaser.CurrentOutputID = nil
		c.chaser.Error = ""
		c.safetyStop = false
	}
	c.mu.Unlock()
	return err
}

func (c *ioController) normalizeChaserRequest(request chaserStartRequest) ([]int, time.Duration, int, error) {
	interval := time.Duration(request.IntervalMs) * time.Millisecond
	if request.IntervalMs == 0 {
		interval = 500 * time.Millisecond
	}
	if interval < c.config.MinInterval || interval > c.config.MaxInterval {
		return nil, 0, 0, fmt.Errorf("%w: intervalMs must be between %d and %d", errInvalidRequest, c.config.MinInterval/time.Millisecond, c.config.MaxInterval/time.Millisecond)
	}
	cycles := request.Cycles
	if cycles == 0 {
		cycles = 3
	}
	if cycles < 1 || cycles > c.config.MaxCycles {
		return nil, 0, 0, fmt.Errorf("%w: cycles must be between 1 and %d", errInvalidRequest, c.config.MaxCycles)
	}

	ids := request.Outputs
	if len(ids) == 0 {
		for address := range c.config.AllowedAddresses {
			if address >= firstOutputAddress && address < firstOutputAddress+outputCount {
				ids = append(ids, outputID(address-firstOutputAddress+1))
			}
		}
		sort.Strings(ids)
	}
	if len(ids) == 0 {
		return nil, 0, 0, fmt.Errorf("%w: no outputs are allowed", errInvalidRequest)
	}
	seen := make(map[int]bool, len(ids))
	addresses := make([]int, 0, len(ids))
	for _, id := range ids {
		address, err := c.outputAddress(id)
		if err != nil {
			return nil, 0, 0, err
		}
		if seen[address] {
			return nil, 0, 0, fmt.Errorf("%w: duplicate output %s", errInvalidRequest, id)
		}
		seen[address] = true
		addresses = append(addresses, address)
	}
	return addresses, interval, cycles, nil
}

func (c *ioController) outputAddress(id string) (int, error) {
	for index := 1; index <= outputCount; index++ {
		if id == outputID(index) {
			address := firstOutputAddress + index - 1
			if !c.config.AllowedAddresses[address] {
				return 0, fmt.Errorf("%w: output %s is not allowed", errInvalidRequest, id)
			}
			return address, nil
		}
	}
	return 0, fmt.Errorf("%w: unknown output id %q", errInvalidRequest, id)
}

func (c *ioController) latchSafetyFailure(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.chaser.State = chaserFaulted
	c.chaser.Error = err.Error()
	c.safetyStop = true
}

func (c *ioController) currentChaser() ioChaserStatus {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.chaser
}

func outputID(channel int) string { return fmt.Sprintf("do-%02d", channel) }
