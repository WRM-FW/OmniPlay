package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Leaving full screen the system took the window out of (not the
// player's toggle) returns to the layout full screen came from: a
// classic watch page must not come back as 网页全屏 in a small window.
func TestLeaveFullScreenRestoresLayout(t *testing.T) {
	t.Parallel()
	for _, prev := range []bool{false, true} {
		a := &app{theater: true, theaterPrev: prev, tookScreen: true, fsWasMaximized: true}
		a.leaveFullScreen()
		if a.theater != prev || a.tookScreen || a.fsWasMaximized {
			t.Fatalf("prev %v: theater %v took %v fsMax %v", prev, a.theater, a.tookScreen, a.fsWasMaximized)
		}
	}
	// Maximized going in: heal is suppressed through the exit transition,
	// so a queued OnUnmaximize heal cannot shrink the restored window.
	a2 := &app{theater: true, tookScreen: true, fsWasMaximized: true}
	a2.leaveFullScreen()
	if !a2.fsHealSuppressUntil.After(time.Now()) {
		t.Fatal("heal not suppressed after maximized full-screen exit")
	}
	// Windowed going in: no suppression, heal may run.
	a3 := &app{theater: true, tookScreen: true}
	a3.leaveFullScreen()
	if a3.fsHealSuppressUntil.After(time.Now()) {
		t.Fatal("heal suppressed after windowed full-screen exit")
	}
	// A full screen the user made themselves: 网页全屏 stays as it was.
	a := &app{theater: true, theaterPrev: false, tookScreen: false}
	a.leaveFullScreen()
	if !a.theater {
		t.Fatal("user full screen: theater turned off")
	}
}

// ASD is Nexora-style global speed: A -0.1, D +0.1, S toggles 1x and
// the previous speed, shared by every platform.
func TestASDGlobalSpeed(t *testing.T) {
	t.Parallel()
	for id, key := range map[keyActionID]ui.Key{actSpeedDown: ui.KeyA, actSpeedUp: ui.KeyD, actSpeedReset: ui.KeyS} {
		found := false
		for _, k := range keyActions[id].keys {
			found = found || k.key == key && k.mods == 0
		}
		if !found {
			t.Fatalf("%s not bound to %v: %v", keyActions[id].id, key, keyActions[id].keys)
		}
	}
	for _, id := range []keyActionID{actSeekBack, actSeekForward, actNext} {
		for _, k := range keyActions[id].keys {
			if k.key == ui.KeyA || k.key == ui.KeyD || k.key == ui.KeyS {
				t.Fatalf("%s still bound to ASD key %v", keyActions[id].id, k.key)
			}
		}
	}
	a := &app{mode: modeBili}
	a.nudgeSpeed(1)
	a.nudgeSpeed(1)
	a.nudgeSpeed(-1)
	for _, m := range []appMode{modeBili, modeDouyin} {
		if got := a.speedOf(m); got != 1.1 {
			t.Fatalf("mode %v speed %v, want 1.1 global", m, got)
		}
	}
	a.resetSpeed() // S: back to 1
	if a.playSpeed() != 1 {
		t.Fatalf("S to 1: %v", a.playSpeed())
	}
	a.mode = modeDouyin
	a.resetSpeed() // S again, other platform: previous speed back
	if a.playSpeed() != 1.1 {
		t.Fatalf("S restore on douyin: %v", a.playSpeed())
	}
}

// The Bilibili stage stays inside the window at narrow, wide and
// maximized sizes, and follows a resize in the same frame.
func TestBiliStageFollowsWindowSize(t *testing.T) {
	t.Parallel()
	a, tt := newBiliPlayingApp(t, &stubBiliService{})
	dir := os.Getenv("DY_FLUENT_SHOT10")
	if dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, s := range []struct {
		name string
		w, h float32
	}{
		{"01-narrow.png", 900, 700},
		{"02-wide.png", 1600, 900},
		{"03-maximized.png", 2560, 1440},
	} {
		tt.SetSize(int(s.w), int(s.h))
		tt.Frame()
		tt.Move(s.w/2, s.h-40)
		tt.Move(s.w/2+10, s.h-40)
		tt.Frame()
		stage, ok := tt.Access("展开侧栏")
		if !ok {
			stage, ok = tt.Access("展开栏")
		}
		if !ok {
			stage, ok = tt.Access("收起栏")
		}
		if !ok {
			t.Fatalf("%s: no panel toggle in %q", s.name, tt.Texts())
		}
		b := stage.Bounds
		if b.X < 0 || b.Y < 0 || b.X+b.W > s.w+1 || b.Y+b.H > s.h+1 || b.W <= 0 || b.H <= 0 {
			t.Fatalf("%s: stage %+v outside %vx%v", s.name, b, s.w, s.h)
		}
		if dir != "" {
			shoot(t, tt, filepath.Join(dir, s.name))
		}
		_ = a
	}
}

// One sidebar for every platform, and no 引力场 entry anywhere.
func TestUnifiedDockNoOrbit(t *testing.T) {
	t.Parallel()
	for name, cat := range map[string]*dockCatalog{"douyin": dyDockCatalog, "bili": biliDockCatalog} {
		for _, id := range cat.order {
			if cat.byID[id].label == "引力场" {
				t.Fatalf("%s sidebar still lists 引力场", name)
			}
		}
		if cat.byID[dyDockHist].label != "历史" || cat.byID[dyDockDownloads].label != "下载列表" {
			t.Fatalf("%s sidebar missing shared entries", name)
		}
	}
	if dyDockCatalog.order[0] != dyDockHist || biliDockCatalog.order[0] != dyDockHist {
		t.Fatal("sidebars do not share the same head order")
	}
}
