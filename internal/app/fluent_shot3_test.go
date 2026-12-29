package app

import (
	"image"
	"os"
	"path/filepath"
	"testing"

	"douyin/internal/hub"
)

// TestFluentShot3 renders round three's surfaces: the 显示来源 pick on top
// of the merged entry's settings page, and the nav sub-rows reading 双平台.
// Runs only with DY_FLUENT_SHOT3=dir.
func TestFluentShot3(t *testing.T) {
	dir := os.Getenv("DY_FLUENT_SHOT3")
	if dir == "" {
		t.Skip("no DY_FLUENT_SHOT3")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	a := newHubApp(t)
	pics := make(chan func(), 64)
	a.img = newImages(fakeCover, func(fn func()) { pics <- fn })
	for _, h := range []*images{a.hubImages(hub.Douyin), a.hubImages(hub.TikTok)} {
		*h = *newImages(fakeCover, func(fn func()) { pics <- fn })
	}
	a.settingsSave.shortSource = "both"
	a.mode = modeDouyin
	tt := newTester(a)
	tt.SetSize(1440, 900)

	a.openModeSettings(modeDouyin)
	settle(tt, pics)
	shoot(t, tt, filepath.Join(dir, "01-settings-short-source.png"))
	a.settingsOpen = false

	a.openShortEntry()
	settle(tt, pics)
	shoot(t, tt, filepath.Join(dir, "02-short-both.png"))
	shootCrop(t, tt, filepath.Join(dir, "03-nav-subrows.png"), image.Rect(0, 0, 300, 460))
}
