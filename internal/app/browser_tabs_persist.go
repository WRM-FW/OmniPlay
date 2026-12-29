package app

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"

	"douyin/internal/bili"
	"douyin/internal/yt"
)

const browserMaxSavedTabs = 30

// 后台空闲标签自动休眠 takes any whole number of minutes up to a day, besides
// its presets (#1211); 0 is off.
const browserSleepMinutesMax = 1440

func init() {
	for zh, en := range map[string]string{
		"启动时恢复上次的标签页": "Restore Previous Tabs on Startup",
		"重新打开 OmniPlay 时恢复上次未关闭的标签页与分组，后台标签将休眠以节省内存": "Restore open tabs and groups when reopening OmniPlay; background tabs start sleeping to save memory",
		"启动时恢复上次的标签页开关":                 "Restore previous tabs on startup toggle",
		"切走播放标签时自动弹出小窗":                 "Auto Picture-in-Picture on Tab Switch",
		"切换到其他标签页时，自动将当前正在播放的视频弹出为悬浮小窗": "Automatically pop out the currently playing video into Picture-in-Picture when switching to another tab",
		"切走播放标签时自动弹出小窗开关":               "Auto Picture-in-Picture on tab switch toggle",
		"后台空闲标签自动休眠":                    "Auto-Sleep Idle Background Tabs",
		"释放长时间未访问的后台标签解码器与内存，点击即可瞬间唤醒":  "Release decoders and memory for idle background tabs; click any tab to wake it instantly",
		"后台空闲标签自动休眠选择":                  "Auto-sleep idle background tabs selection",
		"15 分钟":                         "15 min",
		"30 分钟":                         "30 min",
		"60 分钟":                         "60 min",
		"分钟":                            "min",
		"自定义休眠分钟数输入框":                   "Custom sleep minutes field",
		"自定义休眠分钟数":                      "Custom Sleep Minutes",
		"1–1440 分钟，后台标签空闲这么久后自动休眠":      "1–1440 minutes; a background tab idle this long goes to sleep",
		"请输入 1–1440 之间的整数分钟数":           "Enter a whole number of minutes from 1 to 1440",
		"后台空闲标签将在 %d 分钟后自动休眠":           "Idle background tabs now sleep after %d min",
		"禁止自动休眠此标签页":                    "Never Auto-Sleep This Tab",
		"蓝色":                            "Blue",
		"粉色":                            "Pink",
		"绿色":                            "Green",
		"橙色":                            "Orange",
		"紫色":                            "Purple",
	} {
		if _, exists := enText[zh]; !exists {
			enText[zh] = en
		}
	}
}

func normalizeBrowserSleepMinutes(v int) int {
	if v < 1 || v > browserSleepMinutesMax {
		return 0
	}
	return v
}

// browserSleepMinutesLabel is v's choice in 设置: 关闭, a preset, or 自定义.
func browserSleepMinutesLabel(v int) string {
	switch normalizeBrowserSleepMinutes(v) {
	case 0:
		return "关闭"
	case 15:
		return "15 分钟"
	case 30:
		return "30 分钟"
	case 60:
		return "60 分钟"
	default:
		return "自定义"
	}
}

// parseBrowserSleepMinutesInput is the minutes typed for 自定义: a whole
// number from 1 to browserSleepMinutesMax.
func parseBrowserSleepMinutesInput(s string) (int, bool) {
	v, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || v < 1 || v > browserSleepMinutesMax {
		return 0, false
	}
	return v, true
}

// browserSleepDraft is minutes as the 自定义 field starts with them: empty off.
func browserSleepDraft(minutes int) string {
	return onOff(minutes > 0, strconv.Itoa(minutes), "")
}

// browserSleepChoice is the choice 设置 shows chosen: 自定义 too while its
// field is open on a preset.
func (a *app) browserSleepChoice() string {
	if a.browser.sleepCustom {
		return "自定义"
	}
	return browserSleepMinutesLabel(a.browser.sleepMinutes)
}

