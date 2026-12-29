package app

import (
	"slices"
	"testing"
)

// trayFixture1191 is 抖音 playing in the main pane with a B站 video playing
// beside it in 分屏.
func trayFixture1191(t *testing.T) (*app, *fakeVideoPlayer, *[]*fakeTray) {
	t.Helper()
	factory, created := fakeTrayFactory()
	p := stub("推荐", 1)
	ready(t, p.list[0])
	vp := &fakeVideoPlayer{playing: true}
	a := withRoots(&app{
		mode:    modeDouyin,
		pages:   []*page{p},
		newTray: factory,
		bili: &biliApp{
			player: &biliPlayer{pl: players{vp: vp}},
			stack:  []*biliPage{{kind: biliPagePlayer}},
		},
		split: splitState{on: true, side: modeBili},
	})
	return a, vp, created
}

func trayPlaying1191(a *app, vp *fakeVideoPlayer) []bool {
	return []bool{!a.paused, vp.Playing()}
}

// #1191: closing to the tray with 缩到托盘时继续播放 off silences the main
// pane and the split's other side; both stay paused as the window comes
// back (#785). With the option on they play on.
func TestCloseToTrayPausesBothPanes1191(t *testing.T) {
	t.Parallel()
	for _, keep := range []bool{false, true} {
		a, vp, _ := trayFixture1191(t)
		a.closeToTray, a.trayKeepsPlaying = true, keep
		if !a.keepInTray() || !a.hideToTray() {
			t.Fatalf("keep %v: not kept in the tray", keep)
		}
		want := []bool{keep, keep}
		if got := trayPlaying1191(a, vp); !slices.Equal(got, want) {
			t.Fatalf("keep %v: in the tray panes play %v, want %v", keep, got, want)
		}
		a.showFromTray()
		a.cameBack()
		if got := trayPlaying1191(a, vp); !slices.Equal(got, want) {
			t.Fatalf("keep %v: back from the tray panes play %v, want %v", keep, got, want)
		}
	}
}

// #1191: 最小化窗口时缩到托盘 with 自动暂停 pauses what plays and plays on
// only what it paused as the window comes back.
func TestMinimizeToTrayResumes1191(t *testing.T) {
	t.Parallel()
	a, vp, _ := trayFixture1191(t)
	a.minimizeToTray, a.blurAction = true, blurPause
	a.minimizedToTray()
	if !a.inTray {
		t.Fatal("minimize did not go to the tray")
	}
	if got := trayPlaying1191(a, vp); !slices.Equal(got, []bool{false, false}) {
		t.Fatalf("in the tray panes play %v", got)
	}
	a.showFromTray()
	a.cameBack()
	if got := trayPlaying1191(a, vp); !slices.Equal(got, []bool{true, true}) {
		t.Fatalf("back from the tray panes play %v, want both it paused", got)
	}
}

// #1191: a B站 tab in the background falls silent while the window is in
// the tray, and sounds again as it comes back; 缩到托盘时继续播放 keeps it.
func TestTrayHushesBackgroundTab1191(t *testing.T) {
	t.Parallel()
	for _, keep := range []bool{false, true} {
		a, _, _ := newTestBrowserApp()
		factory, _ := fakeTrayFactory()
		a.newTray, a.volume = factory, 0.8
		a.setBrowserMode(true)
		biliTab := a.openModeBrowserTab(modeBili, false)
		vp := &fakeVideoPlayer{playing: true}
		biliTab.bili = &biliApp{
			player: &biliPlayer{pl: players{vp: vp}},
			stack:  []*biliPage{{kind: biliPagePlayer}},
		}
		a.openModeBrowserTab(modeYouTube, false)
		a.browserApplyAllBackgroundVolumes()
		if vp.volume == 0 {
			t.Fatal("background B站 tab silent before the tray")
		}

		a.closeToTray, a.trayKeepsPlaying = true, keep
		if !a.keepInTray() || !a.hideToTray() {
			t.Fatal("not kept in the tray")
		}
		if silent := vp.volume == 0; silent == keep {
			t.Fatalf("keep %v: background B站 tab volume %v in the tray", keep, vp.volume)
		}
		a.showFromTray()
		if vp.volume == 0 {
			t.Fatalf("keep %v: background B站 tab still silent after coming back", keep)
		}
	}
}

// #1191: macOS reopening the app (Dock, Launchpad) brings back the window
// the tray or 老板键 hid, which AppKit leaves hidden.
func TestReopenRestoresTrayWindow1191(t *testing.T) {
	t.Parallel()
	a, vp, _ := trayFixture1191(t)
	a.posted = make(chan func(), 1)
	a.closeToTray = true
	a.keepInTray()
	a.hideToTray()
	a.reopened(false)
	(<-a.posted)()
	if a.inTray || a.tray != nil {
		t.Fatalf("reopen: in the tray %v, tray icon %v", a.inTray, a.tray != nil)
	}

	a.paused = false // the user plays again
	a.bossKey()
	if !a.bossHidden || !a.inTray || !a.paused {
		t.Fatalf("老板键: hidden %v, in the tray %v, main paused %v", a.bossHidden, a.inTray, a.paused)
	}
	a.reopened(false)
	(<-a.posted)()
	if a.bossHidden || a.inTray || a.paused {
		t.Fatalf("reopen after 老板键: hidden %v, in the tray %v, main paused %v", a.bossHidden, a.inTray, a.paused)
	}
	_ = vp
}
