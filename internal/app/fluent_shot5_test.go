package app

import (
	"image"
	"os"
	"path/filepath"
	"testing"

	"douyin/internal/hub"
)

// TestFluentShot5 renders: main sidebar without the 平台 group label and
// without 抖音/TikTok/双平台 sub-rows, the settings page with no top-right
// × and a 返回 button bottom-left, and 外观与窗口 with no 自动隐藏 item.
// Runs only with DY_FLUENT_SHOT5=dir.
func TestFluentShot5(t *testing.T) {
	dir := os.Getenv("DY_FLUENT_SHOT5")
	if dir == "" {
		t.Skip("no DY_FLUENT_SHOT5")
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
	a.shortAgg = true
	tt := newTester(a)
	tt.SetSize(1440, 900)
	settle(tt, pics)
	shoot(t, tt, filepath.Join(dir, "01-sidebar.png"))

	a.mode = modeHome
	a.shortAgg = false
	settle(tt, pics)
	shootCrop(t, tt, filepath.Join(dir, "04-home-head.png"), image.Rect(0, 0, 1440, 140))

	a.openSettings(settingsModes)
	settle(tt, pics)
	shoot(t, tt, filepath.Join(dir, "02-settings.png"))

	a.settingsPage = settingsLook
	settle(tt, pics)
	shoot(t, tt, filepath.Join(dir, "03-settings-look.png"))
}
