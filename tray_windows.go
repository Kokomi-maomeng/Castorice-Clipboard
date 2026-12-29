package main

import (
	"fmt"
	"runtime"
	"sync/atomic"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	trayMessage = 0x8010
	trayStop    = 0x8011
	trayOpen    = 1
	trayExit    = 2
	nimAdd      = 0
	nimDelete   = 2
	nimVersion  = 4
)

var (
	notifyIcon      = windows.NewLazySystemDLL("shell32.dll").NewProc("Shell_NotifyIconW")
	getModuleHandle = kernel32.NewProc("GetModuleHandleW")
	registerClass   = user32.NewProc("RegisterClassW")
	unregisterClass = user32.NewProc("UnregisterClassW")
	registerMessage = user32.NewProc("RegisterWindowMessageW")
	defaultWindow   = user32.NewProc("DefWindowProcW")
	loadIcon        = user32.NewProc("LoadIconW")
	setTimer        = user32.NewProc("SetTimer")
	killTimer       = user32.NewProc("KillTimer")
	createPopupMenu = user32.NewProc("CreatePopupMenu")
	destroyMenu     = user32.NewProc("DestroyMenu")
	appendMenu      = user32.NewProc("AppendMenuW")
	setDefaultMenu  = user32.NewProc("SetMenuDefaultItem")
	trackPopupMenu  = user32.NewProc("TrackPopupMenu")
	setForeground   = user32.NewProc("SetForegroundWindow")
	getCursorPos    = user32.NewProc("GetCursorPos")
	endMenu         = user32.NewProc("EndMenu")
	postQuit        = user32.NewProc("PostQuitMessage")
)

type windowClass struct {
	style              uint32
	procedure          uintptr
	classExtra         int32
	windowExtra        int32
	instance, icon     uintptr
	cursor, background uintptr
	menuName, name     *uint16
}

type notifyIconData struct {
	size      uint32
	window    uintptr
	id        uint32
	flags     uint32
	callback  uint32
	icon      uintptr
	tip       [128]uint16
	state     uint32
	stateMask uint32
	info      [256]uint16
	version   uint32
	title     [64]uint16
	infoFlags uint32
	guid      windows.GUID
	balloon   uintptr
}

type systemTray struct {
	available atomic.Bool
	window    uintptr
	done      chan struct{}
	data      notifyIconData
	taskbar   uintptr
	version4  bool
	onOpen    func()
	onExit    func()
}

func startTray(open, exit func()) (*systemTray, error) {
	tray := &systemTray{done: make(chan struct{}), onOpen: open, onExit: exit}
	ready := make(chan error, 1)
	go tray.run(ready)
	if err := <-ready; err != nil {
		return nil, err
	}
	return tray, nil
}

func (t *systemTray) run(ready chan<- error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(t.done)
	name, _ := windows.UTF16PtrFromString("CastoriceClipboardTray")
	taskbarName, _ := windows.UTF16PtrFromString("TaskbarCreated")
	t.taskbar, _, _ = registerMessage.Call(uintptr(unsafe.Pointer(taskbarName)))
	instance, _, _ := getModuleHandle.Call(0)
	class := windowClass{procedure: windows.NewCallback(t.windowProc), instance: instance, name: name}
	atom, _, err := registerClass.Call(uintptr(unsafe.Pointer(&class)))
	if atom == 0 {
		ready <- fmt.Errorf("无法注册托盘窗口：%w", err)
		return
	}
	defer unregisterClass.Call(atom, instance)

	// The tray window never becomes visible. A top-level HWND receives
	// TaskbarCreated broadcasts when Explorer restores the notification area.
	window, _, err := createWindow.Call(0x80, atom, 0, 0, 0, 0, 0, 0, 0, 0, instance, 0)
	if window == 0 {
		ready <- fmt.Errorf("无法创建托盘窗口：%w", err)
		return
	}
	t.window = window
	defer destroyWindow.Call(window)
	icon, _, _ := loadIcon.Call(instance, 3) // Application icon resource.
	if icon == 0 {
		icon, _, _ = loadIcon.Call(0, 32512) // IDI_APPLICATION
	}
	const nifMessageIconTip = 0x7
	const nifShowTip = 0x80
	t.data = notifyIconData{window: window, id: 1, flags: nifMessageIconTip | nifShowTip, callback: trayMessage, icon: icon}
	t.data.size = uint32(unsafe.Sizeof(t.data))
	tip, _ := windows.UTF16FromString("Castorice-Clipboard")
	copy(t.data.tip[:], tip)
	t.addIcon()
	defer func() {
		t.available.Store(false)
		t.notify(nimDelete)
	}()
	ready <- nil
	for {
		var msg windowMessage
		result, _, _ := getMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(result) <= 0 || (msg.window == window && msg.id == trayStop) {
			return
		}
		dispatchMessage.Call(uintptr(unsafe.Pointer(&msg)))
	}
}

