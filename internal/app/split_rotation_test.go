package app

import (
	"testing"
	"github.com/egoist/mygo/ui"
)

func TestSplitRotationFollowsBiliVideo(t *testing.T) {
	t.Parallel()
	a, tt := newBiliPlayingApp(t, &stubBiliService{})
	waitUntil(t, a, tt, "stream ready", func() bool { return a.bili.player.pl.vp != nil })
	vp := a.bili.player.pl.vp
	tt.Frame()
	tt.Key(0, ui.KeyR)
	tt.Frame()
	want := orientation{turns: 1}
	check := func(where string, surface *nativeSurface) {
		t.Helper()
		if got := surface.orientationOf(vp); got != want {
			t.Fatalf("%s: orientation = %+v, want %+v", where, got, want)
		}
	}
	check("before split", &a.mainVideo)
	tt.Key(0, ui.KeyT)
	tt.Frame()
	if !a.split.on || a.split.side != modeBili {
		t.Fatal("T did not move Bilibili to the side")
	}
	check("after T", &a.splitVideo)
	a.detachSplitWindow()
	ui.NewTester(a.splitWindowView, 1024, 640).Frame()
	check("detached", &a.splitVideo)
	a.dockSplitWindow()
	tt.Frame()
	check("docked", &a.splitVideo)
	a.splitCloseMain()
	tt.Frame()
	check("back in main", &a.mainVideo)
}

