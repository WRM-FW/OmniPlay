package app

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"douyin/internal/hub"
)

// Batches repeat themselves; appending must drop repeats but keep
// accepting new items batch after batch with no total cap.
func TestHomeAppendNewDedupesAndKeepsGoing(t *testing.T) {
	h := &aggHomeState{}
	mk := func(src hub.Source, from, n int) []hub.Item {
		var out []hub.Item
		for i := from; i < from+n; i++ {
			out = append(out, hub.Item{Source: src, ID: fmt.Sprint(i), Title: "v"})
		}
		return out
	}
	if n := homeAppendNew(h, mk(hub.Bili, 0, 20)); n != 20 {
		t.Fatalf("first batch new = %d", n)
	}
	if n := homeAppendNew(h, mk(hub.Bili, 10, 20)); n != 10 {
		t.Fatalf("overlap batch new = %d, want 10", n)
	}
	if n := homeAppendNew(h, mk(hub.Bili, 0, 30)); n != 0 {
		t.Fatalf("repeat batch new = %d, want 0 (caller asks another batch)", n)
	}
	// Same ID on another source is a different video.
	if n := homeAppendNew(h, mk(hub.Douyin, 0, 6)); n != 6 {
		t.Fatalf("other source new = %d", n)
	}
	for batch := 0; batch < 50; batch++ {
		homeAppendNew(h, mk(hub.TikTok, batch*15, 15))
	}
	if len(h.items) != 20+10+6+750 {
		t.Fatalf("items = %d, want no cap", len(h.items))
	}
}

