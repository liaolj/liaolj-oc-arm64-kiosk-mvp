package main

import (
	"context"
	"errors"
	"sync"
	"testing"
)

func TestSysVAdapterDisabledIsReadOnly(t *testing.T) {
	segment := syntheticN2161Segment(t, 1, 0)
	ops := newFakeSHMOps(11, segment)
	adapter := newSysVIOAdapter(ops, ioAdapterConfig{AllowedAddresses: allOutputAddresses()})
	t.Cleanup(func() { _ = adapter.Close() })

	snapshot := adapter.Snapshot(context.Background())
	if snapshot.TransportState != transportReady || snapshot.Target.Name != "N2161" {
		t.Fatalf("unexpected snapshot: %+v", snapshot)
	}
	if len(ops.attachModes) != 1 || !ops.attachModes[0] {
		t.Fatalf("disabled adapter must attach read-only, modes=%v", ops.attachModes)
	}
	if ops.lastKeyPath != defaultFtokPath || ops.lastProjectID != defaultFtokProjectID || ops.lastGetSize != sharedMemorySize {
		t.Fatalf("unexpected SysV lookup: path=%q project=%d size=%d", ops.lastKeyPath, ops.lastProjectID, ops.lastGetSize)
	}
	for _, flags := range ops.getFlags {
		if flags != 0 {
			t.Fatalf("shmget flags=%#x; IPC_CREAT/RMID are forbidden", flags)
		}
	}
	if err := adapter.Set(context.Background(), 1000, true); !errors.Is(err, errIODisabled) {
		t.Fatalf("Set error=%v, want io disabled", err)
	}
}

func TestSysVAdapterValidatesReadOnlyBeforeWritableAttach(t *testing.T) {
	segment := syntheticN2161Segment(t, 1, 0)
	target, _ := inspectN2161(segment)
	for _, output := range target.Outputs {
		_ = storeCommandWord(segment, output.ValueOffset, true)
	}
	ops := newFakeSHMOps(12, segment)
	adapter := newSysVIOAdapter(ops, ioAdapterConfig{Enabled: true, AllowedAddresses: allOutputAddresses()})
	t.Cleanup(func() { _ = adapter.Close() })

	if err := adapter.Set(context.Background(), 1007, true); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if len(ops.attachModes) != 2 || !ops.attachModes[0] || ops.attachModes[1] {
		t.Fatalf("attach modes=%v, want read-only then read-write", ops.attachModes)
	}
	value, err := loadCommandWord(segment, target.Outputs[7].ValueOffset)
	if err != nil || !value {
		t.Fatalf("command value=%v err=%v", value, err)
	}
	for index, output := range target.Outputs {
		if index == 7 {
			continue
		}
		value, _ := loadCommandWord(segment, output.ValueOffset)
		if value {
			t.Fatalf("recovery all-off did not clear address %d", output.Address)
		}
	}
}

func TestSysVAdapterRequiresAttachedVendorPeer(t *testing.T) {
	segment := syntheticN2161Segment(t, 1, 0)
	ops := newFakeSHMOps(14, segment)
	ops.attachments = 0
	adapter := newSysVIOAdapter(ops, ioAdapterConfig{AllowedAddresses: allOutputAddresses()})
	t.Cleanup(func() { _ = adapter.Close() })

	snapshot := adapter.Snapshot(context.Background())
	if snapshot.TransportState != transportUnavailable || snapshot.Message == "" {
		t.Fatalf("unexpected snapshot: %+v", snapshot)
	}
}

func TestEnabledSysVAdapterReportsUnavailableUntilModuleCanBeReconciled(t *testing.T) {
	segment := syntheticN2161Segment(t, 1, 0)
	segment[nodeSize+nodeIOStatusOffset] = statusRegistered
	ops := newFakeSHMOps(141, segment)
	adapter := newSysVIOAdapter(ops, ioAdapterConfig{Enabled: true, AllowedAddresses: allOutputAddresses()})
	t.Cleanup(func() { _ = adapter.Close() })

	snapshot := adapter.Snapshot(context.Background())
	if snapshot.TransportState != transportUnavailable || snapshot.Message == "" || len(snapshot.Values) != 0 {
		t.Fatalf("unexpected recovery snapshot: %+v", snapshot)
	}
}

