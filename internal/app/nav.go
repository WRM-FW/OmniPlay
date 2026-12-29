package app

import "github.com/egoist/mygo/ui"

// NavigationView geometry, as Windows 11's Settings and Explorer lay
// theirs out: a 280px pane collapsing to a 64px icon rail.
const (
	navWidth        = float32(280)
	navCompactWidth = float32(64)
	navCompactBelow = float32(1250)
)

// navAutoHide reports whether the sidebar is in 自动隐藏 mode: hidden
// until the pointer rests on the window's left edge, then expanded as an
// overlay so the content never jumps.
func (a *app) navAutoHide() bool { return normalizeNavMode(a.settingsSave.navMode) == "auto" }

// navCompact reports whether the resident pane is folded to the icon
// rail: the user's manual fold, or a narrow window.
func (a *app) navCompact(c *ui.Context) bool {
	if a.settingsSave.navCollapsed {
		return true
	}
	winW, _ := c.Size()
	return winW > 0 && winW < navCompactBelow
}

// navWidthFor is the NavigationView's width at this window size, 0 while
// it is hidden or auto-hidden (the overlay takes no layout room); layout
// math that sizes content beside it subtracts this.
func (a *app) navWidthFor(c *ui.Context) float32 {
	if !a.navVisible() || a.navAutoHide() {
		return 0
	}
	return onOff(a.navCompact(c), navCompactWidth, navWidth)
}

