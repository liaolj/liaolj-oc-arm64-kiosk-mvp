package main

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

const (
	transportReady       = "ready"
	transportUnavailable = "unavailable"
	transportABIMismatch = "abi_mismatch"
)

var (
	errInvalidRequest   = errors.New("invalid request")
	errMethodNotAllowed = errors.New("method not allowed")
	errUnsafeRequest    = errors.New("unsafe request origin")
	errIODisabled       = errors.New("IO control is disabled")
	errIOUnavailable    = errors.New("IO transport is unavailable")
	errChaserRunning    = errors.New("chaser is running")
	errIOWriteFailed    = errors.New("IO write failed")
)

type ioAdapterConfig struct {
	Enabled          bool
	AllowedAddresses map[int]bool
	ExpectedModule   string
	KeyPath          string
	ProjectID        uint8
}

type adapterSnapshot struct {
	TransportState string
	Message        string
	Target         hardwareTarget
	Values         map[int]bool
	WriteBlocked   bool
}

type ioHardwareAdapter interface {
	Snapshot(context.Context) adapterSnapshot
	Set(context.Context, int, bool) error
	AllOff(context.Context) error
	Close() error
}

type shmSegmentInfo struct {
	ID          int
	Key         int32
	Size        int
	CTime       int64
	CreatorPID  int32
	Attachments uint64
}

type shmOperations interface {
	Ftok(string, uint8) (int, error)
	Get(key, size, flags int) (int, error)
	Stat(id int) (shmSegmentInfo, error)
	Attach(id int, readOnly bool) ([]byte, error)
	Detach([]byte) error
}

type shmAttachment struct {
	info     shmSegmentInfo
	data     []byte
	readOnly bool
}

type sysVIOAdapter struct {
	mu                  sync.Mutex
	ops                 shmOperations
	config              ioAdapterConfig
	attachment          *shmAttachment
	closed              bool
	lastState           string
	lastError           string
	lastGeneration      shmSegmentInfo
	hasGeneration       bool
	needsAllOff         bool
	everReady           bool
	epochPending        bool
	controlEpochChanged bool
}

func newSysVIOAdapter(ops shmOperations, config ioAdapterConfig) *sysVIOAdapter {
	if config.KeyPath == "" {
		config.KeyPath = defaultFtokPath
	}
	if config.ProjectID == 0 {
		config.ProjectID = defaultFtokProjectID
	}
	if config.ExpectedModule == "" {
		config.ExpectedModule = expectedModuleName
	}
	if config.AllowedAddresses == nil {
		config.AllowedAddresses = map[int]bool{}
	}
	return &sysVIOAdapter{
		ops:       ops,
		config:    config,
		lastState: transportUnavailable,
	}
}

func (a *sysVIOAdapter) Snapshot(ctx context.Context) adapterSnapshot {
	a.mu.Lock()
	defer a.mu.Unlock()

	target, err := a.ensureAttachedLocked(ctx, a.config.Enabled)
	if err != nil {
		return adapterSnapshot{TransportState: a.lastState, Message: a.lastError, Values: map[int]bool{}}
	}

	values := make(map[int]bool, len(target.Outputs))
	for _, output := range target.Outputs {
		value, err := loadCommandWord(a.attachment.data, output.ValueOffset)
		if err != nil {
			a.recordFailureLocked(err)
			return adapterSnapshot{TransportState: a.lastState, Message: a.lastError, Values: map[int]bool{}}
		}
		values[output.Address] = value
	}
	a.lastState = transportReady
	a.lastError = ""
	return adapterSnapshot{TransportState: transportReady, Target: target, Values: values, WriteBlocked: a.controlEpochChanged}
}

