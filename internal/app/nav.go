package app

import "github.com/egoist/mygo/ui"

// Sidebar geometry, after the ChatGPT desktop app: a quiet gray pane
// beside a large-radius content card; auto-hide keeps only a small
// expand button on the card and floats the pane as an overlay card.
const (
	navWidth        = float32(264)
	navCompactWidth = float32(64)
	navCompactBelow = float32(1250)
	shellCardRadius = float32(16)
	shellCardGap    = float32(8)
)

// navAutoHide reports whether the sidebar is in 自动隐藏 mode: hidden
// until the pointer rests on the window's left edge or the expand
// button, then floated over the content so it never jumps.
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

// navWidthFor is the sidebar's width at this window size, 0 while it is
// hidden or auto-hidden (the overlay takes no layout room); layout math
// that sizes content beside it subtracts this.
func (a *app) navWidthFor(c *ui.Context) float32 {
	if !a.navVisible() || a.navAutoHide() {
		return 0
	}
	return onOff(a.navCompact(c), navCompactWidth, navWidth)
}

// contentCard wraps a page in the shell's content card: white (dark:
// one gray step up), 16px corners, hairline edge, a small gap to the
// window edge so the sidebar gray shows around it.
func (a *app) contentCard(c *ui.Context, margin [4]float32, content func()) {
	ui.Box(c.Key("shell-content")).Grow(1).MinWidth(0).MinHeight(0).
		Margin(margin[0], margin[1], margin[2], margin[3]).
		Radius(shellCardRadius).Clip().Background(pal.bg).
		Border(1, pal.hairline).Shadow(0, 2, 12, -4, pal.cardShadow).
		Children(content)
}

// navShell lays out the sidebar beside the content card in resident
// mode, or as a hover overlay card (with a left-edge trigger strip and
// an expand button on the card) in auto-hide mode.
func (a *app) navShell(c *ui.Context, content func()) {
	if !a.navVisible() {
		content()
		return
	}
	if !a.navAutoHide() {
		ui.Row(c.Key("shell")).Fill().AlignItems(ui.Stretch).
			Background(pal.micaTint).Children(func() {
			a.navView(c, a.navCompact(c), 0)
			a.contentCard(c, [4]float32{shellCardGap, shellCardGap, shellCardGap, 0}, content)
		})
		return
	}
	// Auto-hide: the content card takes the whole window; the pane
	// floats over it as its own card.
	ui.Box(c.Key("shell")).Fill().Clip().Background(pal.micaTint).Children(func() {
		ui.Box(c.Key("shell-card-wrap")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
			Children(func() {
				a.contentCard(c, [4]float32{shellCardGap, shellCardGap, shellCardGap, 48}, content)
			})
		edge := ui.ButtonBase(c.Key("nav-edge")).Absolute().Left(0).Top(0).Bottom(0).Width(10).
			FocusRing(false).Label(tl("展开侧边栏"))
		edge.Children(func() {})
		expandHot := false
		if !a.navAutoOpen {
			btn := ui.ButtonBase(c.Key("nav-expand")).Absolute().Left(8).Top(16).Size(32, 32).
				Radius(8).Center().FocusRing(false).Label(tl("展开侧边栏"))
			if btn.Hovered() {
				btn.Background(pal.press)
			}
			btn.Children(func() {
				ui.Icon(c, iconNavToggle).Size(17, 17).TextColor(pal.muted)
			})
			expandHot = btn.Hovered()
			if btn.Clicked() {
				a.navAutoOpen = true
			}
		}
		paneHot := false
		if a.navAutoOpen {
			pane := ui.Box(c.Key("nav-overlay")).Absolute().
				Left(shellCardGap).Top(shellCardGap).Bottom(shellCardGap).Width(navWidth).
				Radius(shellCardRadius).Clip().Background(pal.sidebar).
				Border(1, pal.hairline).Shadow(0, 8, 32, -8, pal.cardShadow)
			paneHot = pane.Hovered()
			pane.Children(func() { a.navView(c, false, navWidth) })
		}
		a.navAutoTick(c, edge.Hovered() || expandHot, paneHot)
	})
}

// navView is the sidebar pane: brand row with the fold toggle, the
// platform entries under a quiet group label, 设置 pinned at the
// bottom. No accent bar, no saturated fills: the chosen row is a light
// gray rounded fill, as in the reference.
func (a *app) navView(c *ui.Context, compact bool, width float32) {
	if width == 0 {
		width = onOff(compact, navCompactWidth, navWidth)
	}
	ui.Column(c.Key("nav")).Width(width).FillHeight().Shrink(0).Padding(14, 12, 12, 12).Gap(2).
		Children(func() {
			ui.Row(c.Key("nav-brand")).Height(40).Padding(0, 4, 6, 8).Gap(8).AlignItems(ui.Center).Children(func() {
				if !compact {
					ui.Image(c, omniLogo(pal.dark)).Size(26, 26).Radius(7)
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
			if !compact {
				ui.Text(c, tl("平台")).FontSize(12).TextColor(pal.faint).
					Padding(10, 0, 4, 10)
			}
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

// navItem is one platform row of the sidebar.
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
// user can switch 抖音 / TikTok / 双平台 in place.
func (a *app) navShortItem(c *ui.Context, compact bool) {
	on := a.shortActive() && !a.settingsOpen
	a.navRow(c, "nav:short", tl("抖音 · TikTok"), on, compact, func() {
		ui.Image(c, douyinLogo).Size(20, 20).Radius(5)
	}, func() { a.openShortEntry() })
	if compact || !on {
		return
	}
	for _, src := range []struct{ id, label string }{
		{"douyin", "抖音"}, {"tiktok", "TikTok"}, {"both", "双平台"},
	} {
		src := src
		picked := a.shortSource() == src.id
		b := ui.ButtonBase(c.Key("nav:short:"+src.id)).Row().Height(34).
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

// navRow is a single sidebar row: chosen is a light gray rounded fill,
// hover lighter still. No indicator bar.
func (a *app) navRow(c *ui.Context, key, label string, on, compact bool, icon func(), act func()) {
	b := ui.ButtonBase(c.Key(key)).Row().Height(fluentNavRowH).Padding(0, 12, 0, 10).Gap(12).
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
