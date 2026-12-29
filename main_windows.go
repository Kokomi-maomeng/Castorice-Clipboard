package main

import (
	"context"
	"embed"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	winOptions "github.com/wailsapp/wails/v2/pkg/options/windows"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"golang.org/x/sys/windows"
)

//go:embed frontend/index.html frontend/styles.css frontend/app.js
var assets embed.FS

type App struct {
	mu         sync.Mutex
	ready      chan struct{}
	ctx        context.Context
	history    *history
	clipboard  *clipboard
	dir        string
	executable string
	prefs      preferences
	tray       *systemTray
	firstShow  bool
	quitting   bool
	startError error
}

func (a *App) startup(ctx context.Context) {
	defer close(a.ready)
	a.mu.Lock()
	defer a.mu.Unlock()
	a.ctx = ctx
	a.prefs.CloseAction = closeToTray
	a.tray, _ = startTray(a.showWindow, a.exit)
	executable, err := os.Executable()
	if err != nil {
		a.startError = err
		return
	}
	a.executable = executable
	a.prefs = readPreferences(filepath.Join(filepath.Dir(executable), "settings.json"))
	a.dir = filepath.Join(filepath.Dir(executable), "history")
	a.history, err = openHistory(a.dir)
	if err != nil {
		a.startError = err
		return
	}
	report := func(err error) {
		runtime.EventsEmit(ctx, "history:error", err.Error())
	}
	a.clipboard, a.startError = startClipboard(func(item clip) {
		if err := a.history.add(item); err != nil {
			report(err)
		}
		runtime.EventsEmit(ctx, "history:changed")
	}, report)
}

func (a *App) showWindow() {
	<-a.ready
	a.mu.Lock()
	ctx, quitting, firstShow := a.ctx, a.quitting, a.firstShow
	a.firstShow = false
	a.mu.Unlock()
	if !quitting {
		runtime.WindowShow(ctx)
		// Windows can apply the launcher's SW_HIDE to the first ShowWindow
		// call for a window that started hidden.
		if firstShow {
			runtime.WindowShow(ctx)
		}
	}
}

func (a *App) beforeClose(ctx context.Context) bool {
	a.mu.Lock()
	hide := !a.quitting && a.prefs.CloseAction == closeToTray && a.tray != nil && a.tray.available.Load()
	if !hide {
		a.quitting = true
	}
	a.mu.Unlock()
	if hide {
		runtime.WindowHide(ctx)
	}
	return hide
}

func (a *App) exit() {
	<-a.ready
	a.mu.Lock()
	if a.quitting {
		a.mu.Unlock()
		return
	}
	a.quitting = true
	ctx := a.ctx
	a.mu.Unlock()
	runtime.Quit(ctx)
}

type appInfo struct {
	Directory string `json:"directory"`
	Listening bool   `json:"listening"`
	Error     string `json:"error"`
}

func (a *App) Info() appInfo {
	<-a.ready
	a.mu.Lock()
	defer a.mu.Unlock()
	info := appInfo{Directory: a.dir, Listening: a.clipboard != nil}
	if a.startError != nil {
		info.Error = a.startError.Error()
	}
	return info
}

func (a *App) List(kind, query string) (historyView, error) {
	a.mu.Lock()
	store, err := a.history, a.startError
	a.mu.Unlock()
	if store == nil {
		return historyView{}, err
	}
	return store.list(kind, query)
}

func (a *App) Details(id string) (string, error) {
	a.mu.Lock()
	store, err := a.history, a.startError
	a.mu.Unlock()
	if store == nil {
		return "", err
	}
	item, err := store.get(id)
	if err != nil {
		return "", err
	}
	if item.Kind == "image" {
		return "data:image/png;base64," + base64.StdEncoding.EncodeToString(item.Data), nil
	}
	return string(item.Data), nil
}

func (a *App) Copy(id string) error {
	a.mu.Lock()
	store, monitor, err := a.history, a.clipboard, a.startError
	a.mu.Unlock()
	if monitor == nil {
		return err
	}
	item, err := store.get(id)
	if err != nil {
		return err
	}
	return monitor.copy(item)
}

func (a *App) Delete(id string) error {
	a.mu.Lock()
	store, err := a.history, a.startError
	a.mu.Unlock()
	if store == nil {
		return err
	}
	return store.remove(id)
}

func (a *App) Export(id string) (bool, error) {
	a.mu.Lock()
	store, ctx, err := a.history, a.ctx, a.startError
	a.mu.Unlock()
	if store == nil {
		return false, err
	}
	item, err := store.get(id)
	if err != nil {
		return false, err
	}
	ext, format := ".txt", "文本文件"
	if item.Kind == "image" {
		ext, format = ".png", "PNG 图片"
	}
	stamp := time.Now().Format("20060102-150405")
	path, err := runtime.SaveFileDialog(ctx, runtime.SaveDialogOptions{
		Title: "导出剪贴板记录", DefaultFilename: "剪贴板-" + stamp + ext,
		Filters: []runtime.FileFilter{{DisplayName: format, Pattern: "*" + ext}},
	})
	if path == "" || err != nil {
		return false, err
	}
	if !strings.EqualFold(filepath.Ext(path), ext) {
		return false, errors.New("请使用 " + ext + " 扩展名")
	}
	if err := writeExport(path, item.Data); err != nil {
		return false, err
	}
	return true, nil
}

func writeExport(path string, data []byte) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".clipboard-export-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, writeErr := file.Write(data)
	if err := errors.Join(writeErr, file.Sync(), file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

func (a *App) OpenFolder() error {
	a.mu.Lock()
	dir := a.dir
	a.mu.Unlock()
	if dir == "" {
		return errors.New("历史目录不可用")
	}
	path, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, nil, path, nil, nil, windows.SW_SHOWNORMAL)
}

func main() {
	startInTray := slices.Contains(os.Args[1:], startupArg)
	app := &App{ready: make(chan struct{}), firstShow: startInTray}
	err := wails.Run(&options.App{
		Title: "Castorice-Clipboard",
		Width: 1120, Height: 770, MinWidth: 620, MinHeight: 570,
		BackgroundColour: options.NewRGB(250, 248, 254),
		AssetServer:      &assetserver.Options{Assets: assets},
		Frameless:        true,
		OnStartup:        app.startup,
		StartHidden:      startInTray,
		OnBeforeClose:    app.beforeClose,
		OnDomReady: func(context.Context) {
			if startInTray {
				<-app.ready
				if app.startError != nil || app.tray == nil || !app.tray.available.Load() {
					app.showWindow()
				}
			}
		},
		OnShutdown: func(context.Context) {
			<-app.ready
			if app.tray != nil {
				app.tray.close()
			}
			if app.clipboard != nil {
				app.clipboard.close()
			}
			if app.history != nil {
				_ = app.history.close()
			}
		},
		Bind: []interface{}{app},
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId: "Castorice-Clipboard-9D650473-8D66-499F-AF63-B1F633D363E2",
			OnSecondInstanceLaunch: func(instance options.SecondInstanceData) {
				if !slices.Contains(instance.Args, startupArg) {
					app.showWindow()
				}
			},
		},
		Windows: &winOptions.Options{Theme: winOptions.Light, DisablePinchZoom: true},
	})
	if err != nil {
		message, _ := windows.UTF16PtrFromString(strings.TrimRight(strings.TrimSpace(err.Error()), "。．."))
		title, _ := windows.UTF16PtrFromString("Castorice-Clipboard")
		user32.NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(message)), uintptr(unsafe.Pointer(title)), 0x10)
	}
}
