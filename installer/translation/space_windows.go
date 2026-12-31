package translation

import (
	"syscall"
	"unsafe"
)

var getDiskFreeSpaceEx = syscall.NewLazyDLL("kernel32.dll").NewProc("GetDiskFreeSpaceExW")

// Use bytes available to this user on the actual destination volume.
// See https://learn.microsoft.com/windows/win32/api/fileapi/nf-fileapi-getdiskfreespaceexw
func availableBytes(folder string) (uint64, bool) {
	p, err := syscall.UTF16PtrFromString(folder)
	if err != nil {
		return 0, false
	}
	var available uint64
	ok, _, _ := getDiskFreeSpaceEx.Call(uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&available)), 0, 0)
	return available, ok != 0
}
