package app

import (
	"context"
	"douyin/internal/hub"
	"fmt"
	"github.com/egoist/mygo/ui"
	"slices"
	"strings"
	"sync"
	"time"
)

// aggHomeState is the aggregate home's state, kept on the app so leaving for
// a platform and coming back keeps the feed, the scroll position, the
// search and the source chips as they were.
type aggHomeState struct {
	loaded, loading bool
	gen             int
	items           []hub.Item // the four platforms' recommendations, interleaved
	errs            map[hub.Source]string
	cont            []hub.Item // 继续观看, from the hub timeline

	query       string
	searchQuery string
	searching   bool
	searchGen   int
	sections    []hub.Section

	list ui.ListState
}

// homeEnsureLoaded starts the aggregate feed's first load. Each platform is
// asked on its own goroutine; one that is signed out, behind a dead proxy or
// simply failing contributes nothing and a quiet note, never a broken page.
func (a *app) homeEnsureLoaded() {
	h := &a.aggHome
	if h.loaded || h.loading {
		return
	}
	h.loading = true
	h.gen++
	gen := h.gen
	for _, src := range hub.Sources() {
		a.hubEnsure(src)
	}
	providers := a.hubProviders()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		bySrc := map[hub.Source][]hub.Item{}
		errs := map[hub.Source]string{}
		var mu sync.Mutex
		var wg sync.WaitGroup
		feed := func(src hub.Source, get func() ([]hub.Item, error)) {
			defer wg.Done()
			items, err := func() (items []hub.Item, err error) {
				defer func() { // one platform failing must not take the page down
					if r := recover(); r != nil {
						items, err = nil, fmt.Errorf("%v", r)
					}
				}()
				return get()
			}()
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				errs[src] = err.Error()
			} else if len(items) == 0 {
				errs[src] = "暂无推荐"
			}
			bySrc[src] = items
		}
		for _, p := range providers {
			wg.Add(1)
			switch p := p.(type) {
			case dyHubProvider:
				go feed(hub.Douyin, p.Feed)
			case ttHubProvider:
				go feed(hub.TikTok, p.Feed)
			case biliHubProvider:
				go feed(hub.Bili, func() ([]hub.Item, error) { return p.Feed(ctx) })
			case ytHubProvider:
				go feed(hub.YouTube, func() ([]hub.Item, error) { return p.Feed(ctx) })
			default:
				wg.Done()
			}
		}
		// 继续观看 rides the same providers' history, merged with the local log.
		cont := a.hubHistoryNow(ctx, providers)
		wg.Wait()
		var items []hub.Item
		for i := 0; ; i++ {
			added := false
			for _, src := range hub.Sources() {
				if list := bySrc[src]; i < len(list) {
					items = append(items, list[i])
					added = true
				}
			}
			if !added {
				break
			}
		}
		var unfinished []hub.Item
		for _, it := range cont {
			if it.Source.Valid() && it.Unfinished() && len(unfinished) < 12 {
				unfinished = append(unfinished, it)
			}
		}
		a.post(func() {
			if a.aggHome.gen != gen {
				return
			}
			a.aggHome.loading, a.aggHome.loaded = false, true
			a.aggHome.items, a.aggHome.errs, a.aggHome.cont = items, errs, unfinished
		})
	}()
}

// homeRefresh reloads the aggregate feed from scratch.
func (a *app) homeRefresh() {
	a.aggHome.loaded = false
	a.homeEnsureLoaded()
}

// homeSearch asks all four platforms at once, reusing the hub's cross-source
// search; sections land grouped by platform, each with its own failure note.
func (a *app) homeSearch(q string) {
	h := &a.aggHome
	q = strings.TrimSpace(q)
	if q == "" {
		h.searchQuery, h.sections = "", nil
		return
	}
	for _, src := range hub.Sources() {
		a.hubEnsure(src)
	}
	providers := a.hubProviders()
	h.searching, h.searchQuery, h.sections = true, q, nil
	h.searchGen++
	gen := h.searchGen
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		hub.SearchAll(ctx, providers, q, 24, func(sec hub.Section) {
			a.post(func() {
				if a.aggHome.searchGen != gen {
					return
				}
				a.aggHome.sections = append(a.aggHome.sections, sec)
				slices.SortFunc(a.aggHome.sections, func(x, y hub.Section) int {
					return slices.Index(hub.Sources(), x.Source) - slices.Index(hub.Sources(), y.Source)
				})
			})
		})
		a.post(func() {
			if a.aggHome.searchGen == gen {
				a.aggHome.searching = false
			}
		})
	}()
}

