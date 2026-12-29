package app

import "github.com/egoist/mygo/ui"

// OmniPlay draws its own caption buttons (HideWindowButtons): MyGo's
// native hover backplate is a 36x28 rounded pill inset in the button,
// which reads as a floating block. Win11's own buttons fill the whole
// 46-wide, title-bar-tall button on hover, square to the window edge:
// gray for minimize/maximize, red with a white glyph for close.

var (
	iconCaptionMin     = strokeIcon(`<path d="M5 12h14"/>`)
	iconCaptionMax     = strokeIcon(`<rect x="6" y="6" width="12" height="12"/>`)
	iconCaptionRestore = strokeIcon(`<path d="M9 9h9v9H9z"/><path d="M6 15V6h9"/>`)
	iconCaptionClose   = strokeIcon(`<path d="M6 6l12 12M18 6L6 18"/>`)
)

const captionButtonW = 46

// captionButtons is the minimize/maximize/close row at the window's
// top-right corner, over the title bar.
func (a *app) captionButtons(c *ui.Context) {
	if a.fullScreen() || (a.clear && a.clearStage) {
		return
	}
	maximized := a.win != nil && a.win.IsMaximized()
	ui.Row(c.Key("caption-buttons")).Absolute().Top(0).Right(0).
		Height(topBarHeight).ZIndex(200).Children(func() {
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
	b := ui.ButtonBase(c.Key(key)).Size(captionButtonW, topBarHeight).Center().
		Radius(0).Label(tl(label)).FocusRing(false)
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
		ui.Icon(c, icon).Size(11, 11).TextColor(fg)
	})
	if b.Clicked() {
		act()
	}
}
