package app

import (
	"bytes"
	"douyin/internal/bili"
	"github.com/egoist/mygo/ui"
	"image/png"
	"slices"
	"testing"
	"time"
)

// OmniPlay's five modes each have their own brand logo: the aggregate home
// the scheme-B mark, the four platforms theirs.
func TestBrandLogoPerMode(t *testing.T) {
	t.Parallel()
	a := &app{}
	cases := []struct {
		mode appMode
		want *ui.Bitmap
	}{
		{modeHome, omniLogo(pal.dark)},
		{modeBili, biliLogo},
		{modeDouyin, douyinLogo},
		{modeTikTok, tiktokLogo},
	}
	seen := make(map[*ui.Bitmap]appMode, len(cases))
	for _, tc := range cases {
		a.mode = tc.mode
		got := a.brandLogo()
		if got == nil || got != tc.want {
			t.Fatalf("%s brandLogo = %v, want non-nil %v", tc.mode, got, tc.want)
		}
		if prev, dup := seen[got]; dup {
			t.Fatalf("%s shares bitmap with %s", tc.mode, prev)
		}
		seen[got] = tc.mode
	}
}

func TestModeLogosTransparentCorners(t *testing.T) {
	t.Parallel()
	assets := []struct {
		name string
		raw  []byte
	}{
		{"douyin_logo.png", douyinLogoPNG},
		{"tiktok_logo.png", tiktokLogoPNG},
		{"bili_logo.png", biliLogoPNG},
	}
	for _, asset := range assets {
		img, err := png.Decode(bytes.NewReader(asset.raw))
		if err != nil {
			t.Fatalf("decode %s: %v", asset.name, err)
		}
		b := img.Bounds()
		if b.Dx() != 256 || b.Dy() != 256 {
			t.Fatalf("%s size = %dx%d, want 256x256", asset.name, b.Dx(), b.Dy())
		}
		corners := [][2]int{
			{b.Min.X, b.Min.Y},
			{b.Max.X - 1, b.Min.Y},
			{b.Min.X, b.Max.Y - 1},
			{b.Max.X - 1, b.Max.Y - 1},
			{b.Min.X + 4, b.Min.Y + 4},
			{b.Max.X - 5, b.Min.Y + 4},
			{b.Min.X + 4, b.Max.Y - 5},
			{b.Max.X - 5, b.Max.Y - 5},
		}
		for _, pt := range corners {
			_, _, _, alpha := img.At(pt[0], pt[1]).RGBA()
			if alpha != 0 {
				t.Fatalf("%s corner (%d,%d) alpha = %d, want 0 (transparent rounded corner)", asset.name, pt[0], pt[1], alpha)
			}
		}
		for _, pt := range [][2]int{{28, 28}, {228, 28}, {28, 228}, {228, 228}} {
			_, _, _, a := img.At(pt[0], pt[1]).RGBA()
			if a>>8 < 240 {
				t.Fatalf("%s cushion pixel (%d,%d) alpha = %d, want opaque squircle base", asset.name, pt[0], pt[1], a>>8)
			}
		}
	}
}

// allModesApp is an app on 抖音 whose other modes open on stubs.
func allModesApp(t *testing.T) (*app, *ui.Tester) {
	t.Helper()
	t.Setenv("HOME", t.TempDir()) // tiktok.New reads TikTok/cookies.json under it
	a := withRoots(&app{
		pages:          []*page{stub("推荐", 1)},
		posted:         make(chan func(), 256),
		newBiliService: func(bili.Config) bili.Service { return &stubBiliService{} },
	})
	tt := newTester(a)
	tt.Frame()
	return a, tt
}

// 循环切换模式 goes round the four modes in the navigation's order, from any
// page, and past the one 分屏 plays beside the main pane.
func TestCycleModeKey(t *testing.T) {
	a, tt := allModesApp(t)
	a.switchMode(modeDouyin)
	tt.Frame()
	var got []appMode
	for range len(modeLayout{}.ordered()) {
		tt.Key(0, ui.KeyM)
		tt.Frame()
		got = append(got, a.mode)
	}
	if want := []appMode{modeTikTok, modeHome, modeBili, modeDouyin}; !slices.Equal(got, want) {
		t.Fatalf("M went %v, want %v", got, want)
	}

	a.split.on, a.split.side = true, modeBili
	a.switchMode(modeHome)
	a.cycleMode()
	if a.mode != modeDouyin {
		t.Fatalf("with B站 beside, from 主页 to %v; want Douyin", a.mode)
	}
}

