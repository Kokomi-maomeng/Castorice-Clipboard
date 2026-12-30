//go:build (linux || darwin) && cgo

package main

/*
#cgo linux pkg-config: gtk+-3.0 x11
#cgo darwin CFLAGS: -fblocks
#cgo darwin LDFLAGS: -framework AppKit -framework ImageIO -framework CoreGraphics -framework UniformTypeIdentifiers
#include "desktop.h"
*/
import "C"

import (
	"bytes"
	"errors"
	"fmt"
	"html"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"
	"unsafe"
)

const runKey = "castorice-clipboard"

func dataRoot(_ string) (string, error) {
	if runtime.GOOS == "darwin" {
		base, err := os.UserConfigDir()
		return filepath.Join(base, "Castorice-Clipboard"), err
	}
	base := os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(base) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(base, "castorice-clipboard"), nil
}

func openNative(name string) error {
	tool := "xdg-open"
	if runtime.GOOS == "darwin" {
		tool = "/usr/bin/open"
	}
	cmd := exec.Command(tool, name)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
func startupFailure(err error) { fmt.Fprintln(os.Stderr, err) }

func startupFile(executable string) (string, []byte, error) {
	if strings.ContainsAny(executable, "\n\r") || !filepath.IsAbs(executable) {
		return "", nil, errors.New("无效的应用路径")
	}
	if runtime.GOOS == "darwin" {
		home, err := os.UserHomeDir()
		path := filepath.Join(home, "Library", "LaunchAgents", "app.castorice.clipboard.plist")
		body := `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict>
<key>Label</key><string>app.castorice.clipboard</string>
<key>ProgramArguments</key><array><string>` + html.EscapeString(executable) + `</string><string>--startup</string></array>
<key>RunAtLoad</key><true/>
</dict></plist>
`
		return path, []byte(body), err
	}
	dir, err := os.UserConfigDir()
	command := strings.NewReplacer(`\`, `\\\\`, `"`, `\\"`, "$", "\\\\$", "\x60", "\\\\\x60", "%", "%%").Replace(executable)
	body := "[Desktop Entry]\nType=Application\nName=Castorice-Clipboard\nExec=\"" + command + "\" --startup\nTerminal=false\n"
	return filepath.Join(dir, "autostart", runKey+".desktop"), []byte(body), err
}
func startupRegistration(_, executable string) (bool, bool, error) {
	path, want, err := startupFile(executable)
	if err != nil {
		return false, false, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, false, nil
	}
	return err == nil, !bytes.Equal(data, want), err
}
func setStartupRegistration(_, exe string, enabled bool) error {
	path, data, err := startupFile(exe)
	if err != nil {
		return err
	}
	if !enabled {
		if err = os.Remove(path); errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	return writeExport(path, data)
}

type systemTray struct {
	available  atomic.Bool
	open, exit func()
}

var trayRef atomic.Pointer[systemTray]

func startTray(open, exit func()) (*systemTray, error) {
	t := &systemTray{open: open, exit: exit}
	trayRef.Store(t)
	return t, nil
}
func (t *systemTray) close() { trayRef.Store(nil) }

//export trayEvent
func trayEvent(event C.int) {
	t := trayRef.Load()
	if t == nil {
		return
	}
	switch event {
	case 0, 1:
		t.available.Store(event == 1)
	case 2:
		go t.open()
	case 3:
		go t.exit()
	}
}

// Serial, bounded hand-off keeps PNG validation and database commits off the UI thread.
type clipboard struct {
	queue         chan clip
	stopped, done chan struct{}
	report        func(error)
	copyMu        sync.Mutex
	serial        atomic.Uint64
	replies       chan copyReply
}
type copyReply struct {
	serial uint64
	ok     bool
}

var nativeRef atomic.Pointer[clipboard]

func startClipboard(capture func(clip), report func(error)) (*clipboard, error) {
	c := &clipboard{queue: make(chan clip, 3), report: report, stopped: make(chan struct{}), done: make(chan struct{}), replies: make(chan copyReply, 1)}
	nativeRef.Store(c)
	go func() {
		defer close(c.done)
		for {
			select {
			case <-c.stopped:
				return
			case v := <-c.queue:
				if v.Kind == "image" {
					cfg, err := png.DecodeConfig(bytes.NewReader(v.Data))
					if err != nil || !validDimensions(cfg.Width, cfg.Height) {
						continue
					}
					if _, err = png.Decode(bytes.NewReader(v.Data)); err != nil {
						continue
					}
				}
				capture(v)
			}
		}
	}()
	C.startDesktop()
	return c, nil
}

func (c *clipboard) close() {
	nativeRef.Store(nil)
	close(c.stopped)
	<-c.done
}

//export receiveClip
func receiveClip(data unsafe.Pointer, n C.int, picture C.int, source *C.char) {
	c := nativeRef.Load()
	if c == nil || data == nil || n <= 0 || n > maxImageBytes || (picture == 0 && n > maxTextBytes) {
		return
	}
	v := clip{Kind: "text", Data: C.GoBytes(data, n)}
	if picture != 0 {
		v.Kind = "image"
	} else if !utf8.Valid(v.Data) {
		return
	}
	if source != nil {
		name := C.GoString(source)
		if len(name) <= 180 && utf8.ValidString(name) && !strings.ContainsAny(name, "/\\") && strings.IndexFunc(name, unicode.IsControl) < 0 {
			v.Source = name
		}
	}
	select {
	case c.queue <- v:
	default:
		c.report(errors.New("复制过快，已跳过一条记录"))
	}
}

//export copyCompleted
func copyCompleted(id C.ulonglong, success C.int) {
	c := nativeRef.Load()
	if c != nil && c.serial.Load() == uint64(id) {
		select {
		case c.replies <- copyReply{uint64(id), success != 0}:
		default:
		}
	}
}
func (c *clipboard) copy(v clip) error {
	c.copyMu.Lock()
	defer c.copyMu.Unlock()
	id := c.serial.Add(1)
	image := 0
	if v.Kind == "image" {
		image = 1
	}
	C.putClip(C.ulonglong(id), unsafe.Pointer(&v.Data[0]), C.int(len(v.Data)), C.int(image))
	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()
	for {
		select {
		case result := <-c.replies:
			if result.serial != id {
				continue
			}
			if !result.ok {
				return errors.New("无法写入系统剪贴板")
			}
			return nil
		case <-timer.C:
			return errors.New("写入剪贴板超时")
		case <-c.stopped:
			return errors.New("应用已退出")
		}
	}
}