// applyBrowserSleepDraft sets the minutes typed for 自定义, or keeps those
// set and says what it takes.
func (a *app) applyBrowserSleepDraft() {
	v, ok := parseBrowserSleepMinutesInput(a.browser.sleepDraft)
	if !ok {
		a.toast = tl("请输入 1–1440 之间的整数分钟数")
		a.browser.sleepDraft = browserSleepDraft(a.browser.sleepMinutes)
		a.redraw()
		return
	}
	a.browser.sleepMinutes = v
	a.browser.sleepDraft = strconv.Itoa(v)
	a.toast = fmt.Sprintf(tl("后台空闲标签将在 %d 分钟后自动休眠"), v)
	a.saveSettings()
	a.redraw()
}

func parseBrowserSleepMinutesLabel(label string) int {
	switch strings.TrimSpace(label) {
	case "15 分钟":
		return 15
	case "30 分钟":
		return 30
	case "60 分钟":
		return 60
	default:
		return 0
	}
}

type browserRestoredContext struct {
	owner    *app
	query    string
	targetID string
}

var (
	browserRestoredCtxMu sync.Mutex
	browserRestoredCtxs  = map[*browserTab]browserRestoredContext{}
)

func browserSetRestoredContext(a *app, t *browserTab, query, targetID string) {
	if t == nil {
		return
	}
	query = strings.TrimSpace(query)
	targetID = strings.TrimSpace(targetID)
	browserRestoredCtxMu.Lock()
	defer browserRestoredCtxMu.Unlock()
	if query == "" && targetID == "" {
		delete(browserRestoredCtxs, t)
		return
	}
	browserRestoredCtxs[t] = browserRestoredContext{
		owner:    a,
		query:    query,
		targetID: targetID,
	}
}

func browserGetRestoredContext(t *browserTab) (query, targetID string, ok bool) {
	if t == nil {
		return "", "", false
	}
	browserRestoredCtxMu.Lock()
	ctx, exists := browserRestoredCtxs[t]
	browserRestoredCtxMu.Unlock()
	if !exists {
		return "", "", false
	}
	return ctx.query, ctx.targetID, true
}

func browserTakeRestoredContext(t *browserTab) (query, targetID string, ok bool) {
	if t == nil {
		return "", "", false
	}
	browserRestoredCtxMu.Lock()
	ctx, exists := browserRestoredCtxs[t]
	if exists {
		delete(browserRestoredCtxs, t)
	}
	browserRestoredCtxMu.Unlock()
	if !exists {
		return "", "", false
	}
	return ctx.query, ctx.targetID, true
}

func (a *app) browserClearRestoredContexts() {
	browserRestoredCtxMu.Lock()
	for t, ctx := range browserRestoredCtxs {
		if ctx.owner == a {
			delete(browserRestoredCtxs, t)
		}
	}
	browserRestoredCtxMu.Unlock()
}

func (a *app) browserPruneRestoredContexts() {
	live := make(map[*browserTab]bool, len(a.browser.tabs))
	for _, t := range slices.Concat(a.browser.tabs, a.browser.closed) {
		if t != nil {
			live[t] = true
		}
	}
	browserRestoredCtxMu.Lock()
	for t, ctx := range browserRestoredCtxs {
		if ctx.owner == a && !live[t] {
			delete(browserRestoredCtxs, t)
		}
	}
	browserRestoredCtxMu.Unlock()
}

func (a *app) browserClearPendingRestore() {
	a.browser.pendingRestoreTabs = nil
	a.browser.pendingRestoreGroups = nil
	a.browser.pendingRestoreActive = 0
	a.browser.pendingRestoreWindows = nil
	a.browser.pendingRestoreReady = false
}

