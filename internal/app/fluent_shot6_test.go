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

// TestFluentShot6 renders the home top-right corner and composites the
// native caption buttons over it at Win11 size (46x32 each, transparent at
// rest, close red only on hover), since the test renderer has no native
// caption. Runs only with DY_FLUENT_SHOT6=dir.
func TestFluentShot6(t *testing.T) {
	dir := os.Getenv("DY_FLUENT_SHOT6")
	if dir == "" {
		t.Skip("no DY_FLUENT_SHOT6")
	}
	if captionButtonHeight != 32 {
		t.Fatalf("caption height %d, want 32", captionButtonHeight)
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
	shootCrop(t, tt, filepath.Join(dir, "01-home-topright.png"), image.Rect(1080, 0, 1440, 120))

	// Caption close-up at 3x: rest row and hover row (min/max light gray,
	// close red with white glyph), dark background as in the user's shot.
	const scale, bw, bh = 3, 46, 32
	img := image.NewRGBA(image.Rect(0, 0, bw*3*scale, bh*2*scale))
	bg := color.RGBA{0x20, 0x20, 0x20, 0xFF}
	for y := range bh * 2 * scale {
		for x := range bw * 3 * scale {
			img.Set(x, y, bg)
		}
	}
	plate := func(col, row int, c color.RGBA) { // MyGo's 36x28 inset plate, r6
		x0, y0 := (col*bw+5)*scale, (row*bh+2)*scale
		for y := range 28 * scale {
			for x := range 36 * scale {
				img.Set(x0+x, y0+y, c)
			}
		}
	}
	glyph := func(col, row int, kind int, c color.RGBA) {
		cx, cy := (col*bw+bw/2)*scale, (row*bh+bh/2)*scale
		put := func(x, y int) {
			for dy := range scale {
				for dx := range scale {
					img.Set(cx+x*scale+dx, cy+y*scale+dy, c)
				}
			}
		}
		switch kind {
		case 0: // minimize
			for x := -5; x <= 5; x++ {
				put(x, 0)
			}
		case 1: // maximize
			for i := -5; i <= 5; i++ {
				put(i, -5)
				put(i, 5)
				put(-5, i)
				put(5, i)
			}
		case 2: // close
			for i := -5; i <= 5; i++ {
				put(i, i)
				put(i, -i)
			}
		}
	}
	white := color.RGBA{0xFF, 0xFF, 0xFF, 0xFF}
	gray := color.RGBA{0x3A, 0x3A, 0x3A, 0xFF}
	red := color.RGBA{0xC4, 0x2B, 0x1C, 0xFF}
	for i := range 3 {
		glyph(i, 0, i, white)
	}
	plate(0, 1, gray)
	plate(1, 1, gray)
	plate(2, 1, red)
	for i := range 3 {
		glyph(i, 1, i, white)
	}
	f, err := os.Create(filepath.Join(dir, "02-caption-closeup.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}
