package main

import (
	"bytes"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync/atomic"
	"unsafe"
)

const (
	nodeCount        = 33
	nodeSize         = 13024
	subInfoSize      = 3220
	maxSubCount      = 4
	sharedMemorySize = nodeCount * nodeSize

	nodeIOTypeOffset       = 0
	nodeIONumOffset        = 1
	nodeChannelModeOffset  = 2
	nodeIsRegisteredOffset = 4
	nodeIsStartOffset      = 5
	nodeSubNumOffset       = 6
	nodeSubIOOffset        = 8
	nodeSlotIDOffset       = 12896
	nodeIOStatusOffset     = 12910
	nodeIONameOffset       = 12913
	nodeIONameLength       = 32

	subIOTypeOffset      = 0
	subIONumOffset       = 1
	subChannelModeOffset = 2
	subRegLenOffset      = 4
	subStartAddrOffset   = 8
	subChannelDataOffset = 20

	devDO            = 1
	doPNP            = 1
	doNPN            = 2
	statusInit       = 0
	statusRegistered = 1
	statusWork       = 2

	outputCount          = 16
	firstOutputAddress   = 1000
	expectedModuleName   = "N2161"
	expectedSlot         = 1
	expectedSubCount     = 1
	defaultFtokPath      = "/usr"
	defaultFtokProjectID = 1
)

var errABIMismatch = errors.New("iolibn shared-memory ABI mismatch")

type hardwareOutput struct {
	Channel     int
	Address     int
	ValueOffset int
}

type hardwareTarget struct {
	Name       string
	Slot       int
	Registered bool
	Started    bool
	State      string
	Outputs    []hardwareOutput
}

func inspectN2161(segment []byte) (hardwareTarget, error) {
	return inspectExpectedModule(segment, expectedModuleName)
}

func inspectExpectedModule(segment []byte, expectedModule string) (hardwareTarget, error) {
	if len(segment) != sharedMemorySize {
		return hardwareTarget{}, fmt.Errorf("%w: segment size=%d want=%d", errABIMismatch, len(segment), sharedMemorySize)
	}
	if nodeSubIOOffset%4 != 0 || subStartAddrOffset%4 != 0 || subChannelDataOffset%4 != 0 {
		return hardwareTarget{}, fmt.Errorf("%w: unaligned ABI constants", errABIMismatch)
	}
	if nodeSubIOOffset+maxSubCount*subInfoSize > nodeSize || subChannelDataOffset+outputCount*4 > subInfoSize {
		return hardwareTarget{}, fmt.Errorf("%w: ABI constants exceed structure bounds", errABIMismatch)
	}

	var matches []hardwareTarget
	for slot := 1; slot < nodeCount; slot++ {
		base := slot * nodeSize
		name := cString(segment[base+nodeIONameOffset : base+nodeIONameOffset+nodeIONameLength])
		if name != expectedModule {
			continue
		}

		subCount := int(segment[base+nodeSubNumOffset])
		if slot != expectedSlot {
			return hardwareTarget{}, fmt.Errorf("%w: %s must be in slot %d, found slot %d", errABIMismatch, expectedModule, expectedSlot, slot)
		}
		if segment[base+nodeIOTypeOffset] != devDO || segment[base+nodeIONumOffset] != outputCount || segment[base+nodeChannelModeOffset] != doPNP {
			return hardwareTarget{}, fmt.Errorf("%w: %s node type does not match 16-channel DO_PNP", errABIMismatch, expectedModule)
		}
		if segment[base+nodeIsRegisteredOffset] != 1 || segment[base+nodeIsStartOffset] != 1 || subCount != expectedSubCount {
			return hardwareTarget{}, fmt.Errorf("%w: %s must be registered, started, and expose exactly one sub module", errABIMismatch, expectedModule)
		}
		slotID, err := loadUint32At(segment, base+nodeSlotIDOffset)
		if err != nil || int(int32(slotID)) != slot {
			return hardwareTarget{}, fmt.Errorf("%w: %s slot id is inconsistent", errABIMismatch, expectedModule)
		}

		for sub := 0; sub < subCount; sub++ {
			subBase := base + nodeSubIOOffset + sub*subInfoSize
			if segment[subBase+subIOTypeOffset] != devDO || segment[subBase+subIONumOffset] != outputCount || segment[subBase+subChannelModeOffset] != doPNP || segment[subBase+subRegLenOffset] != 1 {
				continue
			}
			startAddress, err := loadUint32At(segment, subBase+subStartAddrOffset)
			if err != nil || startAddress != firstOutputAddress {
				continue
			}

			outputs := make([]hardwareOutput, outputCount)
			for channel := 0; channel < outputCount; channel++ {
				outputs[channel] = hardwareOutput{
					Channel:     channel + 1,
					Address:     int(startAddress) + channel,
					ValueOffset: subBase + subChannelDataOffset + channel*4,
				}
			}
			matches = append(matches, hardwareTarget{
				Name:       name,
				Slot:       slot,
				Registered: segment[base+nodeIsRegisteredOffset] != 0,
				Started:    true,
				State:      hardwareModuleState(segment[base+nodeIOStatusOffset]),
				Outputs:    outputs,
			})
		}
	}

	if len(matches) != 1 {
		return hardwareTarget{}, fmt.Errorf("%w: found %d matching %s modules, want exactly one", errABIMismatch, len(matches), expectedModule)
	}
	return matches[0], nil
}

func hardwareModuleState(value byte) string {
	switch value {
	case statusInit:
		return "init"
	case statusRegistered:
		return "registered"
	case statusWork:
		return "work"
	default:
		return "unknown"
	}
}

func cString(value []byte) string {
	if end := bytes.IndexByte(value, 0); end >= 0 {
		value = value[:end]
	}
	return strings.TrimSpace(string(value))
}

func loadCommandWord(segment []byte, offset int) (bool, error) {
	value, err := loadUint32At(segment, offset)
	if err != nil {
		return false, err
	}
	if value > 1 {
		return false, fmt.Errorf("%w: DO command value at offset %d is %d", errABIMismatch, offset, value)
	}
	return value == 1, nil
}

func storeCommandWord(segment []byte, offset int, value bool) error {
	word, err := uint32At(segment, offset)
	if err != nil {
		return err
	}
	var raw uint32
	if value {
		raw = 1
	}
	atomic.StoreUint32(word, raw)
	runtime.KeepAlive(segment)
	return nil
}

func loadUint32At(segment []byte, offset int) (uint32, error) {
	word, err := uint32At(segment, offset)
	if err != nil {
		return 0, err
	}
	value := atomic.LoadUint32(word)
	runtime.KeepAlive(segment)
	return value, nil
}

// uint32At is the only unsafe boundary. SysV mappings are page aligned and all
// accepted ABI word offsets are verified to be four-byte aligned.
func uint32At(segment []byte, offset int) (*uint32, error) {
	if offset < 0 || offset%4 != 0 || offset+4 > len(segment) {
		return nil, fmt.Errorf("%w: invalid uint32 offset %d", errABIMismatch, offset)
	}
	return (*uint32)(unsafe.Pointer(&segment[offset])), nil
}