func TestSysVAdapterDetectsVendorPeerExitAfterAttach(t *testing.T) {
	segment := syntheticN2161Segment(t, 1, 0)
	ops := newFakeSHMOps(15, segment)
	adapter := newSysVIOAdapter(ops, ioAdapterConfig{AllowedAddresses: allOutputAddresses()})
	t.Cleanup(func() { _ = adapter.Close() })
	if got := adapter.Snapshot(context.Background()).TransportState; got != transportReady {
		t.Fatalf("initial state=%q", got)
	}
	ops.dropVendorPeer()
	if got := adapter.Snapshot(context.Background()).TransportState; got != transportUnavailable {
		t.Fatalf("state after peer exit=%q", got)
	}
}

func TestEnabledSysVAdapterReconcilesAllOffWhenSameGenerationPeerReturns(t *testing.T) {
	segment := syntheticN2161Segment(t, 1, 0)
	target, _ := inspectN2161(segment)
	ops := newFakeSHMOps(16, segment)
	adapter := newSysVIOAdapter(ops, ioAdapterConfig{Enabled: true, AllowedAddresses: allOutputAddresses()})
	t.Cleanup(func() { _ = adapter.Close() })

	if got := adapter.Snapshot(context.Background()).TransportState; got != transportReady {
		t.Fatalf("initial state=%q", got)
	}
	_ = storeCommandWord(segment, target.Outputs[3].ValueOffset, true)
	ops.dropVendorPeer()
	if got := adapter.Snapshot(context.Background()).TransportState; got != transportUnavailable {
		t.Fatalf("state after peer exit=%q", got)
	}
	ops.addVendorPeer()
	status := adapter.Snapshot(context.Background())
	if status.TransportState != transportReady || status.Values[1003] || !status.WriteBlocked {
		t.Fatalf("recovery did not reconcile all-off: %+v", status)
	}
	if err := adapter.AllOff(context.Background()); err != nil {
		t.Fatal(err)
	}
	if status := adapter.Snapshot(context.Background()); status.WriteBlocked {
		t.Fatal("verified all-off did not clear the control epoch block")
	}
}

func TestEnabledSysVAdapterReconcilesAllOffBeforeReadyOnNewGeneration(t *testing.T) {
	first := syntheticN2161Segment(t, 1, 0)
	second := syntheticN2161Segment(t, 1, 0)
	target, _ := inspectN2161(second)
	_ = storeCommandWord(second, target.Outputs[5].ValueOffset, true)
	ops := newFakeSHMOps(17, first)
	adapter := newSysVIOAdapter(ops, ioAdapterConfig{Enabled: true, AllowedAddresses: allOutputAddresses()})
	t.Cleanup(func() { _ = adapter.Close() })
	if got := adapter.Snapshot(context.Background()).TransportState; got != transportReady {
		t.Fatalf("initial state=%q", got)
	}

	ops.replace(18, second)
	status := adapter.Snapshot(context.Background())
	if status.TransportState != transportReady || status.Values[1005] {
		t.Fatalf("new generation was exposed before all-off: %+v", status)
	}
}

func TestSysVAdapterABIMismatchNeverAttachesWritable(t *testing.T) {
	segment := syntheticN2161Segment(t, 1, 0)
	segment[nodeSize+nodeSubIOOffset+subChannelModeOffset] = doNPN
	ops := newFakeSHMOps(13, segment)
	adapter := newSysVIOAdapter(ops, ioAdapterConfig{Enabled: true, AllowedAddresses: allOutputAddresses()})
	t.Cleanup(func() { _ = adapter.Close() })

	if err := adapter.Set(context.Background(), 1000, true); !errors.Is(err, errIOUnavailable) {
		t.Fatalf("Set error=%v", err)
	}
	if len(ops.attachModes) != 1 || !ops.attachModes[0] {
		t.Fatalf("ABI mismatch must remain read-only, modes=%v", ops.attachModes)
	}
	if got := adapter.Snapshot(context.Background()).TransportState; got != transportABIMismatch {
		t.Fatalf("transport state=%q", got)
	}
}

func TestSysVAdapterReconnectsWhenGenerationChanges(t *testing.T) {
	first := syntheticN2161Segment(t, 1, 0)
	second := syntheticN2161Segment(t, 1, 0)
	secondTarget, _ := inspectN2161(second)
	_ = storeCommandWord(second, secondTarget.Outputs[0].ValueOffset, true)
	ops := newFakeSHMOps(21, first)
	adapter := newSysVIOAdapter(ops, ioAdapterConfig{AllowedAddresses: allOutputAddresses()})
	t.Cleanup(func() { _ = adapter.Close() })

	if got := adapter.Snapshot(context.Background()).Target.Slot; got != 1 {
		t.Fatalf("first slot=%d", got)
	}
	ops.replace(22, second)
	snapshot := adapter.Snapshot(context.Background())
	if snapshot.Target.Slot != 1 || !snapshot.Values[1000] {
		t.Fatalf("reconnected snapshot=%+v", snapshot)
	}
	if ops.detachCount != 1 {
		t.Fatalf("detach count=%d want=1", ops.detachCount)
	}
}

