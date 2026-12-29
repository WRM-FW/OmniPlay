package app

import (
	"douyin/internal/bili"
	"douyin/internal/hub"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func checkModeView(t *testing.T, a *app, mode appMode, full, theater bool) {
	t.Helper()
	if a.mode != mode || a.fullScreen() != full || a.theater != theater {
		t.Fatalf("got %v fullscreen=%v theater=%v, want %v fullscreen=%v theater=%v", a.mode, a.fullScreen(), a.theater, mode, full, theater)
	}
}

func TestModeMemoryTheaterAndFullscreen(t *testing.T) {
	t.Parallel()
	a, tt, _ := newBiliTestApp(t, &stubBiliService{})
	a.switchMode(modeBili)
	a.biliOpenLive(bili.LiveRoom{RoomID: 123})
	lp := a.bili.live
	waitUntil(t, a, tt, "live playing", func() bool { return lp.pl.vp != nil })
	a.theater = true
	a.setFullScreen(true)
	a.switchMode(modeDouyin)
	checkModeView(t, a, modeDouyin, false, false)
	a.switchMode(modeBili)
	checkModeView(t, a, modeBili, true, true)
	waitUntil(t, a, tt, "live reopened", func() bool { return lp.pl.vp != nil })
	a.switchMode(modeDouyin)
	checkModeView(t, a, modeDouyin, false, false)
	a.bili.stack = nil
	a.switchMode(modeBili)
	checkModeView(t, a, modeBili, false, false)
	a.hubOpenNative(hub.Bili, "other videos")
	checkModeView(t, a, modeBili, false, false)
	if top := a.bili.top(); top == nil || top.kind != biliPageSearch {
		t.Fatal("search did not open")
	}
	a.setFullScreen(true)
	a.hubOpenNative(hub.Bili, "same mode search")
	checkModeView(t, a, modeBili, false, false)
}

func TestModeMemoryShortFeeds(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	dy, tik := stub("推荐", 1), stub("TikTok", 1)
	a := withRoots(&app{pages: []*page{dy}, paused: true})
	a.setFullScreen(true)
	a.switchMode(modeTikTok)
	checkModeView(t, a, modeTikTok, false, false)
	a.pages = append(a.pages, tik)
	a.theater = true
	a.switchMode(modeDouyin)
	checkModeView(t, a, modeDouyin, true, true)
	if a.cur() != dy || !a.paused {
		t.Fatal("lost Douyin feed or pause")
	}
	a.setFullScreen(false)
	a.switchMode(modeTikTok)
	checkModeView(t, a, modeTikTok, false, true)
	if a.cur() != tik || a.paused {
		t.Fatal("lost TikTok feed or inherited pause")
	}
	a.switchMode(modeDouyin)
	checkModeView(t, a, modeDouyin, false, false)
}

func TestModeMemoryBiliLiveAndLocal(t *testing.T) {
	t.Parallel()
	a, tt, _ := newBiliTestApp(t, &stubBiliService{})
	a.switchMode(modeBili)
	a.biliOpenLive(bili.LiveRoom{RoomID: 123})
	lp := a.bili.live
	waitUntil(t, a, tt, "live playing", func() bool { return lp.pl.vp != nil })
	a.theater = true
	a.switchMode(modeDouyin)
	if lp.pl.vp != nil {
		t.Fatal("live stream still open")
	}
	a.switchMode(modeBili)
	checkModeView(t, a, modeBili, false, true)
	waitUntil(t, a, tt, "live reopened", func() bool { return lp.pl.vp != nil && lp.pl.vp.Playing() })
	path := filepath.Join(t.TempDir(), "offline.mp4")
	if err := os.WriteFile(path, []byte("stub"), 0600); err != nil {
		t.Fatal(err)
	}
	a.biliPlayLocalFile(path, "offline", "", "local")
	bp := a.bili.player
	waitUntil(t, a, tt, "local playing", func() bool { return bp.pl.vp != nil })
	bp.pl.vp.(*fakeVideoPlayer).setPos(18 * time.Second)
	a.biliTogglePlay()
	a.setFullScreen(true)
	a.switchMode(modeDouyin)
	a.switchMode(modeBili)
	checkModeView(t, a, modeBili, true, true)
	waitUntil(t, a, tt, "local reopened", func() bool { return bp.pl.vp != nil })
	if bp.pl.vp.Playing() || bp.currentPos() != 18*time.Second {
		t.Fatalf("local returned playing=%v at %v", bp.pl.vp.Playing(), bp.currentPos())
	}
}