// homeSourcePicked is whether src's chip is on, as the settings remember it.
func (a *app) homeSourcePicked(src hub.Source) bool {
	for _, m := range platformModes {
		if modeHubSource(m) == src {
			return a.homeSourceOn(m)
		}
	}
	return true
}

func (a *app) homeToggleSource(src hub.Source) {
	for _, m := range platformModes {
		if modeHubSource(m) == src {
			a.setHomeSource(m, !a.homeSourceOn(m))
			a.saveSettings()
			return
		}
	}
}

// homeView is the aggregate home, laid out like a Windows 11 Store page:
// a title-bar row that keeps clear of the caption buttons (search
// centered, refresh before the safe zone), then the feed directly — no
// source-chip row; source filtering lives in Settings.
func (a *app) homeView(c *ui.Context) {
	h := &a.aggHome
	a.homeEnsureLoaded()
	w, _ := c.Size()
	ui.Column(c.Key("home")).Grow(1).Background(pal.bg).Children(func() {
		ui.Row(c.Key("home-head")).Height(64).Padding(12, 24+captionInsetRight(c), 8, 32).Gap(12).
			AlignItems(ui.Center).DragWindow().Children(func() {
			ui.Text(c, tl("主页")).FontSize(24).FontWeight(boldWeight(600)).TextColor(pal.text).SingleLine()
			ui.Box(c).Grow(1)
			focused := c.Focused(a.homeSearchBox)
			ui.Row(c.Key("home-search")).Width(420).Shrink(1).MinWidth(180).Height(36).Radius(fluentRadiusCard).
				Padding(0, 6, 0, 12).Gap(8).AlignItems(ui.Center).Background(pal.raised).
				Border(1, pal.searchBorder).Shadow(0, 1, 2, -1, pal.cardShadow).Children(func() {
				ui.Icon(c, iconSearch).Size(14, 14).TextColor(pal.muted)
				in := ui.TextInputBase(c.Key("home-search-input"), &h.query).Bind(&a.homeSearchBox).Grow(1).MinWidth(0).
					Placeholder(tl("搜索四个平台")).FontSize(14).Label(tl("聚合搜索"))
				if h.query != "" && iconButton(c.Key("home-search-clear"), iconClose, 12, pal.muted, "清空搜索").Clicked() {
					h.query = ""
					a.homeSearch("")
					in.Focus()
				}
				if in.Submitted() && !in.Composing() {
					a.homeSearch(h.query)
				}
				if focused {
					fluentAccentUnderline(c)
				}
			})
			ui.Box(c).Grow(1)
			rb := iconButton(c.Key("home-refresh"), iconRefresh, 16, pal.muted, "刷新推荐")
			if rb.Clicked() {
				a.homeRefresh()
			}
		})
		rows := a.homeRows(w - a.navWidthFor(c))
		ui.List(c.Key("home-list"), &h.list, len(rows), func(row int) {
			rows[row](c)
		}).Grow(1)
	})
}

// homeRows lays the page out as list rows: status notes, 继续观看, then the
// feed (or the search sections) in an adaptive grid. Vertical short-video
// covers and horizontal long-video covers share the grid; a cover is never
// stretched, only cropped or letterboxed by its own aspect.
func (a *app) homeRows(w float32) []func(c *ui.Context) {
	h := &a.aggHome
	var rows []func(c *ui.Context)
	note := func(text string) {
		rows = append(rows, func(c *ui.Context) {
			ui.Text(c, tl(text)).FontSize(13).TextColor(pal.muted).Padding(8, 24)
		})
	}
	head := func(text string) {
		rows = append(rows, func(c *ui.Context) {
			ui.Text(c, tl(text)).FontSize(16).FontWeight(boldWeight(600)).TextColor(pal.text).Padding(16, 24, 8, 24)
		})
	}
	grid := func(items []hub.Item) {
		rows = append(rows, a.homeGridRows(w, items, "")...)
	}
	if h.searchQuery != "" {
		head("搜索「" + h.searchQuery + "」")
		if h.searching && len(h.sections) == 0 {
			note("正在搜索四个平台…")
		}
		for _, sec := range h.sections {
			if !a.homeSourcePicked(sec.Source) {
				continue
			}
			head(sec.Source.Label())
			if sec.Err != "" {
				note(sec.Source.Label() + " 搜索失败：" + sec.Err)
			} else if len(sec.Items) == 0 {
				note(sec.Source.Label() + " 没有结果")
			} else {
				grid(sec.Items)
			}
		}
		return rows
	}
	if len(h.cont) > 0 {
		var cont []hub.Item
		for _, it := range h.cont {
			if a.homeSourcePicked(it.Source) {
				cont = append(cont, it)
			}
		}
		if len(cont) > 0 {
			head("继续观看")
			grid(cont)
		}
	}
	head("推荐")
	for _, src := range hub.Sources() {
		if msg := h.errs[src]; msg != "" && a.homeSourcePicked(src) {
			note(src.Label() + " 暂不可用：" + msg)
		}
	}
	var items []hub.Item
	for _, it := range h.items {
		if a.homeSourcePicked(it.Source) {
			items = append(items, it)
		}
	}
	switch {
	case h.loading && len(items) == 0:
		note("正在读取四个平台的推荐…")
	case len(items) == 0:
		note("暂时没有推荐，点右上角刷新试试")
	default:
		grid(items)
	}
	return rows
}

