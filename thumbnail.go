package main

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"slices"
	"sync"

	bolt "go.etcd.io/bbolt"
	"golang.org/x/image/draw"
)

const (
	thumbWidth  = 480
	thumbHeight = 288
	thumbBudget = 6 << 20
)

// Only compressed thumbnails are cached, never the full decoded screenshots.
// Serialize decoding before reading the source so a fast scroll cannot queue
// copies of many full-size images in memory.
type thumbnails struct {
	mu      sync.Mutex
	entries []thumbnail
	used    int
}

type thumbnail struct {
	id   string
	data []byte
}

func (c *thumbnails) load(ctx context.Context, h *history, id string) ([]byte, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	for i, entry := range c.entries {
		if entry.id != id {
			continue
		}
		// IDs are immutable. A delete or a retention pass may have removed this one.
		if err := h.db.View(func(tx *bolt.Tx) error {
			_, err := lookup(tx, []byte(id))
			return err
		}); err != nil {
			c.used -= len(entry.data)
			c.entries = slices.Delete(c.entries, i, i+1)
			return nil, err
		}
		copy(c.entries[1:i+1], c.entries[:i])
		c.entries[0] = entry
		return entry.data, nil
	}
	item, err := h.get(id)
	if err != nil || item.Kind != "image" {
		return nil, missingEntry
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	data, err := makeThumbnail(item.Data)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(data) > thumbBudget {
		return data, nil
	}
	for len(c.entries) >= 32 || c.used+len(data) > thumbBudget {
		last := len(c.entries) - 1
		c.used -= len(c.entries[last].data)
		c.entries[last] = thumbnail{}
		c.entries = c.entries[:last]
	}
	c.entries = append(c.entries, thumbnail{})
	copy(c.entries[1:], c.entries)
	c.entries[0] = thumbnail{id: id, data: data}
	c.used += len(data)
	return data, nil
}

func makeThumbnail(data []byte) ([]byte, error) {
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || !validDimensions(cfg.Width, cfg.Height) || len(data) > maxImageBytes {
		return nil, missingEntry
	}
	src, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	scale := min(1.0, float64(thumbWidth)/float64(cfg.Width), float64(thumbHeight)/float64(cfg.Height))
	if scale == 1 && len(data) <= 128<<10 {
		return data, nil
	}
	rect := image.Rect(0, 0, max(1, int(float64(cfg.Width)*scale+0.5)), max(1, int(float64(cfg.Height)*scale+0.5)))
	dst := image.NewRGBA(rect)
	draw.ApproxBiLinear.Scale(dst, rect, src, src.Bounds(), draw.Src, nil)
	var out bytes.Buffer
	encoder := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := encoder.Encode(&out, dst); err != nil {
		return nil, err
	}
	return bytes.Clone(out.Bytes()), nil
}
