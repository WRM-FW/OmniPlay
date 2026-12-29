package app

import "github.com/egoist/mygo/ui"

// Sidebar geometry, after the ChatGPT desktop app: a quiet gray pane
// beside a large-radius content card. The pane is resident and can fold
// to an icon rail.
const (
	navWidth        = float32(264)
	navCompactWidth = float32(64)
	navCompactBelow = float32(1250)
	shellCardRadius = float32(16)
	shellCardGap    = float32(8)
)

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
// hidden; layout math that sizes content beside it subtracts this.
func (a *app) navWidthFor(c *ui.Context) float32 {
	if !a.navVisible() {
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

// navShell lays out the resident sidebar beside the content card.
func (a *app) navShell(c *ui.Context, content func()) {
	if !a.navVisible() {
		content()
		return
	}
	ui.Row(c.Key("shell")).Fill().AlignItems(ui.Stretch).
		Background(pal.micaTint).Children(func() {
		a.navView(c, a.navCompact(c), 0)
		a.contentCard(c, [4]float32{shellCardGap, shellCardGap, shellCardGap, 0}, content)
	})
}

// navView is the sidebar pane: brand row with the fold toggle, the
// platform entries, 设置 pinned at the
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
				{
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

// navShortItem is the merged 抖音·TikTok entry. Which source it opens
// （抖音 / TikTok / 双平台） is picked only in 设置 → 平台设置 → 显示来源；
// the sidebar shows no sub-rows.
func (a *app) navShortItem(c *ui.Context, compact bool) {
	on := a.shortActive() && !a.settingsOpen
	a.navRow(c, "nav:short", tl("抖音 · TikTok"), on, compact, func() {
		ui.Image(c, douyinLogo).Size(20, 20).Radius(5)
	}, func() { a.openShortEntry() })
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
