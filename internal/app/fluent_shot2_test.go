package app

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"douyin/internal/hub"
)

// TestFluentShot2 renders round two's surfaces for a look by eye: dark
// uniform-grid home, settings top-right, folded sidebar, the merged
// 抖音·TikTok aggregate, and a navigation close-up with official icons.
// Runs only with DY_FLUENT_SHOT2=dir.
func TestFluentShot2(t *testing.T) {
	dir := os.Getenv("DY_FLUENT_SHOT2")
	if dir == "" {
		t.Skip("no DY_FLUENT_SHOT2")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	a := newHubApp(t)
	pics := make(chan func(), 64)
	a.img = newImages(fakeCover, func(fn func()) { pics <- fn })
	for _, h := range []*images{a.hubImages(hub.Douyin), a.hubImages(hub.TikTok), a.hubImages(hub.Bili), a.hubImages(hub.YouTube)} {
		*h = *newImages(fakeCover, func(fn func()) { pics <- fn })
	}
	now := time.Now()
	a.aggHome = aggHomeState{
		loaded: true,
		cont: []hub.Item{
			{Source: hub.Bili, ID: "BV1", Title: "【4K】这可能是今年最好的动画短片", Author: "动画研究所", Cover: "wide:#3d5a80", Duration: 12 * time.Minute, Progress: 3 * time.Minute, WatchedAt: now},
			{Source: hub.Douyin, ID: "d0", Title: "猫猫大战扫地机器人", Author: "喵星日常", Cover: "tall:#e07a5f", Duration: 45 * time.Second, Progress: 20 * time.Second, WatchedAt: now},
			{Source: hub.TikTok, ID: "t0", Title: "POV: your cat judges you", Author: "catmemes", Cover: "tall:#f4a261", Duration: 22 * time.Second, Progress: 5 * time.Second, WatchedAt: now},
			{Source: hub.YouTube, ID: "yt0", Title: "How CPUs work, explained simply", Author: "Tech Explained", Cover: "wide:#2a9d8f", Duration: 18 * time.Minute, Progress: 6 * time.Minute, WatchedAt: now},
		},
		items: []hub.Item{
			{Source: hub.Bili, ID: "BV2", Title: "苹果的折叠屏，让我很不体面", Author: "TESTV", Cover: "wide:#264653", Duration: 13 * time.Minute},
			{Source: hub.Douyin, ID: "d1", Title: "云南建水：5毛钱围炉烤豆腐", Author: "郑安眠", Cover: "tall:#9b5de5", Duration: 6 * time.Minute},
			{Source: hub.TikTok, ID: "t1", Title: "LE SQUISHY MYSTÈRE P1", Author: "Craift", Cover: "tall:#e76f51", Duration: 115 * time.Second},
			{Source: hub.YouTube, ID: "yt1", Title: "lofi hip hop radio 📚 beats to relax/study to", Author: "Lofi Girl", Cover: "wide:#6d597a", Live: true},
			{Source: hub.Douyin, ID: "d2", Title: "这片大海未必有我忧郁 #海边日落", Author: "幻术", Cover: "wide:#457b9d", Duration: 14 * time.Second},
			{Source: hub.Bili, ID: "BV3", Title: "葬送的芙莉莲 第5话", Author: "哔哩哔哩番剧", Cover: "wide:#bc6c25", Duration: 24 * time.Minute},
			{Source: hub.TikTok, ID: "t2", Title: "SPIDER-MAN BRAND NEW DAY | INSANE 4K EDIT", Author: "SPIDEYVERSE 4K", Cover: "tall:#06d6a0", Duration: 43 * time.Second},
			{Source: hub.YouTube, ID: "yt2", Title: "I Built a Working PC Inside Minecraft", Author: "Fundy", Cover: "wide:#606c38", Duration: 22 * time.Minute},
		},
	}
	a.mode = modeHome
	a.orbit.theme = "dark"
	tt := newTester(a)
	tt.SetSize(1440, 900)
	settle(tt, pics)
	shoot(t, tt, filepath.Join(dir, "01-home-dark.png"))
	shootCrop(t, tt, filepath.Join(dir, "05-nav.png"), image.Rect(0, 0, 300, 460))

	a.openSettings(settingsChannels)
	settle(tt, pics)
	shoot(t, tt, filepath.Join(dir, "02-settings.png"))
	shootCrop(t, tt, filepath.Join(dir, "02b-settings-topright.png"), image.Rect(1440-560, 0, 1440, 120))
	a.settingsOpen = false

	a.settingsSave.navCollapsed = true
	settle(tt, pics)
	shoot(t, tt, filepath.Join(dir, "03-nav-collapsed.png"))
	a.settingsSave.navCollapsed = false

	a.closeRemember = true
	a.closeChoiceOpen = true
	settle(tt, pics)
	shoot(t, tt, filepath.Join(dir, "06-close-choice.png"))
	a.closeChoiceOpen = false

	a.settingsSave.shortSource = "both"
	a.openShortEntry()
	settle(tt, pics)
	shoot(t, tt, filepath.Join(dir, "04-short-agg.png"))
}

func shootCrop(t *testing.T, tt interface{ Image() *image.RGBA }, path string, r image.Rectangle) {
	t.Helper()
	img := tt.Image()
	r = r.Intersect(img.Bounds())
	crop := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	for y := 0; y < r.Dy(); y++ {
		for x := 0; x < r.Dx(); x++ {
			crop.Set(x, y, img.At(r.Min.X+x, r.Min.Y+y))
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
