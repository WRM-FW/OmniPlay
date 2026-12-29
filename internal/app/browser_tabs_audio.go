package app

import (
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
)

// browser_tabs_audio.go owns true simultaneous background playback ticks,
// per-tab independent audio/mute, sleeping tabs, hover preview snapshots,
// tab groups CRUD, per-tab back/forward/reload, window detachment, and
// Ctrl+W close handling.

// tickBackgroundTabs is browserTickBackgroundTabs, wired in init() to break
// the package-var init cycle through keyActions.
var tickBackgroundTabs func(a *app)

func init() {
	tickBackgroundTabs = func(a *app) { a.browserTickBackgroundTabs(a.clockNow()) }
	entries := map[string]string{
		"蓝色":  "Blue",
		"粉色":  "Pink",
		"绿色":  "Green",
		"橙色":  "Orange",
		"紫色":  "Purple",
		"已休眠": "Sleeping",
		"播放中": "Playing",
		"已静音": "Muted",
		"暂停":  "Paused",
		"新分组": "New Group",
	}
	for zh, en := range entries {
		if _, exists := enText[zh]; !exists {
			enText[zh] = en
		}
	}
}

const browserMaxForwardHistory = 32

// --- Per-Tab Independent Volume & Mute ---

// browserApplyTabVolume computes tab t's effective mute/gain and applies it
// directly to t's own players across every supported mode without modifying
// global a.muted or other tabs.
func (a *app) browserApplyTabVolume(t *browserTab) {
	if t == nil || t.kind != browserTabMode || t.sleeping {
		return
	}
	active := a.browser.activeID == t.id
	own := a.tabsOwnVolume()
	if own && active { // 标签页音量 or a tab's mute may have set t's
		a.volume, a.muted = a.ownTabVolume(t), t.muted
	}
	muted := a.globalMute || a.muted && !own || t.muted || (!active && a.trayHushed())
	if active && a.shownVideoMuted() {
		muted = true
	}
	gain := a.volume * browserTabVolumeScale(t)
	if own {
		gain = a.ownTabVolume(t)
	}
	if muted {
		gain = 0
	}

	switch t.mode {
	case modeDouyin, modeTikTok:
		norm := loudnessNormNow.Load()
		applySlot := func(sl *slot) {
			if sl == nil {
				return
			}
			if sl.ap != nil {
				sl.ap.SetVolume(gain)
			}
			if sl.live != nil {
				sl.live.SetLoudnessNorm(norm)
				sl.live.SetMuted(muted)
				sl.live.SetVolume(gain)
			}
			if sl.music != nil {
				sl.music.SetLoudnessNorm(norm)
				sl.music.SetVolume(gain)
			}
			if cp, ok := sl.vp.(hgClockPlayer); ok {
				cp.SetMuted(muted)
				cp.SetVolume(gain)
			}
		}
		var (
			pages  []*page
			stacks map[*page][]*page
			held   *slot
		)
		if active {
			pages, stacks, held = a.pages, a.stacks, a.held
		} else if t.short != nil {
			pages, stacks, held = t.short.pages, t.short.stacks, t.short.held
		}
		seen := map[*page]bool{}
		applyPage := func(p *page) {
			if p == nil || seen[p] {
				return
			}
			seen[p] = true
			for _, sl := range p.list {
				applySlot(sl)
			}
		}
		for _, p := range pages {
			applyPage(p)
		}
		for root, st := range stacks {
			applyPage(root)
			for _, p := range st {
				applyPage(p)
			}
		}
		applySlot(held)
		if active {
			a.applyDyMusicVolume()
		}
		if active && a.clip != nil {
			if a.clip.pl.ap != nil {
				a.clip.pl.ap.SetVolume(gain)
			}
			if a.clip.pl.live != nil {
				a.clip.pl.live.SetLoudnessNorm(norm)
				a.clip.pl.live.SetMuted(muted)
				a.clip.pl.live.SetVolume(gain)
			}
		}

	case modeBili:
		b := t.bili
		if active && a.bili != nil {
			b = a.bili
		}
		if b != nil {
			if b.player != nil {
				b.player.applyVolume(gain, muted)
			}
			if b.live != nil {
				b.live.applyVolume(gain, muted)
			}
		}

	case modeYouTube:
		y := t.yt
		if active && a.yt != nil {
			y = a.yt
		}
		if y != nil && y.player != nil {
			y.player.applyVolume(gain, muted)
		}

	}
}

