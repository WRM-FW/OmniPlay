package app

import (
	"bytes"
	"douyin/internal/dy"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestOrbitFastCacheSavesUnseenRingAndRestoresInstantly(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	orbitPage := &page{title: "精选", grid: true}
	for i := range 16 {
		orbitPage.list = append(orbitPage.list, &slot{
			v: dy.Video{ID: fmt.Sprintf("v%d", i), Desc: fmt.Sprintf("视频 %d", i)},
		})
	}
	a := &app{
		cacheDir:   dir,
		orbitPicks: orbitPage,
		orbit:      orbitState{source: orbitPicks, offset: 0},
	}
	a.saveOrbitCache()

	// Wait for async atomic write to land.
	cachePath := a.orbitCachePath()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(cachePath); err == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	// Next launch loads the unseen second ring (v8..v15) immediately.
	next := &app{
		cacheDir:   dir,
		orbitPicks: &page{title: "精选", grid: true},
		orbit:      orbitState{source: orbitPicks},
	}
	next.loadOrbitCache()
	if len(next.orbitPicks.list) != orbitRing {
		t.Fatalf("loaded %d cached videos, want %d", len(next.orbitPicks.list), orbitRing)
	}
	if got := next.orbitPicks.list[0].v.ID; got != "v8" {
		t.Fatalf("first cached video is %s, want v8 (next unseen ring)", got)
	}
	if !next.orbitPicks.list[0].cached {
		t.Fatal("cached slot must be marked cached=true for PlayURL refresh")
	}
}

func waitCoverFile(t testing.TB, path string) {
	t.Helper()
	deadline := time.Now().Add(giveUp)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(path); err == nil {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("cover cache did not write %s", path)
}

func TestImagesDiskCoverCacheAndPrune(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	var buf bytes.Buffer
	_ = png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 120, 120)))

	var fetches atomic.Int32
	done := make(chan func(), 16)
	im1 := newImages(func(url string) ([]byte, error) {
		fetches.Add(1)
		return buf.Bytes(), nil
	}, func(fn func()) { done <- fn })
	im1.cacheDir = dir

	im1.getSized("https://example.com/c1.png", coverEdge)
	(<-done)()
	if fetches.Load() != 1 {
		t.Fatalf("first load fetches=%d, want 1", fetches.Load())
	}

	waitCoverFile(t, coverCacheFile(dir, "https://example.com/c1.png", coverEdge))

	// Second images instance with the same cacheDir serves from disk without fetching.
	im2 := newImages(func(url string) ([]byte, error) {
		fetches.Add(1)
		return buf.Bytes(), nil
	}, func(fn func()) { done <- fn })
	im2.cacheDir = dir

	im2.getSized("https://example.com/c1.png", coverEdge)
	(<-done)()
	if fetches.Load() != 1 {
		t.Fatalf("second load hit network: fetches=%d, want 1", fetches.Load())
	}
	if im2.getSized("https://example.com/c1.png", coverEdge) == nil {
		t.Fatal("disk-cached bitmap not loaded")
	}

	// Prune keeps only the newest keep files.
	for i := range 10 {
		p := filepath.Join(dir, fmt.Sprintf("f%d.img", i))
		_ = os.WriteFile(p, []byte("x"), 0o644)
		mt := time.Now().Add(time.Duration(i) * time.Second)
		_ = os.Chtimes(p, mt, mt)
	}
	pruneCoverCache(dir, 4)
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 4 {
		t.Fatalf("after prune: %d files, want 4", len(entries))
	}
}
