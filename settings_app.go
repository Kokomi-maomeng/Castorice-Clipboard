//go:build windows || ((linux || darwin) && cgo)

package main

import (
	"errors"
	"fmt"
	"runtime"
	"strings"
	"time"
)

type settingsView struct {
	Prefs            preferences `json:"prefs"`
	Version          string      `json:"version"`
	Platform         string      `json:"platform"`
	StartupEnabled   bool        `json:"startupEnabled"`
	StartupOtherPath bool        `json:"startupOtherPath"`
	StartupError     string      `json:"startupError"`
	TrayAvailable    bool        `json:"trayAvailable"`
}

func (a *App) Settings() settingsView {
	<-a.ready
	a.mu.Lock()
	defer a.mu.Unlock()
	v := settingsView{Prefs: a.prefs, Version: strings.TrimSpace(version), Platform: runtime.GOOS, TrayAvailable: a.hasTray()}
	enabled, other, err := startupRegistration(runKey, a.executable)
	v.StartupEnabled, v.StartupOtherPath = enabled, other
	if err != nil {
		v.StartupError = fmt.Sprintf("无法读取开机自启状态：%v", err)
	}
	return v
}

func (a *App) SetStartup(enabled bool) error {
	<-a.ready
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.executable == "" {
		return errors.New("无法获取应用路径")
	}
	return setStartupRegistration(runKey, a.executable, enabled)
}

func (a *App) PruneCount(p retention) (int, error) {
	<-a.ready
	if err := p.validate(); err != nil {
		return 0, err
	}
	if a.history == nil {
		return 0, a.startError
	}
	return a.history.countPrunable(p, time.Now())
}

func (a *App) SaveSettings(p preferences, confirmed int) error {
	<-a.ready
	if err := p.validate(); err != nil {
		return err
	}
	if confirmed < 0 {
		return errConfirmPrune
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.history == nil {
		return a.startError
	}
	saved := false
	_, err := a.history.configure(p.Retention, confirmed, func() error {
		if err := writePreferences(a.settingsPath, p); err != nil {
			return err
		}
		saved = true
		return nil
	})
	if err != nil {
		if saved {
			return errors.Join(err, writePreferences(a.settingsPath, a.prefs))
		}
		return err
	}
	a.prefs = p
	return nil
}
