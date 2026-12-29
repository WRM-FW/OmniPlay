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
	items           []hub.Item // the platforms' recommendations, interleaved
	seen            map[string]bool
	page            int // next recommendation batch to ask for (bili fresh_idx)
	loadingMore     bool
	moreNote        string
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
// homeBatch fetches one recommendation batch from every provider in
// parallel and interleaves the answers round-robin. page is bili's
// fresh_idx; douyin/tiktok advance their own feed cursor per call, so
// calling again is the next batch. One platform failing contributes
// nothing and a quiet note, never a broken page.
func (a *app) homeBatch(ctx context.Context, providers []hub.Provider, page int) ([]hub.Item, map[hub.Source]string) {
	bySrc := map[hub.Source][]hub.Item{}
	errs := map[hub.Source]string{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	feed := func(src hub.Source, get func() ([]hub.Item, error)) {
		defer wg.Done()
		items, err := func() (items []hub.Item, err error) {
			defer func() {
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
			go feed(hub.Bili, func() ([]hub.Item, error) { return p.FeedPage(ctx, page) })
		default:
			wg.Done()
		}
	}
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
	return items, errs
}

// homeAppendNew drops items already on the page (by source+id) and
// appends the rest, returning how many were new. Recommendation feeds
// repeat themselves; without this the page would fill with duplicates,
// and with a hard stop on repeats it would end — callers instead ask
// for another batch when a batch brings nothing new.
func homeAppendNew(h *aggHomeState, batch []hub.Item) int {
	if h.seen == nil {
		h.seen = map[string]bool{}
	}
	n := 0
	for _, it := range batch {
		k := it.Key()
		if k == "" || h.seen[k] {
			continue
		}
		h.seen[k] = true
		h.items = append(h.items, it)
		n++
	}
	return n
}

func (a *app) homeEnsureLoaded() {
	h := &a.aggHome
	if h.loaded || h.loading {
		return
	}
	h.loading = true
	h.gen++
	gen := h.gen
	h.items, h.seen, h.page, h.moreNote = nil, map[string]bool{}, 1, ""
	for _, src := range hub.Sources() {
		a.hubEnsure(src)
	}
	providers := a.hubProviders()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		cont := a.hubHistoryNow(ctx, providers)
		var unfinished []hub.Item
		for _, it := range cont {
			if it.Source.Valid() && it.Unfinished() && len(unfinished) < 12 {
				unfinished = append(unfinished, it)
			}
		}
		// First screen: keep pulling batches until the page is deep
		// enough to scroll (one batch is only ~6 douyin + ~15 tiktok +
		// 20 bili at best, far less when a source is down), appending
		// as each batch lands so the first videos show early.
		page := 1
		total := 0
		for round := 0; round < 6 && total < 60; round++ {
			batch, errs := a.homeBatch(ctx, providers, page)
			page++
			done := make(chan int, 1)
			a.post(func() {
				if a.aggHome.gen != gen {
					done <- -1
					return
				}
				n := homeAppendNew(&a.aggHome, batch)
				a.aggHome.page = page
				a.aggHome.errs = errs
				a.aggHome.cont = unfinished
				done <- n
			})
			n := <-done
			if n < 0 {
				return
			}
			total += n
		}
		a.post(func() {
			if a.aggHome.gen == gen {
				a.aggHome.loading, a.aggHome.loaded = false, true
			}
		})
	}()
}

// homeLoadMore pulls the next batches when the list nears its end —
// indefinitely: there is no total cap, and a batch that only repeats
// what is already shown triggers another batch (fresh recommendation
// round) instead of an end-of-feed. Only a run of empty/failed rounds
// pauses, with a note; scrolling again retries.
func (a *app) homeLoadMore() {
	h := &a.aggHome
	if !h.loaded || h.loading || h.loadingMore || h.searchQuery != "" {
		return
	}
	h.loadingMore = true
	h.moreNote = ""
	gen := h.gen
	providers := a.hubProviders()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		page := h.page
		added := 0
		for round := 0; round < 4 && added < 12; round++ {
			batch, _ := a.homeBatch(ctx, providers, page)
			page++
			done := make(chan int, 1)
			a.post(func() {
				if a.aggHome.gen != gen {
					done <- -1
					return
				}
				done <- homeAppendNew(&a.aggHome, batch)
			})
			n := <-done
			if n < 0 {
				return
			}
			added += n
		}
		a.post(func() {
			if a.aggHome.gen != gen {
				return
			}
			a.aggHome.page = page
			a.aggHome.loadingMore = false
			if added == 0 {
				a.aggHome.moreNote = "暂时没有新推荐，继续下滑重试"
			}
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
		ui.Row(c.Key("home-head")).Height(topBarHeight).Padding(10, 24+captionInsetRight(c), 10, 32).Gap(12).
			AlignItems(ui.Center).DragWindow().Children(func() {
			ui.Text(c, tl("主页")).FontSize(24).FontWeight(boldWeight(600)).TextColor(pal.text).SingleLine()
			ui.Box(c).Grow(1)
			focused := c.Focused(a.homeSearchBox)
			ui.Row(c.Key("home-search")).Width(420).Shrink(1).MinWidth(180).Height(36).Radius(fluentRadiusCard).
				Padding(0, 6, 0, 12).Gap(8).AlignItems(ui.Center).Background(pal.raised).
				Border(1, pal.searchBorder).Shadow(0, 1, 2, -1, pal.cardShadow).Children(func() {
				ui.Icon(c, iconSearch).Size(14, 14).TextColor(pal.muted)
				in := ui.TextInputBase(c.Key("home-search-input"), &h.query).Bind(&a.homeSearchBox).Grow(1).MinWidth(0).
					Placeholder(tl("搜索三个平台")).FontSize(14).Label(tl("聚合搜索"))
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
			rb := outlinedRefreshButton(c.Key("home-refresh"), "刷新推荐")
			if rb.Clicked() {
				a.homeRefresh()
			}
		})
		rows := a.homeRows(w - a.navWidthFor(c))
		h.list.NearEnd = 3
		h.list.EndReached = func(_ int) { a.homeLoadMore() }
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
			note("正在搜索三个平台…")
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
		note("正在读取三个平台的推荐…")
	case len(items) == 0:
		note("暂时没有推荐，点右上角刷新试试")
	default:
		grid(items)
		switch {
		case h.loadingMore:
			note("正在加载更多推荐…")
		case h.moreNote != "":
			note(h.moreNote)
		default:
			note("下滑加载更多")
		}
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
