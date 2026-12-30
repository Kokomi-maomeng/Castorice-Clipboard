package main

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	bolt "go.etcd.io/bbolt"
)

type historyQuery struct {
	Companion bool   `json:"companion"` // separate cancellation for the second column
	Kind      string `json:"kind"`
	Query     string `json:"query"`
	Start     int64  `json:"start"` // local minute boundaries sent as UTC epoch milliseconds
	End       int64  `json:"end"`   // exclusive
	Page      int    `json:"page"`
	Size      int    `json:"size"`
}

type historyView struct {
	Items   []entry `json:"items"`
	Total   int     `json:"total"`
	Matched int     `json:"matched"`
	Page    int     `json:"page"`
	Bytes   int64   `json:"bytes"`
}

// A query owns one scratch buffer. Long runs of identical characters should
// not turn a failed substring search into nested loops over the entire text.
type textMatcher struct {
	needle  []byte
	fold    bool
	scratch []byte
}

func (m *textMatcher) matches(data []byte) bool {
	if bytes.Contains(data, m.needle) {
		return true
	}
	if !m.fold {
		return false
	}
	out := m.scratch[:0]
	for len(data) > 0 {
		if b := data[0]; b < utf8.RuneSelf {
			if b >= 'A' && b <= 'Z' {
				b += 'a' - 'A'
			}
			out = append(out, b)
			data = data[1:]
		} else {
			r, n := utf8.DecodeRune(data)
			out = utf8.AppendRune(out, unicode.ToLower(r))
			data = data[n:]
		}
	}
	m.scratch = out
	return bytes.Contains(out, m.needle)
}

func (h *history) list(kind, query string) (historyView, error) {
	return h.page(context.Background(), historyQuery{Kind: kind, Query: query, Page: 1, Size: 100})
}

func (h *history) page(ctx context.Context, q historyQuery) (historyView, error) {
	switch q.Kind {
	case "", "text", "image", "favorite":
	default:
		return historyView{}, errors.New("无效的筛选条件")
	}
	if (q.Size != 50 && q.Size != 100 && q.Size != 200 && q.Size != 500) || q.Page < 1 || len(q.Query) > 2048 {
		return historyView{}, errors.New("请检查页码、每页条数和搜索内容")
	}
	var lower, upper []byte
	if q.Start != 0 || q.End != 0 {
		if q.Start < 0 || q.End <= q.Start || q.End > 253402300799999 {
			return historyView{}, errors.New("请检查筛选时间")
		}
		lower = []byte(time.UnixMilli(q.Start).UTC().Format(fileTime))
		upper = []byte(time.UnixMilli(q.End).UTC().Format(fileTime))
	}
	needle := strings.ToLower(strings.TrimSpace(q.Query))
	matcher := textMatcher{needle: []byte(needle), fold: strings.ToUpper(needle) != needle}
	var key []byte
	v := historyView{Items: make([]entry, 0, q.Size)}
	err := h.db.View(func(tx *bolt.Tx) error {
		t, err := stats(tx)
		if err != nil {
			return err
		}
		v.Total, v.Bytes = t.Count, t.Size
		v.Page = min(q.Page, max(1, (t.Count+q.Size-1)/q.Size))
		offset := (v.Page - 1) * q.Size
		all := q.Kind == "" && len(lower) == 0 && needle == ""
		// Order, kind and star are all in the index. Decode at most one page
		// of JSON, even for a time range spanning many thousands of entries.
		payloads := tx.Bucket(clipsBucket).Cursor()
		for _, name := range [][]byte{pinned, recent} {
			c := tx.Bucket(name).Cursor()
			k, f := c.Last()
			if upper != nil {
				if key, _ := c.Seek(upper); key != nil {
					k, f = c.Prev()
				} else {
					k, f = c.Last()
				}
			}
			for ; k != nil && bytes.Compare(k, lower) >= 0; k, f = c.Prev() {
				if err := ctx.Err(); err != nil {
					return err
				}
				image := f[0]&imageFlag != 0
				if (q.Kind == "image" && !image) || (q.Kind == "text" && image) || (q.Kind == "favorite" && f[0]&starFlag == 0) {
					continue
				}
				id := k[len(fileTime)+1:]
				if needle != "" {
					if image {
						continue
					}
					key = append(append(key[:0], id...), ".txt"...)
					actual, content := payloads.Seek(key)
					if !bytes.Equal(actual, key) || !matcher.matches(content) {
						continue
					}
				}
				v.Matched++
				if v.Matched <= offset || len(v.Items) >= q.Size {
					continue
				}
				e, err := lookup(tx, id)
				if err != nil {
					return err
				}
				v.Items = append(v.Items, e)
				if all && len(v.Items) == q.Size {
					v.Matched = t.Count
					return nil
				}
			}
		}
		return nil
	})
	// A deletion can empty the last filtered page while the window is open.
	if err == nil && v.Page > 1 && len(v.Items) == 0 {
		q.Page = max(1, (v.Matched+q.Size-1)/q.Size)
		return h.page(ctx, q)
	}
	return v, err
}
