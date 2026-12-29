package app

import (
	"encoding/json"
	"io"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"douyin/internal/bili"
	"douyin/internal/dy"
	"douyin/internal/hub"
)

func TestBrowserTabsSimultaneousPlaybackAndVisualDetach(t *testing.T) {
	t.Parallel()
	a, _ := newTestBrowserApp()
	baseNow := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	a.now = func() time.Time { return baseNow }
	a.volume = 0.75
	a.setBrowserMode(true)

	// Mount a second Douyin tab with an active player and verify switching away
	// detaches ONLY visuals without closing the player.
	shortTab := a.openModeBrowserTab(modeDouyin, false)
	shortFP := &fakeHGVideoPlayer{playing: true}
	a.pages = []*page{{list: []*slot{{v: dy.Video{ID: "dy-bg"}, players: players{vp: shortFP}}}}}
	a.web.layout = true

	// Open a Bilibili tab and verify ytTab keeps playing in the background.
	biliTab := a.openModeBrowserTab(modeBili, false)
	if shortFP.closed {
		t.Fatal("switching away from Douyin tab must not close its player")
	}
	if a.web.layout {
		t.Fatal("switching tabs must hide the web layout overlay")
	}
	if !a.browserTabPlaying(shortTab) {
		t.Fatal("expected background Douyin tab to report playing=true")
	}

	// Start Bili playback and switch back to Douyin: Bili keeps playing.
	biliFP := &fakeHGVideoPlayer{playing: true, pos: 30 * time.Second, dur: 180 * time.Second}
	biliTab.bili.player = &biliPlayer{
		video: bili.Video{BVID: "BV1BG", Title: "后台B站", Cover: "https://example.com/bili.jpg"},
		pl:    players{vp: biliFP},
	}
	biliTab.bili.stack = []*biliPage{{kind: biliPagePlayer, video: biliTab.bili.player.video}}

	a.activateBrowserTab(shortTab.id)
	if biliFP.closed || !a.browserTabPlaying(biliTab) {
		t.Fatal("expected Bili tab to keep playing in background after switching back to Douyin")
	}
	if shortFP.closed {
		t.Fatal("expected returning to Douyin tab to keep its player running")
	}
	if a.mode != modeDouyin || a.browser.activeID != shortTab.id {
		t.Fatal("expected shortTab mounted as active")
	}
}

func TestBrowserTabsAutoPipHandoff(t *testing.T) {
	t.Parallel()
	a, _ := newTestBrowserApp()
	a.setBrowserMode(true)
	a.browser.autoPip = true

	b1 := a.openModeBrowserTab(modeBili, false)
	biliFP := &fakeHGVideoPlayer{playing: true, pos: 10 * time.Second, dur: 100 * time.Second}
	b1.bili.player = &biliPlayer{
		video: bili.Video{BVID: "BV1PIP", Title: "AutoPiP Video"},
		pl:    players{vp: biliFP},
	}
	b1.bili.stack = []*biliPage{{kind: biliPagePlayer, video: b1.bili.player.video}}

	// Leaving actively playing Bilibili tab triggers Auto-PiP and records autoPipTabID.
	y1 := a.openModeBrowserTab(modeDouyin, false)
	if !a.pipOn || a.browser.autoPipTabID != b1.id {
		t.Fatalf("expected auto-PiP enabled for b1: pipOn=%v autoPipTabID=%d want=%d", a.pipOn, a.browser.autoPipTabID, b1.id)
	}
	if biliFP.closed {
		t.Fatal("auto-PiP handoff must keep b1's player alive")
	}

	// Returning to b1 automatically closes PiP and clears autoPipTabID.
	a.activateBrowserTab(b1.id)
	if a.pipOn || a.browser.autoPipTabID != 0 {
		t.Fatalf("expected returning to autoPipTabID to close PiP: pipOn=%v autoPipTabID=%d", a.pipOn, a.browser.autoPipTabID)
	}

	// Trigger again, then sleep b1 -> PiP closes cleanly.
	a.activateBrowserTab(y1.id)
	if !a.pipOn || a.browser.autoPipTabID != b1.id {
		t.Fatalf("expected auto-PiP re-triggered: pipOn=%v autoPipTabID=%d", a.pipOn, a.browser.autoPipTabID)
	}
	a.sleepBrowserTab(b1.id)
	if a.pipOn || a.browser.autoPipTabID != 0 {
		t.Fatalf("expected sleeping autoPip tab to close PiP: pipOn=%v autoPipTabID=%d", a.pipOn, a.browser.autoPipTabID)
	}
}

