//go:build !windows

package desktop

import "errors"

var errWindows = errors.New("Интерфейс рабочего стола доступен только в Windows.")

func Folder(hwnd uintptr, title string) string { return "" }
func Zip(hwnd uintptr, title string) string    { return "" }
func Desktop() (string, error)                 { return "", errWindows }
func Link(exe, name string) (string, error)    { return "", errWindows }
