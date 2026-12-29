package app

import (
	"context"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"douyin/internal/bili"
	"douyin/internal/hub"
	"douyin/internal/yt"
)

// TestFluentShot renders the rebuilt Windows 11 Fluent surfaces to PNGs
// for a look by eye: aggregate home, settings, Bilibili, YouTube,
// Douyin, the Bilibili player, and a title-bar close-up. It runs only
// with DY_FLUENT_SHOT=dir.
func TestFluentShot(t *testing.T) {
	dir := os.Getenv("DY_FLUENT_SHOT")
	if dir == "" {
		t.Skip("no DY_FLUENT_SHOT")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Aggregate home + settings + Douyin share the hub fixture app.
	a := newHubApp(t)
	pics := make(chan func(), 64)
	img := newImages(fakeCover, func(fn func()) { pics <- fn })
	a.img = img
	for _, h := range []*images{a.hubImages(hub.Douyin), a.hubImages(hub.TikTok), a.hubImages(hub.Bili), a.hubImages(hub.YouTube)} {
		*h = *newImages(fakeCover, func(fn func()) { pics <- fn })
	}
	now := time.Now()
	a.aggHome = aggHomeState{
		loaded: true,
		cont: []hub.Item{
			{Source: hub.Bili, ID: "BV1", Title: "【4K】这可能是今年最好的动画短片", Author: "动画研究所", Cover: "wide:#3d5a80", Duration: 12 * time.Minute, Progress: 3 * time.Minute, WatchedAt: now},
			{Source: hub.Douyin, ID: "d0", Title: "猫猫大战扫地机器人", Author: "喵星日常", Cover: "tall:#e07a5f", Duration: 45 * time.Second, Progress: 20 * time.Second, WatchedAt: now},
		},
		items: []hub.Item{
			{Source: hub.Bili, ID: "BV2", Title: "苹果的折叠屏，让我很不体面", Author: "TESTV", Cover: "wide:#264653", Duration: 13 * time.Minute},
			{Source: hub.YouTube, ID: "yt1", Title: "How CPUs work, explained simply", Author: "Tech Explained", Cover: "wide:#2a9d8f", Duration: 18 * time.Minute},
			{Source: hub.Douyin, ID: "d1", Title: "云南建水：5毛钱围炉烤豆腐", Author: "郑安眠", Cover: "tall:#9b5de5", Duration: 6 * time.Minute},
			{Source: hub.TikTok, ID: "t1", Title: "POV: your cat judges you", Author: "catmemes", Cover: "tall:#f4a261", Duration: 22 * time.Second},
			{Source: hub.Bili, ID: "BV3", Title: "葬送的芙莉莲 第5话", Author: "哔哩哔哩番剧", Cover: "wide:#e76f51", Duration: 24 * time.Minute},
			{Source: hub.YouTube, ID: "yt2", Title: "Lo-fi beats to study to", Author: "Lofi Girl", Cover: "wide:#6d597a", Live: true},
			{Source: hub.Douyin, ID: "d2", Title: "总裁的替嫁新娘 第12集", Cover: "poster:#457b9d", Episode: 12},
			{Source: hub.TikTok, ID: "t2", Title: "总裁的替嫁新娘", Cover: "poster:#06d6a0", Episode: 3},
		},
	}
	a.mode = modeHome
	tt := newTester(a)
	tt.SetSize(1440, 900)
	settle(tt, pics)
	shoot(t, tt, filepath.Join(dir, "01-home.png"))
	shootTitleBar(t, tt, filepath.Join(dir, "07-titlebar.png"))

	a.orbit.theme = "dark"
	settle(tt, pics)
	shoot(t, tt, filepath.Join(dir, "08-home-dark.png"))
	a.orbit.theme = "light"

	a.openSettings(settingsModes)
	settle(tt, pics)
	shoot(t, tt, filepath.Join(dir, "02-settings.png"))
	a.settingsOpen = false

	a.mode = modeDouyin
	settle(tt, pics)
	shoot(t, tt, filepath.Join(dir, "05-douyin.png"))

	// Bilibili home and player.
	svc := &stubBiliService{
		recommendFn: func(context.Context, int) ([]bili.Video, error) {
			return []bili.Video{
				{AID: 1, BVID: "BV1aa411c7m1", CID: 11, Title: "B站推荐视频：Win11 桌面美化全攻略", Duration: 754, Owner: bili.Author{MID: 7, Name: "数码老白"}},
				{AID: 2, BVID: "BV1bb411c7m2", CID: 12, Title: "这可能是今年最好的动画短片", Duration: 720, Owner: bili.Author{MID: 8, Name: "动画研究所"}},
				{AID: 3, BVID: "BV1cc411c7m3", CID: 13, Title: "云南建水围炉烤豆腐", Duration: 816, Owner: bili.Author{MID: 9, Name: "郑安眠"}},
			}, nil
		},
		detailFn: func(_ context.Context, bvid string) (bili.VideoDetail, error) {
			v := bili.Video{AID: 1, BVID: bvid, CID: 11, Title: "B站推荐视频：Win11 桌面美化全攻略", Duration: 754, Owner: bili.Author{MID: 7, Name: "数码老白"}}
			return bili.VideoDetail{Video: v, Pages: []bili.Page{{CID: 11, Index: 1, Part: "正片", Duration: 754}}}, nil
		},
	}
	ba, btt, _ := newBiliTestApp(t, svc)
	ba.switchMode(modeBili)
	btt.SetSize(1440, 900)
	btt.Frame()
	waitUntil(t, ba, btt, "bili home loaded", func() bool { return ba.bili.homeList(0).loaded })
	settle(btt, pics)
	shoot(t, btt, filepath.Join(dir, "03-bili.png"))
	if err := btt.Click("B站推荐视频：Win11 桌面美化全攻略"); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, ba, btt, "bili player loaded", func() bool {
		bp := ba.bili.player
		return bp != nil && bp.detailLoaded
	})
	settle(btt, pics)
	shoot(t, btt, filepath.Join(dir, "06-player.png"))

	// YouTube home.
	ysvc := &stubYTService{}
	ya := newYT758App(t, ysvc)
	ytt := newTester(ya)
	ya.switchMode(modeYouTube)
	ytt.SetSize(1440, 900)
	ytt.Frame()
	settle(ytt, pics)
	shoot(t, ytt, filepath.Join(dir, "04-youtube.png"))
	_ = yt.Video{}
}

// shootTitleBar crops the top strip of the frame: the title bar with its
// search box and the caption-button safe zone, for a pixel-level check
// that nothing overlaps.
func shootTitleBar(t *testing.T, tt interface{ Image() *image.RGBA }, path string) {
	t.Helper()
	img := tt.Image()
	b := img.Bounds()
	h := min(96, b.Dy())
	crop := image.NewRGBA(image.Rect(0, 0, b.Dx(), h))
	for y := 0; y < h; y++ {
		for x := 0; x < b.Dx(); x++ {
			crop.Set(x, y, img.At(b.Min.X+x, b.Min.Y+y))
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, crop); err != nil {
		t.Fatal(err)
	}
}