func (t *systemTray) notify(operation uintptr) bool {
	ok, _, _ := notifyIcon.Call(operation, uintptr(unsafe.Pointer(&t.data)))
	return ok != 0
}

func (t *systemTray) addIcon() {
	if !t.notify(nimAdd) {
		t.available.Store(false)
		setTimer.Call(t.window, 1, 2000, 0)
		return
	}
	t.data.version = 4
	t.version4 = t.notify(nimVersion)
	killTimer.Call(t.window, 1)
	t.available.Store(true)
}

func (t *systemTray) windowProc(window, message, wParam, lParam uintptr) uintptr {
	switch {
	case message == trayStop:
		endMenu.Call()
		postQuit.Call(0)
		return 0
	case message == trayMessage:
		event := uint16(lParam)
		switch {
		case event == 0x400 || event == 0x401 || (!t.version4 && event == 0x202):
			go t.onOpen()
		case event == 0x7b || (!t.version4 && event == 0x205):
			x, y := int32(int16(wParam)), int32(int16(wParam>>16))
			if !t.version4 || (x == -1 && y == -1) {
				var point struct{ x, y int32 }
				getCursorPos.Call(uintptr(unsafe.Pointer(&point)))
				x, y = point.x, point.y
			}
			t.showMenu(x, y)
		}
		return 0
	case t.window != 0 && message == t.taskbar && t.taskbar != 0:
		// Removing a previous icon also covers DPI-change broadcasts.
		t.notify(nimDelete)
		t.addIcon()
		return 0
	case message == 0x113 && wParam == 1: // WM_TIMER
		if !t.available.Load() {
			t.addIcon()
		}
		return 0
	}
	value, _, _ := defaultWindow.Call(window, message, wParam, lParam)
	return value
}

func (t *systemTray) showMenu(x, y int32) {
	menu, _, _ := createPopupMenu.Call()
	if menu == 0 {
		return
	}
	defer destroyMenu.Call(menu)
	openLabel, _ := windows.UTF16PtrFromString("打开窗口")
	exitLabel, _ := windows.UTF16PtrFromString("退出应用")
	appendMenu.Call(menu, 0, trayOpen, uintptr(unsafe.Pointer(openLabel)))
	appendMenu.Call(menu, 0x800, 0, 0) // MF_SEPARATOR
	appendMenu.Call(menu, 0, trayExit, uintptr(unsafe.Pointer(exitLabel)))
	setDefaultMenu.Call(menu, trayOpen, 0)
	setForeground.Call(t.window)
	selection, _, _ := trackPopupMenu.Call(menu, 0x102, uintptr(x), uintptr(y), 0, t.window, 0)
	postMessage.Call(t.window, 0, 0, 0)
	switch selection {
	case trayOpen:
		go t.onOpen()
	case trayExit:
		go t.onExit()
	}
}

func (t *systemTray) close() {
	postMessage.Call(t.window, trayStop, 0, 0)
	<-t.done
}