// browserExportSavedSession captures the current open tabs, tab groups, and
// active tab index into JSON-serializable structs for persistence across restarts.
func (a *app) browserExportSavedSession() ([]browserSavedTab, []browserSavedGroup, int) {
	if !a.browser.on {
		return nil, nil, 0
	}
	if a.browser.pendingRestoreReady && len(a.browser.pendingRestoreTabs) > 0 {
		// A pending session saved by the ten-mode original may still hold
		// removed-mode tabs; they are dropped, never re-saved.
		var tabs []browserSavedTab
		activeIdx := 0
		for i, st := range a.browser.pendingRestoreTabs {
			if !browserSavedTabKept(st) {
				continue
			}
			if i <= a.browser.pendingRestoreActive {
				activeIdx = len(tabs)
			}
			tabs = append(tabs, st)
		}
		groups := slices.Clone(a.browser.pendingRestoreGroups)
		if activeIdx < 0 || activeIdx >= len(tabs) {
			activeIdx = 0
		}
		return tabs, groups, activeIdx
	}

	a.browserPruneRestoredContexts()

	var groups []browserSavedGroup
	for _, g := range a.browser.groups {
		if g == nil || g.id == 0 {
			continue
		}
		groups = append(groups, browserSavedGroup{
			ID:        g.id,
			Name:      g.name,
			ColorHex:  g.colorHex,
			Collapsed: g.collapsed,
		})
	}

	var tabs []browserSavedTab
	activeIdx := 0
	for _, t := range a.browser.tabs {
		if t == nil {
			continue
		}
		if len(tabs) >= browserMaxSavedTabs {
			break
		}
		if t.id == a.browser.activeID {
			activeIdx = len(tabs)
		}
		tabs = append(tabs, a.browserExportSavedTab(t))
	}
	if activeIdx < 0 || activeIdx >= len(tabs) {
		activeIdx = 0
	}
	return tabs, groups, activeIdx
}

func (a *app) browserExportSavedTab(t *browserTab) browserSavedTab {
	kind := "mode"
	if t.kind == browserTabNew {
		kind = "new"
	}
	var query, targetID string
	if t.kind == browserTabMode {
		query, targetID = a.browserExtractTabContext(t)
		if query == "" && targetID == "" {
			if pq, pt, ok := browserGetRestoredContext(t); ok {
				query, targetID = pq, pt
			}
		}
	}
	saved := browserSavedTab{
		Kind:        kind,
		Mode:        t.mode.String(),
		Pinned:      t.pinned,
		Muted:       t.muted,
		GroupID:     t.groupID,
		CustomTitle: t.customTitle,
		NoAutoSleep: t.noAutoSleep,
		Omnibox:     t.omnibox,
		Query:       query,
		TargetID:    targetID,
	}
	if s := browserTabVolumeScale(t); s < 0.999 {
		saved.VolumeScale = s
	}
	if a.tabsOwnVolume() && t.volumeSet {
		saved.Volume, saved.VolumeSet = t.volume, true
	}
	return saved
}

func (a *app) browserExtractTabContext(t *browserTab) (query, targetID string) {
	if t == nil || t.kind != browserTabMode {
		return "", ""
	}
	active := a.browser.activeID == t.id

	switch t.mode {
	case modeBili:
		b := t.bili
		if active && a.bili != nil {
			b = a.bili
		}
		if b == nil {
			return "", ""
		}
		if top := b.top(); top != nil {
			switch top.kind {
			case biliPageSearch:
				if q := strings.TrimSpace(top.query); q != "" {
					return q, ""
				}
			case biliPagePlayer:
				var bvid string
				if b.player != nil {
					bvid = strings.TrimSpace(b.player.video.BVID)
				}
				if bvid == "" {
					bvid = strings.TrimSpace(top.video.BVID)
				}
				if bvid != "" {
					return "", bvid
				}
			case biliPageLive:
				var roomID int64
				if b.live != nil {
					roomID = b.live.room.RoomID
				}
				if roomID <= 0 {
					roomID = top.live.RoomID
				}
				if roomID > 0 {
					return "", fmt.Sprintf("live:%d", roomID)
				}
			}
		}
		if b.player != nil {
			if bvid := strings.TrimSpace(b.player.video.BVID); bvid != "" {
				return "", bvid
			}
		}
		if b.live != nil && b.live.room.RoomID > 0 {
			return "", fmt.Sprintf("live:%d", b.live.room.RoomID)
		}

	case modeYouTube:
		y := t.yt
		if active && a.yt != nil {
			y = a.yt
		}
		if y == nil {
			return "", ""
		}
		if top := y.top(); top != nil {
			switch top.kind {
			case ytPageSearch:
				if q := strings.TrimSpace(top.query); q != "" {
					return q, ""
				}
			case ytPagePlayer:
				var vid string
				if y.player != nil {
					vid = strings.TrimSpace(y.player.video.ID)
				}
				if vid == "" {
					vid = strings.TrimSpace(top.video.ID)
				}
				if vid != "" {
					return "", vid
				}
			}
		}
		if y.player != nil {
			if vid := strings.TrimSpace(y.player.video.ID); vid != "" {
				return "", vid
			}
		}

	case modeDouyin, modeTikTok:
		var pages []*page
		if active {
			pages = a.pages
		} else if t.short != nil {
			pages = t.short.pages
		}
		if len(pages) > 0 {
			if cur := pages[len(pages)-1]; cur != nil {
				if q := strings.TrimSpace(cur.query); q != "" {
					return q, ""
				}
			}
		}

	}

	return "", ""
}

