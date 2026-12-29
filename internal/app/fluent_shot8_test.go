package app

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"douyin/internal/hub"
)

// TestFluentShot8 renders the aggregate home (three platforms, no
// YouTube in the nav) and composites the self-drawn caption buttons at
// their spec: 46 wide, topBarHeight tall, hover fill full-bleed square
// (gray, close red #c42b1c white glyph). Runs only with DY_FLUENT_SHOT8=dir.
func TestFluentShot8(t *testing.T) {
	dir := os.Getenv("DY_FLUENT_SHOT8")
	if dir == "" {
		t.Skip("no DY_FLUENT_SHOT8")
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
	shoot(t, tt, filepath.Join(dir, "01-home.png"))
	shootCrop(t, tt, filepath.Join(dir, "02-home-topright.png"), image.Rect(1080, 0, 1440, 120))

	const scale, bw, bh = 3, captionButtonW, topBarHeight
	img := image.NewRGBA(image.Rect(0, 0, bw*3*scale, bh*2*scale))
	bg := color.RGBA{0xF7, 0xF7, 0xF7, 0xFF}
	for y := range bh * 2 * scale {
		for x := range bw * 3 * scale {
			img.Set(x, y, bg)
		}
	}
	fill := func(col, row int, c color.RGBA) { // full-bleed hover, square
		for y := range bh * scale {
			for x := range bw * scale {
				img.Set((col*bw)*scale+x, (row*bh)*scale+y, c)
			}
		}
	}
	gray := color.RGBA{0xE8, 0xE8, 0xE8, 0xFF}
	red := color.RGBA{0xC4, 0x2B, 0x1C, 0xFF}
	fill(0, 1, gray)
	fill(1, 1, gray)
	fill(2, 1, red)
	glyph := func(col, row, kind int, c color.RGBA) {
		cx, cy := (col*bw+bw/2)*scale, (row*bh+bh/2)*scale
		put := func(x, y int) {
			for dy := range scale {
				for dx := range scale {
					img.Set(cx+x*scale+dx, cy+y*scale+dy, c)
				}
			}
		}
		switch kind {
		case 0:
			for x := -5; x <= 5; x++ {
				put(x, 0)
			}
		case 1:
			for i := -5; i <= 5; i++ {
				put(i, -5)
				put(i, 5)
				put(-5, i)
				put(5, i)
			}
		case 2:
			for i := -5; i <= 5; i++ {
				put(i, i)
				put(i, -i)
			}
		}
	}
	ink := color.RGBA{0x1A, 0x1A, 0x1A, 0xFF}
	whiteC := color.RGBA{0xFF, 0xFF, 0xFF, 0xFF}
	for row := range 2 {
		for col := range 3 {
			c := ink
			if row == 1 && col == 2 {
				c = whiteC
			}
			glyph(col, row, col, c)
		}
	}
	f, err := os.Create(filepath.Join(dir, "03-caption-closeup.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}