// TestFluentShot9 renders the aggregate home deep with videos and the
// loading-more footer. Runs only with DY_FLUENT_SHOT9=dir.
func TestFluentShot9(t *testing.T) {
	dir := os.Getenv("DY_FLUENT_SHOT9")
	if dir == "" {
		t.Skip("no DY_FLUENT_SHOT9")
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
	srcs := []hub.Source{hub.Bili, hub.Douyin, hub.TikTok}
	for i := 0; i < 90; i++ {
		homeAppendNew(&a.aggHome, []hub.Item{{
			Source: srcs[i%3], ID: fmt.Sprint(i),
			Title: fmt.Sprintf("推荐视频 %d：三平台聚合无限下滑", i+1), Author: "作者",
		}})
	}
	a.aggHome.loaded = true
	a.aggHome.loadingMore = true
	a.mode = modeHome
	tt := newTester(a)
	tt.SetSize(1440, 900)
	settle(tt, pics)
	shoot(t, tt, filepath.Join(dir, "01-home-many.png"))
	// Footer state at the bottom of the list.
	a.aggHome.list.ScrollToEnd()
	settle(tt, pics)
	shoot(t, tt, filepath.Join(dir, "02-home-loading-more.png"))
	shootCrop(t, tt, filepath.Join(dir, "03-footer.png"), image.Rect(280, 760, 1440, 900))
	shootCrop(t, tt, filepath.Join(dir, "04-caption.png"), image.Rect(1080, 0, 1440, 90))

	// Pixel-measure the rendered caption glyphs: dark pixels in the
	// caption zone must span ~10px tall, centered on the title-bar
	// center line (shellCardGap + topBarHeight/2).
	img := tt.Image()
	minY, maxY := 1<<30, -1
	for y := 0; y < 90; y++ {
		for x := 1440 - int(captionRight) - 3*captionButtonW; x < 1440-int(captionRight); x++ {
			r, g, b, _ := img.At(x, y).RGBA()
			if r>>8 < 90 && g>>8 < 90 && b>>8 < 90 {
				minY, maxY = min(minY, y), max(maxY, y)
			}
		}
	}
	center := float64(minY+maxY) / 2
	want := float64(captionTop) + float64(captionHeight)/2
	t.Logf("caption glyph pixels y=%d..%d center=%.1f want=%.1f height=%d", minY, maxY, center, want, maxY-minY+1)
	if maxY < 0 || math.Abs(center-want) > 1.5 || maxY-minY+1 < 9 || maxY-minY+1 > 12 {
		t.Fatalf("caption glyph off spec: y=%d..%d center=%.1f want %.1f", minY, maxY, center, want)
	}
	if captionHeight != topBarHeight || captionGlyph != 10 || captionButtonW != 46 {
		t.Fatalf("caption spec drifted: h=%d glyph=%d w=%d", captionHeight, captionGlyph, captionButtonW)
	}

	// Composite closeup at 4x: title bar, refresh outline and the three
	// caption buttons on one center line; close hover red clipped by
	// the card's 16px top-right corner (gray outside the arc).
	const sc = 4
	W, H := (32+3*captionButtonW+int(captionRight))*sc, (int(captionTop)+captionHeight+16)*sc
	out := image.NewRGBA(image.Rect(0, 0, W, H))
	gray := color.RGBA{0xE9, 0xE9, 0xE9, 0xFF}
	whiteC := color.RGBA{0xFF, 0xFF, 0xFF, 0xFF}
	red := color.RGBA{0xC4, 0x2B, 0x1C, 0xFF}
	ink := color.RGBA{0x1A, 0x1A, 0x1A, 0xFF}
	cardX1 := W - int(captionRight)*sc // card right edge
	cardY0 := int(captionTop) * sc
	for y := range H {
		for x := range W {
			out.Set(x, y, gray)
		}
	}
	insideCard := func(x, y int) bool {
		if y < cardY0 || x > cardX1 {
			return false
		}
		// top-right arc, radius shellCardRadius
		cx, cy := cardX1-int(shellCardRadius)*sc, cardY0+int(shellCardRadius)*sc
		if x > cx && y < cy {
			dx, dy := float64(x-cx), float64(y-cy)
			return dx*dx+dy*dy <= float64(int(shellCardRadius)*sc)*float64(int(shellCardRadius)*sc)
		}
		return true
	}
	closeX0 := cardX1 - captionButtonW*sc
	for y := range H {
		for x := range W {
			if !insideCard(x, y) {
				continue
			}
			c := whiteC
			minX0 := cardX1 - 3*captionButtonW*sc
			if x >= minX0 && x < minX0+captionButtonW*sc && y < cardY0+captionHeight*sc {
				c = color.RGBA{0xE8, 0xE8, 0xE8, 0xFF} // minimize hover, clipped to title bar
			}
			if x >= closeX0 && y < cardY0+captionHeight*sc {
				c = red
			}
			out.Set(x, y, c)
		}
	}
	// refresh outline (32px) + glyphs, all on the center line
	cy := cardY0 + captionHeight*sc/2
	rect := func(x0, y0, x1, y1 int, c color.RGBA) {
		for x := x0; x <= x1; x++ {
			out.Set(x, y0, c)
			out.Set(x, y1, c)
		}
		for y := y0; y <= y1; y++ {
			out.Set(x0, y, c)
			out.Set(x1, y, c)
		}
	}
	rect(4*sc, cy-16*sc, 36*sc, cy+16*sc, ink)
	for i := 0; i < 3; i++ {
		cx := cardX1 - (3-i)*captionButtonW*sc + captionButtonW*sc/2
		c := ink
		if i == 2 {
			c = whiteC
		}
		for d := -5 * sc; d <= 5*sc; d++ {
			switch i {
			case 0:
				out.Set(cx+d, cy, c)
			case 1:
				out.Set(cx+d, cy-5*sc, c)
				out.Set(cx+d, cy+5*sc, c)
				out.Set(cx-5*sc, cy+d, c)
				out.Set(cx+5*sc, cy+d, c)
			case 2:
				out.Set(cx+d, cy+d, c)
				out.Set(cx+d, cy-d, c)
			}
		}
	}
	f, err := os.Create(filepath.Join(dir, "05-caption-closeup.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, out); err != nil {
		t.Fatal(err)
	}
}