func TestBrowserTabsIndependentVolumeAndMuteAllModes(t *testing.T) {
	t.Parallel()
	a, _ := newTestBrowserApp()
	a.volume = 1.5
	a.volumeBoost = true
	a.muted = false
	a.setBrowserMode(true)

	ddTab := a.browser.tabs[0]
	ddFP := &fakeHGVideoPlayer{playing: true}
	a.feed.list = []*slot{{v: dy.Video{ID: "dy1"}, players: players{vp: ddFP}}}
	a.feed.idx = 0
	a.pages = []*page{a.feed}

	bTab := a.openModeBrowserTab(modeBili, false)
	bFP := &fakeHGVideoPlayer{playing: true}
	bTab.bili.player = &biliPlayer{video: bili.Video{BVID: "BV_VOL"}, pl: players{vp: bFP}}

	tTab := a.openModeBrowserTab(modeDouyin, false)
	tFP := &fakeHGVideoPlayer{playing: true}
	a.pages = []*page{{list: []*slot{{v: dy.Video{ID: "dy-vol"}, players: players{vp: tFP}}}}}
	tTab.short.pages = a.pages

	// Apply volumes to all tabs: all receive boost gain 1.5 unmuted.
	a.browserApplyAllBackgroundVolumes()
	for name, fp := range map[string]*fakeHGVideoPlayer{"dy": ddFP, "bili": bFP, "dy2": tFP} {
		if fp.muted || fp.volume != 1.5 {
			t.Fatalf("%s expected muted=false vol=1.5, got muted=%v vol=%v", name, fp.muted, fp.volume)
		}
	}

	// Mute only bTab (background tab): only bFP is muted; active tab stays tTab; global a.muted stays false.
	a.toggleMuteBrowserTab(bTab.id)
	if a.browser.activeID != tTab.id || a.muted {
		t.Fatalf("muting background tab corrupted active/global state: active=%d a.muted=%v", a.browser.activeID, a.muted)
	}
	if !bFP.muted || bFP.volume != 0 {
		t.Fatalf("bTab expected muted=true vol=0, got muted=%v vol=%v", bFP.muted, bFP.volume)
	}
	if tFP.muted || tFP.volume != 1.5 || ddFP.muted || ddFP.volume != 1.5 {
		t.Fatal("muting bTab must not affect sibling tabs")
	}

	// muteOtherBrowserTabs(tTab.id) mutes ddTab and bTab while keeping tTab unmuted.
	a.muteOtherBrowserTabs(tTab.id)
	if !ddTab.muted || !ddFP.muted || ddFP.volume != 0 {
		t.Fatalf("expected ddTab muted by muteOtherBrowserTabs: tab=%v fpMuted=%v fpVol=%v", ddTab.muted, ddFP.muted, ddFP.volume)
	}
	if tTab.muted || tFP.muted || tFP.volume != 1.5 {
		t.Fatalf("expected tTab to remain unmuted: tab=%v fpMuted=%v fpVol=%v", tTab.muted, tFP.muted, tFP.volume)
	}

	// Global mute silences tTab too without flipping tTab.muted.
	a.globalMute = true
	a.browserApplyAllBackgroundVolumes()
	if tTab.muted || !tFP.muted || tFP.volume != 0 {
		t.Fatalf("expected globalMute to silence tFP while keeping tTab.muted=false: tab=%v fpMuted=%v fpVol=%v", tTab.muted, tFP.muted, tFP.volume)
	}
}