func (a *app) browserApplyAllBackgroundVolumes() {
	if !a.browser.on {
		return
	}
	for _, t := range a.browser.tabs {
		if t != nil && t.kind == browserTabMode && !t.sleeping {
			a.browserApplyTabVolume(t)
		}
	}
}

func (a *app) muteOtherBrowserTabs(keepID uint64) {
	for _, other := range a.browser.tabs {
		if other == nil || other.id == keepID {
			continue
		}
		other.muted = true
		a.browserApplyTabVolume(other)
	}
	a.redraw()
}

// --- Background Tab Ticker & Idle Sleeping ---

func (a *app) browserTickBackgroundTabs(now time.Time) {
	if !a.browser.on || len(a.browser.tabs) == 0 {
		return
	}
	if now.IsZero() {
		now = a.clockNow()
	}
	if !a.browser.lastBgTick.IsZero() && now.Sub(a.browser.lastBgTick) < browserBgTickInterval {
		return
	}
	a.browser.lastBgTick = now

	tickVP := func(vp videoPlayer) {
		if sp, ok := vp.(*streamPlayer); ok {
			sp.update()
		}
	}
	sleepAfter := time.Duration(a.browser.sleepMinutes) * time.Minute

	for _, t := range a.browser.tabs {
		if t == nil || t.id == a.browser.activeID || t.kind != browserTabMode || t.sleeping {
			continue
		}
		switch t.mode {
		case modeDouyin, modeTikTok:
			if t.short != nil && len(t.short.pages) > 0 {
				if p := t.short.pages[len(t.short.pages)-1]; p != nil && p.idx >= 0 && p.idx < len(p.list) {
					if sl := p.list[p.idx]; sl != nil {
						tickVP(sl.vp)
					}
				}
			}
		case modeBili:
			a.browserTickBackgroundBili(t)
		case modeYouTube:
			if t.yt != nil && t.yt.player != nil {
				yp := t.yt.player
				tickVP(yp.pl.vp)
				muted := yp.sponsor.muted
				a.browserWithTab(t, func() { a.ytTick(yp, yp.at(), yp.duration()) })
				yp.pictured = yp.pictured || yp.pl.vp != nil && yp.reload.played > 0
				if muted && !yp.sponsor.muted {
					a.browserApplyTabVolume(t) // the segment muted is over
				}
			}
		}

		if sleepAfter > 0 && !t.pinned && !t.noAutoSleep && !a.browserTabPlaying(t) && !t.lastActiveAt.IsZero() && now.Sub(t.lastActiveAt) >= sleepAfter {
			a.sleepBrowserTab(t.id)
		}
	}
	a.browserFollowBackground()
}

// browserFollowBackground keeps browserTickBackgroundTabs coming while a
// background tab plays: a still page draws no frame to call it, nor does a
// window covered or behind the lock screen.
func (a *app) browserFollowBackground() {
	if a.win == nil || a.quitting || a.browser.bgTickNext || !slices.ContainsFunc(a.browser.tabs, func(t *browserTab) bool {
		return t != nil && t.id != a.browser.activeID && a.browserTabPlaying(t)
	}) {
		return
	}
	a.browser.bgTickNext = true
	time.AfterFunc(time.Second, func() {
		a.postQuiet(func() {
			a.browser.bgTickNext, a.browser.lastBgTick = false, time.Time{}
			if !a.quitting {
				tickBackgroundTabs(a)
			}
		})
	})
}

