package main

import (
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	bolt "go.etcd.io/bbolt"
)

const (
	maxTextBytes    = 1 << 20
	maxImageBytes   = 16 << 20
	maxPixels       = 16_000_000
	duplicateWindow = 2 * time.Minute
	fileTime        = "20060102T150405.000000000"
	historyFile     = "clipboard.db"
)

var clipsBucket = []byte("clips")

type clip struct {
	Kind   string
	Data   []byte
	Width  int
	Height int
	Source string
	Reused bool
}

type entry struct {
	fingerprint uint32
	Source      string    `json:"source"`
	Reused      bool      `json:"reused"`
	Favorite    bool      `json:"favorite"`
	Pinned      bool      `json:"pinned"`
	ID          string    `json:"id"`
	Kind        string    `json:"kind"`
	Time        time.Time `json:"time"`
	Bytes       int64     `json:"bytes"`
	Preview     string    `json:"preview"`
	Width       int       `json:"width"`
	Height      int       `json:"height"`
}

// Only the current page crosses the bridge. Payloads stay in the original v1.0
// bucket. Separate, ordered keys let a repeated copy move without changing ID.
var (
	metadata     = []byte("metadata")
	pinned       = []byte("pinned")
	recent       = []byte("recent")
	ordinary     = []byte("ordinary")
	counters     = []byte("counters")
	statsKey     = []byte("stats")
	missingEntry = errors.New("这条记录已不存在")
)

type totals struct {
	Count    int
	Ordinary int
	Size     int64
}

type history struct {
	mu     sync.Mutex // Serializes policy changes and writers, never held during search.
	db     *bolt.DB
	policy retention
}

func openHistory(dir string) (*history, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	db, err := bolt.Open(filepath.Join(dir, historyFile), 0600, &bolt.Options{Timeout: time.Second})
	if err != nil {
		return nil, err
	}
	if err = migrateHistory(db, dir); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("无法迁移旧历史：%w", err)
	}
	return &history{db: db}, nil
}

func (h *history) close() error { return h.db.Close() }

func stats(tx *bolt.Tx) (t totals, err error) {
	err = json.Unmarshal(tx.Bucket(counters).Get(statsKey), &t)
	return
}

func (t totals) save(tx *bolt.Tx) error {
	data, err := json.Marshal(t)
	if err != nil {
		return err
	}
	return tx.Bucket(counters).Put(statsKey, data)
}