func TestBrowserTabsBackgroundTickAndIdleAutoSleep(t *testing.T) {
	t.Parallel()
	a, _ := newTestBrowserApp()
	now := time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC)
	a.now = func() time.Time { return now }
	a.setBrowserMode(true)
	a.browser.sleepMinutes = 5

	idleTab := a.openModeBrowserTab(modeBili, false)
	idleFP := &fakeHGVideoPlayer{playing: false, pos: 12 * time.Second, dur: 60 * time.Second}
	idleTab.bili.player = &biliPlayer{
		video:  bili.Video{BVID: "BV_IDLE"},
		paused: true,
		pl:     players{vp: idleFP},
	}

	playingTab := a.openModeBrowserTab(modeDouyin, false)
	pladFP := &fakeHGVideoPlayer{playing: true, pos: 20 * time.Second, dur: 120 * time.Second}
	a.pages = []*page{{list: []*slot{{v: dy.Video{ID: "dy-play"}, players: players{vp: pladFP}}}}}
	playingTab.short.pages = a.pages

	pinnedTab := a.openModeBrowserTab(modeHome, false)
	a.togglePinBrowserTab(pinnedTab.id)

	// Switch to a fourth active tab so idleTab, playingTab, and pinnedTab are all background.
	activeTab := a.openNewBrowserTab()

	// Refusing to sleep active tab or New Tab.
	a.sleepBrowserTab(activeTab.id)
	if activeTab.sleeping {
		t.Fatal("active/New Tab must not sleep")
	}

	// First tick at +1m: not idle long enough yet.
	now = now.Add(1 * time.Minute)
	a.browserTickBackgroundTabs(now)
	if idleTab.sleeping || playingTab.sleeping || pinnedTab.sleeping {
		t.Fatal("no tab should auto-sleep before sleepMinutes elapses")
	}

	// Throttled tick at +1m + 100ms (< 250ms): ignored.
	lastTick := a.browser.lastBgTick
	a.browserTickBackgroundTabs(now.Add(100 * time.Millisecond))
	if !a.browser.lastBgTick.Equal(lastTick) {
		t.Fatal("expected browserTickBackgroundTabs to throttle within browserBgTickInterval")
	}

	// Tick at +6m (>= 5m): ONLY idleTab sleeps; playingTab and pinnedTab stay awake!
	now = now.Add(5 * time.Minute)
	a.browserTickBackgroundTabs(now)
	if !idleTab.sleeping || !idleFP.closed || idleTab.bili.player.pl.vp != nil {
		t.Fatalf("expected idle paused background tab to auto-sleep: sleeping=%v closed=%v", idleTab.sleeping, idleFP.closed)
	}
	if idleTab.bili.player.resume != 12*time.Second {
		t.Fatalf("expected auto-slept tab resume=12s, got %v", idleTab.bili.player.resume)
	}
	if playingTab.sleeping || pladFP.closed {
		t.Fatal("actively playing background tab must NOT auto-sleep")
	}
	if pinnedTab.sleeping {
		t.Fatal("pinned background tab must NOT auto-sleep")
	}

	// Waking idleTab (explicit wakeBrowserTab or activating it) clears sleeping.
	a.wakeBrowserTab(idleTab.id)
	if idleTab.sleeping {
		t.Fatal("expected wakeBrowserTab to clear sleeping flag")
	}
	a.sleepBrowserTab(idleTab.id)
	if !idleTab.sleeping {
		t.Fatal("expected sleepBrowserTab to sleep idleTab again")
	}
	a.activateBrowserTab(idleTab.id)
	if idleTab.sleeping || a.browser.activeID != idleTab.id {
		t.Fatalf("expected activating sleeping tab to wake it: sleeping=%v active=%d", idleTab.sleeping, a.browser.activeID)
	}
}

func TestBrowserTabsPreviewSnapshotAcrossModes(t *testing.T) {
	t.Parallel()
	a, _ := newTestBrowserApp()
	a.setBrowserMode(true)

	bTab := a.openModeBrowserTab(modeBili, false)
	bTab.bili.player = &biliPlayer{
		video: bili.Video{BVID: "BV_PREV", Title: "预览测试", Cover: "https://example.com/b.jpg"},
		pl:    players{vp: &fakeHGVideoPlayer{playing: true, pos: 33 * time.Second, dur: 120 * time.Second}},
	}
	bTab.bili.stack = []*biliPage{{kind: biliPagePlayer, video: bTab.bili.player.video}}

	info := a.browserTabPreview(bTab)
	if info.title != "预览测试" || !info.playing || info.status != tl("播放中") {
		t.Fatalf("unexpected playing preview: %+v", info)
	}
	if !info.hasProg || info.at != 33*time.Second || info.dur != 120*time.Second {
		t.Fatalf("unexpected preview progress: %+v", info)
	}
	if info.coverURL != "https://example.com/b.jpg" || info.coverImg != bTab.bili.img {
		t.Fatalf("unexpected preview cover: url=%q img=%v", info.coverURL, info.coverImg)
	}

	// Muted status takes precedence over playing.
	a.toggleMuteBrowserTab(bTab.id)
	if info := a.browserTabPreview(bTab); info.status != tl("已静音") || !info.muted {
		t.Fatalf("expected muted preview status, got %+v", info)
	}
	a.toggleMuteBrowserTab(bTab.id)

	// Paused status when player is paused.
	bTab.bili.player.paused = true
	if info := a.browserTabPreview(bTab); info.status != tl("暂停") || info.playing {
		t.Fatalf("expected paused preview status, got %+v", info)
	}

	// Sleeping status when tab sleeps.
	_ = a.openNewBrowserTab()
	a.sleepBrowserTab(bTab.id)
	if info := a.browserTabPreview(bTab); info.status != tl("已休眠") || !info.sleeping {
		t.Fatalf("expected sleeping preview status, got %+v", info)
	}

	// A Douyin tab previews its video's cover.
	shortTab := &browserTab{
		id: 501, kind: browserTabMode, mode: modeDouyin,
		short: &shortTabSession{mode: modeDouyin, paused: true, pages: []*page{{list: []*slot{{
			v:       dy.Video{Desc: "深潜", Cover: "https://example.com/dy.jpg"},
			players: players{vp: &fakeHGVideoPlayer{}},
		}}}}},
	}
	if shortInfo := a.browserTabPreview(shortTab); shortInfo.coverURL != "https://example.com/dy.jpg" || shortInfo.status != tl("暂停") {
		t.Fatalf("unexpected tt preview: %+v", shortInfo)
	}
}

