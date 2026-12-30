//go:build windows || ((linux || darwin) && cgo)

package main

import (
	"bytes"
	"image/png"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestPreviewTransport(t *testing.T) {
	a := &App{history: testHistory(t), ready: make(chan struct{})}
	close(a.ready)
	data := samplePNG(t, 1200, 600)
	item, err := a.history.record(clip{Kind: "image", Data: data}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/preview/", "/thumb/", "/thumb/../", "/unknown/"} {
		rr := httptest.NewRecorder()
		a.image(rr, httptest.NewRequest(http.MethodGet, path+item.ID, nil))
		if path != "/preview/" && path != "/thumb/" {
			if rr.Code != 404 {
				t.Fatalf("path %s accepted", path)
			}
			continue
		}
		if rr.Code != 200 || rr.Header().Get("Cache-Control") != "no-store" || rr.Header().Get("Content-Type") != "image/png" {
			t.Fatal(rr.Result().Status)
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(rr.Body.Bytes()))
		if err != nil || path == "/preview/" && !bytes.Equal(data, rr.Body.Bytes()) || path == "/thumb/" && cfg.Width != 480 {
			t.Fatalf("wrong response %s %v", path, err)
		}
	}
	if err := a.OpenProjectLink("unknown"); err == nil {
		t.Fatal("accepted unknown project link")
	}
}
