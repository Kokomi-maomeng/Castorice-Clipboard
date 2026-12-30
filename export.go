package main

import (
	"errors"
	"os"
	"path/filepath"
)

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
