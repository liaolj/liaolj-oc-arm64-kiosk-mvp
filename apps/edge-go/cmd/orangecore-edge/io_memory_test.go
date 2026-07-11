package main

import (
	"encoding/binary"
	"testing"
)

func TestIOLibNABIContract(t *testing.T) {
	if sharedMemorySize != 429792 || nodeCount != 33 || nodeSize != 13024 || subInfoSize != 3220 {
		t.Fatalf("unexpected ABI sizes: shm=%d nodes=%d node=%d sub=%d", sharedMemorySize, nodeCount, nodeSize, subInfoSize)
	}
	if nodeSubIOOffset != 8 || nodeIsStartOffset != 5 || nodeSubNumOffset != 6 || nodeIONameOffset != 12913 || nodeIOStatusOffset != 12910 || nodeSlotIDOffset != 12896 {
		t.Fatalf("unexpected node offsets")
	}
	if subIONumOffset != 1 || subRegLenOffset != 4 || subStartAddrOffset != 8 || subChannelDataOffset != 20 {
		t.Fatalf("unexpected sub offsets")
	}
	if defaultFtokPath != "/usr" || defaultFtokProjectID != 1 || expectedModuleName != "N2161" || expectedSlot != 1 || expectedSubCount != 1 {
		t.Fatalf("unexpected target identity constants")
	}

	segment := syntheticN2161Segment(t, 1, 0)
	target, err := inspectN2161(segment)
	if err != nil {
		t.Fatalf("inspectN2161: %v", err)
	}
	if target.Name != "N2161" || target.Slot != 1 || len(target.Outputs) != 16 {
		t.Fatalf("unexpected target: %+v", target)
	}
	for i, output := range target.Outputs {
		if output.Channel != i+1 || output.Address != 1000+i {
			t.Fatalf("output %d = %+v", i, output)
		}
		want := nodeSize + nodeSubIOOffset + subChannelDataOffset + i*4
		if output.ValueOffset != want {
			t.Fatalf("output %d offset=%d want=%d", i, output.ValueOffset, want)
		}
	}
}

func TestInspectN2161FailsClosed(t *testing.T) {
	tests := []struct {
		name    string
		segment func(*testing.T) []byte
	}{
		{"wrong size", func(t *testing.T) []byte { return make([]byte, sharedMemorySize-1) }},
		{"no module", func(t *testing.T) []byte { return make([]byte, sharedMemorySize) }},
		{"duplicate module", func(t *testing.T) []byte {
			segment := syntheticN2161Segment(t, 1, 0)
			seedN2161(t, segment, 2, 0)
			return segment
		}},
		{"wrong slot", func(t *testing.T) []byte { return syntheticN2161Segment(t, 2, 0) }},
		{"wrong sub count", func(t *testing.T) []byte { return syntheticN2161Segment(t, 1, 1) }},
		{"not registered", func(t *testing.T) []byte {
			segment := syntheticN2161Segment(t, 1, 0)
			segment[nodeSize+nodeIsRegisteredOffset] = 0
			return segment
		}},
		{"not started", func(t *testing.T) []byte {
			segment := syntheticN2161Segment(t, 1, 0)
			segment[nodeSize+nodeIsStartOffset] = 0
			return segment
		}},
		{"wrong mode", func(t *testing.T) []byte {
			segment := syntheticN2161Segment(t, 1, 0)
			segment[nodeSize+nodeSubIOOffset+subChannelModeOffset] = doNPN
			return segment
		}},
		{"wrong range", func(t *testing.T) []byte {
			segment := syntheticN2161Segment(t, 1, 0)
			binary.LittleEndian.PutUint32(segment[nodeSize+nodeSubIOOffset+subStartAddrOffset:], 1001)
			return segment
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := inspectN2161(tt.segment(t)); err == nil {
				t.Fatal("expected ABI mismatch")
			}
		})
	}
}

func TestCommandWordUsesAtomicBooleanValues(t *testing.T) {
	segment := syntheticN2161Segment(t, 1, 0)
	target, err := inspectN2161(segment)
	if err != nil {
		t.Fatal(err)
	}
	output := target.Outputs[7]
	before := append([]byte(nil), segment...)

	if err := storeCommandWord(segment, output.ValueOffset, true); err != nil {
		t.Fatal(err)
	}
	if got, err := loadCommandWord(segment, output.ValueOffset); err != nil || !got {
		t.Fatalf("load=%v err=%v", got, err)
	}
	for i := range segment {
		if i >= output.ValueOffset && i < output.ValueOffset+4 {
			continue
		}
		if segment[i] != before[i] {
			t.Fatalf("byte %d changed outside command word", i)
		}
	}

	if err := storeCommandWord(segment, output.ValueOffset+1, false); err == nil {
		t.Fatal("expected unaligned offset rejection")
	}
}

func syntheticN2161Segment(t *testing.T, slot, sub int) []byte {
	t.Helper()
	segment := make([]byte, sharedMemorySize)
	seedN2161(t, segment, slot, sub)
	return segment
}

func seedN2161(t *testing.T, segment []byte, slot, sub int) {
	t.Helper()
	base := slot * nodeSize
	if slot < 1 || slot >= nodeCount || sub < 0 || sub >= maxSubCount || base+nodeSize > len(segment) {
		t.Fatalf("invalid synthetic module slot=%d sub=%d", slot, sub)
	}
	segment[base+nodeIOTypeOffset] = devDO
	segment[base+nodeIONumOffset] = outputCount
	segment[base+nodeChannelModeOffset] = doPNP
	segment[base+nodeIsRegisteredOffset] = 1
	segment[base+nodeIsStartOffset] = 1
	segment[base+nodeSubNumOffset] = byte(sub + 1)
	segment[base+nodeIOStatusOffset] = statusWork
	binary.LittleEndian.PutUint32(segment[base+nodeSlotIDOffset:], uint32(slot))
	copy(segment[base+nodeIONameOffset:base+nodeIONameOffset+nodeIONameLength], "N2161")

	subBase := base + nodeSubIOOffset + sub*subInfoSize
	segment[subBase+subIOTypeOffset] = devDO
	segment[subBase+subIONumOffset] = outputCount
	segment[subBase+subChannelModeOffset] = doPNP
	segment[subBase+subRegLenOffset] = 1
	binary.LittleEndian.PutUint32(segment[subBase+subStartAddrOffset:], firstOutputAddress)
}
