package desktop

import (
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

var (
	fileOpenDialog = syscall.GUID{Data1: 0xdc1c5a9c, Data2: 0xe88a, Data3: 0x4dde, Data4: [8]byte{0xa5, 0xa1, 0x60, 0xf8, 0x2a, 0x20, 0xae, 0xf7}}
	iidOpen        = syscall.GUID{Data1: 0xd57c7288, Data2: 0xd4ad, Data3: 0x4768, Data4: [8]byte{0xbe, 0x02, 0x9d, 0x96, 0x95, 0x32, 0xd9, 0x60}}
)

// Folder shows a modal folder picker on the owning window's UI thread.
func Folder(hwnd uintptr, title string) string { return pick(hwnd, title, true) }

// Zip returns the selected local .zip file. Cancellation leaves the field unchanged.
func Zip(hwnd uintptr, title string) string { return pick(hwnd, title, false) }

func pick(hwnd uintptr, title string, folder bool) string {
	done, err := apartment()
	if err != nil {
		return ""
	}
	defer done()
	dialog, err := create(&fileOpenDialog, &iidOpen)
	if err != nil {
		return ""
	}
	defer dialog.release()

	// IFileDialog slots include IUnknown (0..2) and IModalWindow.Show (3).
	const (
		show            = 3
		setFileTypes    = 4
		setOptions      = 9
		setTitle        = 17
		getResult       = 20
		pickFolders     = 0x20
		forceFilesystem = 0x40
		pathMustExist   = 0x800
		fileMustExist   = 0x1000
		noChangeDir     = 0x8
		noRecent        = 0x02000000
	)
	flags := uintptr(forceFilesystem | pathMustExist | noChangeDir | noRecent)
	if folder {
		flags |= pickFolders
	} else {
		flags |= fileMustExist
		name, _ := syscall.UTF16PtrFromString("Архив ZIP (*.zip)")
		filter, _ := syscall.UTF16PtrFromString("*.zip")
		// COMDLG_FILTERSPEC
		spec := struct{ name, filter *uint16 }{name, filter}
		hr, _, _ := syscall.SyscallN(dialog.vtbl[setFileTypes], uintptr(unsafe.Pointer(dialog)), 1, uintptr(unsafe.Pointer(&spec)))
		if int32(hr) < 0 {
			return ""
		}
	}
	hr, _, _ := syscall.SyscallN(dialog.vtbl[setOptions], uintptr(unsafe.Pointer(dialog)), flags)
	if int32(hr) < 0 || dialog.setText(setTitle, title) != nil {
		return ""
	}
	hr, _, _ = syscall.SyscallN(dialog.vtbl[show], uintptr(unsafe.Pointer(dialog)), hwnd)
	if int32(hr) < 0 { // Includes HRESULT_FROM_WIN32(ERROR_CANCELLED).
		return ""
	}
	var item *object
	hr, _, _ = syscall.SyscallN(dialog.vtbl[getResult], uintptr(unsafe.Pointer(dialog)), uintptr(unsafe.Pointer(&item)))
	if int32(hr) < 0 {
		return ""
	}
	defer item.release()

	const getDisplayName = 5          // IShellItem::GetDisplayName
	const filesystemPath = 0x80058000 // SIGDN_FILESYSPATH
	var raw *uint16
	hr, _, _ = syscall.SyscallN(item.vtbl[getDisplayName], uintptr(unsafe.Pointer(item)), filesystemPath, uintptr(unsafe.Pointer(&raw)))
	if int32(hr) < 0 {
		return ""
	}
	path := readString(raw)
	if !filepath.IsAbs(path) || (!folder && !strings.EqualFold(filepath.Ext(path), ".zip")) {
		return ""
	}
	return path
}
