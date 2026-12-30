package main

import (
	"errors"
	"strings"
	"unicode/utf16"

	"golang.org/x/sys/windows/registry"
)

const (
	runKey   = `Software\Microsoft\Windows\CurrentVersion\Run`
	runValue = "Castorice-Clipboard"
)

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
