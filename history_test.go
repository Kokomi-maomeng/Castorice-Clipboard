package main

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestHistoryReopensSearchesAndDeletes(t *testing.T) {
	dir := t.TempDir()
	h, err := openHistory(dir)
	if err != nil {
		t.Fatal(err)
	}
	longText := strings.Repeat("猫", 100) + "Finding a Phrase"
	if err := h.add(clip{Kind: "text", Data: []byte(longText)}); err != nil {
		t.Fatal(err)
	}
	if err := h.close(); err != nil {
		t.Fatal(err)
	}
	h, err = openHistory(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer h.close()
	view, err := h.list("text", "finding a phrase")
	if err != nil || len(view.Items) != 1 {
		t.Fatalf("search returned %d entries, error = %v", len(view.Items), err)
	}
	id := view.Items[0].ID
	if preview := view.Items[0].Preview; !utf8.ValidString(preview) || !strings.HasSuffix(preview, "…") {
		t.Fatal("truncated preview must remain valid Unicode")
	}
	got, err := h.get(id)
	if err != nil || !bytes.Equal(got.Data, []byte(longText)) {
		t.Fatalf("stored text changed, error = %v", err)
	}
	if err := h.remove(id); err != nil {
		t.Fatal(err)
	}
	if _, err := h.get(id); err == nil {
		t.Fatal("deleted entry is still accessible")
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 1 || files[0].Name() != historyFile {
		t.Fatalf("history directory should contain only the database, error = %v", err)
	}
}

func TestHistoryUnlimitedAtStartup(t *testing.T) {
	const maxItems = 500
	dir := t.TempDir()
	first := time.Now().UTC()
	for index := 0; index <= maxItems; index++ {
		id := first.Add(time.Duration(index)*time.Second).Format(fileTime) + "_test"
		if err := os.WriteFile(filepath.Join(dir, id+".txt"), []byte("clip"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	h, err := openHistory(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer h.close()
	view, err := h.list("", "")
	if err != nil || view.Total != maxItems+1 || view.Bytes != 4*(maxItems+1) {
		t.Fatalf("history count = %d, size = %d, error = %v", view.Total, view.Bytes, err)
	}
	if !view.Items[0].Time.Equal(first.Add(maxItems * time.Second)) {
		t.Fatal("newest entry should be first")
	}
	if _, err := os.Stat(filepath.Join(dir, first.Format(fileTime)+"_test.txt")); !os.IsNotExist(err) {
		t.Fatalf("oldest entry still exists on disk, error = %v", err)
	}
}

func TestLegacyHistoryMigrationAndCleanupRetry(t *testing.T) {
	dir := t.TempDir()
	now := time.Now().UTC()
	textID := now.Format(fileTime) + "_text"
	imageID := now.Add(time.Second).Format(fileTime) + "_image"
	text := []byte("第一行\r\n第二行。")
	var picture bytes.Buffer
	if err := png.Encode(&picture, image.NewNRGBA(image.Rect(0, 0, 6, 3))); err != nil {
		t.Fatal(err)
	}
	for _, legacy := range []struct {
		name string
		data []byte
	}{
		{textID + ".txt", text},
		{imageID + ".png", picture.Bytes()},
		{"my-export.txt", []byte("export")},
	} {
		if err := os.WriteFile(filepath.Join(dir, legacy.name), legacy.data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	h, err := openHistory(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, imageID+".png")); !os.IsNotExist(err) {
		t.Fatalf("migrated image file was not removed, error = %v", err)
	}
	// Simulate restarting after the commit but before a legacy file was removed.
	if err := os.WriteFile(filepath.Join(dir, textID+".txt"), text, 0600); err != nil {
		t.Fatal(err)
	}
	h, err = openHistory(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer h.close()
	view, err := h.list("", "")
	if err != nil || view.Total != 2 || view.Items[0].ID != imageID || view.Items[0].Width != 6 || view.Items[0].Height != 3 {
		t.Fatalf("migrated entries are incomplete or duplicated, error = %v", err)
	}
	gotText, textErr := h.get(textID)
	gotImage, imageErr := h.get(imageID)
	if textErr != nil || imageErr != nil || !bytes.Equal(gotText.Data, text) || !bytes.Equal(gotImage.Data, picture.Bytes()) {
		t.Fatal("migration modified the clipboard payload")
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 2 || files[0].Name() != historyFile || files[1].Name() != "my-export.txt" {
		t.Fatalf("migration did not distinguish legacy files from unrelated files, error = %v", err)
	}
}
