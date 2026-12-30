package discover

import (
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

// Read Steam's Unicode registry values directly. RegGetValueW also expands
// REG_EXPAND_SZ paths and ensures the returned value is NUL terminated.
func steamPath(hive syscall.Handle, key, value string) string {
	fn := syscall.NewLazyDLL("advapi32.dll").NewProc("RegGetValueW")
	if fn.Find() != nil {
		return ""
	}
	subkey, _ := syscall.UTF16PtrFromString(key)
	field, _ := syscall.UTF16PtrFromString(value)
	var buf [32768]uint16
	size := uint32(unsafe.Sizeof(buf))
	const stringTypes = 0x02 | 0x04 // RRF_RT_REG_SZ | RRF_RT_REG_EXPAND_SZ
	rc, _, _ := fn.Call(uintptr(hive), uintptr(unsafe.Pointer(subkey)), uintptr(unsafe.Pointer(field)),
		stringTypes, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)))
	if rc != 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:])
}

func steamRoots() []string {
	roots := []string{
		steamPath(syscall.HKEY_CURRENT_USER, `Software\Valve\Steam`, "SteamPath"),
		steamPath(syscall.HKEY_LOCAL_MACHINE, `Software\WOW6432Node\Valve\Steam`, "InstallPath"),
		steamPath(syscall.HKEY_LOCAL_MACHINE, `Software\Valve\Steam`, "InstallPath"),
	}
	for _, key := range []string{"ProgramFiles(x86)", "ProgramFiles"} {
		if base := os.Getenv(key); base != "" {
			roots = append(roots, filepath.Join(base, "Steam"))
		}
	}
	return append(roots, `C:\Program Files (x86)\Steam`, `C:\Program Files\Steam`)
}

func gogRoots() []string {
	return []string{`C:\GOG Games`, `C:\Program Files (x86)\GOG Galaxy\Games`}
}

// DISPLAY_DEVICEW, wingdi.h. Ask for the primary display adapter only.
// On switchable graphics hardware KJK may choose a different render adapter.
type displayDevice struct {
	Size    uint32
	Name    [32]uint16
	Label   [128]uint16
	Flags   uint32
	ID, Key [128]uint16
}

func primaryGPU() string {
	fn := syscall.NewLazyDLL("user32.dll").NewProc("EnumDisplayDevicesW")
	if fn.Find() != nil {
		return ""
	}
	const primaryDevice = 0x4
	for i := uintptr(0); i < 64; i++ {
		var device displayDevice
		device.Size = uint32(unsafe.Sizeof(device))
		ok, _, _ := fn.Call(0, i, uintptr(unsafe.Pointer(&device)), 0)
		if ok == 0 {
			break
		}
		if device.Flags&primaryDevice != 0 {
			return syscall.UTF16ToString(device.Label[:])
		}
	}
	return ""
}
