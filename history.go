package main

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	bolt "go.etcd.io/bbolt"
)

const (
	maxTextBytes  = 1 << 20
	maxImageBytes = 16 << 20
	maxPixels     = 16_000_000
	maxItems      = 500
	maxTotalBytes = 128 << 20
	fileTime      = "20060102T150405.000000000"
	historyFile   = "clipboard.db"
)

var clipsBucket = []byte("clips")

type clip struct {
	Kind   string
	Data   []byte
	Width  int
	Height int
}

type entry struct {
	ID      string    `json:"id"`
	Kind    string    `json:"kind"`
	Time    time.Time `json:"time"`
	Bytes   int64     `json:"bytes"`
	Preview string    `json:"preview"`
	Width   int       `json:"width"`
	Height  int       `json:"height"`
}

type history struct {
	mu    sync.Mutex
	db    *bolt.DB
	items []entry
	bytes int64
}

func openHistory(dir string) (*history, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	db, err := bolt.Open(filepath.Join(dir, historyFile), 0600, &bolt.Options{Timeout: time.Second})
	if err != nil {
		return nil, err
	}
	if err := migrateHistory(db, dir); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("无法迁移旧历史：%w", err)
	}
	h := &history{db: db}
	err = db.Update(func(tx *bolt.Tx) error {
		bucket := tx.Bucket(clipsBucket)
		cursor := bucket.Cursor()
		for key, data := cursor.Last(); key != nil; key, data = cursor.Prev() {
			e, ok := identifyEntry(string(key))
			if !ok || !e.describe(data) {
				return errors.New("历史数据库中存在无法读取的记录")
			}
			h.items = append(h.items, e)
			h.bytes += e.Bytes
		}
		n, total, err := pruneOldest(bucket, h.items, h.bytes)
		h.items, h.bytes = h.items[:n], total
		return err
	})
	if err != nil {
		_ = db.Close()
		return nil, err
	}
	return h, nil
}

func migrateHistory(db *bolt.DB, dir string) error {
	files, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var imported []string
	err = db.Update(func(tx *bolt.Tx) error {
		bucket, err := tx.CreateBucketIfNotExists(clipsBucket)
		if err != nil {
			return err
		}
		for _, file := range files {
			e, ok := identifyEntry(file.Name())
			if !ok || !file.Type().IsRegular() {
				continue
			}
			info, err := file.Info()
			if err != nil {
				return err
			}
			if info.Size() > int64(e.limit()) {
				continue
			}
			path := filepath.Join(dir, file.Name())
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if !e.describe(data) {
				continue
			}
			key := []byte(file.Name())
			if existing := bucket.Get(key); existing == nil {
				if err := bucket.Put(key, data); err != nil {
					return err
				}
			} else if !bytes.Equal(existing, data) {
				return errors.New("旧历史和数据库中有编号相同但内容不同的记录")
			}
			imported = append(imported, path)
		}
		return nil
	})
	if err != nil {
		return err
	}
	// Legacy files are removed only after all accepted data is committed.
	// Starting again after an interrupted cleanup reuses the same keys.
	for _, path := range imported {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

func identifyEntry(name string) (entry, bool) {
	ext := filepath.Ext(name)
	id := strings.TrimSuffix(name, ext)
	stamp, suffix, ok := strings.Cut(id, "_")
	if !ok || suffix == "" || (ext != ".txt" && ext != ".png") {
		return entry{}, false
	}
	when, err := time.Parse(fileTime, stamp)
	if err != nil {
		return entry{}, false
	}
	kind := "text"
	if ext == ".png" {
		kind = "image"
	}
	return entry{ID: id, Kind: kind, Time: when}, true
}

func (e entry) limit() int {
	if e.Kind == "image" {
		return maxImageBytes
	}
	return maxTextBytes
}

func (e *entry) describe(data []byte) bool {
	if len(data) == 0 || len(data) > e.limit() {
		return false
	}
	e.Bytes = int64(len(data))
	if e.Kind == "image" {
		cfg, err := png.DecodeConfig(bytes.NewReader(data))
		if err != nil || !validDimensions(cfg.Width, cfg.Height) {
			return false
		}
		e.Width, e.Height = cfg.Width, cfg.Height
		return true
	}
	if !utf8.Valid(data) {
		return false
	}
	e.Preview = preview(string(data))
	return true
}

func validDimensions(width, height int) bool {
	return width > 0 && height > 0 && width <= maxPixels/height
}

func preview(s string) string {
	for index := range s {
		if index >= 260 {
			return s[:index] + "…"
		}
	}
	return s
}

func (e entry) key() []byte {
	if e.Kind == "image" {
		return []byte(e.ID + ".png")
	}
	return []byte(e.ID + ".txt")
}

func (h *history) close() error {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.db.Close()
}

func (h *history) add(item clip) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	when := time.Now().UTC()
	e := entry{
		ID:   when.Format(fileTime) + "_" + rand.Text(),
		Kind: item.Kind, Time: when,
	}
	if (item.Kind != "text" && item.Kind != "image") || !e.describe(item.Data) {
		return errors.New("无法记录此剪贴板内容")
	}
	items := make([]entry, 1+len(h.items))
	items[0] = e
	copy(items[1:], h.items)
	keep, total := len(items), h.bytes+e.Bytes
	if err := h.db.Update(func(tx *bolt.Tx) error {
		bucket := tx.Bucket(clipsBucket)
		if err := bucket.Put(e.key(), item.Data); err != nil {
			return err
		}
		var err error
		keep, total, err = pruneOldest(bucket, items, total)
		return err
	}); err != nil {
		return err
	}
	h.items, h.bytes = items[:keep], total
	return nil
}

func pruneOldest(bucket *bolt.Bucket, items []entry, total int64) (int, int64, error) {
	n := len(items)
	for n > maxItems || total > maxTotalBytes {
		n--
		e := items[n]
		if err := bucket.Delete(e.key()); err != nil {
			return n, total, err
		}
		total -= e.Bytes
	}
	return n, total, nil
}

func (h *history) remove(id string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	for index, e := range h.items {
		if id == e.ID {
			if err := h.db.Update(func(tx *bolt.Tx) error {
				return tx.Bucket(clipsBucket).Delete(e.key())
			}); err != nil {
				return err
			}
			h.items = slices.Delete(h.items, index, index+1)
			h.bytes -= e.Bytes
			break
		}
	}
	return nil
}

func (h *history) get(id string) (clip, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, e := range h.items {
		if id == e.ID {
			item := clip{Kind: e.Kind, Width: e.Width, Height: e.Height}
			err := h.db.View(func(tx *bolt.Tx) error {
				item.Data = bytes.Clone(tx.Bucket(clipsBucket).Get(e.key()))
				return nil
			})
			return item, err
		}
	}
	return clip{}, errors.New("这条记录已不存在")
}

type historyView struct {
	Items []entry `json:"items"`
	Total int     `json:"total"`
	Bytes int64   `json:"bytes"`
}

func (h *history) list(kind, query string) (historyView, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	result := historyView{Items: []entry{}, Total: len(h.items), Bytes: h.bytes}
	needle := []byte(strings.ToLower(strings.TrimSpace(query)))
	err := h.db.View(func(tx *bolt.Tx) error {
		bucket := tx.Bucket(clipsBucket)
		for _, e := range h.items {
			if kind != "" && kind != e.Kind {
				continue
			}
			if len(needle) != 0 && (e.Kind != "text" || !bytes.Contains(bytes.ToLower(bucket.Get(e.key())), needle)) {
				continue
			}
			result.Items = append(result.Items, e)
		}
		return nil
	})
	return result, err
}