// navShell lays out the sidebar beside the content in resident mode, or
// as a hover overlay (with a left-edge trigger strip) in auto-hide mode.
func (a *app) navShell(c *ui.Context, content func()) {
	if !a.navVisible() {
		content()
		return
	}
	if !a.navAutoHide() {
		ui.Row(c.Key("shell")).Fill().AlignItems(ui.Stretch).Children(func() {
			a.navView(c, a.navCompact(c))
			ui.Box(c.Key("shell-content")).Grow(1).MinWidth(0).MinHeight(0).Clip().Children(content)
		})
		return
	}
	// Auto-hide: content takes the whole window; the pane floats over it.
	ui.Box(c.Key("shell")).Fill().Clip().Children(func() {
		ui.Box(c.Key("shell-content")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Clip().Children(content)
		edge := ui.ButtonBase(c.Key("nav-edge")).Absolute().Left(0).Top(0).Bottom(0).Width(10).
			FocusRing(false).Label(tl("展开侧边栏"))
		edge.Children(func() {})
		paneHot := false
		if a.navAutoOpen {
			pane := ui.Box(c.Key("nav-overlay")).Absolute().Left(0).Top(0).Bottom(0).Width(navWidth).
				Shadow(2, 0, 16, -4, pal.cardShadow)
			paneHot = pane.Hovered()
			pane.Children(func() { a.navView(c, false) })
		}
		a.navAutoTick(c, edge.Hovered(), paneHot)
	})
}

// navView is OmniPlay's Windows 11 NavigationView: the scheme-B brand and
// the fold toggle at the top, 主页 / 哔哩哔哩 / YouTube / 抖音·TikTok (one
// merged entry) as 40px rows with the platforms' official icons, 设置
// pinned at the bottom. The pane is the translucent Fluent ground over
// the window's Mica; the chosen row carries the Win11 treatment: a filled
// background plus a 3px system-accent indicator bar.
func (a *app) navView(c *ui.Context, compact bool) {
	width := onOff(compact, navCompactWidth, navWidth)
	ui.Column(c.Key("nav")).Width(width).Shrink(0).Padding(12, 12, 12, 12).Gap(4).
		Background(pal.micaTint).Children(func() {
		ui.Row(c.Key("nav-brand")).Height(52).Padding(0, 4, 4, 8).Gap(8).AlignItems(ui.Center).Children(func() {
			if !compact {
				ui.Image(c, omniLogo(pal.dark)).Size(28, 28).Radius(7)
				ui.Text(c, "OmniPlay").FontSize(15).FontWeight(boldWeight(600)).TextColor(pal.text).SingleLine().Grow(1)
			}
			if !a.navAutoHide() {
				tog := iconButton(c.Key("nav-fold"), iconNavToggle, 16, pal.muted,
					onOff(compact, "展开侧边栏", "折叠侧边栏"))
				if tog.Clicked() {
					a.settingsSave.navCollapsed = !a.settingsSave.navCollapsed
					a.saveSettings()
				}
			}
		})
		a.navItem(c, modeHome, compact)
		a.navItem(c, modeBili, compact)
		a.navItem(c, modeYouTube, compact)
		a.navShortItem(c, compact)
		ui.Box(c).Grow(1)
		a.navRow(c, "nav:settings", tl("设置"), a.settingsOpen, compact, func() {
			ui.Icon(c, iconSettings).Size(18, 18).TextColor(pal.text)
		}, func() { a.openSettings(settingsChannels) })
	})
}

// navItem is one platform row of the NavigationView.
func (a *app) navItem(c *ui.Context, m appMode, compact bool) {
	on := a.mode == m && !a.settingsOpen && !a.shortAgg
	a.navRow(c, "nav:"+m.String(), tl(onOff(m == modeHome, "主页", modeTitle(m))), on, compact, func() {
		if m == modeHome {
			ui.Icon(c, iconHome).Size(18, 18).TextColor(pal.text)
		} else {
			ui.Image(c, modeLogo(m)).Size(20, 20).Radius(5)
		}
	}, func() {
		a.settingsOpen = false
		a.shortAgg = false
		a.switchMode(m)
	})
}

// navShortItem is the merged 抖音·TikTok entry; while it is active and the
// pane is expanded, its three sources sit under it as sub-rows so the
// user can switch 抖音 / TikTok / 二者聚合 in place.
func (a *app) navShortItem(c *ui.Context, compact bool) {
	on := a.shortActive() && !a.settingsOpen
	a.navRow(c, "nav:short", tl("抖音 · TikTok"), on, compact, func() {
		ui.Image(c, douyinLogo).Size(20, 20).Radius(5)
	}, func() { a.openShortEntry() })
	if compact || !on {
		return
	}
	for _, src := range []struct{ id, label string }{
		{"douyin", "抖音"}, {"tiktok", "TikTok"}, {"both", "二者聚合"},
	} {
		src := src
		picked := a.shortSource() == src.id
		b := ui.ButtonBase(c.Key("nav:short:"+src.id)).Row().Height(32).
			Padding(0, 12, 0, 46).Gap(8).Radius(fluentRadiusNav).AlignItems(ui.Center).
			Justify(ui.Start).FocusRing(false).Label(tl(src.label))
		switch {
		case picked:
			b.Background(pal.press)
		case b.Hovered():
			b.Background(pal.hover)
		}
		b.Children(func() {
			ui.Text(c, tl(src.label)).FontSize(13).
				FontWeight(boldWeight(onOff(picked, 600, 400))).TextColor(pal.text).SingleLine()
		})
		if b.Clicked() {
			a.pickShortSource(src.id)
		}
	}
}

// navRow is a single NavigationView row with the Win11 states: chosen is
// a filled background with the accent indicator bar, hover a lighter
// fill, pressed darker still.
func (a *app) navRow(c *ui.Context, key, label string, on, compact bool, icon func(), act func()) {
	b := ui.ButtonBase(c.Key(key)).Row().Height(fluentNavRowH).Padding(0, 12, 0, 12).Gap(14).
		Radius(fluentRadiusNav).AlignItems(ui.Center).Justify(ui.Start).FocusRing(false).Label(label)
	switch {
	case on:
		b.Background(pal.press)
	case b.Pressed():
		b.Background(pal.press)
	case b.Hovered():
		b.Background(pal.hover)
	}
	b.Children(func() {
		if on {
			ui.Box(c).Absolute().Left(0).Top(11).Width(3).Height(18).Radius(1.5).Background(pal.accent)
		}
		icon()
		if !compact {
			ui.Text(c, label).FontSize(14).
				FontWeight(boldWeight(onOff(on, 600, 400))).TextColor(pal.text).SingleLine()
		}
	})
	if b.Clicked() {
		act()
	}
}
