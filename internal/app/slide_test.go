package app

import (
	"douyin/internal/dy"
	"github.com/egoist/mygo/ui"
	"image"
	"image/color"
	"path/filepath"
	"testing"
)

// solidCover is a portrait cover all in c.
func solidCover(c color.RGBA) *picture {
	img := image.NewRGBA(image.Rect(0, 0, 90, 160))
	for i := range img.Pix {
		img.Pix[i] = []uint8{c.R, c.G, c.B, 255}[i%4]
	}
	return &picture{bmp: ui.NewBitmap(img)}
}

var (
	red  = color.RGBA{255, 0, 0, 255}
	blue = color.RGBA{0, 0, 255, 255}
)

func isRed(c color.RGBA) bool  { return c.R > 200 && c.B < 60 }
func isBlue(c color.RGBA) bool { return c.B > 200 && c.R < 60 }

// Stepping to the next video slides the last one's cover up and out as the
// next one's comes in from below; once in, the picture shows as it is.
func TestStepSlides(t *testing.T) {
	t.Parallel()
	im := newImages(func(string) ([]byte, error) { select {} }, func(func()) {})
	im.m["red"] = solidCover(red)
	im.m["blue"] = solidCover(blue)
	p := &page{title: "推荐", done: true, list: []*slot{
		{v: dy.Video{ID: "a", Poster: "red"}, loading: true},
		{v: dy.Video{ID: "b", Poster: "blue"}, loading: true},
	}}
	a := withRoots(&app{pages: []*page{p}, img: im})
	tt := newTester(a)
	tt.Frame()
	at := func(y float32) color.RGBA {
		return tt.Image().RGBAAt(600, int(y))
	}
	a.step(1)
	tt.Frame()
	tt.Advance(slideTime / 3)
	top, bottom := at(140), at(450)
	if !isRed(top) || !isBlue(bottom) {
		t.Fatalf("mid slide: top %v, bottom %v; want the red cover leaving above the blue one", top, bottom)
	}
	tt.Advance(slideTime)
	tt.Frame()
	if a.slide != nil {
		t.Fatal("the slide did not end")
	}
	if c := at(140); !isBlue(c) {
		t.Fatalf("after the slide the top shows %v, want the blue cover", c)
	}
}

// With the system asking for less motion a step cuts straight over, unless
// 系统关闭动画时保留上下滑动 is on: then 抖音's wheel and arrow keys slide as
// they do with motion on, and nothing else does (#1555).
func TestReducedMotionStepSlides1555(t *testing.T) {
	t.Parallel()
	key := func(k ui.Key) func(*app, *ui.Tester) { return func(_ *app, tt *ui.Tester) { tt.Key(0, k) } }
	wheel := func(dy float32) func(*app, *ui.Tester) {
		return func(_ *app, tt *ui.Tester) { tt.Scroll(600, 300, 0, dy) }
	}
	autoNext := func(a *app, _ *ui.Tester) {
		a.advanceAfterFrame(a.cur(), a.shownVideo())
		(<-a.posted)()
	}
	for _, tc := range []struct {
		name  string
		on    bool
		up    bool
		act   func(*app, *ui.Tester)
		slide bool
	}{
		{name: "off, key", act: key(ui.KeyDown)},
		{name: "off, wheel", act: wheel(6)},
		{name: "on, down key", on: true, act: key(ui.KeyDown), slide: true},
		{name: "on, up key", on: true, up: true, act: key(ui.KeyUp), slide: true},
		{name: "on, wheel down", on: true, act: wheel(6), slide: true},
		{name: "on, wheel up", on: true, up: true, act: wheel(-6), slide: true},
		{name: "on, 连播", on: true, act: autoNext},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			im := newImages(func(string) ([]byte, error) { select {} }, func(func()) {})
			im.m["red"], im.m["blue"] = solidCover(red), solidCover(blue)
			p := &page{title: "推荐", done: true, list: []*slot{
				{v: dy.Video{ID: "a", Poster: "red"}, loading: true},
				{v: dy.Video{ID: "b", Poster: "blue"}, loading: true},
			}}
			if tc.up { // from the second, red, back to the first, blue
				p.list[0].v.Poster, p.list[1].v.Poster, p.idx = "blue", "red", 1
			}
			a := withRoots(&app{pages: []*page{p}, img: im, slideAlways: tc.on, autoNext: true, posted: make(chan func(), 8)})
			tt := ui.NewTesterWith(func(c *ui.Context) {
				unlock := lockTestView(a)
				defer unlock()
				a.view(c)
			}, 1100, 760, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
			tt.Frame()
			from := p.idx
			tc.act(a, tt)
			tt.Frame()
			tt.Advance(slideTime / 3)
			if p.idx == from {
				t.Fatal("the step did not move to the other video")
			}
			at := func(y int) color.RGBA { return tt.Image().RGBAAt(600, y) }
			// By now the cover left fills only the end it leaves by: the top
			// going down, the bottom going up.
			leaving, coming := at(140), at(450)
			if tc.up {
				leaving, coming = at(570), at(300)
			}
			if tc.slide && (!isRed(leaving) || !isBlue(coming)) {
				t.Fatalf("mid slide: leaving %v, coming %v; want red going as blue comes", leaving, coming)
			}
			if !tc.slide && (!isBlue(leaving) || !isBlue(coming)) {
				t.Fatalf("after a cut: %v and %v; want the blue cover at once", leaving, coming)
			}
			tt.Advance(slideTime)
			tt.Frame()
			if !isBlue(at(140)) || !isBlue(at(450)) {
				t.Fatalf("after the step: %v and %v, want the blue cover", at(140), at(450))
			}
		})
	}
}

func TestSlideAlwaysSetting1555(t *testing.T) {
	t.Parallel()
	file := filepath.Join(t.TempDir(), "settings.json")
	a := withRoots(&app{pages: []*page{stub("推荐", 1)}})
	a.loadSettings(file)
	if a.slideAlways {
		t.Fatal("on by default; it should follow the system")
	}
	// The switch left 设置 in the simplification; a value saved before
	// still loads and is kept.
	tt := newTester(a)
	a.openSettings(settingsWatch)
	tt.Frame()
	if tt.HasText("系统关闭动画时保留上下滑动开关") {
		t.Fatal("the removed switch is still offered")
	}
	a.slideAlways = true
	flushTestSettings(t, a)
	next := &app{}
	next.loadSettings(file)
	if !next.slideAlways {
		t.Fatal("the switch was not kept")
	}
}
