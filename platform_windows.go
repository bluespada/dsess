package dsess

import (
	"os"
	"syscall"
	"unsafe"
)

const (
	lockfileExclusiveLock   = 0x00000002
	lockfileFailImmediately = 0x00000001
)

var lockFileExProc = syscall.NewLazyDLL("kernel32.dll").NewProc("LockFileEx")

func lockFileExclusive(file *os.File) error {
	var overlapped syscall.Overlapped
	result, _, callErr := lockFileExProc.Call(
		file.Fd(),
		uintptr(lockfileExclusiveLock|lockfileFailImmediately),
		0,
		uintptr(0xffffffff),
		uintptr(0xffffffff),
		uintptr(unsafe.Pointer(&overlapped)),
	)
	if result == 0 {
		return callErr
	}
	return nil
}

func syncDirectoryPath(dir string) error {
	return nil
}
