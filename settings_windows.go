package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf16"

	"golang.org/x/sys/windows/registry"
)

const (
	closeToTray = "tray"
	closeToExit = "exit"
	startupArg  = "--startup"
	runKey      = `Software\Microsoft\Windows\CurrentVersion\Run`
	runValue    = "Castorice-Clipboard"
)

type preferences struct {
	CloseAction string `json:"closeAction"`
}

func readPreferences(path string) preferences {
	prefs := preferences{CloseAction: closeToTray}
	if data, err := os.ReadFile(path); err == nil {
		var stored preferences
		if json.Unmarshal(data, &stored) == nil && stored.CloseAction == closeToExit {
			prefs.CloseAction = closeToExit
		}
	}
	return prefs
}

func writePreferences(path string, prefs preferences) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".settings-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	writeErr := json.NewEncoder(file).Encode(prefs)
	if err := errors.Join(writeErr, file.Sync(), file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

func startupCommand(executable string) string {
	// Quote the full path even when it contains no spaces.
	return `"` + executable + `" ` + startupArg
}

func startupRegistration(path, executable string) (enabled, differentPath bool, err error) {
	key, err := registry.OpenKey(registry.CURRENT_USER, path, registry.QUERY_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return false, false, nil
	}
	if err != nil {
		return false, false, err
	}
	defer key.Close()
	command, _, err := key.GetStringValue(runValue)
	if errors.Is(err, registry.ErrNotExist) {
		return false, false, nil
	}
	if err != nil {
		return false, false, err
	}
	return true, !strings.EqualFold(command, startupCommand(executable)), nil
}

func setStartupRegistration(path, executable string, enabled bool) error {
	if enabled {
		command := startupCommand(executable)
		// Windows documents a 260-character limit for commands in Run.
		if len(utf16.Encode([]rune(command))) > 260 {
			return errors.New("应用路径过长，无法注册开机自启")
		}
		key, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.SET_VALUE)
		if err != nil {
			return err
		}
		defer key.Close()
		return key.SetStringValue(runValue, command)
	}
	key, err := registry.OpenKey(registry.CURRENT_USER, path, registry.SET_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer key.Close()
	if err := key.DeleteValue(runValue); !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	return nil
}

type settingsView struct {
	CloseAction      string `json:"closeAction"`
	StartupEnabled   bool   `json:"startupEnabled"`
	StartupOtherPath bool   `json:"startupOtherPath"`
	StartupError     string `json:"startupError"`
	TrayAvailable    bool   `json:"trayAvailable"`
}

func (a *App) Settings() settingsView {
	<-a.ready
	a.mu.Lock()
	defer a.mu.Unlock()
	view := settingsView{CloseAction: a.prefs.CloseAction, TrayAvailable: a.tray != nil && a.tray.available.Load()}
	if a.executable == "" {
		view.StartupError = "无法获取应用路径"
		return view
	}
	enabled, different, err := startupRegistration(runKey, a.executable)
	view.StartupEnabled, view.StartupOtherPath = enabled, different
	if err != nil {
		view.StartupError = fmt.Sprintf("无法读取开机自启状态：%v", err)
	}
	return view
}

func (a *App) SetStartup(enabled bool) error {
	<-a.ready
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.executable == "" {
		return errors.New("无法获取应用路径")
	}
	if err := setStartupRegistration(runKey, a.executable, enabled); err != nil {
		return fmt.Errorf("无法更新开机自启：%w", err)
	}
	return nil
}

func (a *App) SetCloseAction(action string) error {
	if action != closeToTray && action != closeToExit {
		return errors.New("无效的关闭行为")
	}
	<-a.ready
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.executable == "" {
		return errors.New("无法获取应用路径")
	}
	prefs := preferences{CloseAction: action}
	if err := writePreferences(filepath.Join(filepath.Dir(a.executable), "settings.json"), prefs); err != nil {
		return fmt.Errorf("无法保存关闭行为：%w", err)
	}
	a.prefs = prefs
	return nil
}