// seekSettled clears *seeking once the player no longer seeks, as the stage's
// tick does for a video shown.
func seekSettled(seeking *bool, still func() bool) bool {
	if *seeking && !still() {
		*seeking = false
	}
	return !*seeking
}

func (a *app) browserTickBackgroundBili(t *browserTab) {
	if t == nil || t.bili == nil {
		return
	}
	if t.bili.player != nil {
		if sp, ok := t.bili.player.pl.vp.(*streamPlayer); ok {
			sp.update()
		}
		bp := t.bili.player
		if !bp.paused && !bp.finished && seekSettled(&bp.seeking, bp.isSeeking) && bp.pl.vp != nil {
			at := bp.at()
			dur := bp.duration()
			reopened := false
			a.browserWithTab(t, func() { reopened = a.biliReopen(bp) })
			if reopened {
				return
			}
			if bp.ended(at, dur) {
				bp.finished = true
				donePos := dur
				if donePos <= 0 {
					donePos = at
				}
				bp.lastAt = donePos
				bp.resume = donePos
				a.browserWithTab(t, func() {
					if v, ok := a.biliWatchedLater(bp, at, dur); ok {
						defer a.biliTakeOffWatchLater(bp, v, false)
					}
					a.biliReportProgress(bp, donePos, true)
					if !a.biliAutoNext {
						bp.paused = true
						bp.pauseMedia()
					} else if bp.pgc != nil && bp.pgcEpIdx+1 < len(bp.pgc.Episodes) {
						a.biliPlayPGCEpisodeFor(bp, bp.pgcEpIdx+1, 0)
					} else if bp.partIdx+1 < len(bp.detail.Pages) {
						a.biliPlayPartFor(bp, bp.partIdx+1)
					} else if bp.hasPlaylist() && bp.playlist.hasNext() {
						a.biliPlayPlaylistAtFor(bp, bp.playlist, bp.playlist.nextPos())
					} else if idx := bp.seasonEpIndex(); idx >= 0 && idx+1 < len(bp.detail.Season.Episodes) {
						a.biliPlaySeasonEpisodeFor(bp, bp.detail.Season.Episodes[idx+1])
					} else {
						bp.paused = true
						bp.pauseMedia()
					}
				})
				a.browserApplyTabVolume(t)
			} else {
				bp.reload.moved(at - bp.lastAt)
				bp.lastAt = at
				bp.resume = at
				a.browserWithTab(t, func() { a.biliReportProgress(bp, at, false) })
			}
		}
	}
	if t.bili.live != nil {
		if sp, ok := t.bili.live.pl.vp.(*streamPlayer); ok {
			sp.update()
		}
	}
}

// --- Clean Shutdown of Background Tabs ---

// browserPrepareShutdown captures the current foreground tab into its
// browserTab entry before the first settings flush so Session Restore persists
// the freshest state.
func (a *app) browserPrepareShutdown() {
	if !a.browser.on {
		return
	}
	if cur := a.browserActiveTab(); cur != nil && cur.kind == browserTabMode {
		a.browserCaptureCurrentIntoTab(cur)
	}
}

func (a *app) browserCheckpointBackgroundTab(t *browserTab) {
	if t == nil || t.kind != browserTabMode {
		return
	}
	switch t.mode {
	case modeBili:
		if t.bili != nil && t.bili.player != nil {
			bp := t.bili.player
			if (bp.pl.vp != nil || bp.pl.live != nil || bp.pl.ap != nil) && !bp.finished {
				pos := bp.currentPos()
				bp.resume = pos
				orig := a.bili
				a.bili = t.bili
				defer func() { a.bili = orig }()
				a.biliReportProgress(bp, pos, true)
			}
		}
	case modeYouTube:
		if t.yt != nil && t.yt.player != nil {
			orig := a.yt
			a.yt = t.yt
			defer func() { a.yt = orig }()
			a.ytCheckpoint()
		}
	}
}