func TestBrowserTabsGroupsCRUD(t *testing.T) {
	t.Parallel()
	a, _ := newTestBrowserApp()
	a.volume = 0.8
	a.setBrowserMode(true)
	t1 := a.browser.tabs[0]
	t2 := a.openModeBrowserTab(modeBili, false)
	t3 := a.openModeBrowserTab(modeDouyin, false)

	// Pin t2 first; adding t2 to a group must unpin it cleanly.
	a.togglePinBrowserTab(t2.id)
	if !t2.pinned {
		t.Fatal("expected t2 pinned")
	}

	g1 := a.createBrowserTabGroup("", "", t2.id)
	if g1 == nil || g1.id == 0 || g1.name != tl("新分组") || g1.colorHex != browserGroupColorPresets[0].hex {
		t.Fatalf("unexpected default group: %+v", g1)
	}
	if t2.pinned || t2.groupID != g1.id {
		t.Fatalf("expected t2 unpinned and attached to g1: pinned=%v groupID=%d", t2.pinned, t2.groupID)
	}
	if a.browserGroupByID(g1.id) != g1 {
		t.Fatal("browserGroupByID did not find g1")
	}

	a.setBrowserTabGroup(t3.id, g1.id)
	if t3.groupID != g1.id {
		t.Fatalf("expected t3 in g1, got %d", t3.groupID)
	}

	a.renameBrowserTabGroup(g1.id, "学习资料")
	a.recolorBrowserTabGroup(g1.id, "#22c55e")
	a.toggleBrowserTabGroupCollapsed(g1.id)
	if g1.name != "学习资料" || g1.colorHex != "#22c55e" || !g1.collapsed {
		t.Fatalf("group mutations failed: %+v", g1)
	}

	// Mute whole group applies directly to member players.
	bFP := &fakeHGVideoPlayer{playing: true, volume: 0.8}
	shortFP := &fakeHGVideoPlayer{playing: true, volume: 0.8}
	t2.bili.player = &biliPlayer{video: bili.Video{BVID: "BV_G"}, pl: players{vp: bFP}}
	t3.short.pages = []*page{{list: []*slot{{v: dy.Video{ID: "tt-g"}, players: players{vp: shortFP}}}}}
	a.pages = t3.short.pages
	a.muteBrowserTabGroup(g1.id, true)
	if !t2.muted || !t3.muted || !bFP.muted || !shortFP.muted || t1.muted {
		t.Fatalf("muteBrowserTabGroup failed: t1=%v t2=%v t3=%v bFP=%v shortFP=%v", t1.muted, t2.muted, t3.muted, bFP.muted, shortFP.muted)
	}

	// Removing last tabs from g1 automatically prunes empty group.
	a.setBrowserTabGroup(t2.id, 0)
	if a.browserGroupByID(g1.id) == nil {
		t.Fatal("g1 still has t3 and should not be pruned yet")
	}
	a.setBrowserTabGroup(t3.id, 0)
	if a.browserGroupByID(g1.id) != nil {
		t.Fatal("empty group g1 should have been pruned when last tab left")
	}

	// Ungroup preserves tabs and removes group.
	g2 := a.createBrowserTabGroup("临时", "#ec4899", t2.id)
	a.setBrowserTabGroup(t3.id, g2.id)
	a.ungroupBrowserTabGroup(g2.id)
	if a.browserGroupByID(g2.id) != nil || t2.groupID != 0 || t3.groupID != 0 {
		t.Fatal("ungroupBrowserTabGroup failed")
	}

	// Close group closes all non-pinned tabs in group and removes group.
	g3 := a.createBrowserTabGroup("待关闭", "", t2.id)
	a.setBrowserTabGroup(t3.id, g3.id)
	a.closeBrowserTabGroup(g3.id)
	if a.browserGroupByID(g3.id) != nil || a.browserTabByID(t2.id) != nil || a.browserTabByID(t3.id) != nil {
		t.Fatal("closeBrowserTabGroup did not close member tabs and remove group")
	}
	if a.browserTabByID(t1.id) == nil {
		t.Fatal("closeBrowserTabGroup must not close unrelated tabs")
	}
}

