package main

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"testing"
	"time"
)

func samplePNG(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	img.Set(0, 0, color.NRGBA{R: 255, A: 128})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestThumbnailDimensions(t *testing.T) {
	for _, tc := range [][4]int{{1920, 1080, 480, 270}, {450, 900, 144, 288}, {1, 1500, 1, 288}, {64, 32, 64, 32}} {
		data := samplePNG(t, tc[0], tc[1])
		thumb, err := makeThumbnail(data)
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(bytes.NewReader(thumb))
		if err != nil || img.Bounds().Dx() != tc[2] || img.Bounds().Dy() != tc[3] {
			t.Fatalf("thumbnail %v: %v", tc, err)
		}
		if tc[0] == 64 && !bytes.Equal(data, thumb) {
			t.Error("small transparent image was changed")
		}
	}
	if _, err := makeThumbnail([]byte("not png")); err == nil {
		t.Fatal("accepted invalid image")
	}
}

func TestBoundedThumbnailCache(t *testing.T) {
	var cache thumbnails
	h := testHistory(t)
	now := time.Now()
	ctx := context.Background()
	e := textAt(t, h, "notes", now)
	if _, err := cache.load(ctx, h, e.ID); err == nil {
		t.Fatal("returned a text item")
	}
	data := samplePNG(t, 10, 20)
	var last entry
	for i := 0; i < 40; i++ {
		item, err := h.record(clip{Kind: "image", Data: data}, now.Add(time.Duration(i)*3*time.Minute))
		if err != nil {
			t.Fatal(err)
		}
		last = item
		if _, err = cache.load(ctx, h, item.ID); err != nil {
			t.Fatal(err)
		}
	}
	if len(cache.entries) != 32 || cache.used != 32*len(data) {
		t.Fatal("cache limit")
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := cache.load(cancelled, h, last.ID); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if err := h.remove(last.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := cache.load(ctx, h, last.ID); err == nil {
		t.Fatal("served a deleted image")
	}
}

func TestThumbnailByteBudget(t *testing.T) {
	cache := thumbnails{used: thumbBudget, entries: []thumbnail{{id: "old", data: make([]byte, thumbBudget)}}}
	h := testHistory(t)
	data := samplePNG(t, 48, 48)
	e, err := h.record(clip{Kind: "image", Data: data}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = cache.load(context.Background(), h, e.ID); err != nil {
		t.Fatal(err)
	}
	if len(cache.entries) != 1 || cache.entries[0].id != e.ID || cache.used != len(data) {
		t.Fatal("old thumbnail was not evicted")
	}
}