// browserShutdownBackgroundTabs checkpoints and releases all background and
// recently-closed tab media resources while leaving a.browser.tabs and
// a.browser.groups intact for the final Session Restore flush.
func (a *app) browserShutdownBackgroundTabs() {
	if !a.browser.on {
		return
	}
	seen := make(map[*browserTab]bool, len(a.browser.tabs)+len(a.browser.closed))
	shutdownOne := func(t *browserTab) {
		if t == nil || seen[t] || t.kind != browserTabMode {
			return
		}
		seen[t] = true
		a.browserCheckpointBackgroundTab(t)
		if (t.mode == modeDouyin || t.mode == modeTikTok) && t.short != nil && t.short.liveChat != nil && t.short.liveChat != a.liveChat {
			chat := t.short.liveChat
			t.short.liveChat = nil
			if chat.cancel != nil {
				chat.cancel()
			}
			chat.closeWeb()
		}
		a.browserSuspendTabMedia(t, true)
	}
	for _, t := range a.browser.tabs {
		if t == nil || t.id == a.browser.activeID || t.kind != browserTabMode || t.sleeping {
			continue
		}
		shutdownOne(t)
	}
	for _, t := range a.browser.closed {
		if t == nil || t.id == a.browser.activeID || t.kind != browserTabMode {
			continue
		}
		shutdownOne(t)
	}
}

func (a *app) sleepBrowserTab(id uint64) {
	t := a.browserTabByID(id)
	if t == nil || t.id == a.browser.activeID || t.kind == browserTabNew || t.sleeping {
		return
	}
	if a.browser.autoPipTabID == t.id {
		a.setPip(false)
		a.browser.autoPipTabID = 0
	}
	a.browserSuspendTabMedia(t, true)
	t.sleeping = true
	a.redraw()
}

func (a *app) wakeBrowserTab(id uint64) {
	t := a.browserTabByID(id)
	if t == nil {
		return
	}
	wasSleeping := t.sleeping
	t.sleeping = false
	t.lastActiveAt = a.clockNow()
	if t.id == a.browser.activeID && t.kind == browserTabMode && wasSleeping {
		a.browser.switching = true
		a.browserMountTab(t, true)
		a.browser.switching = false
		a.browserApplyTabVolume(t)
	}
	a.redraw()
}

// --- Hover Preview Snapshot ---

func (a *app) browserTabPreview(t *browserTab) browserTabPreviewInfo {
	if t == nil {
		return browserTabPreviewInfo{}
	}
	info := browserTabPreviewInfo{
		title:    a.browserTabTitle(t),
		platform: tl(a.modeTitle(t.mode)),
		playing:  a.browserTabPlaying(t),
		muted:    t.muted,
		sleeping: t.sleeping,
	}
	if t.kind == browserTabNew {
		info.platform = ""
		return info
	}

	active := a.browser.activeID == t.id
	hasPausedPlayer := false

	switch t.mode {
	case modeDouyin, modeTikTok:
		var (
			pages  []*page
			paused bool
		)
		if active {
			pages, paused = a.pages, a.paused
		} else if t.short != nil {
			pages, paused = t.short.pages, t.short.paused
		}
		if len(pages) > 0 {
			if p := pages[len(pages)-1]; p != nil && (!p.grid || p.playing) && p.idx >= 0 && p.idx < len(p.list) {
				if sl := p.list[p.idx]; sl != nil {
					info.coverURL = sl.v.Cover
					info.coverImg = a.img
					if sl.v.Duration > 0 && sl.v.Live == nil {
						info.hasProg = true
						info.at = sl.at()
						info.dur = sl.v.Duration
					}
					if paused && (sl.vp != nil || sl.live != nil || sl.ap != nil || sl.music != nil || sl.resume > 0) {
						hasPausedPlayer = true
					}
				}
			}
		}

	case modeBili:
		b := t.bili
		if active && a.bili != nil {
			b = a.bili
		}
		if b != nil {
			info.coverImg = b.img
			if lp := b.live; lp != nil {
				info.coverURL = lp.room.Cover
				if lp.paused && (lp.pl.vp != nil || lp.pl.live != nil || lp.pl.ap != nil) {
					hasPausedPlayer = true
				}
			} else if bp := b.player; bp != nil {
				info.coverURL = browserFirstNonEmpty(bp.detail.Cover, bp.video.Cover)
				if bp.pgc != nil {
					info.coverURL = browserFirstNonEmpty(bp.pgc.Cover, info.coverURL)
				}
				if dur := bp.duration(); dur > 0 {
					info.hasProg = true
					info.at = bp.at()
					info.dur = dur
				}
				if bp.paused && !bp.finished {
					hasPausedPlayer = true
				}
			} else if top := b.top(); top != nil {
				info.coverURL = browserFirstNonEmpty(top.video.Cover, top.live.Cover)
			}
		}

	case modeYouTube:
		y := t.yt
		if active && a.yt != nil {
			y = a.yt
		}
		if y != nil {
			info.coverImg = y.img
			if yp := y.player; yp != nil {
				info.coverURL = browserFirstNonEmpty(yp.detail.Cover, yp.video.Cover)
				if dur := yp.duration(); dur > 0 {
					info.hasProg = true
					info.at = yp.at()
					info.dur = dur
				}
				if yp.paused && !yp.finished {
					hasPausedPlayer = true
				}
			} else if top := y.top(); top != nil {
				info.coverURL = top.video.Cover
			}
		}

	}

	switch {
	case info.sleeping:
		info.status = tl("已休眠")
	case info.muted:
		info.status = tl("已静音")
	case info.playing:
		info.status = tl("播放中")
	case hasPausedPlayer:
		info.status = tl("暂停")
	}
	return info
}

