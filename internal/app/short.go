package app

import (
	"douyin/internal/hub"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// The merged 抖音·TikTok entry: one NavigationView row for both short-video
// platforms, sharing the official icon. The user picks what it opens —
// 抖音 only, TikTok only, or 二者聚合 (a mixed feed with source badges) —
// and the pick persists (settingsSave.shortSource).

func normalizeShortSource(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "tiktok":
		return "tiktok"
	case "both", "aggregate", "merged":
		return "both"
	}
	return "douyin"
}

func normalizeNavMode(raw string) string {
	if strings.EqualFold(strings.TrimSpace(raw), "auto") {
		return "auto"
	}
	return "pinned"
}

func (a *app) shortSource() string { return normalizeShortSource(a.settingsSave.shortSource) }

// openShortEntry opens the merged entry as the user picked it.
func (a *app) openShortEntry() {
	a.settingsOpen = false
	switch a.shortSource() {
	case "tiktok":
		a.shortAgg = false
		a.switchMode(modeTikTok)
	case "both":
		a.shortAgg = true
		a.homeEnsureLoaded()
	default:
		a.shortAgg = false
		a.switchMode(modeDouyin)
	}
}

// pickShortSource changes the merged entry's source and goes there.
func (a *app) pickShortSource(src string) {
	a.settingsSave.shortSource = normalizeShortSource(src)
	a.saveSettings()
	a.openShortEntry()
}

func (a *app) shortActive() bool {
	return a.shortAgg || a.mode == modeDouyin || a.mode == modeTikTok
}

// shortAggView is 二者聚合: 抖音 and TikTok recommendations interleaved in
// the uniform grid, each card badged with its source; clicking plays it in
// its own platform. The segmented control switches the entry's source.
func (a *app) shortAggView(c *ui.Context) {
	a.homeEnsureLoaded()
	w, _ := c.Size()
	ui.Column(c.Key("short-agg")).Grow(1).Background(pal.bg).Children(func() {
		ui.Row(c.Key("short-head")).Height(64).Padding(12, 24+captionInsetRight(c), 8, 32).Gap(16).
			AlignItems(ui.Center).DragWindow().Children(func() {
			ui.Image(c, douyinLogo).Size(28, 28).Radius(7)
			ui.Text(c, tl("抖音 · TikTok")).FontSize(24).FontWeight(boldWeight(600)).TextColor(pal.text).SingleLine()
			ui.Box(c).Grow(1)
			fluentSegmented(c, "short-source", []string{tl("抖音"), "TikTok", tl("二者聚合")}, 2, func(i int) {
				a.pickShortSource([]string{"douyin", "tiktok", "both"}[i])
			})
		})
		var items []hub.Item
		for _, it := range a.aggHome.items {
			if it.Source == hub.Douyin || it.Source == hub.TikTok {
				items = append(items, it)
			}
		}
		rows := a.homeGridRows(w-a.navWidthFor(c), items,
			onOff(a.aggHome.loading && len(items) == 0, "正在读取抖音与 TikTok 的推荐…", "暂时没有推荐，点主页刷新试试"))
		ui.List(c.Key("short-list"), &a.shortList, len(rows), func(row int) {
			rows[row](c)
		}).Grow(1)
	})
}

// navAutoTick drives the auto-hide sidebar's debounce: expand after the
// pointer rests on the left edge strip, hide after it leaves the pane.
// Returns whether the pane should be expanded this frame.
func (a *app) navAutoTick(c *ui.Context, edgeHot, paneHot bool) bool {
	now := time.Now()
	if !a.navAutoOpen {
		a.navLeaveSince = time.Time{}
		if edgeHot {
			if a.navHoverSince.IsZero() {
				a.navHoverSince = now
			}
			c.Invalidate()
			if now.Sub(a.navHoverSince) >= 150*time.Millisecond {
				a.navAutoOpen = true
				a.navHoverSince = time.Time{}
			}
		} else {
			a.navHoverSince = time.Time{}
		}
		return a.navAutoOpen
	}
	a.navHoverSince = time.Time{}
	if paneHot {
		a.navLeaveSince = time.Time{}
	} else {
		if a.navLeaveSince.IsZero() {
			a.navLeaveSince = now
		}
		c.Invalidate()
		if now.Sub(a.navLeaveSince) >= 350*time.Millisecond {
			a.navAutoOpen = false
			a.navLeaveSince = time.Time{}
		}
	}
	return a.navAutoOpen
}
