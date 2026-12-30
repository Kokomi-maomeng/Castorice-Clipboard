//go:build windows || ((linux || darwin) && cgo)

package main

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	linuxOptions "github.com/wailsapp/wails/v2/pkg/options/linux"
	winOptions "github.com/wailsapp/wails/v2/pkg/options/windows"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed frontend/*.html frontend/*.css frontend/*.js
var assets embed.FS

//go:embed VERSION
var version string

//go:embed winres/icon.png
var appIcon []byte

type App struct {
	mu                            sync.Mutex
	ready                         chan struct{}
	done                          chan struct{}
	ctx                           context.Context
	history                       *history
	clipboard                     *clipboard
	dir, executable, settingsPath string
	prefs                         preferences
	tray                          *systemTray
	firstShow, quitting           bool
	hidden                        atomic.Bool
	startError                    error
	searchMu                      sync.Mutex
	cancelSearch                  [2]context.CancelFunc
	thumbs                        thumbnails
	previewMu                     sync.Mutex
}

func (a *App) startup(ctx context.Context) {
	defer close(a.ready)
	a.ctx = ctx
	a.prefs = defaults()
	a.tray, _ = startTray(a.showWindow, a.exit)
	exe, err := os.Executable()
	if err != nil {
		a.startError = err
		return
	}
	a.executable = exe
	dir, err := dataRoot(exe)
	if err != nil {
		a.startError = err
		return
	}
	a.settingsPath = filepath.Join(dir, "settings.json")
	a.prefs = readPreferences(a.settingsPath)
	a.dir = filepath.Join(dir, "history")
	a.history, err = openHistory(a.dir)
	if err != nil {
		a.startError = err
		return
	}
	if _, err = a.history.configure(a.prefs.Retention, -1, nil); err != nil {
		a.startError = err
		return
	}
	a.cleanViewer()
	report := func(err error) { runtime.EventsEmit(ctx, "history:error", err.Error()) }
	a.clipboard, a.startError = startClipboard(func(item clip) {
		if err := a.history.add(item); err != nil {
			report(err)
			return
		}
		a.changed()
	}, report)
	go func() {
		timer := time.NewTicker(time.Minute)
		defer timer.Stop()
		for {
			select {
			case <-a.done:
				return
			case <-timer.C:
				n, err := a.history.expire()
				if err != nil {
					report(err)
				} else if n > 0 {
					a.changed()
				}
			}
		}
	}()
}

func (a *App) changed() {
	if !a.hidden.Load() {
		runtime.EventsEmit(a.ctx, "history:changed")
	}
}

func (a *App) hasTray() bool { return a.tray != nil && a.tray.available.Load() }

func (a *App) showWindow() {
	<-a.ready
	a.mu.Lock()
	ctx, quitting, firstShow := a.ctx, a.quitting, a.firstShow
	a.firstShow = false
	a.mu.Unlock()
	if quitting {
		return
	}
	runtime.WindowShow(ctx)
	if firstShow {
		runtime.WindowShow(ctx)
	}
	runtime.WindowUnminimise(ctx)
	a.hidden.Store(false)
	runtime.EventsEmit(ctx, "window:shown")
}

func (a *App) beforeClose(ctx context.Context) bool {
	<-a.ready
	a.mu.Lock()
	hide := !a.quitting && a.prefs.CloseAction == closeToTray && a.hasTray()
	if !hide {
		a.quitting = true
	}
	a.mu.Unlock()
	if hide {
		a.hidden.Store(true)
		runtime.EventsEmit(ctx, "window:hidden")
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
	a.mu.Unlock()
	runtime.Quit(a.ctx)
}

func (a *App) shutdown(context.Context) {
	<-a.ready
	close(a.done)
	a.searchMu.Lock()
	for _, cancel := range a.cancelSearch {
		if cancel != nil {
			cancel()
		}
	}
	a.searchMu.Unlock()
	if a.tray != nil {
		a.tray.close()
	}
	if a.clipboard != nil {
		a.clipboard.close()
	}
	if a.history != nil {
		_ = a.history.close()
		a.cleanViewer()
	}
}

type appInfo struct {
	Directory string `json:"directory"`
	Hidden    bool   `json:"hidden"`
	Error     string `json:"error"`
}

func (a *App) Info() appInfo {
	<-a.ready
	info := appInfo{Directory: a.dir, Hidden: a.hidden.Load()}
	if a.startError != nil {
		info.Error = a.startError.Error()
	}
	return info
}

func (a *App) List(q historyQuery) (historyView, error) {
	<-a.ready
	if a.history == nil {
		return historyView{}, a.startError
	}
	a.searchMu.Lock()
	slot := 0
	if q.Companion {
		slot = 1
	}
	if cancel := a.cancelSearch[slot]; cancel != nil {
		cancel()
	}
	ctx, cancel := context.WithCancel(a.ctx)
	a.cancelSearch[slot] = cancel
	a.searchMu.Unlock()
	defer cancel()
	return a.history.page(ctx, q)
}

func (a *App) Details(id string) (string, error) {
	<-a.ready
	if a.history == nil {
		return "", a.startError
	}
	item, err := a.history.get(id)
	if err != nil {
		return "", err
	}
	if item.Kind != "text" {
		return "", errors.New("这条记录不是文字")
	}
	return string(item.Data), nil
}

func (a *App) OpenProjectLink(name string) error {
	<-a.ready
	var link string
	switch name {
	case "github":
		link = "https://github.com/Kokomi-maomeng/Castorice-Clipboard"
	case "license":
		link = "https://www.apache.org/licenses/LICENSE-2.0"
	default:
		return errors.New("无效的项目链接")
	}
	runtime.BrowserOpenURL(a.ctx, link)
	return nil
}

// Serve the original PNG through the embedded webview transport, without
// creating base64/JSON copies or a listening HTTP server.
func (a *App) image(w http.ResponseWriter, r *http.Request) {
	<-a.ready
	id, ok := strings.CutPrefix(r.URL.Path, "/preview/")
	thumb := !ok
	if thumb {
		id, ok = strings.CutPrefix(r.URL.Path, "/thumb/")
	}
	if r.Method != "GET" || !ok || a.history == nil || len(id) > 512 || strings.Contains(id, "/") {
		http.NotFound(w, r)
		return
	}
	var data []byte
	if thumb {
		data, _ = a.thumbs.load(r.Context(), a.history, id)
	} else if item, err := a.history.get(id); err == nil && item.Kind == "image" {
		data = item.Data
	}
	if len(data) == 0 {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Length", fmt.Sprint(len(data)))
	_, _ = w.Write(data)
}

func (a *App) Copy(id string) (string, error) {
	<-a.ready
	if a.clipboard == nil {
		return "", a.startError
	}
	item, err := a.history.get(id)
	if err != nil {
		return "", err
	}
	if err = a.clipboard.copy(item); err != nil {
		return "", err
	}
	item.Reused = true
	e, err := a.history.record(item, time.Now())
	if err != nil {
		return "", fmt.Errorf("已复制，但更新历史失败：%w", err)
	}
	return e.ID, nil
}

func (a *App) Delete(id string) error {
	<-a.ready
	if a.history == nil {
		return a.startError
	}
	return a.history.remove(id)
}

func (a *App) Mark(id, flag string, enabled, confirmed bool) error {
	<-a.ready
	if a.history == nil {
		return a.startError
	}
	return a.history.mark(id, flag, enabled, confirmed)
}

func (a *App) OpenFolder() error {
	<-a.ready
	if a.dir == "" {
		return errors.New("历史目录不可用")
	}
	return openNative(a.dir)
}

func (a *App) cleanViewer() {
	a.previewMu.Lock()
	defer a.previewMu.Unlock()
	dir := filepath.Join(a.dir, ".viewer")
	files, _ := os.ReadDir(dir)
	for _, f := range files {
		if f.Type().IsRegular() && strings.HasPrefix(f.Name(), "preview-") && strings.HasSuffix(f.Name(), ".png") {
			_ = os.Remove(filepath.Join(dir, f.Name()))
		}
	}
	_ = os.Remove(dir)
}

func (a *App) ViewImage(id string) error {
	<-a.ready
	if a.history == nil {
		return a.startError
	}
	item, err := a.history.get(id)
	if err != nil {
		return err
	}
	if item.Kind != "image" {
		return errors.New("请选择图片记录")
	}
	a.previewMu.Lock()
	defer a.previewMu.Unlock()
	dir := filepath.Join(a.dir, ".viewer")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, "preview-*.png")
	if err != nil {
		return err
	}
	_, writeErr := f.Write(item.Data)
	err = errors.Join(writeErr, f.Close())
	if err == nil {
		err = openNative(f.Name())
	}
	if err != nil {
		_ = os.Remove(f.Name())
		return err
	}
	time.AfterFunc(10*time.Minute, func() { _ = os.Remove(f.Name()) })
	return nil
}

func (a *App) Export(id string) (bool, error) {
	<-a.ready
	store, ctx, err := a.history, a.ctx, a.startError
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

func main() {
	startInTray := slices.Contains(os.Args[1:], startupArg)
	app := &App{ready: make(chan struct{}), firstShow: startInTray, done: make(chan struct{})}
	app.hidden.Store(startInTray)
	err := wails.Run(&options.App{
		Title: "Castorice-Clipboard",
		Width: 1120, Height: 750, MinWidth: 620, MinHeight: 570,
		BackgroundColour: options.NewRGB(250, 248, 254),
		AssetServer:      &assetserver.Options{Assets: assets, Handler: http.HandlerFunc(app.image)},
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
		OnShutdown: app.shutdown,
		Bind:       []interface{}{app},
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId: "Castorice-Clipboard-9D650473-8D66-499F-AF63-B1F633D363E2",
			OnSecondInstanceLaunch: func(instance options.SecondInstanceData) {
				if !slices.Contains(instance.Args, startupArg) {
					app.showWindow()
				}
			},
		},
		Linux:   &linuxOptions.Options{ProgramName: "castorice-clipboard", Icon: appIcon, WebviewGpuPolicy: linuxOptions.WebviewGpuPolicyNever},
		Windows: &winOptions.Options{Theme: winOptions.SystemDefault, DisablePinchZoom: true},
	})
	if err != nil {
		startupFailure(err)
	}
}
