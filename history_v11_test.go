package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	bolt "go.etcd.io/bbolt"
)

func testHistory(t testing.TB) *history {
	t.Helper()
	h, err := openHistory(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = h.close() })
	return h
}
func textAt(t testing.TB, h *history, value string, when time.Time) entry {
	t.Helper()
	e, err := h.record(clip{Kind: "text", Data: []byte(value), Source: "Editor"}, when)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestDedupWindowSourceAndReopen(t *testing.T) {
	dir := t.TempDir()
	h, err := openHistory(dir)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	a := textAt(t, h, "A", now)
	if err := h.mark(a.ID, "favorite", true, false); err != nil {
		t.Fatal(err)
	}
	textAt(t, h, "B", now.Add(time.Second))
	item, err := h.get(a.ID)
	if err != nil {
		t.Fatal(err)
	}
	item.Reused = true
	same, err := h.record(item, now.Add(duplicateWindow))
	if err != nil || same.ID != a.ID || !same.Favorite || same.Source != "Editor" {
		t.Fatalf("short reuse %v %v", same, err)
	}
	if err := h.mark(a.ID, "pinned", true, false); err != nil {
		t.Fatal(err)
	}
	if err = h.close(); err != nil {
		t.Fatal(err)
	}
	h, err = openHistory(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer h.close()
	next, err := h.record(item, now.Add(24*time.Hour))
	if err != nil || next.ID == a.ID || next.Favorite || next.Pinned {
		t.Fatalf("next day %v %v", next, err)
	}
	v, err := h.list("", "")
	if err != nil || v.Total != 3 || v.Bytes != 3 || v.Items[0].ID != a.ID || !v.Items[0].Reused || !v.Items[0].Time.Equal(same.Time) || v.Items[1].ID != next.ID {
		t.Fatalf("order or metadata after restart %+v %v", v, err)
	}
	if err = h.mark(a.ID, "pinned", false, false); err != nil {
		t.Fatal(err)
	}
	v, _ = h.list("favorite", "a")
	if v.Matched != 1 || v.Items[0].ID != a.ID {
		t.Fatal("favorite + search did not persist")
	}
	var buf bytes.Buffer
	if err = png.Encode(&buf, image.NewGray(image.Rect(0, 0, 3, 2))); err != nil {
		t.Fatal(err)
	}
	for i := range 3 {
		if _, err = h.record(clip{Kind: "image", Data: buf.Bytes()}, now.Add(time.Duration(i)*time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	v, _ = h.list("image", "")
	if v.Matched != 1 {
		t.Fatal("repeated PNG not merged")
	}
}

func TestPruneConfirmationAndProtection(t *testing.T) {
	h := testHistory(t)
	now := time.Now().Add(-time.Minute)
	ids := make([]string, 8)
	for i := range ids {
		ids[i] = textAt(t, h, fmt.Sprintf("v%d", i), now.AddDate(0, 0, i-7)).ID
	}
	if err := h.mark(ids[0], "favorite", true, false); err != nil {
		t.Fatal(err)
	}
	if err := h.mark(ids[1], "pinned", true, false); err != nil {
		t.Fatal(err)
	}
	policy := retention{Age: 4, Unit: "day", Count: 3}
	if n, err := h.configure(policy, 0, nil); n != 3 || !errors.Is(err, errConfirmPrune) {
		t.Fatal(n, err)
	}
	if _, err := h.configure(policy, 3, func() error { return os.ErrPermission }); err == nil {
		t.Fatal("ignored settings write error")
	}
	if v, _ := h.list("", ""); v.Total != 8 {
		t.Fatal("cleaned before confirmation")
	}
	if n, err := h.configure(policy, 3, nil); n != 3 || err != nil {
		t.Fatal(n, err)
	}
	for i, id := range ids {
		_, err := h.get(id)
		if (err != nil) != (i >= 2 && i <= 4) {
			t.Fatal("retention mismatch", i, err)
		}
	}
	if err := h.mark(ids[0], "favorite", false, false); !errors.Is(err, errConfirmPrune) {
		t.Fatal("unprotect must warn")
	}
	if err := h.mark(ids[0], "favorite", false, true); err != nil {
		t.Fatal(err)
	}
	if _, err := h.get(ids[0]); !errors.Is(err, missingEntry) {
		t.Fatal("expired unprotected item survived")
	}
	textAt(t, h, "fresh", now.Add(30*time.Second))
	if _, err := h.get(ids[5]); err == nil {
		t.Fatal("count not enforced on new copy")
	}
	if n, err := h.configure(retention{Age: 1, Unit: "day"}, -1, nil); n != 1 || err != nil {
		t.Fatal(n, err)
	}
	if v, _ := h.list("", ""); v.Total != 3 || v.Items[0].ID != ids[1] {
		t.Fatal("age limit did not protect pinned item")
	}
}

func TestCalendarAndInvalidLimits(t *testing.T) {
	for unit, limit := range map[string]int{"day": 3650, "week": 520, "month": 120, "year": 10} {
		if (retention{Unit: unit, Age: limit, Count: 100000}).validate() != nil {
			t.Fatal(unit)
		}
		for _, p := range []retention{{Unit: unit, Age: limit + 1}, {Unit: unit, Age: -1}, {Unit: unit, Count: 100001}, {Unit: unit, Count: -1}, {Unit: "bad"}} {
			if p.validate() == nil {
				t.Fatal("accepted invalid retention", p)
			}
		}
	}
	for _, tc := range []struct{ unit, from, to string }{{"month", "2024-03-31", "2024-02-29"}, {"year", "2024-02-29", "2023-02-28"}, {"week", "2025-01-01", "2024-12-25"}} {
		from, _ := time.ParseInLocation("2006-01-02", tc.from, time.Local)
		want, _ := time.ParseInLocation("2006-01-02", tc.to, time.Local)
		if string((retention{Age: 1, Unit: tc.unit}).cutoff(from)) != want.UTC().Format(fileTime) {
			t.Fatal(tc)
		}
	}
	path := filepath.Join(t.TempDir(), "settings.json")
	prefs := preferences{CloseAction: "exit", Color: "cyan", Theme: "dark", Retention: retention{Age: 9, Unit: "week", Count: 1000}}
	if err := writePreferences(path, prefs); err != nil || readPreferences(path) != prefs {
		t.Fatal("settings round trip", err)
	}
	if err := os.WriteFile(path, []byte(`{"retention":{"age":99999999,"unit":"year","count":2}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if got := readPreferences(path); got != defaults() {
		t.Fatal("invalid settings must not delete history", got)
	}
}

func TestMinuteAndPagination(t *testing.T) {
	h := testHistory(t)
	start := time.Now().UTC().Truncate(time.Minute)
	for i := range 103 {
		textAt(t, h, fmt.Sprintf("笔记 ÅBC %03d", i), start.Add(time.Duration(i)*time.Second))
	}
	q := historyQuery{Size: 50, Page: 2, Kind: "text", Query: "åbc", Start: start.UnixMilli(), End: start.Add(time.Minute).UnixMilli()}
	v, err := h.page(context.Background(), q)
	if err != nil || v.Total != 103 || v.Matched != 60 || len(v.Items) != 10 || !v.Items[9].Time.Equal(start) {
		t.Fatal(v.Total, v.Matched, len(v.Items), err)
	}
	q.Query = "笔记"
	q.Page = 999999999
	if v, err = h.page(context.Background(), q); err != nil || v.Page != 2 {
		t.Fatal(v.Page, err)
	}
	q.Size = 99999999
	if _, err = h.page(context.Background(), q); err == nil {
		t.Fatal("unbounded page")
	}
	q.Size = 50
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = h.page(canceled, q); !errors.Is(err, context.Canceled) {
		t.Fatal("stale query did not stop", err)
	}
}

func TestV10DatabaseIsIndexedWithoutLoss(t *testing.T) {
	dir := t.TempDir()
	db, err := bolt.Open(filepath.Join(dir, historyFile), 0600, nil)
	if err != nil {
		t.Fatal(err)
	}
	stamp := time.Now().UTC().Format(fileTime)
	if err = db.Update(func(tx *bolt.Tx) error {
		b, err := tx.CreateBucket(clipsBucket)
		if err != nil {
			return err
		}
		return b.Put([]byte(stamp+"_old.txt"), []byte("原文。\n"))
	}); err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	h, err := openHistory(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer h.close()
	v, err := h.list("", "")
	if err != nil || v.Total != 1 || v.Items[0].Preview != "原文。\n" || v.Items[0].Source != "" {
		t.Fatal(v, err)
	}
}

func BenchmarkPagedHistory(b *testing.B) {
	h := testHistory(b)
	when := time.Now().Add(-7 * 24 * time.Hour)
	for batch := range 100 {
		err := h.update(func(tx *bolt.Tx, t *totals) error {
			for i := range 1000 {
				stamp := when.Add(time.Duration(batch*1000+i) * time.Second)
				e := entry{ID: stamp.UTC().Format(fileTime) + "_bench", Kind: "text", Time: stamp}
				data := []byte(fmt.Sprintf("Example %d %s", i, strings.Repeat("文", 20)))
				if !e.describe(data) {
					b.Fatal("fixture")
				}
				if err := tx.Bucket(clipsBucket).Put(e.key(), data); err != nil {
					return err
				}
				if err := t.insert(tx, e); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			b.Fatal(err)
		}
	}
	for _, task := range []historyQuery{{Size: 100, Page: 1}, {Size: 100, Page: 1000}, {Size: 100, Page: 1, Query: "example 123"}} {
		b.Run(fmt.Sprintf("page%d-search%t", task.Page, task.Query != ""), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				v, err := h.page(context.Background(), task)
				if err != nil || v.Total != 100000 || len(v.Items) != 100 {
					b.Fatal(err)
				}
			}
		})
	}
}