// browserSavedTabKept reports whether a saved tab names one of OmniPlay's
// five modes (or is a new-tab page). Tabs of removed modes and plugins,
// saved by the ten-mode original, are discarded on restore.
func browserSavedTabKept(st browserSavedTab) bool {
	if strings.EqualFold(strings.TrimSpace(st.Kind), "new") {
		return true
	}
	_, ok := parseBuiltinAppMode(st.Mode)
	return ok
}

// browserRestoreSavedSession recreates tabs and tab groups from a saved session.
// Background mode tabs are marked sleeping so cold startup does not spin up
// multiple decoders at once; their query/target context is restored on wake.
func (a *app) browserRestoreSavedSession(tabs []browserSavedTab, groups []browserSavedGroup, activeIdx int) {
	if !a.browser.on || len(tabs) == 0 {
		return
	}

	// Suspend any existing live tabs before replacing the workspace.
	for _, old := range a.browser.tabs {
		if old != nil && old.kind == browserTabMode && a.browserTabHasSession(old) {
			a.browserSuspendTabMedia(old, true)
		}
	}
	a.browserClearRestoredContexts()
	a.browserClearPendingRestore()

	// Restore groups and advance nextGroupID past the max restored ID.
	a.browser.groups = nil
	var maxGroupID uint64
	validGroups := make(map[uint64]bool, len(groups))
	for _, sg := range groups {
		if sg.ID == 0 || validGroups[sg.ID] {
			continue
		}
		colorHex := strings.TrimSpace(sg.ColorHex)
		if colorHex == "" && len(browserGroupColorPresets) > 0 {
			colorHex = browserGroupColorPresets[0].hex
		}
		a.browser.groups = append(a.browser.groups, &browserTabGroup{
			id:        sg.ID,
			name:      strings.TrimSpace(sg.Name),
			colorHex:  colorHex,
			collapsed: sg.Collapsed,
		})
		validGroups[sg.ID] = true
		if sg.ID > maxGroupID {
			maxGroupID = sg.ID
		}
	}
	if a.browser.nextGroupID <= maxGroupID {
		a.browser.nextGroupID = maxGroupID + 1
	}

	limit := min(len(tabs), browserMaxSavedTabs)
	restored := make([]*browserTab, 0, limit)
	restoredActive := -1
	for i := 0; i < limit; i++ {
		st := tabs[i]
		kind := browserTabMode
		if strings.EqualFold(strings.TrimSpace(st.Kind), "new") {
			kind = browserTabNew
		}
		mode, ok := parseBuiltinAppMode(st.Mode)
		if kind == browserTabMode && !ok {
			continue // a removed mode's or plugin's tab: discarded, not restored
		}
		if i <= activeIdx {
			restoredActive = len(restored)
		}
		gid := st.GroupID
		if gid != 0 && !validGroups[gid] {
			gid = 0
		}
		var volScale float64
		if st.VolumeScale > 0 && st.VolumeScale < 0.999 {
			volScale = max(0.1, min(1.0, st.VolumeScale))
		}
		t := &browserTab{
			id:          a.nextBrowserTabID(),
			kind:        kind,
			mode:        mode,
			pinned:      st.Pinned,
			muted:       st.Muted,
			volumeScale: volScale,
			volume:      max(0, st.Volume),
			volumeSet:   st.VolumeSet,
			sleeping:    kind == browserTabMode,
			groupID:     gid,
			customTitle: st.CustomTitle,
			noAutoSleep: st.NoAutoSleep,
			omnibox:     st.Omnibox,
		}
		if kind == browserTabMode {
			browserSetRestoredContext(a, t, st.Query, st.TargetID)
		}
		restored = append(restored, t)
	}
	if len(restored) == 0 {
		// Every saved tab was of a removed mode: start on the aggregate home.
		restored = append(restored, &browserTab{
			id:   a.nextBrowserTabID(),
			kind: browserTabMode,
			mode: modeHome,
		})
		restoredActive = 0
	}
	// Groups left empty by discarded tabs go too.
	a.browser.groups = slices.DeleteFunc(a.browser.groups, func(g *browserTabGroup) bool {
		return g == nil || !slices.ContainsFunc(restored, func(t *browserTab) bool { return t.groupID == g.id })
	})

	if restoredActive < 0 || restoredActive >= len(restored) {
		restoredActive = 0
	}
	activeTab := restored[restoredActive]
	activeTab.sleeping = false
	activeTab.lastActiveAt = a.clockNow()

	a.browserClearTransientUI()
	a.browser.tabs = restored
	a.browser.closed = nil
	a.browser.activeID = activeTab.id
	a.takeTabVolume(activeTab)

	if activeTab.kind == browserTabNew {
		a.applyModeStage(modeMemory{})
		a.browserApplyTabVolume(activeTab)
	} else {
		a.browser.switching = true
		a.browserMountTab(activeTab, true)
		a.browser.switching = false
		a.browserApplyRestoredContext(activeTab)
		a.browserApplyTabVolume(activeTab)
	}

	if a.win != nil {
		a.win.SetTitle(a.osWindowTitle(tl(a.windowTitle())))
	}
	a.syncSplitWindowTitle()
	a.syncNowPlaying()
	a.redraw()
}

