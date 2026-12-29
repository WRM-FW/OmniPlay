package app

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"douyin/internal/bili"
	"douyin/internal/media"
)

// newBiliBackgroundApp plays every Bilibili video in a fake player, once a
// value comes from gate when there is one.
func newBiliBackgroundApp(gate chan struct{}) (*app, *[]*fakeHGVideoPlayer) {
	a, svc := newTestBrowserApp()
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	a.now = func() time.Time { return now }
	a.volume = 0.8
	svc.detailFn = func(_ context.Context, bvid string) (bili.VideoDetail, error) {
		return bili.VideoDetail{
			Video: bili.Video{BVID: bvid, Title: bvid, CID: 1, Duration: 100 * time.Second},
			Pages: []bili.Page{{CID: 1, Part: "正片"}},
		}, nil
	}
	svc.playURLFn = func(_ context.Context, bvid string, _ int64, _ int) (bili.Playback, error) {
		return bili.Playback{URL: "https://example.com/" + bvid + ".mp4", Duration: 100 * time.Second}, nil
	}
	var opened []*fakeHGVideoPlayer
	a.openBiliStream = func(ctx context.Context, _ string, _ media.StreamOptions, _ bool) (players, error) {
		if gate != nil {
			select {
			case <-gate:
			case <-ctx.Done():
				return players{}, ctx.Err()
			}
		}
		fp := &fakeHGVideoPlayer{dur: 100 * time.Second}
		a.post(func() { opened = append(opened, fp) })
		return players{vp: fp}, nil
	}
	a.setBrowserMode(true)
	return a, &opened
}

// A Bilibili video still loading as another Bilibili tab shows plays in its
// own tab, at that tab's volume, and leaves the shown one alone (#1572).
func TestBrowserTabsBiliLoadsInBackground(t *testing.T) {
	t.Parallel()
	gate := make(chan struct{})
	a, _ := newBiliBackgroundApp(gate)
	loading := a.openModeBrowserTab(modeBili, false)
	a.biliOpenVideo(bili.Video{BVID: "BV_A", Title: "A", CID: 1})
	b := loading.bili
	shown := a.openModeBrowserTab(modeBili, false)
	loading.muted = true
	if a.bili != shown.bili || a.bili == b {
		t.Fatal("the second tab should have a session of its own")
	}
	close(gate)
	waitPosted(t, a, func() bool { return b.player != nil && !b.player.loading && b.player.pl.vp != nil })
	fp, ok := b.player.pl.vp.(*fakeHGVideoPlayer)
	if !ok || fp.closed || !fp.playing || b.player.errMsg != "" {
		t.Fatalf("background video did not play: vp=%v err=%q", b.player.pl.vp, b.player.errMsg)
	}
	if !fp.muted {
		t.Fatal("a muted tab's video came on with sound")
	}
	if a.bili != shown.bili || a.bili.player != nil {
		t.Fatal("the shown tab changed")
	}
}

// What the tab waits for goes with it once it closes.
func TestBrowserTabsClosedTabDropsLoadingVideo(t *testing.T) {
	t.Parallel()
	gate := make(chan struct{})
	a, opened := newBiliBackgroundApp(nil)
	a.openBiliStream = func(context.Context, string, media.StreamOptions, bool) (players, error) {
		<-gate // deaf to the cancel, as a stream just opened is
		fp := &fakeHGVideoPlayer{dur: 100 * time.Second}
		a.post(func() { *opened = append(*opened, fp) })
		return players{vp: fp}, nil
	}
	loading := a.openModeBrowserTab(modeBili, false)
	a.biliOpenVideo(bili.Video{BVID: "BV_A", Title: "A", CID: 1})
	a.openModeBrowserTab(modeBili, false)
	a.closeBrowserTab(loading.id)
	close(gate)
	waitPosted(t, a, func() bool { return len(*opened) == 1 && (*opened)[0].closed })
}

// A background Bilibili video that ends plays the next part in its own
// tab, and one that fails opens again where it last played.
func TestBrowserTabsBiliAdvancesBehindBiliTab(t *testing.T) {
	t.Parallel()
	a, svc := newTestBrowserApp()
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	a.now = func() time.Time { return now }
	a.biliAutoNext = true
	svc.playURLFn = func(_ context.Context, bvid string, _ int64, _ int) (bili.Playback, error) {
		return bili.Playback{URL: "https://example.com/" + bvid + ".mp4", Duration: 60 * time.Second}, nil
	}
	a.openBiliStream = func(_ context.Context, url string, _ media.StreamOptions, _ bool) (players, error) {
		return players{vp: &fakeHGVideoPlayer{url: url, dur: 60 * time.Second}}, nil
	}
	a.setBrowserMode(true)
	tab := a.openModeBrowserTab(modeBili, false)
	b := tab.bili
	b.player = &biliPlayer{
		video:  bili.Video{BVID: "BV1"},
		detail: bili.VideoDetail{Pages: []bili.Page{{CID: 1}, {CID: 2}}},
		pl:     players{vp: &fakeHGVideoPlayer{playing: true, pos: 60 * time.Second, dur: 60 * time.Second, err: io.EOF}},
	}
	shown := a.openModeBrowserTab(modeBili, false)
	a.browserTickBackgroundTabs(now.Add(time.Second))
	waitPosted(t, a, func() bool { return b.player.partIdx == 1 && b.player.pl.vp != nil })
	if a.bili != shown.bili || a.bili.player != nil || !b.player.pl.vp.Playing() {
		t.Fatal("the next part should play in its own tab")
	}

	// Failing there, it opens again where it was, and is followed on.
	tick, part := 1, b.player.pl.vp.(*fakeHGVideoPlayer)
	at := func(fp *fakeHGVideoPlayer, pos time.Duration, err error) {
		fp.pos, fp.err = pos, err
		tick++
		a.browserTickBackgroundTabs(now.Add(time.Duration(tick) * time.Second))
	}
	at(part, 9*time.Second, nil)
	at(part, 10*time.Second, nil)
	at(part, 10*time.Second, errors.New("connection reset"))
	waitPosted(t, a, func() bool { return b.player.pl.vp != nil && b.player.pl.vp != part })
	again := b.player.pl.vp.(*fakeHGVideoPlayer)
	if len(again.seeks) != 1 || again.seeks[0] != 10*time.Second {
		t.Fatalf("reopened at %v, want 10s", again.seeks)
	}
	at(again, 12*time.Second, nil)
	if b.player.lastAt != 12*time.Second {
		t.Fatalf("after the seek the tab stays at %v, want 12s", b.player.lastAt)
	}
}