func TestBrowserTabsBackForwardReloadAndCloseShortcut(t *testing.T) {
	t.Parallel()
	a, _ := newTestBrowserApp()
	a.setBrowserMode(true)
	ddTab := a.browser.tabs[0]

	// Douyin back/forward.
	if a.browserTabCanGoBack(ddTab) || a.browserTabCanGoForward(ddTab) {
		t.Fatal("fresh Douyin tab should have neither back nor forward")
	}
	p2 := &page{title: "搜索：测试", grid: true, query: "测试"}
	a.pages = append(a.pages, p2)
	if !a.browserTabCanGoBack(ddTab) {
		t.Fatal("expected Douyin tab to support back")
	}
	if !a.browserTabGoBack() || len(a.pages) != 1 || !a.browserTabCanGoForward(ddTab) {
		t.Fatalf("Douyin back failed: pages=%d canFwd=%v", len(a.pages), a.browserTabCanGoForward(ddTab))
	}
	if !a.browserTabGoForward() || len(a.pages) != 2 || a.cur() != p2 || a.browserTabCanGoForward(ddTab) {
		t.Fatalf("Douyin forward failed: pages=%d cur=%v", len(a.pages), a.cur())
	}

	// Bilibili back/forward + reload only active tab.
	b1 := a.openModeBrowserTab(modeBili, false)
	searchPage := &biliPage{kind: biliPageSearch, title: "搜索：go", query: "go", results: newBiliVideoList()}
	b1.bili.stack = []*biliPage{searchPage}
	if !a.browserTabCanGoBack(b1) || !a.browserTabGoBack() || len(b1.bili.stack) != 0 {
		t.Fatal("Bili back failed")
	}
	if !a.browserTabCanGoForward(b1) || !a.browserTabGoForward() || len(b1.bili.stack) != 1 || b1.bili.top().query != "go" {
		t.Fatal("Bili forward failed")
	}
	if !a.browserReloadActiveTab() {
		t.Fatal("expected browserReloadActiveTab to succeed on active Bili tab")
	}

	a.closeBrowserTab(b1.id)
	a.openNewBrowserTab()

	// Cmd+W shortcut closes active tab until only a single New Tab remains, then returns false.
	if !a.browserHandleCloseShortcut(nil) {
		t.Fatal("expected Cmd+W to close active tab when multiple tabs exist")
	}
	// Close remaining ddTab -> leaves sole New Tab.
	if !a.browserHandleCloseShortcut(nil) {
		t.Fatal("expected Cmd+W to close last mode tab and spawn sole New Tab")
	}
	if len(a.browser.tabs) != 1 || a.browser.tabs[0].kind != browserTabNew {
		t.Fatalf("expected sole New Tab remaining, got %d tabs", len(a.browser.tabs))
	}
	if a.browserHandleCloseShortcut(nil) {
		t.Fatal("expected Cmd+W on sole remaining New Tab to return false so window closes")
	}
}