// browserMaybeRestoreOnReady applies any pending saved browser session stashed
// during early loadSettings once the window is ready.
func (a *app) browserMaybeRestoreOnReady() {
	if !a.browser.pendingRestoreReady {
		return
	}
	if !a.browser.on || !a.browser.restoreSession || len(a.browser.pendingRestoreTabs) == 0 {
		a.browserClearPendingRestore()
		return
	}
	tabs := slices.Clone(a.browser.pendingRestoreTabs)
	groups := slices.Clone(a.browser.pendingRestoreGroups)
	activeIdx := a.browser.pendingRestoreActive
	windows := a.browser.pendingRestoreWindows
	a.browserClearPendingRestore()
	a.browserRestoreSavedSession(tabs, groups, activeIdx)
	a.restoreWindows(windows)
}

// browserApplyPendingActiveContext restores any stashed query/target context
// when a sleeping restored tab is woken and focused.
func (a *app) browserApplyPendingActiveContext() {
	if !a.browser.on {
		return
	}
	cur := a.browserActiveTab()
	if cur == nil || cur.kind != browserTabMode {
		return
	}
	if _, _, ok := browserGetRestoredContext(cur); !ok {
		return
	}
	cur.sleeping = false
	cur.lastActiveAt = a.clockNow()
	a.browserApplyRestoredContext(cur)
}

