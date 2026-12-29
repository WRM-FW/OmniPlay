package app

import "github.com/egoist/mygo/ui"

// navWidth is the NavigationView column's width, as Windows 11's Settings
// and Explorer lay theirs out.
const navWidth = float32(220)

// navCompactWidth is the NavigationView's compact (icons-only) width, used
// under navCompactBelow so a platform's own sidebar and top bar keep room —
// Windows 11's NavigationView collapses the same way.
const (
	navCompactWidth = float32(64)
	navCompactBelow = float32(1250)
)

// navView is OmniPlay's left navigation: a Windows 11 NavigationView in
// MyGo drawing — the scheme-B brand at the top, 主页 and the four platforms
// as 40px rows with an accent bar on the chosen one, 设置 pinned at the
// bottom. The column itself paints nothing, so the window's Mica shows
// through it; the content beside it stays opaque.
// navWidthFor is the NavigationView's width at this window size, 0 while
// it is hidden; layout math that sizes content beside it subtracts this.
func (a *app) navWidthFor(c *ui.Context) float32 {
	if !a.navVisible() {
		return 0
	}
	winW, _ := c.Size()
	return onOff(winW > 0 && winW < navCompactBelow, navCompactWidth, navWidth)
}

func (a *app) navView(c *ui.Context) {
	winW, _ := c.Size()
	compact := winW > 0 && winW < navCompactBelow
	width := onOff(compact, navCompactWidth, navWidth)
	ui.Column(c.Key("nav")).Width(width).Shrink(0).Padding(12, 12, 12, 12).Gap(2).Children(func() {
		ui.Row(c.Key("nav-brand")).Height(48).Padding(0, 8, 4, 8).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Image(c, omniLogo(pal.dark)).Size(28, 28).Radius(7)
			if !compact {
				ui.Text(c, "OmniPlay").FontSize(15).FontWeight(boldWeight(600)).TextColor(pal.text).SingleLine()
			}
		})
		for _, m := range builtinModes {
			a.navItem(c, m, compact)
		}
		ui.Box(c).Grow(1)
		b := ui.ButtonBase(c.Key("nav:settings")).Row().Height(40).Padding(0, 8, 0, 8).Gap(12).
			Radius(6).AlignItems(ui.Center).Justify(ui.Start).FocusRing(false).Label(tl("设置"))
		if a.settingsOpen {
			b.Background(pal.hover)
		} else if b.Hovered() {
			b.Background(pal.hover)
		}
		b.Children(func() {
			ui.Icon(c, iconSettings).Size(18, 18).TextColor(pal.muted)
			if !compact {
				ui.Text(c, tl("设置")).FontSize(14).TextColor(pal.text).SingleLine()
			}
		})
		if b.Clicked() {
			a.openSettings(settingsChannels)
		}
	})
}

// navItem is one NavigationView row: the platform's own logo, its name, and
// on the chosen row the Fluent accent bar and a filled background.
func (a *app) navItem(c *ui.Context, m appMode, compact bool) {
	on := a.mode == m && !a.settingsOpen
	b := ui.ButtonBase(c.Key("nav:"+m.String())).Row().Height(40).Padding(0, 8, 0, 8).Gap(12).
		Radius(6).AlignItems(ui.Center).Justify(ui.Start).FocusRing(false).Label(tl(modeTitle(m)))
	switch {
	case on:
		b.Background(pal.hover)
	case b.Hovered():
		b.Background(pal.hover)
	}
	b.Children(func() {
		if on {
			ui.Box(c).Absolute().Left(0).Top(10).Width(3).Height(20).Radius(1.5).Background(pal.accent)
		}
		ui.Image(c, modeLogo(m)).Size(20, 20).Radius(5)
		if !compact {
			ui.Text(c, tl(onOff(m == modeHome, "主页", modeTitle(m)))).FontSize(14).
				FontWeight(boldWeight(onOff(on, 600, 400))).TextColor(pal.text).SingleLine()
		}
	})
	if b.Clicked() {
		a.settingsOpen = false
		a.switchMode(m)
	}
}