func TestBrowserTabsShutdownReleasesBackgroundAndPreservesSession(t *testing.T) {
	t.Parallel()
	file := filepath.Join(t.TempDir(), "settings.json")
	a, _ := newTestBrowserApp()
	a.loadSettings(file)
	hlog, err := hub.OpenLog(filepath.Join(t.TempDir(), "hub.json"))
	if err != nil {
		t.Fatalf("hub.OpenLog: %v", err)
	}
	a.hub = hlog
	a.setBrowserMode(true)

	// Foreground Douyin tab initially, with a playing video slot.
	ddTab := a.browser.tabs[0]
	ddFP := &fakeHGVideoPlayer{playing: true, pos: 15 * time.Second, dur: 60 * time.Second}
	a.feed.list = []*slot{{v: dy.Video{ID: "dy-bg"}, players: players{vp: ddFP}}}
	a.feed.idx = 0
	a.pages = []*page{a.feed}

	// Background Bilibili tab playing at 42s.
	biliTab := a.openModeBrowserTab(modeBili, false)
	biliFP := &fakeHGVideoPlayer{playing: true, pos: 42 * time.Second, dur: 180 * time.Second}
	biliTab.bili.player = &biliPlayer{
		video: bili.Video{BVID: "BV1SHUTDOWN", Title: "后台B站", CID: 1001, Duration: 180 * time.Second},
		pl:    players{vp: biliFP},
	}
	biliTab.bili.stack = []*biliPage{{kind: biliPagePlayer, video: biliTab.bili.player.video}}

	// Recently-closed tab carrying a live player must also be released on shutdown.
	closedFP := &fakeHGVideoPlayer{playing: true}
	a.browser.closed = append(a.browser.closed, &browserTab{
		id:   9999,
		kind: browserTabMode,
		mode: modeBili,
		bili: &biliApp{
			player: &biliPlayer{
				video: bili.Video{BVID: "BV_CLOSED"},
				pl:    players{vp: closedFP},
			},
		},
	})

	// Put tabs into a group to verify groups are preserved too.
	grp := a.createBrowserTabGroup("追剧组", "#3b82f6", biliTab.id)

	// Active foreground Douyin tab with live player and a fresh search pushed right before shutdown.
	shortTab := a.openModeBrowserTab(modeDouyin, false)
	shortFP := &fakeHGVideoPlayer{playing: true, pos: 25 * time.Second, dur: 120 * time.Second}
	a.pages = []*page{{title: "搜索：fresh-query", grid: true, query: "fresh-query",
		list: []*slot{{v: dy.Video{ID: "dy-active", Desc: "Active TT"}, players: players{vp: shortFP}}}}}
	shortTab.short.pages = a.pages

	a.shutdownBeforeDestroy()

	// Every active, background, and closed media resource must be released.
	if !shortFP.closed {
		t.Fatal("expected active Douyin player closed on shutdown")
	}
	if !ddFP.closed {
		t.Fatal("expected background Douyin player closed on shutdown")
	}
	if !biliFP.closed || biliTab.bili.player.pl.vp != nil {
		t.Fatal("expected background Bilibili player closed on shutdown")
	}
	if !closedFP.closed {
		t.Fatal("expected recently-closed tab player closed on shutdown")
	}

	// Background progress checkpoints must have flushed to the cross-mode hub.
	if it, ok := a.hub.Get(hub.Bili, "BV1SHUTDOWN"); !ok || it.Progress != 42*time.Second {
		t.Fatalf("expected background Bili hub checkpoint 42s, got ok=%v it=%+v", ok, it)
	}
	// Tabs and groups must NOT be wiped so Session Restore persists open session.
	if len(a.browser.tabs) != 3 || len(a.browser.groups) != 1 || a.browser.groups[0].id != grp.id {
		t.Fatalf("shutdown clobbered browser session: tabs=%d groups=%d", len(a.browser.tabs), len(a.browser.groups))
	}
	if shortTab.short == nil {
		t.Fatal("browserPrepareShutdown did not capture active tab before flush")
	}

	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("read flushed settings.json: %v", err)
	}
	var disk settings
	if err := json.Unmarshal(raw, &disk); err != nil {
		t.Fatalf("unmarshal settings.json: %v", err)
	}
	if len(disk.BrowserSavedTabs) != 3 || len(disk.BrowserSavedGroups) != 1 {
		t.Fatalf("persisted session mismatch: tabs=%d groups=%d", len(disk.BrowserSavedTabs), len(disk.BrowserSavedGroups))
	}
	if disk.BrowserSavedTabs[2].Query != "fresh-query" {
		t.Fatalf("expected active tab fresh search query persisted, got %+v", disk.BrowserSavedTabs[2])
	}
	_ = ddTab
}

