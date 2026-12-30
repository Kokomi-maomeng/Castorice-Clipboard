package main

import (
	"golang.org/x/sys/windows"
	"path/filepath"
	"strings"
	"unsafe"
)

func dataRoot(executable string) (string, error) { return filepath.Dir(executable), nil }

func openNative(name string) error {
	path, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, nil, path, nil, nil, windows.SW_SHOWNORMAL)
}

func startupFailure(err error) {
	message, _ := windows.UTF16PtrFromString(strings.TrimRight(strings.TrimSpace(err.Error()), "。．."))
	title, _ := windows.UTF16PtrFromString("Castorice-Clipboard")
	user32.NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(message)), uintptr(unsafe.Pointer(title)), 0x10)
}

func sourceForWindow(owner uintptr) string {
	if owner == 0 {
		return ""
	}
	var pid uint32
	if _, err := windows.GetWindowThreadProcessId(windows.HWND(owner), &pid); err != nil || pid == 0 {
		return ""
	}
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(handle)
	buf := make([]uint16, 1024)
	size := uint32(len(buf))
	if windows.QueryFullProcessImageName(handle, 0, &buf[0], &size) != nil {
		return ""
	}
	return filepath.Base(windows.UTF16ToString(buf[:size]))
}