// The modes' order and the ones hidden load from the settings, a damaged or
// ten-mode list as far as it reads, and go into a backup and out of it. The
// aggregate home always shows.
func TestModeLayoutSettings(t *testing.T) {
	t.Parallel()
	if s := settingsApp(t, `{}`).current(); s.ModeOrder != nil || s.HiddenModes != nil {
		t.Fatalf("a first launch saves order %q hidden %q", s.ModeOrder, s.HiddenModes)
	}
	a := settingsApp(t, `{"modeOrder":["youtube","douyin","bogus","youtube","hongguo"],
		"hiddenModes":["douyin","hongguo","tiktok","bilibili","youtube","renren","tvbox","fanqie","live","ximalaya","dongpian"]}`)
	if got, want := a.modes.ordered(), []appMode{modeDouyin, modeHome, modeBili, modeTikTok}; !slices.Equal(got, want) {
		t.Fatalf("order %v, want %v", got, want)
	}
	if got := a.modes.shown(); !slices.Equal(got, []appMode{modeHome}) {
		t.Fatalf("with every platform hidden the lists show %v, want the home alone", got)
	}
	s := a.current()
	if !slices.Equal(s.ModeOrder, []string{"douyin", "home", "bilibili", "tiktok"}) ||
		!slices.Equal(s.HiddenModes, []string{"douyin", "bilibili", "tiktok"}) {
		t.Fatalf("saved order %q hidden %q", s.ModeOrder, s.HiddenModes)
	}

	data, err := a.settingsBackupJSON(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	to := settingsApp(t, `{"edgeDockOff":true}`)
	if _, err := to.restoreSettings(data); err != nil {
		t.Fatal(err)
	}
	if !to.modes.equal(a.modes) || to.dockOff {
		t.Fatalf("restored order %v shown %v dock off %v", to.modes.ordered(), to.modes.shown(), to.dockOff)
	}

	a.modes.reset()
	if order, hidden := a.modes.names(); order != nil || hidden != nil {
		t.Fatalf("after reset the settings keep order %q hidden %q", order, hidden)
	}
}

// 循环切换模式 lists the modes in the order set, without the hidden ones.
func TestModeListsFollowLayout(t *testing.T) {
	a, tt := allModesApp(t)
	a.modes.move(modeBili, -1) // before the home
	for _, m := range []appMode{modeTikTok} {
		a.modes.hide(m, true)
	}
	a.switchMode(modeDouyin)
	tt.Frame()
	var got []appMode
	for range 3 {
		tt.Key(0, ui.KeyM)
		tt.Frame()
		got = append(got, a.mode)
	}
	if want := []appMode{modeBili, modeHome, modeDouyin}; !slices.Equal(got, want) {
		t.Fatalf("M went %v, want %v", got, want)
	}
}

// 设置 → 频道与账号 moves a mode up and hides it; the home stays shown.
func TestModeSettingsPage(t *testing.T) {
	t.Parallel()
	a := withRoots(&app{pages: []*page{stub("推荐", 1)}})
	tt := newTester(a)
	for _, m := range []appMode{modeTikTok} {
		a.modes.hide(m, true)
	}
	a.openSettings(settingsChannels)
	tt.Frame()
	for _, label := range []string{"哔哩哔哩 上移", "显示 哔哩哔哩", "显示 抖音"} {
		clickScrolledDrain(t, a, tt, label)
		tt.Frame()
	}
	if got := a.modes.ordered()[0]; got != modeBili {
		t.Fatalf("上移 left %v first", got)
	}
	if got := a.modes.shown(); !slices.Equal(got, []appMode{modeHome}) {
		t.Fatalf("after hiding B站 and then 抖音 the lists show %v; want the home kept", got)
	}
}

// The side pane offers B站, and nothing else.
func TestSideModeSwitcherOffersBiliOnly(t *testing.T) {
	a, tt := allModesApp(t)
	a.splitOpen()
	a.split.menu = sideMenuMode
	tt.Frame()

	if _, okBili := tt.Find("副栏看 哔哩哔哩"); !okBili {
		t.Fatalf("side mode menu missing B站: texts=%q", tt.Texts())
	}
	for _, gone := range []string{"副栏看 抖音", "副栏看 TikTok", "副栏看 OmniPlay", "副栏看 YouTube"} {
		if _, ok := tt.Find(gone); ok {
			t.Fatalf("side mode menu offers %q: %q", gone, tt.Texts())
		}
	}
}
