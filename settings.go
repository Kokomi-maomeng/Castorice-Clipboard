package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
)

const (
	closeToTray = "tray"
	closeToExit = "exit"
	startupArg  = "--startup"
)

type preferences struct {
	CloseAction string    `json:"closeAction"`
	Theme       string    `json:"theme"`
	Color       string    `json:"color"`
	Retention   retention `json:"retention"`
}

func defaults() preferences {
	return preferences{CloseAction: closeToTray, Theme: "system", Color: "violet", Retention: retention{Unit: "day"}}
}

func (p preferences) validate() error {
	if p.CloseAction != closeToTray && p.CloseAction != closeToExit {
		return errors.New("无效的关闭行为")
	}
	if !slices.Contains([]string{"light", "dark", "system"}, p.Theme) ||
		!slices.Contains([]string{"violet", "blue", "green", "rose", "amber", "teal", "cyan", "indigo", "coral", "slate"}, p.Color) {
		return errors.New("无效的外观设置")
	}
	return p.Retention.validate()
}

func readPreferences(path string) preferences {
	p := defaults()
	if data, err := os.ReadFile(path); err == nil {
		var saved preferences
		if json.Unmarshal(data, &saved) == nil {
			if saved.CloseAction == closeToExit {
				p.CloseAction = closeToExit
			}
			if saved.Retention.validate() == nil {
				p.Retention = saved.Retention
			}
			p.Theme, p.Color = saved.Theme, saved.Color
			if p.validate() != nil {
				p.Theme, p.Color = "system", "violet"
			}
		}
	}
	return p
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