func (a *app) browserApplyRestoredContext(t *browserTab) {
	if t == nil || t.kind != browserTabMode {
		return
	}
	query, targetID, ok := browserTakeRestoredContext(t)
	if !ok || (query == "" && targetID == "") {
		return
	}
	if t.id != a.browser.activeID {
		return
	}
	canFetch := a.win != nil || a.posted != nil

	if query != "" {
		switch t.mode {
		case modeHome:
			if canFetch {
				a.openHubSearch(query)
			}
		case modeDouyin:
			a.query = query
			if canFetch && a.c != nil {
				a.browserRunModeSearch(modeDouyin, query, false)
			} else {
				a.pages = append(a.pages, &page{title: "搜索：" + query, grid: true, query: query})
			}
		case modeTikTok:
			a.query = query
			if canFetch && a.tt != nil {
				a.browserRunModeSearch(modeTikTok, query, false)
			} else {
				a.pages = append(a.pages, &page{title: "搜索：" + query, grid: true, query: query})
			}
		case modeBili:
			if a.bili != nil {
				if canFetch && a.bili.svc != nil {
					a.biliSearch(query)
				} else {
					a.bili.stack = append(a.bili.stack, &biliPage{
						kind:        biliPageSearch,
						title:       "搜索：" + query,
						query:       query,
						results:     newBiliVideoList(),
						pgcResults:  newBiliPGCList(),
						liveResults: newBiliLiveList(),
						userResults: newBiliUserList(),
					})
				}
			}
		case modeYouTube:
			if a.yt != nil {
				if canFetch && a.yt.svc != nil {
					a.ytSearch(query)
				} else {
					a.yt.stack = append(a.yt.stack, &ytPage{
						kind:    ytPageSearch,
						title:   "搜索：" + query,
						query:   query,
						results: newYTVideoList(),
					})
				}
			}
		}
		a.browserCaptureCurrentIntoTab(t)
		return
	}

	// Restore TargetID when no search query was saved.
	switch t.mode {
	case modeBili:
		if a.bili == nil {
			return
		}
		if rawRoom, isLive := strings.CutPrefix(targetID, "live:"); isLive {
			if rid, err := strconv.ParseInt(strings.TrimSpace(rawRoom), 10, 64); err == nil && rid > 0 {
				room := bili.LiveRoom{RoomID: rid, Title: t.customTitle}
				if canFetch && a.bili.svc != nil {
					a.biliOpenLive(room)
				} else {
					a.bili.live = &biliLivePlayer{room: room}
					a.bili.stack = append(a.bili.stack, &biliPage{kind: biliPageLive, title: t.customTitle, live: room})
				}
			}
		} else if bvid := bili.ExtractBVID(targetID); bvid != "" {
			v := bili.Video{BVID: bvid, Title: browserFirstNonEmpty(t.customTitle, bvid)}
			if canFetch && a.bili.svc != nil {
				a.biliOpenVideoInMain(v, 0, nil, false)
			} else {
				a.bili.player = &biliPlayer{video: v}
				a.bili.stack = append(a.bili.stack, &biliPage{kind: biliPagePlayer, title: v.Title, video: v})
			}
		} else if rid, err := strconv.ParseInt(targetID, 10, 64); err == nil && rid > 0 {
			room := bili.LiveRoom{RoomID: rid, Title: t.customTitle}
			if canFetch && a.bili.svc != nil {
				a.biliOpenLive(room)
			} else {
				a.bili.live = &biliLivePlayer{room: room}
				a.bili.stack = append(a.bili.stack, &biliPage{kind: biliPageLive, title: t.customTitle, live: room})
			}
		}

	case modeYouTube:
		if a.yt == nil {
			return
		}
		v := yt.Video{ID: targetID, Title: browserFirstNonEmpty(t.customTitle, targetID)}
		if canFetch && a.yt.svc != nil {
			a.ytOpenVideo(v)
		} else {
			a.yt.player = &ytPlayer{video: v}
			a.yt.stack = append(a.yt.stack, &ytPage{kind: ytPagePlayer, title: v.Title, video: v})
		}

	}
	a.browserCaptureCurrentIntoTab(t)
}
