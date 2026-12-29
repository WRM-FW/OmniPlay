package app

import (
	"testing"
	"github.com/egoist/mygo/ui"
)

// says reports whether tt's stage says label and value as every player's does:
// apart, at its top left, rather than as one line in a toast.
func says(t *testing.T, tt *ui.Tester, label, value string) ui.Rect {
	t.Helper()
	tt.Frame()
	l, ok := tt.Find(label)
	if !ok || !tt.HasText(value) || tt.HasText(label+" "+value) {
		t.Fatalf("want %q %q on the stage, not in a toast; texts %q", label, value, tt.Texts())
	}
	return l
}

// The side pane says its own volume over its picture.
func TestSidePaneWheelSaysVolumeOnThePicture(t *testing.T) {
	t.Parallel()
	s := newSideBili(t, true)
	stage, ok := s.tt.Find("副栏画面")
	if !ok {
		t.Fatal("no side stage")
	}
	s.a.setSideVolume(0.5, false)
	s.tt.Wheel(stage.X+stage.W/2, stage.Y+stage.H/2, 0, -120)
	if at := says(t, s.tt, "音量", "55%"); at.X < stage.X {
		t.Fatalf("said at %v, want over the side's picture at %v", at, stage)
	}
	shot(t, s.tt, "side-wheel.png")
}

// 小窗 says the volume over its own picture, the main window nothing.
func TestPipWheelSaysVolumeInPip(t *testing.T) {
	t.Parallel()
	a, tt, _ := newPlayingShortVideo(t)
	a.setPip(true)
	pt := newPipTester(a, 480, 270)
	pt.Frame()
	a.setVolume(0.5, false)
	pt.HoldModifiers(ui.Alt)
	pt.Wheel(240, 120, 0, -120)
	pt.HoldModifiers(0)
	tt.Frame()
	says(t, pt, "音量", "55%")
	shot(t, pt, "pip-wheel.png")
	if tt.HasText("55%") || tt.HasText("音量 55%") {
		t.Fatalf("the main window says it too: %q", tt.Texts())
	}
}