// --- Tab Groups CRUD ---

func (a *app) browserGroupByID(id uint64) *browserTabGroup {
	if id == 0 {
		return nil
	}
	for _, g := range a.browser.groups {
		if g != nil && g.id == id {
			return g
		}
	}
	return nil
}

func (a *app) browserPruneEmptyGroup(groupID uint64) {
	if groupID == 0 {
		return
	}
	for _, t := range a.browser.tabs {
		if t != nil && t.groupID == groupID {
			return
		}
	}
	a.browser.groups = slices.DeleteFunc(a.browser.groups, func(g *browserTabGroup) bool {
		return g == nil || g.id == groupID
	})
}

func (a *app) createBrowserTabGroup(name, colorHex string, tabID uint64) *browserTabGroup {
	name = strings.TrimSpace(name)
	if name == "" {
		name = tl("新分组")
	}
	colorHex = strings.TrimSpace(colorHex)
	if colorHex == "" && len(browserGroupColorPresets) > 0 {
		colorHex = browserGroupColorPresets[len(a.browser.groups)%len(browserGroupColorPresets)].hex
	}
	a.browser.nextGroupID++
	g := &browserTabGroup{
		id:       a.browser.nextGroupID,
		name:     name,
		colorHex: colorHex,
	}
	a.browser.groups = append(a.browser.groups, g)
	if tabID != 0 {
		a.setBrowserTabGroup(tabID, g.id)
	}
	a.saveSettings()
	a.redraw()
	return g
}

func (a *app) setBrowserTabGroup(tabID, groupID uint64) {
	t := a.browserTabByID(tabID)
	if t == nil {
		return
	}
	if groupID != 0 && a.browserGroupByID(groupID) == nil {
		return
	}
	oldGroupID := t.groupID
	if groupID != 0 && t.pinned {
		a.togglePinBrowserTab(t.id)
	}
	t.groupID = groupID
	if oldGroupID != 0 && oldGroupID != groupID {
		a.browserPruneEmptyGroup(oldGroupID)
	}
	a.saveSettings()
	a.redraw()
}

func (a *app) toggleBrowserTabGroupCollapsed(groupID uint64) {
	g := a.browserGroupByID(groupID)
	if g == nil {
		return
	}
	g.collapsed = !g.collapsed
	a.saveSettings()
	a.redraw()
}