func migrateHistory(db *bolt.DB, dir string) error {
	files, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var imported []string
	err = db.Update(func(tx *bolt.Tx) error {
		first := tx.Bucket(metadata) == nil
		for _, name := range [][]byte{clipsBucket, metadata, recent, pinned, ordinary, counters} {
			if _, err := tx.CreateBucketIfNotExists(name); err != nil {
				return err
			}
		}
		bucket := tx.Bucket(clipsBucket)
		var t totals
		if first {
			// Populate the small indexes once. Never read all PNGs on subsequent starts.
			if err := bucket.ForEach(func(key, data []byte) error {
				e, ok := identifyEntry(string(key))
				if !ok || !e.describe(data) {
					return errors.New("历史数据库中存在无法读取的记录")
				}
				return t.insert(tx, e)
			}); err != nil {
				return err
			}
		} else {
			var err error
			if t, err = stats(tx); err != nil {
				return err
			}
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
				if err := t.insert(tx, e); err != nil {
					return err
				}
			} else if !bytes.Equal(existing, data) {
				return errors.New("旧历史和数据库中有编号相同但内容不同的记录")
			}
			imported = append(imported, path)
		}
		return t.save(tx)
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
	e.fingerprint = crc32.ChecksumIEEE(data)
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
			return strings.Clone(s[:index]) + "…"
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

func (e entry) order() []byte { return []byte(e.Time.UTC().Format(fileTime) + "|" + e.ID) }
func (e entry) group() []byte {
	if e.Pinned {
		return pinned
	}
	return recent
}

const (
	imageFlag byte = 1
	starFlag  byte = 2
)

func (t *totals) insert(tx *bolt.Tx, e entry) error {
	data, err := json.Marshal(e)
	if err != nil {
		return err
	}
	if err = tx.Bucket(metadata).Put([]byte(e.ID), data); err != nil {
		return err
	}
	var flag byte
	if e.Kind == "image" {
		flag |= imageFlag
	}
	if e.Favorite {
		flag |= starFlag
	}
	key := e.order()
	// A short checksum rejects non-matches without re-reading older images.
	// Never merge on a checksum alone.
	if e.fingerprint == 0 {
		e.fingerprint = crc32.ChecksumIEEE(tx.Bucket(clipsBucket).Get(e.key()))
	}
	index := binary.LittleEndian.AppendUint32([]byte{flag}, e.fingerprint)
	if err = tx.Bucket(e.group()).Put(key, index); err != nil {
		return err
	}
	if !e.Pinned && !e.Favorite {
		if err = tx.Bucket(ordinary).Put(key, []byte(e.ID)); err != nil {
			return err
		}
		t.Ordinary++
	}
	t.Count++
	t.Size += e.Bytes
	return nil
}

// Drop index keys only for moves, and the payload as well for real deletions.
func (t *totals) drop(tx *bolt.Tx, e entry, payload bool) error {
	key := e.order()
	if err := tx.Bucket(e.group()).Delete(key); err != nil {
		return err
	}
	if !e.Pinned && !e.Favorite {
		if err := tx.Bucket(ordinary).Delete(key); err != nil {
			return err
		}
		t.Ordinary--
	}
	if payload {
		if err := tx.Bucket(metadata).Delete([]byte(e.ID)); err != nil {
			return err
		}
		if err := tx.Bucket(clipsBucket).Delete(e.key()); err != nil {
			return err
		}
	}
	t.Count--
	t.Size -= e.Bytes
	return nil
}

func lookup(tx *bolt.Tx, id []byte) (e entry, err error) {
	data := tx.Bucket(metadata).Get(id)
	if len(data) == 0 {
		return e, missingEntry
	}
	err = json.Unmarshal(data, &e)
	return
}

func (h *history) get(id string) (item clip, err error) {
	err = h.db.View(func(tx *bolt.Tx) error {
		e, err := lookup(tx, []byte(id))
		if err != nil {
			return err
		}
		item = clip{Kind: e.Kind, Width: e.Width, Height: e.Height, Source: e.Source, Reused: e.Reused,
			Data: bytes.Clone(tx.Bucket(clipsBucket).Get(e.key()))}
		if len(item.Data) == 0 {
			return missingEntry
		}
		return nil
	})
	return
}

func (h *history) update(fn func(*bolt.Tx, *totals) error) error {
	return h.db.Update(func(tx *bolt.Tx) error {
		t, err := stats(tx)
		if err != nil {
			return err
		}
		if err = fn(tx, &t); err != nil {
			return err
		}
		return t.save(tx)
	})
}

func (h *history) add(item clip) error {
	_, err := h.record(item, time.Now())
	return err
}

func (h *history) record(item clip, now time.Time) (entry, error) {
	now = now.UTC()
	e := entry{ID: now.Format(fileTime) + "_" + rand.Text(), Time: now, Kind: item.Kind, Source: item.Source, Reused: item.Reused}
	if (item.Kind != "text" && item.Kind != "image") || !e.describe(item.Data) {
		return entry{}, errors.New("无法记录此剪贴板内容")
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	err := h.update(func(tx *bolt.Tx, t *totals) error {
		found, err := duplicate(tx, e, item.Data)
		if err != nil {
			return err
		}
		if found.ID != "" {
			if err = t.drop(tx, found, false); err != nil {
				return err
			}
			e.ID, e.Favorite, e.Pinned = found.ID, found.Favorite, found.Pinned
			if e.Reused || e.Source == "" {
				e.Source = found.Source
			}
		} else if err = tx.Bucket(clipsBucket).Put(e.key(), item.Data); err != nil {
			return err
		}
		if err = t.insert(tx, e); err != nil {
			return err
		}
		return t.prune(tx, h.policy, now)
	})
	return e, err
}

// Compare actual bytes only for same-kind candidates in a bounded time range.
// This also catches A, B, A and preserves the flags on A.
func duplicate(tx *bolt.Tx, e entry, data []byte) (entry, error) {
	since := []byte(e.Time.Add(-duplicateWindow).Format(fileTime))
	for _, group := range [][]byte{pinned, recent} {
		c := tx.Bucket(group).Cursor()
		for k, v := c.Last(); k != nil && bytes.Compare(k, since) >= 0; k, v = c.Prev() {
			if (v[0]&imageFlag != 0) != (e.Kind == "image") || (len(v) >= 5 && binary.LittleEndian.Uint32(v[1:]) != e.fingerprint) {
				continue
			}
			prev, err := lookup(tx, k[len(fileTime)+1:])
			if err != nil {
				return entry{}, err
			}
			if !prev.Time.After(e.Time) && prev.Bytes == e.Bytes && bytes.Equal(tx.Bucket(clipsBucket).Get(prev.key()), data) {
				return prev, nil
			}
		}
	}
	return entry{}, nil
}

func (h *history) remove(id string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.update(func(tx *bolt.Tx, t *totals) error {
		e, err := lookup(tx, []byte(id))
		if err != nil {
			return err
		}
		return t.drop(tx, e, true)
	})
}

func (h *history) mark(id, flag string, enabled, confirmed bool) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.update(func(tx *bolt.Tx, t *totals) error {
		e, err := lookup(tx, []byte(id))
		if err != nil {
			return err
		}
		if err = t.drop(tx, e, false); err != nil {
			return err
		}
		switch flag {
		case "favorite":
			e.Favorite = enabled
		case "pinned":
			e.Pinned = enabled
		default:
			return errors.New("无效的标记")
		}
		if err = t.insert(tx, e); err != nil {
			return err
		}
		now := time.Now()
		if !confirmed && t.toRemove(tx, h.policy, now) > 0 {
			return errConfirmPrune
		}
		return t.prune(tx, h.policy, now)
	})
}
