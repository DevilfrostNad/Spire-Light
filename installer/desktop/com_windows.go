package desktop

import (
	"fmt"
	"runtime"
	"syscall"
	"unsafe"
)

var (
	ole            = syscall.NewLazyDLL("ole32.dll")
	initCOM        = ole.NewProc("CoInitializeEx")
	uninitCOM      = ole.NewProc("CoUninitialize")
	createInstance = ole.NewProc("CoCreateInstance")
	freeString     = ole.NewProc("CoTaskMemFree")
	stringLength   = syscall.NewLazyDLL("kernel32.dll").NewProc("lstrlenW")
)

// All calls are synchronous, on a pinned STA. An already initialized STA
// returns S_FALSE, which still needs a matching CoUninitialize.
func apartment() (func(), error) {
	runtime.LockOSThread()
	hr, _, _ := initCOM.Call(0, 0x2|0x4) // APARTMENTTHREADED | DISABLE_OLE1DDE
	if err := result("CoInitializeEx", hr); err != nil {
		runtime.UnlockOSThread()
		return nil, err
	}
	return func() {
		uninitCOM.Call()
		runtime.UnlockOSThread()
	}, nil
}

func result(op string, hr uintptr) error {
	if int32(hr) < 0 {
		return fmt.Errorf("%s (HRESULT 0x%08X)", op, uint32(hr))
	}
	return nil
}

// IUnknown and the Shell interfaces below expose a pointer to a table of
// functions. The longest table used is IFileOpenDialog, with 29 slots.
type object struct{ vtbl *[29]uintptr }

func (o *object) release() {
	syscall.SyscallN(o.vtbl[2], uintptr(unsafe.Pointer(o)))
}

func create(class, iid *syscall.GUID) (*object, error) {
	var o *object
	hr, _, _ := createInstance.Call(uintptr(unsafe.Pointer(class)), 0, 1, // CLSCTX_INPROC_SERVER
		uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&o)))
	return o, result("CoCreateInstance", hr)
}

func (o *object) setText(method int, text string) error {
	value, err := syscall.UTF16PtrFromString(text)
	if err != nil {
		return err
	}
	hr, _, _ := syscall.SyscallN(o.vtbl[method], uintptr(unsafe.Pointer(o)), uintptr(unsafe.Pointer(value)))
	return result("Windows Shell", hr)
}

func readString(p *uint16) string {
	if p == nil {
		return ""
	}
	defer freeString.Call(uintptr(unsafe.Pointer(p)))
	n, _, _ := stringLength.Call(uintptr(unsafe.Pointer(p)))
	return syscall.UTF16ToString(unsafe.Slice(p, n))
}