func TestBrowserTabsBackgroundTickAutoNextAndProgressSync(t *testing.T) {
	t.Parallel()
	a, _ := newTestBrowserApp()
	now := time.Date(2026, 6, 1, 14, 0, 0, 0, time.UTC)
	a.now = func() time.Time { return now }
	a.volume = 0.8
	a.biliAutoNext = true
	a.setBrowserMode(true)

	// 1. Background Bili multi-part tab.
	bPartTab := a.openModeBrowserTab(modeBili, false)
	bPartTab.bili.svc = nil
	bPartFP := &fakeHGVideoPlayer{playing: true, pos: 40 * time.Second, dur: 100 * time.Second}
	bPartTab.bili.player = &biliPlayer{
		video: bili.Video{BVID: "BV_PART", Title: "分P视频", CID: 101, Duration: 100 * time.Second},
		detail: bili.VideoDetail{
			Video: bili.Video{BVID: "BV_PART", Title: "分P视频"},
			Pages: []bili.Page{
				{CID: 101, Part: "P1", Duration: 100 * time.Second},
				{CID: 102, Part: "P2", Duration: 120 * time.Second},
			},
		},
		partIdx: 0,
		pl:      players{vp: bPartFP},
	}

	// 2. Background Bili playlist tab.
	bPlTab := a.openModeBrowserTab(modeBili, false)
	bPlTab.bili.svc = nil
	bPlFP := &fakeHGVideoPlayer{playing: true, pos: 59 * time.Second, dur: 60 * time.Second, err: io.EOF}
	plItems := []bili.Video{
		{BVID: "BV_PL_1", Title: "列表1", CID: 201},
		{BVID: "BV_PL_2", Title: "列表2", CID: 202},
	}
	pl := newBiliPlaylist(biliPlaylistWatchLater, 0, "稍后再看", plItems, 0, biliPlayOrderSeq, false, 1)
	bPlTab.bili.player = &biliPlayer{
		video:    plItems[0],
		playlist: pl,
		pl:       players{vp: bPlFP},
	}
	bPlTab.bili.stack = []*biliPage{{kind: biliPagePlayer, video: plItems[0]}}

	// 3. Background Bili tab for progress sync.
	syncTab := a.openModeBrowserTab(modeBili, false)
	syncFP := &fakeHGVideoPlayer{playing: true, pos: 17 * time.Second, dur: 200 * time.Second}
	syncTab.bili.player = &biliPlayer{video: bili.Video{BVID: "BV_SYNC"}, pl: players{vp: syncFP}}

	// Open a foreground Bili tab and keep a sentinel foreground a.bili pointer
	// to verify background ticks never switch active tab or mutate it.
	fgBiliTab := a.openModeBrowserTab(modeBili, false)
	fgBiliPtr := a.bili

	// Tick 1: mid-playback progress sync + playlist EOF advancement.
	now = now.Add(time.Second)
	a.browserTickBackgroundTabs(now)

	if bPartTab.bili.player.lastAt != 40*time.Second || bPartTab.bili.player.resume != 40*time.Second || bPartTab.bili.player.partIdx != 0 {
		t.Fatalf("mid-playback Bili sync failed: lastAt=%v resume=%v partIdx=%d", bPartTab.bili.player.lastAt, bPartTab.bili.player.resume, bPartTab.bili.player.partIdx)
	}
	if pl.pos != 1 || bPlTab.bili.player.video.BVID != "BV_PL_2" {
		t.Fatalf("background Bili playlist auto-next failed: pos=%d bvid=%q", pl.pos, bPlTab.bili.player.video.BVID)
	}
	if syncTab.bili.player.lastAt != 17*time.Second || syncTab.bili.player.resume != 17*time.Second {
		t.Fatalf("background Bili sync failed: lastAt=%v resume=%v", syncTab.bili.player.lastAt, syncTab.bili.player.resume)
	}
	// Trigger EOF on the background Bili multi-part tab.
	bPartFP.pos = 100 * time.Second
	bPartFP.err = io.EOF

	now = now.Add(time.Second)
	a.browserTickBackgroundTabs(now)

	if bPartTab.bili.player.partIdx != 1 || bPartTab.bili.player.finished || bPartTab.bili.player.paused || !bPartFP.closed {
		t.Fatalf("background Bili multi-part auto-next failed: partIdx=%d finished=%v paused=%v oldClosed=%v",
			bPartTab.bili.player.partIdx, bPartTab.bili.player.finished, bPartTab.bili.player.paused, bPartFP.closed)
	}
	// Verify active tab and foreground mode pointers were never mutated.
	if a.browser.activeID != fgBiliTab.id || a.bili != fgBiliPtr {
		t.Fatalf("background auto-next mutated foreground state: activeID=%d want=%d biliSame=%v",
			a.browser.activeID, fgBiliTab.id, a.bili == fgBiliPtr)
	}

	// Also verify when biliAutoNext is false, EOF pauses without advancing.
	a.biliAutoNext = false
	bNoAutoFP := &fakeHGVideoPlayer{playing: true, pos: 120 * time.Second, dur: 120 * time.Second, err: io.EOF}
	bPartTab.bili.player.detail.Pages = append(bPartTab.bili.player.detail.Pages, bili.Page{CID: 103, Part: "P3", Duration: 120 * time.Second})
	bPartTab.bili.player.pl.vp = bNoAutoFP
	now = now.Add(time.Second)
	a.browserTickBackgroundTabs(now)
	if bPartTab.bili.player.partIdx != 1 || !bPartTab.bili.player.finished || !bPartTab.bili.player.paused {
		t.Fatalf("expected Bili EOF with biliAutoNext=false to pause without advancing: partIdx=%d finished=%v paused=%v",
			bPartTab.bili.player.partIdx, bPartTab.bili.player.finished, bPartTab.bili.player.paused)
	}
}

