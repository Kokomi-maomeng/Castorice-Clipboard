package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestWriteExportPreservesTextBytes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "导出记录.txt")
	if err := os.WriteFile(path, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	want := []byte("带标点。\r\n另起一行 😀")
	if err := writeExport(path, want); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("export changed the payload, error = %v", err)
	}
}
