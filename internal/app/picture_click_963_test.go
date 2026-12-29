package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
	"github.com/egoist/mygo/ui"
)

func middleClickAt(tt *ui.Tester, x, y float32) {
	tt.PressButton(2, x, y)
	tt.ReleaseButton(2, x, y)
}

// #963: on 抖音 the playing picture takes the right button's 网页全屏, while
// a cover card's right click still opens its preview (#917).
func TestPictureRightTheaterDouyin(t *testing.T) {
	t.Parallel()
	a, tt := coverFeed(t)
	a.setRightClick(pictureTheater)
	rightClickCard(t, tt, "推荐视频1")
	if a.theater || !a.dyPreview.open {
		t.Fatalf("cover card right click: theater %v preview %v", a.theater, a.dyPreview.open)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	a.setFeedGrid(false)
	tt.Frame()
	tt.RightClickAt(500, 300)
	tt.Frame()
	if !a.theater || a.fullScreen() {
		t.Fatalf("right click on the picture: theater %v fullScreen %v", a.theater, a.fullScreen())
	}
}

// #963: with MyBili's own right-click action (#361) set, the right button is
// MyBili's; the middle button still does the global choice.
func TestPictureMiddleClickWithBiliRightAction(t *testing.T) {
	t.Parallel()
	a, tt := newBiliPlayingApp(t, &stubBiliService{})
	tt.SetSize(1400, 860)
	tt.Frame()
	bp := a.bili.player
	full, ok := tt.Find("全屏")
	if !ok {
		t.Fatalf("no 全屏 button: %q", tt.Texts())
	}
	x, y := full.X-200, full.Y-150
	a.setRightClick(pictureTheater)
	a.middleClick = pictureFullScreen
	bp.drawerOpen = false
	a.biliRight = [2]biliRightAction{biliRightComments, biliRightNone}

	tt.RightClickAt(x, y)
	tt.Frame()
	if a.theater || !bp.drawerOpen {
		t.Fatalf("right click with B 站's action: theater %v comments %v", a.theater, bp.drawerOpen)
	}
	middleClickAt(tt, x, y)
	tt.Frame()
	if !a.fullScreen() {
		t.Fatal("middle click on the B 站 picture did not go full screen")
	}
}

// #963: a settings.json from before the choice, with rightClickFullScreen
// on, keeps the right button at 切换全屏, and a choice made since wins.
func TestPictureClickLegacySettingMigrates(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, file string
		want       pictureAction
	}{
		{"old switch on", `{"rightClickFullScreen":true}`, pictureFullScreen},
		{"new choice", `{"rightClickFullScreen":true,"rightClickAction":"theater"}`, pictureTheater},
		{"nothing", `{}`, pictureNone},
	} {
		file := filepath.Join(t.TempDir(), "settings.json")
		if err := os.WriteFile(file, []byte(tc.file), 0o644); err != nil {
			t.Fatal(err)
		}
		a := withRoots(&app{pages: []*page{stub("推荐", 1)}})
		a.loadSettings(file)
		if got := a.pictureButtonAction(1); got != tc.want {
			t.Fatalf("%s: right button %q, want %q", tc.name, got, tc.want)
		}
		if a.middleClick != pictureNone {
			t.Fatalf("%s: middle button %q, want 无", tc.name, a.middleClick)
		}
		flushTestSettings(t, a)
	}
}

// #963: both choices made in 设置 → 播放与弹幕 survive a restart, and the
// file still tells an older build the right button goes full screen.
func TestPictureClickSettingsPersist(t *testing.T) {
	t.Parallel()
	file := filepath.Join(t.TempDir(), "settings.json")
	a := withRoots(&app{pages: []*page{stub("推荐", 1)}})
	a.loadSettings(file)
	tt := newTester(a)
	a.openSettings(settingsWatch)
	tt.Frame()
	clickScrolledDrain(t, a, tt, "鼠标右键切换全屏开关") // brings the rows near
	tt.Frame()
	var right, middle ui.Rect
	for range 10 {
		var ok, ok2 bool
		right, ok = tt.Find("鼠标右键动作选择")
		middle, ok2 = tt.Find("鼠标中键动作选择")
		if !ok || !ok2 {
			t.Fatalf("no action choices: %q", tt.Texts())
		}
		if middle.H >= right.H {
			break
		}
		tt.Scroll(550, 200, 0, 80)
		tt.Advance(100 * time.Millisecond)
		drainFrames(a, tt, 1)
	}
	tt.ClickAt(right.X+right.W*0.8, right.Y+right.H/2) // 切换网页全屏, the last
	tt.Frame()
	tt.ClickAt(middle.X+middle.W/2, middle.Y+middle.H/2) // 切换全屏, the middle
	tt.Frame()
	if a.pictureButtonAction(1) != pictureTheater || a.middleClick != pictureFullScreen {
		t.Fatalf("picked: right %q middle %q, want theater and fullscreen", a.pictureButtonAction(1), a.middleClick)
	}
	flushTestSettings(t, a)

	next := withRoots(&app{pages: []*page{stub("推荐", 1)}})
	next.loadSettings(file)
	if next.pictureButtonAction(1) != pictureTheater || next.middleClick != pictureFullScreen {
		t.Fatalf("after restart: right %q middle %q", next.pictureButtonAction(1), next.middleClick)
	}
	flushTestSettings(t, next)

	next.setRightClick(pictureFullScreen)
	next.saveSettings()
	flushTestSettings(t, next)
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var saved map[string]any
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	if saved["rightClickFullScreen"] != true || saved["rightClickAction"] != "fullscreen" {
		t.Fatalf("saved %s, want rightClickFullScreen true beside rightClickAction fullscreen", raw)
	}
}
