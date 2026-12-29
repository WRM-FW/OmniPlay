package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// Older builds relaunch short feeds without a resume argument. The main
// window can still come back fullscreen from mygo's saved window state.
func TestWindowsRelaunchRestoresCaption(t *testing.T) {
	t.Parallel()
	for _, goos := range []string{"windows", "darwin", "linux"} {
		a := withRoots(&app{pages: []*page{stub("推荐", 1)}, winFS: true})
		a.restoreLaunchWindow(goos)
		a.resumeLaunch(nil)
		tt := newTester(a)
		tt.Frame()
		if goos == "windows" {
			if a.fullScreen() || a.theater || a.buttonsHide {
				t.Fatal("relaunch left Windows caption buttons hidden")
			}
		} else if !a.fullScreen() {
			t.Fatalf("%s lost native fullscreen restoration", goos)
		}
	}
}

// #504: relaunchUpdated and hideToTray must synchronously flush debounced
// settings before the updated process starts or an installer terminates a
// tray-hidden app.
func TestRelaunchUpdatedAndHideToTrayFlushPendingSettings(t *testing.T) {
	file := filepath.Join(t.TempDir(), "settings.json")
	factory, _ := fakeTrayFactory()
	a := withRoots(&app{
		pages:   []*page{stub("推荐", 1)},
		newTray: factory,
	})
	a.loadSettings(file)

	// Queue a debounced setting change without calling flushSettings manually.
	a.autoNext = true
	a.setVolume(0.65, false)
	a.saveSettings()

	origRelaunch := relaunchApp
	t.Cleanup(func() { relaunchApp = origRelaunch })

	var sawFlushed bool
	relaunchApp = func(_ ...string) {
		raw, err := os.ReadFile(file)
		if err != nil {
			return
		}
		var s settings
		if json.Unmarshal(raw, &s) == nil && s.AutoNext && s.Volume == 0.65 {
			sawFlushed = true
		}
	}
	a.relaunchUpdated()
	if !sawFlushed {
		t.Fatal("relaunchUpdated did not flush pending debounced settings before relaunching")
	}

	// Queue another debounced setting change and hide to tray.
	a.closeToTray = true
	a.setVolume(0.45, false)
	a.saveSettings()
	if !a.hideToTray() {
		t.Fatal("hideToTray returned false")
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("read settings after hideToTray: %v", err)
	}
	var s settings
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatalf("unmarshal settings after hideToTray: %v", err)
	}
	if !s.CloseToTray || s.Volume != 0.45 {
		t.Fatalf("hideToTray did not flush pending settings: closeToTray=%v volume=%v", s.CloseToTray, s.Volume)
	}
}
