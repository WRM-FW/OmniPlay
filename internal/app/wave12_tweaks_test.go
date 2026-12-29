package app

import (
	"encoding/json"
	"image"
	"image/color"
	"image/draw"
	"os"
	"path/filepath"
	"testing"
	"github.com/egoist/mygo/ui"
)

func wave12TempSettings(t *testing.T) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(file, []byte(`{"volume":0.5}`), 0o600); err != nil {
		t.Fatal(err)
	}
	return file
}

// #1183: cover preview wheel zoom, drag pan, reset, and Settings-gated right/middle click fill & fullscreen.
func TestWave12CoverPreviewZoomPanAndMouseFullscreen(t *testing.T) {
	t.Parallel()
	settingsFile := wave12TempSettings(t)
	a, tt := coverFeed(t)
	a.loadSettings(settingsFile)
	a.setFeedGrid(true)
	a.img = newImages(nil, nil)
	cover := image.NewRGBA(image.Rect(0, 0, 320, 180))
	draw.Draw(cover, cover.Bounds(), image.NewUniform(color.RGBA{R: 40, G: 120, B: 210, A: 255}), image.Point{}, draw.Src)
	bmp := ui.NewBitmap(cover)
	for _, s := range a.feed.list {
		s.v.W, s.v.H = 320, 180
		a.img.m["@full:"+douyinCoverKey(dyPlayerCover(s.v))], a.img.m[s.v.Poster] = &picture{bmp: bmp}, &picture{bmp: bmp}
	}
	tt.Frame()

	rightClickCard(t, tt, "推荐视频1")
	stage, ok := tt.Find("快捷预览封面")
	if !a.dyPreview.open || !ok {
		t.Fatalf("preview did not open: open=%v stage=%v", a.dyPreview.open, ok)
	}
	cx, cy := stage.X+stage.W/2, stage.Y+stage.H/2
	tt.Wheel(cx, cy, 0, -120)
	tt.Wheel(cx, cy, 0, -120)
	tt.Frame()
	zoomed := a.dyPreview.zoomLevel()
	tt.Press(cx, cy)
	tt.Move(cx+36, cy+20)
	tt.Release(cx+36, cy+20)
	tt.Frame()
	if zoomed <= 1.2 || (a.dyPreview.panX == 0 && a.dyPreview.panY == 0) {
		t.Fatalf("zoom/pan failed: zoom=%v pan=(%v,%v)", zoomed, a.dyPreview.panX, a.dyPreview.panY)
	}
	tt.Wheel(cx, cy, 0, 120)
	tt.Frame()
	if a.dyPreview.zoomLevel() >= zoomed {
		t.Fatalf("wheel down did not zoom out: %v -> %v", zoomed, a.dyPreview.zoomLevel())
	}
	tt.Key(0, ui.Key0)
	tt.Frame()
	if a.dyPreview.zoomLevel() != 1 || a.dyPreview.panX != 0 || a.dyPreview.panY != 0 {
		t.Fatalf("Key0 did not reset: %+v", a.dyPreview)
	}
	tt.Wheel(cx, cy, 0, -120)
	tt.Frame()
	tt.ClickAt(cx, cy)
	tt.ClickAt(cx, cy)
	tt.Frame()
	tt.RightClickAt(cx, cy)
	tt.PressButton(2, cx, cy)
	tt.ReleaseButton(2, cx, cy)
	tt.Frame()
	if a.dyPreview.zoomLevel() != 1 || a.dyPreview.winFill || a.dyPreview.sysFS || a.fullScreen() {
		t.Fatalf("reset/disabled mouse check failed: zoom=%v winFill=%v sysFS=%v fs=%v", a.dyPreview.zoomLevel(), a.dyPreview.winFill, a.dyPreview.sysFS, a.fullScreen())
	}
	// Enable via Settings and verify persistence.
	tt.Key(0, ui.KeyEscape)
	a.openSettings(settingsWatch)
	a.settingsQuery = "封面快捷预览"
	tt.Frame()
	if err := tt.Click("封面快捷预览右键中键放大开关"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	flushTestSettings(t, a)
	reloaded := &app{}
	reloaded.loadSettings(settingsFile)
	if !a.dyPreview.mouseZoom || !reloaded.dyPreview.mouseZoom {
		t.Fatalf("dyCoverPreviewMouse not persisted: live=%v reloaded=%v", a.dyPreview.mouseZoom, reloaded.dyPreview.mouseZoom)
	}
	a.settingsQuery, a.settingsOpen = "", false
	tt.Frame()

	rightClickCard(t, tt, "推荐视频1")
	stage, _ = tt.Find("快捷预览封面")
	cx, cy = stage.X+stage.W/2, stage.Y+stage.H/2
	tt.RightClickAt(cx, cy)
	tt.Frame()
	if !a.dyPreview.winFill || a.dyPreview.sysFS {
		t.Fatalf("right click did not enter window-fill: winFill=%v sysFS=%v", a.dyPreview.winFill, a.dyPreview.sysFS)
	}
	tt.RightClickAt(cx, cy)
	tt.Frame()
	if a.dyPreview.winFill {
		t.Fatal("second right click did not exit window-fill")
	}
	tt.PressButton(2, cx, cy)
	tt.ReleaseButton(2, cx, cy)
	tt.Frame()
	if !a.dyPreview.sysFS || !a.fullScreen() {
		t.Fatalf("middle click did not enter fullscreen: sysFS=%v fs=%v", a.dyPreview.sysFS, a.fullScreen())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.dyPreview.sysFS || a.dyPreview.winFill || a.fullScreen() {
		t.Fatalf("Esc did not exit fullscreen: sysFS=%v winFill=%v fs=%v", a.dyPreview.sysFS, a.dyPreview.winFill, a.fullScreen())
	}
	if a.dyPreview.open {
		tt.Key(0, ui.KeyEscape)
		tt.Frame()
	}
	if a.dyPreview.open {
		t.Fatal("Esc did not close preview")
	}
}

// #1147: 弹幕字体大小 in 设置 → 播放与弹幕 → 弹幕与 AI 字幕 syncs & persists.
func TestWave12DanmakuFontSizeSetting(t *testing.T) {
	t.Parallel()
	settingsFile := wave12TempSettings(t)
	a := withRoots(&app{pages: []*page{stub("推荐", 1)}})
	a.loadSettings(settingsFile)
	a.openSettings(settingsWatch)
	tt := newTester(a)
	tt.Frame()

	clickScrolledDrain(t, a, tt, "弹幕字体大小调节")
	tt.Key(0, ui.KeyHome)
	for range 6 {
		tt.Key(0, ui.KeyRight)
	}
	tt.Frame()
	got := a.danmakuStyle().Size
	flushTestSettings(t, a)
	raw, err := os.ReadFile(settingsFile)
	var saved settings
	next := &app{}
	next.loadSettings(settingsFile)
	if got != dmMinSize+6 || err != nil || json.Unmarshal(raw, &saved) != nil || saved.DanmakuSize != got || next.danmakuStyle().Size != got {
		t.Fatalf("danmaku size mismatch: got=%v saved=%v reloaded=%v err=%v", got, saved.DanmakuSize, next.danmakuStyle().Size, err)
	}
	st := a.danmakuStyle()
	st.Size = 26
	a.setDanmakuStyle(st)
	tt.Frame()
	if !tt.HasText("26px") {
		t.Fatal("settings view did not reflect 26px")
	}
}

