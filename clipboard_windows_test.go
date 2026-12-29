package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"strings"
	"testing"
)

func TestDecodeClipboardTextLimitsAndUnicode(t *testing.T) {
	raw := []byte{0x2b, 0x73, 0x3d, 0xd8, 0x00, 0xde, 0, 0, 0x41, 0}
	if got := string(decodeText(raw).Data); got != "猫😀" {
		t.Fatalf("clipboard payload = %q", got)
	}
	if got := decodeText(bytes.Repeat([]byte{'a', 0}, maxTextBytes+1)); got.Kind != "" {
		t.Fatal("oversized UTF-16 text was recorded")
	}
	if got := decodeText(append(bytes.Repeat([]byte{'a', 0}, maxTextBytes), 0, 0)); len(got.Data) != maxTextBytes {
		t.Fatal("exactly 1 MiB of text should be accepted")
	}
	if got := decodeText([]byte{0, 0}); strings.TrimSpace(string(got.Data)) != "" || got.Kind != "" {
		t.Fatal("empty clipboard text should be ignored")
	}
}

func TestBitmapV5PixelLayout(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 1, 2))
	img.SetNRGBA(0, 0, color.NRGBA{R: 0x11, G: 0x22, B: 0x33, A: 0x44})
	img.SetNRGBA(0, 1, color.NRGBA{R: 0x55, G: 0x66, B: 0x77, A: 0xff})
	data := bitmapV5(img)
	if got := int32(binary.LittleEndian.Uint32(data[8:])); got != -2 {
		t.Fatalf("DIB height = %d, want top-down -2", got)
	}
	if !bytes.Equal(data[124:], []byte{0x33, 0x22, 0x11, 0x44, 0x77, 0x66, 0x55, 0xff}) {
		t.Fatalf("unexpected BGRA pixels: %x", data[124:])
	}
}
