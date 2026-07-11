//go:build linux

package main

import (
	"fmt"
	"runtime"

	"golang.org/x/sys/unix"
)

type systemSHMOps struct{}

func newSystemSHMOps() shmOperations { return systemSHMOps{} }

func (systemSHMOps) Ftok(path string, projectID uint8) (int, error) {
	if runtime.GOARCH != "arm64" {
		return 0, fmt.Errorf("iolibn SysV ABI is supported only on linux/arm64")
	}
	var stat unix.Stat_t
	if err := unix.Stat(path, &stat); err != nil {
		return 0, err
	}
	return ftokKey(uint64(stat.Dev), uint64(stat.Ino), projectID), nil
}

func (systemSHMOps) Get(key, size, flags int) (int, error) {
	return unix.SysvShmGet(key, size, flags)
}

func (systemSHMOps) Stat(id int) (shmSegmentInfo, error) {
	var descriptor unix.SysvShmDesc
	if _, err := unix.SysvShmCtl(id, unix.IPC_STAT, &descriptor); err != nil {
		return shmSegmentInfo{}, err
	}
	return shmSegmentInfo{
		ID:          id,
		Key:         descriptor.Perm.Key,
		Size:        int(descriptor.Segsz),
		CTime:       descriptor.Ctime,
		CreatorPID:  descriptor.Cpid,
		Attachments: descriptor.Nattch,
	}, nil
}

func (systemSHMOps) Attach(id int, readOnly bool) ([]byte, error) {
	flags := 0
	if readOnly {
		flags = unix.SHM_RDONLY
	}
	return unix.SysvShmAttach(id, 0, flags)
}

func (systemSHMOps) Detach(data []byte) error { return unix.SysvShmDetach(data) }

// ftokKey mirrors Linux libc ftok(3): low inode bits, low device byte, and an
// eight-bit project id. Conversion through int32 preserves key_t sign.
func ftokKey(device, inode uint64, projectID uint8) int {
	key := uint32(inode&0xffff) | uint32(device&0xff)<<16 | uint32(projectID)<<24
	return int(int32(key))
}