func (a *sysVIOAdapter) Set(ctx context.Context, address int, value bool) error {
	if !a.config.Enabled {
		return errIODisabled
	}
	if !a.config.AllowedAddresses[address] {
		return fmt.Errorf("%w: output address %d is not allowed", errInvalidRequest, address)
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	target, err := a.ensureAttachedLocked(ctx, true)
	if err != nil {
		return err
	}
	if a.controlEpochChanged {
		return fmt.Errorf("%w: shared-memory control epoch changed; all-off is required before the next command", errIOUnavailable)
	}
	if target.State != "work" {
		return fmt.Errorf("%w: %s state is %s", errIOUnavailable, target.Name, target.State)
	}
	output, ok := findHardwareOutput(target, address)
	if !ok {
		return fmt.Errorf("%w: address %d is outside the validated N2161 topology", errInvalidRequest, address)
	}
	if err := storeCommandWord(a.attachment.data, output.ValueOffset, value); err != nil {
		return fmt.Errorf("%w: %v", errIOWriteFailed, err)
	}
	actual, err := loadCommandWord(a.attachment.data, output.ValueOffset)
	if err != nil || actual != value {
		return fmt.Errorf("%w: command-memory verification failed for address %d", errIOWriteFailed, address)
	}
	if err := a.verifyGenerationLocked(); err != nil {
		a.recordFailureLocked(err)
		return err
	}
	return nil
}

func (a *sysVIOAdapter) AllOff(ctx context.Context) error {
	if !a.config.Enabled {
		return errIODisabled
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	target, err := a.ensureAttachedLocked(ctx, true)
	if err != nil {
		return err
	}
	if target.State != "work" {
		return fmt.Errorf("%w: %s state is %s", errIOUnavailable, target.Name, target.State)
	}
	for _, output := range target.Outputs {
		if !a.config.AllowedAddresses[output.Address] {
			continue
		}
		if err := storeCommandWord(a.attachment.data, output.ValueOffset, false); err != nil {
			return fmt.Errorf("%w: all-off failed at address %d: %v", errIOWriteFailed, output.Address, err)
		}
	}
	for _, output := range target.Outputs {
		if !a.config.AllowedAddresses[output.Address] {
			continue
		}
		value, err := loadCommandWord(a.attachment.data, output.ValueOffset)
		if err != nil || value {
			return fmt.Errorf("%w: all-off verification failed at address %d", errIOWriteFailed, output.Address)
		}
	}
	if err := a.verifyGenerationLocked(); err != nil {
		a.recordFailureLocked(err)
		return err
	}
	a.controlEpochChanged = false
	a.epochPending = false
	return nil
}

func (a *sysVIOAdapter) Close() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.closed = true
	return a.detachLocked()
}

func (a *sysVIOAdapter) ensureAttachedLocked(ctx context.Context, wantWrite bool) (hardwareTarget, error) {
	if err := ctx.Err(); err != nil {
		return hardwareTarget{}, err
	}
	if a.closed {
		return hardwareTarget{}, fmt.Errorf("%w: adapter is closed", errIOUnavailable)
	}
	if wantWrite && !a.config.Enabled {
		return hardwareTarget{}, errIODisabled
	}

	info, err := a.resolveSegmentLocked()
	if err != nil {
		a.recordFailureLocked(err)
		return hardwareTarget{}, fmt.Errorf("%w: %w", errIOUnavailable, err)
	}
	if a.attachment == nil || !sameGeneration(a.attachment.info, info) {
		if err := a.detachLocked(); err != nil {
			a.recordFailureLocked(err)
			return hardwareTarget{}, fmt.Errorf("%w: detach stale segment: %v", errIOUnavailable, err)
		}
		if err := a.attachLocked(info, true); err != nil {
			a.recordFailureLocked(err)
			return hardwareTarget{}, wrapUnavailable(err)
		}
	} else if info.Attachments < 2 {
		err := fmt.Errorf("shared-memory peer is not attached")
		a.recordFailureLocked(err)
		return hardwareTarget{}, fmt.Errorf("%w: %v", errIOUnavailable, err)
	}

	target, err := validateStableTarget(a.attachment.data, a.config.ExpectedModule)
	if err != nil {
		a.recordFailureLocked(err)
		return hardwareTarget{}, wrapUnavailable(err)
	}
	if !wantWrite {
		a.lastState = transportReady
		a.lastError = ""
		return target, nil
	}

	if a.attachment.readOnly {
		// Never make an unvalidated mapping writable. Drop the read-only mapping,
		// resolve the current generation again, then validate the writable mapping.
		if err := a.detachLocked(); err != nil {
			a.recordFailureLocked(err)
			return hardwareTarget{}, fmt.Errorf("%w: detach read-only segment: %v", errIOUnavailable, err)
		}
		info, err = a.resolveSegmentLocked()
		if err != nil {
			a.recordFailureLocked(err)
			return hardwareTarget{}, fmt.Errorf("%w: %w", errIOUnavailable, err)
		}
		if err := a.attachLocked(info, false); err != nil {
			a.recordFailureLocked(err)
			return hardwareTarget{}, wrapUnavailable(err)
		}
		target, err = validateStableTarget(a.attachment.data, a.config.ExpectedModule)
		if err != nil {
			a.recordFailureLocked(err)
			return hardwareTarget{}, wrapUnavailable(err)
		}
		if err := a.verifyGenerationLocked(); err != nil {
			a.recordFailureLocked(err)
			return hardwareTarget{}, err
		}
	}
	if a.needsAllOff {
		if target.State != "work" {
			err := fmt.Errorf("%w: %s state is %s during recovery", errIOUnavailable, target.Name, target.State)
			a.recordFailureLocked(err)
			return hardwareTarget{}, err
		}
		if err := a.clearAllowedLocked(target); err != nil {
			a.recordFailureLocked(err)
			return hardwareTarget{}, err
		}
		if err := a.verifyGenerationLocked(); err != nil {
			a.recordFailureLocked(err)
			return hardwareTarget{}, err
		}
		a.needsAllOff = false
		if a.epochPending {
			a.controlEpochChanged = true
			a.epochPending = false
		}
	}
	a.lastState = transportReady
	a.lastError = ""
	a.everReady = true
	return target, nil
}

func (a *sysVIOAdapter) resolveSegmentLocked() (shmSegmentInfo, error) {
	key, err := a.ops.Ftok(a.config.KeyPath, a.config.ProjectID)
	if err != nil {
		return shmSegmentInfo{}, fmt.Errorf("derive shared-memory key: %w", err)
	}
	id, err := a.ops.Get(key, sharedMemorySize, 0)
	if err != nil {
		return shmSegmentInfo{}, fmt.Errorf("find shared-memory segment: %w", err)
	}
	info, err := a.ops.Stat(id)
	if err != nil {
		return shmSegmentInfo{}, fmt.Errorf("stat shared-memory segment: %w", err)
	}
	if info.ID != id || info.Key != int32(key) || info.Size != sharedMemorySize {
		return shmSegmentInfo{}, fmt.Errorf("%w: segment id=%d key=%#x size=%d", errABIMismatch, info.ID, info.Key, info.Size)
	}
	return info, nil
}

func (a *sysVIOAdapter) attachLocked(info shmSegmentInfo, readOnly bool) error {
	data, err := a.ops.Attach(info.ID, readOnly)
	if err != nil {
		return fmt.Errorf("attach shared-memory segment: %w", err)
	}
	if len(data) != sharedMemorySize {
		_ = a.ops.Detach(data)
		return fmt.Errorf("%w: attached size=%d want=%d", errABIMismatch, len(data), sharedMemorySize)
	}
	attachedInfo, err := a.ops.Stat(info.ID)
	if err != nil {
		_ = a.ops.Detach(data)
		return fmt.Errorf("stat attached shared-memory segment: %w", err)
	}
	if !sameGeneration(info, attachedInfo) || attachedInfo.Attachments < 2 {
		_ = a.ops.Detach(data)
		return fmt.Errorf("%w: shared-memory peer is not attached", errIOUnavailable)
	}
	a.attachment = &shmAttachment{info: attachedInfo, data: data, readOnly: readOnly}
	if a.config.Enabled && (!a.hasGeneration || !sameGeneration(a.lastGeneration, attachedInfo)) {
		if a.hasGeneration && a.everReady {
			a.epochPending = true
		}
		a.lastGeneration = attachedInfo
		a.hasGeneration = true
		a.needsAllOff = true
	}
	return nil
}

func (a *sysVIOAdapter) clearAllowedLocked(target hardwareTarget) error {
	for _, output := range target.Outputs {
		if !a.config.AllowedAddresses[output.Address] {
			continue
		}
		if err := storeCommandWord(a.attachment.data, output.ValueOffset, false); err != nil {
			return fmt.Errorf("%w: recovery all-off failed at address %d: %v", errIOWriteFailed, output.Address, err)
		}
	}
	for _, output := range target.Outputs {
		if !a.config.AllowedAddresses[output.Address] {
			continue
		}
		value, err := loadCommandWord(a.attachment.data, output.ValueOffset)
		if err != nil || value {
			return fmt.Errorf("%w: recovery all-off verification failed at address %d", errIOWriteFailed, output.Address)
		}
	}
	return nil
}

func (a *sysVIOAdapter) verifyGenerationLocked() error {
	current, err := a.resolveSegmentLocked()
	if err != nil {
		return fmt.Errorf("%w: shared-memory generation changed: %w", errIOUnavailable, err)
	}
	if a.attachment == nil || !sameGeneration(a.attachment.info, current) {
		return fmt.Errorf("%w: shared-memory generation changed", errIOUnavailable)
	}
	if current.Attachments < 2 {
		return fmt.Errorf("%w: shared-memory peer is not attached", errIOUnavailable)
	}
	return nil
}

func (a *sysVIOAdapter) detachLocked() error {
	if a.attachment == nil {
		return nil
	}
	data := a.attachment.data
	a.attachment = nil
	return a.ops.Detach(data)
}

func (a *sysVIOAdapter) recordFailureLocked(err error) {
	if a.config.Enabled {
		a.needsAllOff = true
		if a.everReady {
			a.epochPending = true
		}
	}
	if errors.Is(err, errABIMismatch) {
		a.lastState = transportABIMismatch
	} else {
		a.lastState = transportUnavailable
	}
	a.lastError = err.Error()
	_ = a.detachLocked()
}

func validateStableTarget(segment []byte, expectedModule string) (hardwareTarget, error) {
	first, err := inspectExpectedModule(segment, expectedModule)
	if err != nil {
		return hardwareTarget{}, err
	}
	second, err := inspectExpectedModule(segment, expectedModule)
	if err != nil {
		return hardwareTarget{}, err
	}
	if !sameHardwareTarget(first, second) {
		return hardwareTarget{}, fmt.Errorf("%w: %s topology changed during validation", errABIMismatch, expectedModule)
	}
	return second, nil
}

func sameHardwareTarget(a, b hardwareTarget) bool {
	if a.Name != b.Name || a.Slot != b.Slot || a.Registered != b.Registered || a.Started != b.Started || a.State != b.State || len(a.Outputs) != len(b.Outputs) {
		return false
	}
	for i := range a.Outputs {
		if a.Outputs[i] != b.Outputs[i] {
			return false
		}
	}
	return true
}

func sameGeneration(a, b shmSegmentInfo) bool {
	return a.ID == b.ID && a.Key == b.Key && a.Size == b.Size && a.CTime == b.CTime && a.CreatorPID == b.CreatorPID
}

func findHardwareOutput(target hardwareTarget, address int) (hardwareOutput, bool) {
	for _, output := range target.Outputs {
		if output.Address == address {
			return output, true
		}
	}
	return hardwareOutput{}, false
}

func wrapUnavailable(err error) error {
	return fmt.Errorf("%w: %w", errIOUnavailable, err)
}