func TestBrowserTabsPerTabVolumeScaleMixing(t *testing.T) {
	t.Parallel()
	a, _ := newTestBrowserApp()
	a.volume = 0.8
	a.muted = false
	a.setBrowserMode(true)

	bTab := a.openModeBrowserTab(modeBili, false)
	bFP := &fakeHGVideoPlayer{playing: true}
	bTab.bili.player = &biliPlayer{video: bili.Video{BVID: "BV_SCALE"}, pl: players{vp: bFP}}

	shortTab := a.openModeBrowserTab(modeDouyin, false)
	shortFP := &fakeHGVideoPlayer{playing: true}
	shortTab.short.pages = []*page{{list: []*slot{{v: dy.Video{ID: "dy-scale"}, players: players{vp: shortFP}}}}}

	dTab := a.openModeBrowserTab(modeDouyin, false)
	dFP := &fakeHGVideoPlayer{playing: true}
	a.pages = []*page{{list: []*slot{{v: dy.Video{ID: "dy-scale"}, players: players{vp: dFP}}}}}
	dTab.short.pages = a.pages

	almostEqual := func(got, want float64) bool { return math.Abs(got-want) < 1e-6 }

	// Baseline: every tab scales at 1.0 of a.volume (0.8).
	a.browserApplyAllBackgroundVolumes()
	if !almostEqual(bFP.volume, 0.8) || !almostEqual(dFP.volume, 0.8) || !almostEqual(shortFP.volume, 0.8) {
		t.Fatalf("baseline volumes mismatch: bili=%v dy=%v dy2=%v", bFP.volume, dFP.volume, shortFP.volume)
	}

	// Scale Bili to 50% -> only Bili changes; global a.volume and sibling tabs unaffected.
	a.setBrowserTabVolumeScale(bTab.id, 0.5)
	if a.volume != 0.8 {
		t.Fatalf("setBrowserTabVolumeScale mutated global volume: %v", a.volume)
	}
	if !almostEqual(bFP.volume, 0.4) || bFP.muted {
		t.Fatalf("bili scaled 50%% = (vol=%v muted=%v), want (0.4, false)", bFP.volume, bFP.muted)
	}
	if !almostEqual(dFP.volume, 0.8) || !almostEqual(shortFP.volume, 0.8) {
		t.Fatalf("sibling tab volumes changed: yt=%v dy2=%v", dFP.volume, shortFP.volume)
	}

	// Mute Bili, then set volume scale to 25% -> unmutes automatically and applies 0.8 * 0.25 = 0.2.
	a.toggleMuteBrowserTab(bTab.id)
	if !bTab.muted || !bFP.muted || bFP.volume != 0 {
		t.Fatalf("expected bTab muted: tab=%v fpMuted=%v vol=%v", bTab.muted, bFP.muted, bFP.volume)
	}
	a.setBrowserTabVolumeScale(bTab.id, 0.25)
	if bTab.muted || bFP.muted || !almostEqual(bFP.volume, 0.2) {
		t.Fatalf("expected setBrowserTabVolumeScale to unmute and set 0.2: tabMuted=%v fpMuted=%v vol=%v", bTab.muted, bFP.muted, bFP.volume)
	}

	// Scale Douyin to 75%, then change global a.volume to 1.0.
	a.setBrowserTabVolumeScale(shortTab.id, 0.75)
	a.volume = 1.0
	a.browserApplyAllBackgroundVolumes()
	if !almostEqual(bFP.volume, 0.25) || !almostEqual(shortFP.volume, 0.75) || !almostEqual(dFP.volume, 1.0) {
		t.Fatalf("post global-volume-change mix mismatch: bili=%v dy2=%v dy=%v", bFP.volume, shortFP.volume, dFP.volume)
	}

	// Clamping & reset to 100%.
	a.setBrowserTabVolumeScale(dTab.id, 0.02)
	if !almostEqual(browserTabVolumeScale(dTab), 0.1) || !almostEqual(dFP.volume, 0.1) {
		t.Fatalf("expected low clamp to 0.1, got scale=%v vol=%v", browserTabVolumeScale(dTab), dFP.volume)
	}
	a.setBrowserTabVolumeScale(dTab.id, 1.0)
	if dTab.volumeScale != 0 || !almostEqual(browserTabVolumeScale(dTab), 1.0) || !almostEqual(dFP.volume, 1.0) {
		t.Fatalf("expected 1.0 reset to clear stored scale: raw=%v eff=%v vol=%v", dTab.volumeScale, browserTabVolumeScale(dTab), dFP.volume)
	}
}
