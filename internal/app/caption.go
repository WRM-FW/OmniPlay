package app

import "github.com/egoist/mygo/ui"

// OmniPlay draws its own caption buttons (HideWindowButtons): MyGo's
// native hover backplate is a 36x28 rounded pill inset in the button,
// which reads as a floating block. Win11's own buttons fill the whole
// 46-wide, title-bar-tall button on hover, square to the window edge:
// gray for minimize/maximize, red with a white glyph for close.

// Glyphs are drawn on a 10x10 grid filling the whole viewBox, so at
// Size(10,10) the glyph itself is 10px — not a 24-grid glyph shrunk
// inside padding, which rendered ~6px and read as tiny.
func captionIcon(paths string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10" fill="none" stroke="currentColor" stroke-width="1">` + paths + `</svg>`))
}

var (
	iconCaptionMin     = captionIcon(`<path d="M0 5h10"/>`)
	iconCaptionMax     = captionIcon(`<rect x="0.5" y="0.5" width="9" height="9"/>`)
	iconCaptionRestore = captionIcon(`<path d="M2.5 2.5h7v7h-7z"/><path d="M0.5 7.5v-7h7"/>`)
	iconCaptionClose   = captionIcon(`<path d="M0 0l10 10M10 0L0 10"/>`)
)

// Caption geometry, locked to the shell's content card and title bar:
// the buttons sit inside the card's top-right corner (shellCardGap from
// the window edge), exactly topBarHeight tall — no more, no less — so
// the hover fill never crosses the title bar's top or bottom edge, and
// the 10px glyph centers on the title bar's center line, the same line
// the refresh/search controls sit on.
const (
	captionTop    = shellCardGap
	captionRight  = shellCardGap
	captionHeight = topBarHeight
	captionGlyph  = 10
)

const captionButtonW = 46

// captionButtons is the minimize/maximize/close row at the window's
// top-right corner, over the title bar.
func (a *app) captionButtons(c *ui.Context) {
	if a.fullScreen() || (a.clear && a.clearStage) {
		return
	}
	maximized := a.win != nil && a.win.IsMaximized()
	ui.Row(c.Key("caption-buttons")).Absolute().Top(captionTop).Right(captionRight).
		Height(captionHeight).Clip().ZIndex(200).Children(func() {
		a.captionButton(c, "caption-min", iconCaptionMin, "最小化", false, func() {
			if a.win != nil {
				a.win.Minimize()
			}
		})
		icon, label := iconCaptionMax, "最大化"
		if maximized {
			icon, label = iconCaptionRestore, "还原"
		}
		a.captionButton(c, "caption-max", icon, label, false, func() {
			if a.win == nil {
				return
			}
			if a.win.IsMaximized() {
				a.win.Unmaximize()
			} else {
				a.win.Maximize()
			}
		})
		a.captionButton(c, "caption-close", iconCaptionClose, "关闭", true, func() {
			if a.win != nil {
				a.win.Close()
			}
		})
	})
}

func (a *app) captionButton(c *ui.Context, key string, icon *ui.SVG, label string, closeBtn bool, act func()) {
	b := ui.ButtonBase(c.Key(key)).Size(captionButtonW, captionHeight).Center().
		Label(tl(label)).FocusRing(false)
	if closeBtn {
		// The close button sits in the content card's rounded corner:
		// clip its hover fill to that corner so red never paints
		// outside the window's rounded rectangle.
		b.Radius(0, shellCardRadius, 0, 0).Clip()
	} else {
		// Hover fill clipped to the button rect, which is exactly the
		// title bar's height: never past its top or bottom edge.
		b.Radius(0).Clip()
	}
	bg, fg := ui.Transparent, pal.text
	switch {
	case closeBtn && b.Pressed():
		bg, fg = ui.Hex("#a4262c"), white
	case closeBtn && b.Hovered():
		bg, fg = ui.Hex("#c42b1c"), white
	case b.Pressed():
		bg = pal.press
	case b.Hovered():
		bg = pal.hover
	}
	b.Background(bg)
	b.Children(func() {
		ui.Icon(c, icon).Size(captionGlyph, captionGlyph).TextColor(fg)
	})
	if b.Clicked() {
		act()
	}
}