func (a *app) renameBrowserTabGroup(groupID uint64, name string) {
	g := a.browserGroupByID(groupID)
	if g == nil {
		return
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return
	}
	g.name = name
	a.saveSettings()
	a.redraw()
}

func (a *app) recolorBrowserTabGroup(groupID uint64, colorHex string) {
	g := a.browserGroupByID(groupID)
	if g == nil {
		return
	}
	colorHex = strings.TrimSpace(colorHex)
	if colorHex == "" {
		return
	}
	g.colorHex = colorHex
	a.saveSettings()
	a.redraw()
}

func (a *app) muteBrowserTabGroup(groupID uint64, muted bool) {
	if a.browserGroupByID(groupID) == nil {
		return
	}
	for _, t := range a.browser.tabs {
		if t != nil && t.groupID == groupID {
			t.muted = muted
			a.browserApplyTabVolume(t)
		}
	}
	a.redraw()
}

func (a *app) ungroupBrowserTabGroup(groupID uint64) {
	if a.browserGroupByID(groupID) == nil {
		return
	}
	for _, t := range a.browser.tabs {
		if t != nil && t.groupID == groupID {
			t.groupID = 0
		}
	}
	a.browser.groups = slices.DeleteFunc(a.browser.groups, func(g *browserTabGroup) bool {
		return g == nil || g.id == groupID
	})
	a.saveSettings()
	a.redraw()
}

func (a *app) closeBrowserTabGroup(groupID uint64) {
	if a.browserGroupByID(groupID) == nil {
		return
	}
	var ids []uint64
	for _, t := range a.browser.tabs {
		if t != nil && t.groupID == groupID && !t.pinned {
			ids = append(ids, t.id)
		}
	}
	for _, id := range ids {
		a.closeBrowserTab(id)
	}
	a.browserPruneEmptyGroup(groupID)
	a.saveSettings()
	a.redraw()
}

// --- Per-Tab Back / Forward / Reload ---

func (a *app) browserTabCanGoBack(t *browserTab) bool {
	if t == nil || t.kind != browserTabMode {
		return false
	}
	active := a.browser.activeID == t.id
	switch t.mode {
	case modeDouyin, modeTikTok:
		var pages []*page
		if active {
			pages = a.pages
		} else if t.short != nil {
			pages = t.short.pages
		}
		if len(pages) > 1 {
			return true
		}
		if len(pages) == 1 && pages[0] != nil && pages[0].grid && pages[0].playing {
			return true
		}
		return false
	case modeBili:
		b := t.bili
		if active && a.bili != nil {
			b = a.bili
		}
		return b != nil && len(b.stack) > 0
	case modeYouTube:
		y := t.yt
		if active && a.yt != nil {
			y = a.yt
		}
		return y != nil && len(y.stack) > 0
	default:
		return false
	}
}

func (a *app) browserTabCanGoForward(t *browserTab) bool {
	return t != nil && t.kind == browserTabMode && len(t.forward) > 0
}

func browserPushForward(t *browserTab, entry browserTabForwardEntry) {
	t.forward = append(t.forward, entry)
	if len(t.forward) > browserMaxForwardHistory {
		t.forward = t.forward[len(t.forward)-browserMaxForwardHistory:]
	}
}

func (a *app) browserTabGoBack() bool {
	cur := a.browserActiveTab()
	if cur == nil || !a.browserTabCanGoBack(cur) {
		return false
	}
	switch cur.mode {
	case modeDouyin, modeTikTok:
		if p := a.cur(); p != nil && p.grid && p.playing {
			browserPushForward(cur, browserTabForwardEntry{
				shortGridPlay:   true,
				shortGridPage:   p,
				shortGridIdx:    p.idx,
				shortGridPaused: a.paused,
			})
			a.back()
			a.browserCaptureCurrentIntoTab(cur)
			a.redraw()
			return true
		}
		if len(a.pages) <= 1 {
			return false
		}
		top := a.pages[len(a.pages)-1]
		browserPushForward(cur, browserTabForwardEntry{shortPage: top})
		a.back()
		a.browserCaptureCurrentIntoTab(cur)
		a.redraw()
		return true

	case modeBili:
		if a.bili == nil || len(a.bili.stack) == 0 {
			return false
		}
		browserPushForward(cur, browserTabForwardEntry{biliPage: a.bili.top()})
		a.biliPop()
		a.redraw()
		return true

	case modeYouTube:
		if a.yt == nil || len(a.yt.stack) == 0 {
			return false
		}
		browserPushForward(cur, browserTabForwardEntry{ytPage: a.yt.top()})
		a.ytPop()
		a.redraw()
		return true

	default:
		return false
	}
}

