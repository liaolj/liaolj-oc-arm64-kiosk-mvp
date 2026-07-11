//go:build !linux

package main

import "fmt"

type unsupportedSHMOps struct{}

func newSystemSHMOps() shmOperations { return unsupportedSHMOps{} }

func (unsupportedSHMOps) Ftok(string, uint8) (int, error) {
	return 0, fmt.Errorf("iolibn SysV ABI is supported only on linux/arm64")
}

func (unsupportedSHMOps) Get(int, int, int) (int, error) {
	return 0, fmt.Errorf("SysV shared memory is unavailable")
}

func (unsupportedSHMOps) Stat(int) (shmSegmentInfo, error) {
	return shmSegmentInfo{}, fmt.Errorf("SysV shared memory is unavailable")
}

func (unsupportedSHMOps) Attach(int, bool) ([]byte, error) {
	return nil, fmt.Errorf("SysV shared memory is unavailable")
}

func (unsupportedSHMOps) Detach([]byte) error { return nil }