func TestSysVAdapterAllOffUsesStrictAllowlist(t *testing.T) {
	segment := syntheticN2161Segment(t, 1, 0)
	target, _ := inspectN2161(segment)
	for _, output := range target.Outputs {
		_ = storeCommandWord(segment, output.ValueOffset, true)
	}
	ops := newFakeSHMOps(31, segment)
	adapter := newSysVIOAdapter(ops, ioAdapterConfig{Enabled: true, AllowedAddresses: map[int]bool{1000: true, 1002: true}})
	t.Cleanup(func() { _ = adapter.Close() })

	if err := adapter.AllOff(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, output := range target.Outputs {
		value, _ := loadCommandWord(segment, output.ValueOffset)
		want := output.Address != 1000 && output.Address != 1002
		if value != want {
			t.Fatalf("address %d value=%v want=%v", output.Address, value, want)
		}
	}
}

func TestSysVAdapterSerializesConcurrentWrites(t *testing.T) {
	segment := syntheticN2161Segment(t, 1, 0)
	ops := newFakeSHMOps(41, segment)
	adapter := newSysVIOAdapter(ops, ioAdapterConfig{Enabled: true, AllowedAddresses: allOutputAddresses()})
	t.Cleanup(func() { _ = adapter.Close() })

	var wait sync.WaitGroup
	errorsChannel := make(chan error, 64)
	for index := 0; index < 64; index++ {
		wait.Add(1)
		go func(index int) {
			defer wait.Done()
			errorsChannel <- adapter.Set(context.Background(), firstOutputAddress+index%outputCount, index%2 == 0)
		}(index)
	}
	wait.Wait()
	close(errorsChannel)
	for err := range errorsChannel {
		if err != nil {
			t.Fatal(err)
		}
	}
}

type fakeSHMOps struct {
	mu            sync.Mutex
	id            int
	segment       []byte
	ctime         int64
	getErr        error
	attachModes   []bool
	detachCount   int
	attachments   uint64
	lastKeyPath   string
	lastProjectID uint8
	lastGetSize   int
	getFlags      []int
}

func newFakeSHMOps(id int, segment []byte) *fakeSHMOps {
	return &fakeSHMOps{id: id, segment: segment, ctime: int64(id), attachments: 1}
}

func (f *fakeSHMOps) Ftok(path string, projectID uint8) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lastKeyPath = path
	f.lastProjectID = projectID
	return 0x1234, nil
}

func (f *fakeSHMOps) Get(_ int, size int, flags int) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lastGetSize = size
	f.getFlags = append(f.getFlags, flags)
	if f.getErr != nil {
		return 0, f.getErr
	}
	return f.id, nil
}

func (f *fakeSHMOps) Stat(id int) (shmSegmentInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if id != f.id {
		return shmSegmentInfo{}, errors.New("removed segment")
	}
	return shmSegmentInfo{ID: f.id, Key: 0x1234, Size: len(f.segment), CTime: f.ctime, CreatorPID: 99, Attachments: f.attachments}, nil
}

func (f *fakeSHMOps) Attach(id int, readOnly bool) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if id != f.id {
		return nil, errors.New("removed segment")
	}
	f.attachModes = append(f.attachModes, readOnly)
	f.attachments++
	return f.segment, nil
}

func (f *fakeSHMOps) Detach([]byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.detachCount++
	if f.attachments > 0 {
		f.attachments--
	}
	return nil
}

func (f *fakeSHMOps) replace(id int, segment []byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.id = id
	f.segment = segment
	f.ctime++
}

func (f *fakeSHMOps) dropVendorPeer() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.attachments > 0 {
		f.attachments--
	}
}

func (f *fakeSHMOps) addVendorPeer() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.attachments++
}

func (f *fakeSHMOps) failGet(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.getErr = err
}

func allOutputAddresses() map[int]bool {
	addresses := make(map[int]bool, outputCount)
	for address := firstOutputAddress; address < firstOutputAddress+outputCount; address++ {
		addresses[address] = true
	}
	return addresses
}