// homeCard is one Fluent card: cover with the platform badge and duration,
// title, author. Clicking switches to the platform and plays it there.
func (a *app) homeCard(c *ui.Context, it hub.Item, w float32) {
	// Uniform grid: every cover is the same 16:9 box, cropped to fill —
	// portrait covers center-crop, never letterbox/blur, so rows align
	// with no blank gaps under horizontal cards.
	coverH := w * 9 / 16
	b := ui.ButtonBase(c.Key("home-card:" + it.Key())).Column().Width(w).Shrink(0).Radius(8).
		AlignItems(ui.Stretch).Justify(ui.Start).FocusRing(false).Label(tl(hubItemTitle(it)))
	b.Background(onOff(b.Hovered(), pal.hover, pal.raised)).Border(1, pal.cardBorder)
	b.Children(func() {
		ui.Box(c.Key("cover")).Height(coverH).Radius(8).Clip().Background(pal.well).Children(func() {
			if bmp := a.hubCover(it.Source, it.Cover, coverEdge); bmp != nil {
				ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover).Transition(coverFadeFor(bmp))
			}
			ui.Row(c).Absolute().Top(6).Left(6).Height(20).Padding(0, 7, 0, 5).Gap(4).Radius(6).
				AlignItems(ui.Center).Background(ui.RGBA(0, 0, 0, 0.6)).Children(func() {
				a.hubSourceDot(c, it.Source)
				ui.Text(c, tl(it.Source.Label())).FontSize(11).TextColor(ui.RGBA(255, 255, 255, 0.92)).SingleLine()
			})
			if it.Live {
				liveBadge(c)
			} else if it.Duration > 0 {
				ui.Row(c).Absolute().Bottom(6).Right(6).Height(18).PaddingX(5).Radius(5).
					AlignItems(ui.Center).Background(ui.RGBA(0, 0, 0, 0.6)).Children(func() {
					ui.Text(c, tl(clock(it.Duration))).FontSize(11).TextColor(ui.RGBA(255, 255, 255, 0.92))
				})
			}
			if it.Progress > 0 && it.Duration > 0 && !it.Live {
				a.watchBar(c, watchedFrac(it, 0), a.hubSourceColor(it.Source))
			}
		})
		ui.Column(c).Height(76).Padding(10, 12).Gap(4).Children(func() {
			ui.Text(c, tl(hubItemTitle(it))).FontSize(14).FontWeight(boldWeight(600)).TextColor(pal.text).MaxLines(2).Height(40)
			ui.Text(c, tl(hubItemSub(it))).FontSize(12).TextColor(pal.muted).SingleLine().Height(16)
		})
	})
	if b.Clicked() {
		a.hubOpenItem(it)
	}
}

// homeGridRows lays items out in the uniform card grid (same card size in
// every row and column), or one quiet note when there is nothing to show.
func (a *app) homeGridRows(w float32, items []hub.Item, emptyNote string) []func(c *ui.Context) {
	if len(items) == 0 {
		if emptyNote == "" {
			return nil
		}
		return []func(c *ui.Context){func(c *ui.Context) {
			ui.Text(c, tl(emptyNote)).FontSize(13).TextColor(pal.muted).Padding(8, 24)
		}}
	}
	cols := max(2, int((w-48+16)/276))
	cardW := (w - 48 - 16*float32(cols-1)) / float32(cols)
	var rows []func(c *ui.Context)
	for i := 0; i < len(items); i += cols {
		chunk := items[i:min(i+cols, len(items))]
		rows = append(rows, func(c *ui.Context) {
			ui.Row(c).Padding(8, 24).Gap(16).AlignItems(ui.Stretch).Children(func() {
				for _, it := range chunk {
					a.homeCard(c, it, cardW)
				}
			})
		})
	}
	return rows
}
