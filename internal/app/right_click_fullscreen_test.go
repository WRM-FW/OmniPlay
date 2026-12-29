package app

import (
	"path/filepath"
	"testing"
	"time"
	"github.com/egoist/mygo/ui"
)

// #963: on 抖音, the single-video picture goes full screen on a right
// click, while a cover card's right click still opens its preview (#917).
func TestRightClickFullScreenDouyin(t *testing.T) {
	t.Parallel()
	a, tt := coverFeed(t)
	a.rightClickFullScreen = true
	rightClickCard(t, tt, "推荐视频1")
	if a.fullScreen() || !a.dyPreview.open {
		t.Fatalf("cover card right click: fullScreen %v preview %v", a.fullScreen(), a.dyPreview.open)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	a.setFeedGrid(false)
	tt.Frame()
	if !tt.HasText("全屏") {
		t.Fatalf("no single-video player: %q", tt.Texts())
	}
	tt.RightClickAt(500, 300)
	tt.Frame()
	if !a.fullScreen() {
		t.Fatal("right click on the playing picture did not go full screen")
	}
	tt.RightClickAt(500, 300)
	tt.Frame()
	if a.fullScreen() {
		t.Fatal("second right click did not leave full screen")
	}
}

// #963: MyBili's own right-click action (#361) wins over the global one;
// with it at 无, the global right click goes full screen.
func TestRightClickFullScreenYieldsToBiliAction(t *testing.T) {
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
	a.rightClickFullScreen = true

	bp.drawerOpen = false
	a.biliRight = [2]biliRightAction{biliRightComments, biliRightNone}
	tt.RightClickAt(x, y)
	tt.Frame()
	if a.fullScreen() || !bp.drawerOpen {
		t.Fatalf("B 站 action set: fullScreen %v comments %v", a.fullScreen(), bp.drawerOpen)
	}

	a.biliRight = [2]biliRightAction{}
	tt.Advance(time.Second)
	tt.RightClickAt(x, y)
	tt.Frame()
	if !a.fullScreen() {
		t.Fatal("B 站 at 无: the right click did not go full screen")
	}
}

// #963: the switch in 设置 → 播放与弹幕 is off on a first launch and its
// state survives a restart.
func TestRightClickFullScreenSettingPersists(t *testing.T) {
	t.Parallel()
	file := filepath.Join(t.TempDir(), "settings.json")
	a := withRoots(&app{pages: []*page{stub("推荐", 1)}})
	a.loadSettings(file)
	if a.rightClickFullScreen {
		t.Fatal("right-click full screen is on by default")
	}
	tt := newTester(a)
	a.openSettings(settingsWatch)
	tt.Frame()
	clickScrolledDrain(t, a, tt, "鼠标右键切换全屏开关")
	tt.Frame()
	if !a.rightClickFullScreen {
		t.Fatal("the switch did not turn it on")
	}
	flushTestSettings(t, a)

	next := withRoots(&app{pages: []*page{stub("推荐", 1)}})
	next.loadSettings(file)
	if !next.rightClickFullScreen {
		t.Fatal("right-click full screen did not survive a restart")
	}
	flushTestSettings(t, next)
}

