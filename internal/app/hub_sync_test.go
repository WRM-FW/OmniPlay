package app

import (
	"douyin/internal/bili"
	"douyin/internal/hub"
	"testing"
	"time"
)

func TestHubBiliProgressThrottleAndFinish(t *testing.T) {
	a := newHubApp(t)
	t.Cleanup(func() { _ = a.hub.Flush() })
	a.ensureBili()

	dur := 2 * time.Minute
	vp := &fakeVideoPlayer{playing: true, pos: 5 * time.Second, dur: dur}
	bp := &biliPlayer{
		video: bili.Video{
			AID:      101,
			BVID:     "BV1sync12345",
			CID:      202,
			Title:    "B站进度同步测试",
			Owner:    bili.Author{Name: "UP主"},
			Duration: dur,
		},
		pl: players{vp: vp},
	}
	a.bili.player = bp

	// Simulate 60fps playback ticks within the throttle window: Hub should only
	// be written once on the first tick, not on every frame.
	startRev := a.hubRev
	for i := range 60 {
		at := 5*time.Second + time.Duration(i)*16*time.Millisecond
		vp.pos = at
		a.biliTick(bp, at, dur)
	}
	if got := a.hubRev - startRev; got != 1 {
		t.Fatalf("60 rapid ticks caused %d hub writes, want 1", got)
	}

	// Once biliProgressReportInterval elapses, the next non-forced tick writes.
	bp.lastHubWall = time.Now().Add(-biliProgressReportInterval - time.Second)
	vp.pos = 25 * time.Second
	a.biliTick(bp, 25*time.Second, dur)
	if got := a.hubRev - startRev; got != 2 {
		t.Fatalf("after interval elapsed, hub writes = %d, want 2", got)
	}

	// Reaching the end of the video must force-report completion to Hub so the
	// card shows 已看完 instead of staying at the last throttled timestamp.
	vp.pos = dur - 100*time.Millisecond
	a.biliTick(bp, dur-100*time.Millisecond, dur)
	if !bp.finished {
		t.Fatal("expected bp.finished = true at end of playback")
	}
	items := a.hub.Recent(0)
	if len(items) != 1 {
		t.Fatalf("hub items = %+v, want 1", items)
	}
	it := items[0]
	if it.Source != hub.Bili || it.ID != "BV1sync12345" {
		t.Fatalf("unexpected item = %+v", it)
	}
	if it.Duration != dur || it.Progress != dur {
		t.Fatalf("finished item duration=%v progress=%v, want both %v", it.Duration, it.Progress, dur)
	}
	if txt := hubProgressText(it); txt != "已看完" {
		t.Fatalf("hubProgressText = %q, want 已看完", txt)
	}
}
