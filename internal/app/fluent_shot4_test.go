package app

import (
	"os"
	"path/filepath"
	"testing"

	"douyin/internal/hub"
)

// TestFluentShot4 renders the ChatGPT-style sidebar: resident pane beside
// the content card, auto-hide collapsed to the expand button, and the
// auto-hide overlay card. Runs only with DY_FLUENT_SHOT4=dir.
func TestFluentShot4(t *testing.T) {
	dir := os.Getenv("DY_FLUENT_SHOT4")
	if dir == "" {
		t.Skip("no DY_FLUENT_SHOT4")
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
	a.mode = modeHome
	tt := newTester(a)
	tt.SetSize(1440, 900)
	settle(tt, pics)
	shoot(t, tt, filepath.Join(dir, "01-resident.png"))

	a.settingsSave.navMode = "auto"
	a.navAutoOpen = false
	settle(tt, pics)
	shoot(t, tt, filepath.Join(dir, "02-autohide-collapsed.png"))

	a.navAutoOpen = true
	tt.Frame() // one frame: settle would outlast the 350ms auto-hide
	shoot(t, tt, filepath.Join(dir, "03-autohide-overlay.png"))
}
