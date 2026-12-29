package main

import (
	"crypto/rand"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows/registry"
)

func TestCloseActionPersists(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if got := readPreferences(path).CloseAction; got != closeToTray {
		t.Fatalf("new installation close action = %q", got)
	}
	for _, action := range []string{closeToExit, closeToTray} {
		if err := writePreferences(path, preferences{CloseAction: action}); err != nil {
			t.Fatal(err)
		}
		if got := readPreferences(path).CloseAction; got != action {
			t.Fatalf("saved close action = %q, want %q", got, action)
		}
	}
}

func TestStartupRegistration(t *testing.T) {
	// Exercise the same registry operations without creating an actual logon entry.
	key := `Software\CastoriceClipboardTest-` + rand.Text()
	t.Cleanup(func() { _ = registry.DeleteKey(registry.CURRENT_USER, key) })
	exe := `C:\示例 目录\Castorice-Clipboard.exe`
	assertState := func(path string, wantEnabled, wantOtherPath bool) {
		t.Helper()
		enabled, otherPath, err := startupRegistration(key, path)
		if err != nil || enabled != wantEnabled || otherPath != wantOtherPath {
			t.Fatalf("startup enabled = %t, other path = %t, error = %v", enabled, otherPath, err)
		}
	}
	assertState(exe, false, false)
	if err := setStartupRegistration(key, exe, true); err != nil {
		t.Fatal(err)
	}
	assertState(exe, true, false)
	assertState(`C:\Another Installation\Castorice-Clipboard.exe`, true, true)
	reg, err := registry.OpenKey(registry.CURRENT_USER, key, registry.QUERY_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	command, _, err := reg.GetStringValue(runValue)
	reg.Close()
	if err != nil || command != `"C:\示例 目录\Castorice-Clipboard.exe" --startup` {
		t.Fatalf("logon command = %q, error = %v", command, err)
	}
	for range 2 {
		if err := setStartupRegistration(key, exe, false); err != nil {
			t.Fatal(err)
		}
		assertState(exe, false, false)
	}
}