func (a *app) browserTabGoForward() bool {
	cur := a.browserActiveTab()
	if cur == nil || !a.browserTabCanGoForward(cur) {
		return false
	}
	entry := cur.forward[len(cur.forward)-1]
	cur.forward = cur.forward[:len(cur.forward)-1]

	switch cur.mode {
	case modeDouyin, modeTikTok:
		if entry.shortGridPlay {
			p := a.cur()
			if p == nil || !p.grid || p.playing || (entry.shortGridPage != nil && p != entry.shortGridPage) {
				return false
			}
			if entry.shortGridIdx >= 0 && (len(p.list) == 0 || entry.shortGridIdx < len(p.list)) {
				p.idx = entry.shortGridIdx
			}
			p.playing = true
			p.paused = entry.shortGridPaused
			a.sheet = nil
			a.paused = entry.shortGridPaused
			a.fill()
			a.browserCaptureCurrentIntoTab(cur)
			a.redraw()
			return true
		}
		if entry.shortPage == nil {
			return false
		}
		a.cover(entry.shortPage)
		a.pages = append(a.pages, entry.shortPage)
		a.uncover()
		a.fill()
		a.browserCaptureCurrentIntoTab(cur)
		a.redraw()
		return true

	case modeBili:
		if a.bili == nil || entry.biliPage == nil {
			return false
		}
		if entry.biliPage.kind == biliPagePlayer && entry.biliPage.video.BVID != "" && a.bili.svc != nil {
			a.biliOpenVideo(entry.biliPage.video)
		} else if entry.biliPage.kind == biliPageLive && entry.biliPage.live.RoomID > 0 && a.bili.svc != nil {
			a.biliOpenLive(entry.biliPage.live)
		} else {
			a.bili.stack = append(a.bili.stack, entry.biliPage)
			a.biliEnsureActiveLoaded()
		}
		a.redraw()
		return true

	case modeYouTube:
		if a.yt == nil || entry.ytPage == nil {
			return false
		}
		if entry.ytPage.kind == ytPagePlayer && entry.ytPage.video.ID != "" && a.yt.svc != nil {
			a.ytOpenVideo(entry.ytPage.video)
		} else {
			a.yt.stack = append(a.yt.stack, entry.ytPage)
			a.ytEnsureActiveLoaded()
		}
		a.redraw()
		return true

	default:
		return false
	}
}

func (a *app) browserReloadActiveTab() bool {
	if !a.browser.on {
		return false
	}
	cur := a.browserActiveTab()
	if cur == nil || cur.kind != browserTabMode {
		return false
	}
	switch cur.mode {
	case modeHome:
		a.homeEnsureLoaded()
	case modeDouyin, modeTikTok:
		a.refreshKey()
	case modeBili:
		a.biliRefreshKey()
	case modeYouTube:
		a.ytRefreshKey()
	}
	a.redraw()
	return true
}

// --- Ctrl+W Close Handling ---

func (a *app) browserHandleCloseShortcut(w *mygo.Window) bool {
	if a.browser.on && (w == nil || w == a.win) {
		if cur := a.browserActiveTab(); cur != nil {
			if len(a.browser.tabs) == 1 && cur.kind == browserTabNew {
				return false
			}
			a.closeBrowserTab(cur.id)
			return true
		}
	}
	return false
}
