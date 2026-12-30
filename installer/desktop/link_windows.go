package desktop

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

var (
	knownFolder    = syscall.NewLazyDLL("shell32.dll").NewProc("SHGetKnownFolderPath")
	desktopID      = syscall.GUID{Data1: 0xb4bfcc3a, Data2: 0xdb2c, Data3: 0x424c, Data4: [8]byte{0xb0, 0x29, 0x7f, 0xe9, 0x9a, 0x87, 0xc6, 0x41}}
	shellLink      = syscall.GUID{Data1: 0x00021401, Data4: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidShellLinkW  = syscall.GUID{Data1: 0x000214f9, Data4: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidPersistFile = syscall.GUID{Data1: 0x0000010b, Data4: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
)

// Desktop follows per-user folder redirection, including OneDrive.
func Desktop() (string, error) {
	done, err := apartment()
	if err != nil {
		return "", err
	}
	defer done()
	return desktopDirectory()
}

func desktopDirectory() (string, error) {
	var raw *uint16
	hr, _, _ := knownFolder.Call(uintptr(unsafe.Pointer(&desktopID)), 0, 0, uintptr(unsafe.Pointer(&raw)))
	path := readString(raw)
	if err := result("SHGetKnownFolderPath", hr); err != nil {
		return "", err
	}
	if !filepath.IsAbs(path) {
		return "", fmt.Errorf("Не найдена папка рабочего стола.")
	}
	return path, nil
}

// Link creates a per-user shortcut to the installer in play mode.
// Neither the shortcut nor the program is launched here.
func Link(exe, name string) (string, error) {
	done, err := apartment()
	if err != nil {
		return "", err
	}
	defer done()
	dir, err := desktopDirectory()
	if err != nil {
		return "", err
	}
	return saveShortcut(dir, exe, name)
}

func saveShortcut(dir, exe, name string) (string, error) {
	path, err := linkPath(dir, exe, name)
	if err != nil {
		return "", err
	}
	link, err := create(&shellLink, &iidShellLinkW)
	if err != nil {
		return "", err
	}
	defer link.release()
	// IShellLinkW methods. The shell quotes the path independently of arguments.
	const setPath, setWorkingDirectory, setArguments = 20, 9, 11
	if err := link.setText(setPath, exe); err != nil {
		return "", err
	}
	if err := link.setText(setWorkingDirectory, filepath.Dir(exe)); err != nil {
		return "", err
	}
	if err := link.setText(setArguments, "--play"); err != nil {
		return "", err
	}
	var persist *object
	hr, _, _ := syscall.SyscallN(link.vtbl[0], uintptr(unsafe.Pointer(link)),
		uintptr(unsafe.Pointer(&iidPersistFile)), uintptr(unsafe.Pointer(&persist)))
	if err := result("QueryInterface(IPersistFile)", hr); err != nil {
		return "", err
	}
	defer persist.release()

	// IPersistFile::Save can overwrite files. Save inside a fresh folder,
	// then MoveFileW into place. MoveFileW refuses an occupied destination
	// even if another program created it after linkPath's initial check.
	tmp, err := os.MkdirTemp(dir, ".spire-link-")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp)
	src := filepath.Join(tmp, "play.lnk")
	defer os.Remove(src)
	from, err := syscall.UTF16PtrFromString(src)
	if err != nil {
		return "", err
	}
	to, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return "", err
	}
	const save = 6
	hr, _, _ = syscall.SyscallN(persist.vtbl[save], uintptr(unsafe.Pointer(persist)), uintptr(unsafe.Pointer(from)), 1)
	if err := result("IPersistFile.Save", hr); err != nil {
		return "", err
	}
	if err := syscall.MoveFile(from, to); err != nil {
		return "", fmt.Errorf("Не удалось сохранить ярлык. %w", err)
	}
	return path, nil
}
