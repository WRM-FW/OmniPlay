package app

import (
	"github.com/egoist/mygo/ui"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// barWidth1724 is the share of row y, between the cover's round corners, in
// the accent from its left on.
func barWidth1724(tt *ui.Tester, accent ui.Color, y, w int) float32 {
	const corner = 12
	img := tt.Image()
	near := func(x int) bool {
		p := img.RGBAAt(x, y)
		return math.Abs(float64(p.R)-float64(accent.R)) < 12 && math.Abs(float64(p.G)-float64(accent.G)) < 12 && math.Abs(float64(p.B)-float64(accent.B)) < 12
	}
	x := corner
	for x < w-corner && near(x) {
		x++
	}
	switch x {
	case corner:
		return 0
	case w - corner:
		return 1
	}
	return float32(x) / float32(w)
}

func saveWatchBarShot(t *testing.T, tt *ui.Tester) {
	dir := os.Getenv("MYDOUYIN_SHOTS")
	if dir == "" {
		return
	}
	f, err := os.Create(filepath.Join(dir, "1724-"+filepath.Base(filepath.Dir(t.Name()))+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

// 设置 → 外观与窗口 colors the bars of every mode's covers: a swatch or a
// #RRGGBB typed, kept in the settings and in a backup. What is no color changes
// nothing, and 跟随主题 is each mode's accent again (#1724).
func TestWatchBarColor1724(t *testing.T) {
	t.Parallel()
	for _, theme := range []string{"light", "dark"} {
		a := settingsApp(t, `{"theme":"`+theme+`","watchBarColor":"url(x)"}`)
		if got := a.current().WatchBarColor; got != "" {
			t.Fatalf("a damaged color loads as %q", got)
		}
		a.openSettings(settingsLook)
		tt := newTester(a)
		tt.Frame()
		is := func(want string) {
			t.Helper()
			tt.Frame()
			if got := a.current().WatchBarColor; got != want {
				t.Fatalf("color %q, want %q", got, want)
			}
		}
		clickScrolledDrain(t, a, tt, "进度条颜色：绿色")
		is("#22c55e")
		clickScrolledDrain(t, a, tt, "自定义进度条颜色")
		tt.Key(ui.Cmd, ui.KeyA)
		tt.Type("#FFE9")
		is("#22c55e")
		tt.Scroll(550, 400, 0, 160)
		tt.Frame()
		shotTo(t, tt, "watch-color-invalid-"+theme)
		tt.Type("A8")
		is("#ffe9a8")
		shotTo(t, tt, "watch-color-"+theme)

		data, err := a.settingsBackupJSON(time.Now())
		if err != nil {
			t.Fatal(err)
		}
		to := settingsApp(t, `{}`)
		if _, err := to.restoreSettings(data); err != nil || to.watchBarHex != "#ffe9a8" {
			t.Fatalf("restored %q: %v", to.watchBarHex, err)
		}

		const w = 300
		drawn := func(color string) float32 {
			accent := ui.Color{}
			bar := ui.NewTester(func(c *ui.Context) {
				defer lockTestView(a)()
				accent = pal.accent
				ui.Box(c).Size(w, 100).Background(ui.Hex("#888888")).Children(func() { a.watchBar(c, 0.5, pal.accent) })
			}, w, 100)
			bar.Frame()
			if color != "" {
				accent = ui.Hex(color)
			}
			return barWidth1724(bar, accent, 98, w)
		}
		if got := drawn("#ffe9a8"); math.Abs(float64(got-0.5)) > 0.03 {
			t.Fatalf("%s: the chosen color is over %.2f of the cover", theme, got)
		}
		clickScrolledDrain(t, a, tt, "进度条颜色跟随主题")
		is("")
		if got := drawn(""); math.Abs(float64(got-0.5)) > 0.03 {
			t.Fatalf("%s: the accent is over %.2f of the cover", theme, got)
		}
	}
}
