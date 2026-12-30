package main

import (
	"bytes"
	"errors"
	"fmt"
	"time"

	bolt "go.etcd.io/bbolt"
)

var errConfirmPrune = errors.New("需要确认清理历史")

type retention struct {
	Age   int    `json:"age"`
	Unit  string `json:"unit"`
	Count int    `json:"count"`
}

func (p retention) validate() error {
	maxAge := map[string]int{"day": 3650, "week": 520, "month": 120, "year": 10}[p.Unit]
	if maxAge == 0 || p.Age < 0 || p.Age > maxAge {
		return fmt.Errorf("留存时长超出范围，当前单位最多可填 %d", maxAge)
	}
	if p.Count < 0 || p.Count > 100000 {
		return errors.New("留存条数应在 1 到 100000 之间，或选择不限")
	}
	return nil
}

// Month and year limits use local calendar time. Clamp March 31 minus one
// month to the last day of February instead of rolling forward into March.
func (p retention) cutoff(now time.Time) []byte {
	if p.Age == 0 {
		return nil
	}
	local := now.Local()
	var cutoff time.Time
	switch p.Unit {
	case "day":
		cutoff = local.AddDate(0, 0, -p.Age)
	case "week":
		cutoff = local.AddDate(0, 0, -7*p.Age)
	case "month", "year":
		months := p.Age
		if p.Unit == "year" {
			months *= 12
		}
		first := local.AddDate(0, -months, 1-local.Day())
		last := first.AddDate(0, 1, -1)
		cutoff = first.AddDate(0, 0, min(local.Day(), last.Day())-1)
	default:
		return nil
	}
	return []byte(cutoff.UTC().Format(fileTime))
}

func (t totals) toRemove(tx *bolt.Tx, p retention, now time.Time) int {
	n := 0
	if p.Age > 0 {
		cutoff := p.cutoff(now)
		c := tx.Bucket(ordinary).Cursor()
		for k, _ := c.First(); k != nil && bytes.Compare(k, cutoff) < 0; k, _ = c.Next() {
			n++
		}
	}
	if p.Count > 0 {
		n = max(n, t.Ordinary-p.Count)
	}
	return n
}

func (t *totals) prune(tx *bolt.Tx, p retention, now time.Time) error {
	n := t.toRemove(tx, p, now)
	for range n {
		// Re-seek after each deletion. A cursor becomes invalid when keys move.
		_, id := tx.Bucket(ordinary).Cursor().First()
		e, err := lookup(tx, id)
		if err != nil {
			return err
		}
		if err = t.drop(tx, e, true); err != nil {
			return err
		}
	}
	return nil
}

func (h *history) countPrunable(p retention, now time.Time) (int, error) {
	var count int
	err := h.db.View(func(tx *bolt.Tx) error {
		t, err := stats(tx)
		if err != nil {
			return err
		}
		count = t.toRemove(tx, p, now)
		return nil
	})
	return count, err
}

// Serialize confirmation, settings persistence and the prune against new captures.
func (h *history) configure(p retention, confirmed int, save func() error) (int, error) {
	if err := p.validate(); err != nil {
		return 0, err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.configureLocked(p, confirmed, save)
}

func (h *history) configureLocked(p retention, confirmed int, save func() error) (int, error) {
	now := time.Now()
	n, err := h.countPrunable(p, now)
	if err != nil {
		return 0, err
	}
	if confirmed >= 0 && n != confirmed {
		return n, errConfirmPrune
	}
	if save != nil {
		if err = save(); err != nil {
			return 0, err
		}
	}
	if n > 0 {
		err = h.update(func(tx *bolt.Tx, t *totals) error { return t.prune(tx, p, now) })
		if err != nil {
			return 0, err
		}
	}
	h.policy = p
	return n, nil
}

func (h *history) expire() (int, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.policy.Age == 0 {
		return 0, nil
	}
	return h.configureLocked(h.policy, -1, nil)
}
