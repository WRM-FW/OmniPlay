package app

import (
	"errors"
	"slices"
	"strings"
	"time"

	"douyin/internal/dy"
)

func init() {
	quickOpenModeFn = func(a *app, mode appMode) { a.quickOpenMode(mode) }
}

// browser_tabs_session.go owns multi-instance tab creation, active-tab mounting,
// non-disruptive simultaneous background playback, visual detachment on tab
// switches, explicit suspension (for sleep/close/teardown), duplicate/pin/mute,
// non-disruptive background execution, and closed-tab restoration.

func (a *app) nextBrowserTabID() uint64 {
	a.browser.nextID++
	return a.browser.nextID
}

func (a *app) browserTabByID(id uint64) *browserTab {
	if id == 0 {
		return nil
	}
	for _, t := range a.browser.tabs {
		if t != nil && t.id == id {
			return t
		}
	}
	return nil
}

// setBrowserMode toggles desktop Browser Tab Mode on or off without losing the
// active session.
func (a *app) setBrowserMode(on bool) {
	if a.host != nil {
		a.host.setBrowserMode(on)
		return
	}
	if a.browser.on == on {
		if on && len(a.browser.tabs) == 0 {
			a.browserBootstrapInitialTab()
		}
		return
	}
	if on {
		a.browser.on = true
		if a.browser.layout == "" {
			a.browser.layout = browserTabsTop
		}
		if len(a.browser.tabs) == 0 {
			a.browserBootstrapInitialTab()
		}
	} else {
		for _, w := range slices.Clone(a.windows) { // classic mode has the one
			w.closeWindow()
		}
		a.browserTeardownToClassic()
		a.browser.on = false
	}
	a.saveSettings()
	a.redraw()
}

func (a *app) toggleBrowserMode() {
	a.setBrowserMode(!a.browser.on)
}

func (a *app) browserTabOpenPosition() browserTabOpenPosition {
	return normalizeBrowserTabOpenPosition(string(a.browser.openPosition))
}

func (a *app) setBrowserTabOpenPosition(position browserTabOpenPosition) {
	a.browser.openPosition = normalizeBrowserTabOpenPosition(string(position))
	a.saveSettings()
	a.redraw()
}

func (a *app) setBrowserTabLayout(layout browserTabLayout) {
	a.browser.layout = normalizeBrowserTabLayout(string(layout))
	a.saveSettings()
	a.redraw()
}

func (a *app) browserBootstrapInitialTab() {
	id := a.nextBrowserTabID()
	mode := a.mode
	if !mode.valid() {
		mode = modeHome
	}
	tab := &browserTab{
		id:           id,
		kind:         browserTabMode,
		mode:         mode,
		lastActiveAt: a.clockNow(),
	}
	a.browserCaptureCurrentIntoTab(tab)
	a.browser.tabs = []*browserTab{tab}
	a.browser.activeID = id
	a.browser.mainVolume = a.volume
	a.keepTabVolume()
}

func (a *app) browserTabHasSession(t *browserTab) bool {
	if t == nil || t.kind != browserTabMode {
		return false
	}
	switch t.mode {
	case modeHome:
		return true // the aggregate home keeps its state on app, not per tab
	case modeBili:
		return t.bili != nil
	case modeYouTube:
		return t.yt != nil
	case modeDouyin, modeTikTok:
		return t.short != nil
	default:
		return false
	}
}

func (a *app) browserDetachTabSession(t *browserTab) {
	if t == nil {
		return
	}
	t.short = nil
	t.bili = nil
	t.yt = nil
}

func (a *app) browserCaptureCurrentIntoTab(t *browserTab) {
	if t == nil || t.kind == browserTabNew {
		return
	}
	t.mode = a.mode
	if !t.mode.valid() {
		t.mode = modeHome
	}
	switch a.mode {
	case modeBili:
		t.bili = a.bili
		if a.bili != nil {
			if a.browser.sharedBili == nil {
				a.browser.sharedBili = a.bili
			}
			a.browserSyncBiliAuthOut(a.bili)
		}
	case modeYouTube:
		t.yt = a.yt
		if a.yt != nil {
			if a.browser.sharedYT == nil {
				a.browser.sharedYT = a.yt
			}
			a.browserSyncYTAuthOut(a.yt)
		}
	case modeDouyin:
		stacks := a.stacks
		if stacks == nil {
			stacks = map[*page][]*page{}
		}
		tabPages := a.tabPages
		if tabPages == nil {
			tabPages = map[int]*page{}
		}
		t.short = &shortTabSession{
			mode:        modeDouyin,
			pages:       a.pages,
			stacks:      stacks,
			query:       a.query,
			paused:      a.paused,
			held:        a.held,
			sheet:       a.sheet,
			picks:       a.picks,
			feed:        a.feed,
			appFeed:     a.appFeed,
			nearby:      a.nearby,
			home:        a.home,
			orbitPicks:  a.orbitPicks,
			follow:      a.follow,
			friends:     a.friends,
			live:        a.live,
			drama:       a.drama,
			mine:        a.mine,
			mineTab:     a.mineTab,
			mineFrom:    a.mineFrom,
			tab:         a.tab,
			tabPages:    tabPages,
			liveChat:    a.liveChat,
			theater:     a.theater,
			theaterPrev: a.theaterPrev,
		}
	case modeTikTok:
		stacks := a.stacks
		if stacks == nil {
			stacks = map[*page][]*page{}
		}
		t.short = &shortTabSession{
			mode:        modeTikTok,
			pages:       a.pages,
			stacks:      stacks,
			query:       a.query,
			paused:      a.paused,
			held:        a.held,
			sheet:       a.sheet,
			feed:        a.ttFeed,
			follow:      a.ttFollow,
			live:        a.ttLive,
			mine:        a.mine,
			mineTab:     a.mineTab,
			mineFrom:    a.mineFrom,
			liveChat:    a.liveChat,
			theater:     a.theater,
			theaterPrev: a.theaterPrev,
		}
	}
}

func (a *app) browserCaptureStage(t *browserTab) {
	if t == nil || t.kind != browserTabMode || a.split.on {
		return
	}
	m := a.playerStage()
	if m.stage != modeStageNormal && a.canRestoreModeStage() {
		t.stage = m
	} else {
		t.stage = modeMemory{}
	}
}

func (a *app) browserSyncBiliAuthOut(b *biliApp) {
	s := a.browser.sharedBili
	if s == nil || b == nil || s == b {
		return
	}
	if b.acctGen > s.acctGen || (b.authChecked && !s.authChecked) {
		s.authChecked = b.authChecked
		s.acctGen = b.acctGen
		s.signedIn = b.signedIn
		s.account = b.account
	}
}

func (a *app) browserSyncBiliAuthIn(b *biliApp) {
	s := a.browser.sharedBili
	if s == nil || b == nil || s == b {
		return
	}
	if s.acctGen > b.acctGen || (s.authChecked && !b.authChecked) {
		b.authChecked = s.authChecked
		b.acctGen = s.acctGen
		b.signedIn = s.signedIn
		b.account = s.account
	}
}

func (a *app) browserSyncYTAuthOut(y *ytApp) {
	s := a.browser.sharedYT
	if s == nil || y == nil || s == y {
		return
	}
	if y.accountGen > s.accountGen || (y.authChecked && !s.authChecked) {
		s.authChecked = y.authChecked
		s.accountGen = y.accountGen
		s.signedIn = y.signedIn
		s.account = y.account
	}
}

func (a *app) browserSyncYTAuthIn(y *ytApp) {
	s := a.browser.sharedYT
	if s == nil || y == nil || s == y {
		return
	}
	if s.accountGen > y.accountGen || (s.authChecked && !y.authChecked) {
		y.authChecked = s.authChecked
		y.accountGen = s.accountGen
		y.signedIn = s.signedIn
		y.account = s.account
	}
}

// --- Shared canonical instance accessors (preserve active foreground pointers) ---

func (a *app) browserEnsureSharedBili() *biliApp {
	if a.host != nil {
		return a.host.browserEnsureSharedBili()
	}
	if a.browser.sharedBili != nil {
		return a.browser.sharedBili
	}
	if a.bili != nil {
		a.browser.sharedBili = a.bili
		return a.bili
	}
	prev := a.bili
	a.bili = nil
	s := a.ensureBili()
	a.browser.sharedBili = s
	a.bili = prev
	return s
}

func (a *app) browserEnsureSharedYT() *ytApp {
	if a.host != nil {
		return a.host.browserEnsureSharedYT()
	}
	if a.browser.sharedYT != nil {
		return a.browser.sharedYT
	}
	if a.yt != nil {
		a.browser.sharedYT = a.yt
		return a.yt
	}
	prev := a.yt
	a.yt = nil
	s := a.ensureYT()
	a.browser.sharedYT = s
	a.yt = prev
	return s
}

// --- Isolated per-tab instance constructors ---

func (a *app) browserNewBiliInstance() *biliApp {
	shared := a.browserEnsureSharedBili()
	b := newBiliApp(a.biliConfig())
	b.root = a.biliStartRoot()
	if shared != nil {
		b.svc = shared.svc
		b.img = shared.img
		b.sponsor = shared.sponsor
		b.prefsLoaded = shared.prefsLoaded
		b.recSrc = shared.recSrc
		b.filter = shared.filter
		b.authChecked = shared.authChecked
		b.acctGen = shared.acctGen
		b.signedIn = shared.signedIn
		b.account = shared.account
	}
	return b
}

func (a *app) browserNewYTInstance() *ytApp {
	shared := a.browserEnsureSharedYT()
	y := newYTApp(a.ytConfig())
	a.startInstance(y)
	if shared != nil {
		y.svc = shared.svc
		y.img = shared.img
		y.downloads = shared.downloads
		y.authChecked = shared.authChecked
		y.accountGen = shared.accountGen
		y.signedIn = shared.signedIn
		y.account = shared.account
	}
	return y
}

func (a *app) browserNewShortSession(m appMode) *shortTabSession {
	if m == modeTikTok {
		c := a.tt
		if c == nil {
			c = a.ensureTikTokClient()
		}
		var feed, follow, live *page
		if c != nil {
			feed = &page{title: "For You", next: c.Feed}
			follow = &page{title: "关注", next: c.FollowFeed(), grid: true, restart: c.FollowFeed}
			live = &page{title: "直播", next: c.LiveRooms(), grid: true, liveOnly: true, restart: c.LiveRooms, covers: liveCovers}
		} else {
			feed = &page{title: "For You"}
			follow = &page{title: "关注", grid: true}
			live = &page{title: "直播", grid: true, liveOnly: true, covers: liveCovers}
		}
		return &shortTabSession{
			mode:   modeTikTok,
			pages:  []*page{a.ttStartPage(feed, follow, live)},
			stacks: map[*page][]*page{},
			feed:   feed,
			follow: follow,
			live:   live,
		}
	}

	var feed, appFeed, nearby, picks, home, orbitPicks, follow, friends, live, drama *page
	if a.c != nil {
		feed = &page{title: "推荐", next: a.c.Feed}
		appFeed = appFeedPage(a.c)
		nearby = a.nearbyPage(a.c)
		picks = picksPage(a.c, "精选", 0)
		home = &page{title: "引力场", grid: true}
		orbitPicks = a.orbitPicksPage(a.c)
		follow = a.followPage(a.c.FollowFeed)
		friends = &page{title: "朋友", next: a.c.FriendFeed(), grid: true, restart: a.c.FriendFeed}
		live = &page{title: "直播", next: a.c.LiveRooms(), grid: true, liveOnly: true, restart: a.c.LiveRooms, covers: liveCovers}
		drama = picksPage(a.c, "短剧", 300214)
	} else {
		feed = &page{title: "推荐"}
		appFeed = &page{title: "App 推荐"}
		nearby = &page{title: "同城"}
		picks = &page{title: "精选", grid: true}
		home = &page{title: "引力场", grid: true}
		orbitPicks = &page{title: "精选", grid: true}
		follow = &page{title: "关注", grid: true}
		friends = &page{title: "朋友", grid: true}
		live = &page{title: "直播", grid: true, liveOnly: true, covers: liveCovers}
		drama = &page{title: "短剧", grid: true}
	}
	a.applyFeedGridPref(feed)
	a.applyFeedGridPref(appFeed)
	a.applyFeedGridPref(nearby)
	root := home
	switch a.launchPage {
	case "picks":
		root = picks
	case "feed":
		root = feed
	}
	return &shortTabSession{
		mode:       modeDouyin,
		pages:      []*page{root},
		stacks:     map[*page][]*page{},
		picks:      picks,
		feed:       feed,
		appFeed:    appFeed,
		nearby:     nearby,
		home:       home,
		orbitPicks: orbitPicks,
		follow:     follow,
		friends:    friends,
		live:       live,
		drama:      drama,
		tabPages:   map[int]*page{0: picks},
	}
}

func (a *app) browserEnsureTabSession(t *browserTab) {
	if t != nil && t.kind == browserTabMode && !t.mode.valid() {
		t.mode = modeHome
	}
	if t == nil || t.kind != browserTabMode || a.browserTabHasSession(t) {
		return
	}
	switch t.mode {
	case modeBili:
		t.bili = a.browserNewBiliInstance()
	case modeYouTube:
		t.yt = a.browserNewYTInstance()
	case modeDouyin, modeTikTok:
		t.short = a.browserNewShortSession(t.mode)
	}
}

// --- Shared image cache detection & Instant Suspend ---

func (a *app) splitUsesImg(im *images) bool {
	if !a.split.on || im == nil {
		return false
	}
	switch a.split.side {
	case modeBili:
		return a.bili != nil && a.bili.img == im
	case modeYouTube:
		return a.yt != nil && a.yt.img == im
	default:
		return false
	}
}

func (a *app) browserOtherTabSharesImg(excludeID uint64, im *images) bool {
	if im == nil {
		return false
	}
	var tabs []*browserTab
	for _, w := range a.allWindows() { // which share the caches
		if w.splitUsesImg(im) {
			return true
		}
		tabs = append(tabs, w.browser.tabs...)
	}
	own := a.browserTabByID(excludeID)
	for _, t := range tabs {
		if t == nil || t == own {
			continue
		}
		if (t.bili != nil && t.bili.img == im) || (t.yt != nil && t.yt.img == im) {
			return true
		}
	}
	return false
}

func (a *app) browserHasOtherShortTab(excludeID uint64) bool {
	if a.split.on && (a.split.side == modeDouyin || a.split.side == modeTikTok) {
		return true
	}
	own := a.browserTabByID(excludeID)
	for _, w := range a.allWindows() {
		for _, t := range w.browser.tabs {
			if t != nil && t != own && t.kind == browserTabMode && (t.mode == modeDouyin || t.mode == modeTikTok) {
				return true
			}
		}
	}
	return false
}

func (a *app) browserHasModeTabs() bool {
	for _, t := range a.browser.tabs {
		if t != nil && t.kind == browserTabMode {
			return true
		}
	}
	return false
}

func (a *app) browserReleaseBackgroundSlot(s *slot) {
	if s == nil {
		return
	}
	s.gone = s.loading
	if s.cancel != nil {
		s.cancel()
		s.cancel, s.loading = nil, false
		s.loadGen++
	}
	if (s.vp != nil || s.live != nil || s.ap != nil) && s.v.Live == nil {
		s.resume = s.at()
		if s.seeking && s.live != nil && s.live.Seeking() {
			s.resume = s.seekTarget
		}
	}
	s.players.close()
	s.players = players{}
	s.clock.stop(a.clockNow())
	s.rewindAlbum(a.clockNow())
	s.err = nil
	s.clearDanmaku()
	s.dmLoading, s.seeking = false, false
	s.seekAt, s.seekWait, s.seekLanded, s.seekLandedAt = time.Time{}, false, false, 0
	s.dmTo = max(0, s.resume-a.dmVideoFlight()) / (32 * time.Second) * (32 * time.Second)
	s.dmFrom = s.dmTo
	s.dmGen++
}

// browserDetachTabVisuals hides ONLY visual native layers, web views, and
// transient overlays when switching away from an active tab, while keeping all
// video/audio decoders alive and continuously playing in the background.
func (a *app) browserDetachTabVisuals(t *browserTab) {
	a.mainVideo.hide()
	a.mainVideo.player = nil
	a.web.layout = false
	a.ttWeb.layout = false
	if t == nil || t.kind != browserTabMode {
		return
	}
	switch t.mode {
	case modeDouyin, modeTikTok:
		if s := t.short; s != nil && len(s.pages) > 0 && s.pages[len(s.pages)-1] != nil {
			s.pages[len(s.pages)-1].paused = s.paused
		}
	case modeBili:
		if b := t.bili; b != nil {
			b.stopPreview()
			if a.bili == b {
				a.biliCloseLogin()
			}
			b.accountOpen = false
		}
	case modeYouTube:
		if y := t.yt; y != nil {
			if a.yt == y {
				a.ytCloseLogin()
				a.ytCloseVerify()
			}
			y.accountOpen = false
			y.downloadsOpen, y.downloadOptionsOpen = false, false
			y.downloadOptions = nil
		}
	}
}

// browserSuspendTabMedia performs Instant Suspend on tab t, releasing any open
// hardware decoders, streams, and audio players while preserving resume
// timestamps and navigation stacks. When backgroundOnly is true, foreground
// window surfaces, PiP, and shared image caches are left untouched.
func (a *app) browserSuspendTabMedia(t *browserTab, backgroundOnly bool) {
	if t == nil || t.kind != browserTabMode {
		return
	}
	switch t.mode {
	case modeDouyin, modeTikTok:
		s := t.short
		if s == nil {
			return
		}
		if len(s.pages) > 0 && s.pages[len(s.pages)-1] != nil {
			s.pages[len(s.pages)-1].paused = s.paused
		}
		if !backgroundOnly {
			a.setPip(false)
			a.preload.close()
			a.clipPreload.close()
			a.closeLiveRoom()
			s.liveChat = nil
		}
		releaseSlot := func(sl *slot) {
			if sl == nil {
				return
			}
			if backgroundOnly {
				a.browserReleaseBackgroundSlot(sl)
			} else {
				a.release(sl)
			}
		}
		if s.held != nil {
			releaseSlot(s.held)
			s.held = nil
		}
		seenPages := map[*page]bool{}
		releasePage := func(p *page) {
			if p == nil || seenPages[p] {
				return
			}
			seenPages[p] = true
			for _, sl := range p.list {
				releaseSlot(sl)
			}
		}
		for _, p := range s.pages {
			releasePage(p)
		}
		for root, stack := range s.stacks {
			releasePage(root)
			for _, p := range stack {
				releasePage(p)
			}
		}
		if !a.browserHasOtherShortTab(t.id) {
			a.img.clear()
			a.photos.clear()
		}
		if !backgroundOnly {
			a.mainVideo.hide()
			a.mainVideo.player = nil
		}
	case modeBili:
		b := t.bili
		if b == nil {
			return
		}
		b.stopPreview()
		if !backgroundOnly && a.bili == b {
			a.setPip(false)
			a.biliCloseLogin()
		}
		b.accountOpen = false
		if bp := b.player; bp != nil {
			if (bp.pl.vp != nil || bp.pl.live != nil || bp.pl.ap != nil) && !bp.finished {
				bp.resume = bp.currentPos()
				if !backgroundOnly && a.bili == b {
					a.biliReportProgress(bp, bp.resume, true)
				}
			}
			bp.releasePlayer()
		}
		if b.live != nil {
			b.live.closeAll()
		}
		if !a.biliHasWindows() && !a.browserOtherTabSharesImg(t.id, b.img) {
			b.img.clear()
		}
		if !backgroundOnly {
			a.dropPicture(modeBili)
		}
	case modeYouTube:
		y := t.yt
		if y == nil {
			return
		}
		y.prefetch.close()
		if !backgroundOnly && a.yt == y {
			a.ytCloseLogin()
			a.ytCloseVerify()
			a.ytCheckpoint()
		}
		y.accountOpen = false
		y.downloadsOpen, y.downloadOptionsOpen = false, false
		y.downloadOptions = nil
		if yp := y.player; yp != nil {
			if (yp.pl.vp != nil || yp.pl.live != nil || yp.pl.ap != nil) && !yp.finished {
				yp.resume = yp.at()
			}
			yp.releasePlayer()
		}
		if !a.browserOtherTabSharesImg(t.id, y.img) {
			y.img.clear()
		}
		if !backgroundOnly {
			a.dropPicture(modeYouTube)
		}
	}
}

// --- Short-video platform handler swapping & tab mounting ---

func (a *app) browserSwapShortPlatform(toTikTok bool) {
	if toTikTok {
		if a.dySnap == nil {
			a.dySnap = &platformSnapshot{}
		}
		a.dySnap.me = a.me
		a.dySnap.signedIn = a.signedIn
		a.dySnap.mine = a.mine
		a.dySnap.mineTab = a.mineTab

		if tt := a.tt; tt != nil {
			a.setLiked = tt.SetLiked
			a.setSaved = func(v dy.Video, on bool) error { return tt.SetSaved(v.ID, v.AuthorID, on) }
			a.setFollowed = tt.SetFollowed
			a.likeComment = tt.SetCommentLiked
			a.publishComment = tt.PublishComment
			a.uploadCommentImage = nil
			a.replies = tt.Replies
			a.fetchLiveRoom = tt.LiveRoom
			a.sendDanmaku = nil
		}
		if a.ttSnap != nil {
			a.me = a.ttSnap.me
			a.signedIn = a.ttSnap.signedIn
			a.mine = a.ttSnap.mine
			a.mineTab = a.ttSnap.mineTab
		} else {
			a.me = dy.User{}
			a.signedIn = false
			a.mine = nil
			a.mineTab = ""
		}
		return
	}

	if a.ttSnap == nil {
		a.ttSnap = &platformSnapshot{}
	}
	a.ttSnap.me = a.me
	a.ttSnap.signedIn = a.signedIn
	a.ttSnap.mine = a.mine
	a.ttSnap.mineTab = a.mineTab

	if a.c != nil {
		a.setLiked = a.c.SetLiked
		a.setSaved = douyinSave(a.c)
		a.setFollowed = a.c.SetFollowed
		a.likeComment = a.c.SetCommentLiked
		a.publishComment = a.c.PublishComment
		a.uploadCommentImage = a.c.UploadCommentImage
		a.replies = a.c.Replies
		a.fetchLiveRoom = nil
		a.sendDanmaku = func(id string, at time.Duration, text string) error {
			if a.me.UID == "" {
				return errors.New("账号还没载入")
			}
			return a.c.SendDanmaku(id, a.me.UID, at, text)
		}
	}
	if a.dySnap != nil {
		a.me = a.dySnap.me
		a.signedIn = a.dySnap.signedIn
		a.mine = a.dySnap.mine
		a.mineTab = a.dySnap.mineTab
	}
}

func (a *app) browserClearTransientUI() {
	a.brandMenuOpen = false
	a.closeAISubSession()
	a.notes, a.dms = nil, nil
	a.cancelSuggestions()
	a.ttWeb.layout = false
	a.shareOpen, a.moreOpen, a.qualityOpen, a.speedOpen, a.volumeOpen, a.dmSettingsOpen = false, false, false, false, false, false
	a.orbit.hotOpen = false
	a.group.open, a.cmShare = false, nil
	a.picViewer.open = false
	if a.liveChat != nil {
		a.liveChat.gifts.open = false
	}
	a.clearDanmakuCanvases()
}

func (a *app) browserInstallTabPointers(t *browserTab) {
	if t == nil || t.kind != browserTabMode {
		return
	}
	if (a.mode == modeTikTok) != (t.mode == modeTikTok) {
		a.browserSwapShortPlatform(t.mode == modeTikTok)
	}
	if !t.mode.valid() {
		t.mode = modeHome
	}
	a.mode = t.mode
	switch t.mode {
	case modeBili:
		a.bili = t.bili
		a.browserSyncBiliAuthIn(t.bili)
	case modeYouTube:
		a.yt = t.yt
		a.browserSyncYTAuthIn(t.yt)
	case modeDouyin:
		if s := t.short; s != nil {
			a.pages = s.pages
			a.stacks = s.stacks
			if a.stacks == nil {
				a.stacks = map[*page][]*page{}
			}
			a.query = s.query
			a.paused = s.paused
			a.held = s.held
			a.sheet = s.sheet
			a.picks = s.picks
			a.feed = s.feed
			a.appFeed = s.appFeed
			a.nearby = s.nearby
			a.home = s.home
			a.orbitPicks = s.orbitPicks
			a.follow = s.follow
			a.friends = s.friends
			a.live = s.live
			a.drama = s.drama
			if s.mine != nil {
				a.mine = s.mine
			}
			a.mineTab = s.mineTab
			a.mineFrom = s.mineFrom
			a.tab = s.tab
			a.tabPages = s.tabPages
			if a.tabPages == nil {
				a.tabPages = map[int]*page{}
			}
			a.liveChat = s.liveChat
			a.theater = s.theater
			a.theaterPrev = s.theaterPrev
		}
	case modeTikTok:
		if s := t.short; s != nil {
			a.pages = s.pages
			a.stacks = s.stacks
			if a.stacks == nil {
				a.stacks = map[*page][]*page{}
			}
			a.query = s.query
			a.paused = s.paused
			a.held = s.held
			a.sheet = s.sheet
			a.ttFeed = s.feed
			a.ttFollow = s.follow
			a.ttLive = s.live
			if s.mine != nil {
				a.mine = s.mine
			}
			a.mineTab = s.mineTab
			a.mineFrom = s.mineFrom
			a.liveChat = s.liveChat
			a.theater = s.theater
			a.theaterPrev = s.theaterPrev
		}
	}
}

func (a *app) browserModeSupportsPip(m appMode) bool {
	switch m {
	case modeDouyin, modeTikTok, modeBili:
		return true
	default:
		return false
	}
}

func (a *app) browserMountLiveTab(t *browserTab) {
	if t == nil || t.kind != browserTabMode {
		return
	}
	prevMode := a.mode
	a.browserEnsureTabSession(t)
	a.browserInstallTabPointers(t)
	a.syncThemeSource()
	a.recordGroupMode(prevMode)
	a.split.prev = prevMode
	a.recordGroupMode(t.mode)
	if prevMode == modeYouTube && t.mode != modeYouTube && !(a.split.on && a.split.side == modeYouTube) {
		a.ytWeb.touch()
	}
	if a.modeMemory == nil {
		a.modeMemory = make(map[appMode]modeMemory)
	}
	a.modeMemory[t.mode] = t.stage
	var m modeMemory
	if !a.split.on && a.canRestoreModeStage() {
		m = t.stage
	}
	a.applyModeStage(m)
	a.applyRate()
	a.browserApplyTabVolume(t)
}

func (a *app) browserMountTab(t *browserTab, returning bool) {
	if t == nil || t.kind != browserTabMode {
		return
	}
	prevMode := a.mode
	a.browserEnsureTabSession(t)
	a.browserInstallTabPointers(t)
	a.syncThemeSource()
	a.recordGroupMode(prevMode)
	a.split.prev = prevMode
	a.recordGroupMode(t.mode)
	if prevMode == modeYouTube && t.mode != modeYouTube && !(a.split.on && a.split.side == modeYouTube) {
		a.ytWeb.touch()
	}
	if a.modeMemory == nil {
		a.modeMemory = make(map[appMode]modeMemory)
	}
	a.modeMemory[t.mode] = t.stage
	a.resumeMainMode(t.mode, returning)
	if a.isShortVideo() && len(a.pages) > 0 {
		a.paused = a.cur().paused
		if len(a.pages) == 1 {
			a.refreshStale(a.cur())
		}
		a.fill()
	}
	a.applyRate()
	a.browserApplyTabVolume(t)
}

// --- Teardown to Classic Mode ---

func (a *app) browserTeardownToClassic() {
	if a.browser.autoPipTabID != 0 {
		a.setPip(false)
		a.browser.autoPipTabID = 0
	}
	cur := a.browserActiveTab()
	if cur != nil && cur.kind == browserTabNew {
		for _, t := range a.browser.tabs {
			if t != nil && t.kind == browserTabMode {
				a.activateBrowserTab(t.id)
				cur = t
				break
			}
		}
	}
	for _, t := range a.browser.tabs {
		if t != nil && t != cur {
			a.browserSuspendTabMedia(t, true)
		}
	}
	for _, t := range a.browser.closed {
		if t != nil {
			a.browserSuspendTabMedia(t, true)
		}
	}
	a.browser.tabs = nil
	a.browser.closed = nil
	a.browser.groups = nil
	a.browser.activeID = 0
	a.browser.quick = browserQuickPanel{}
	a.browser.sharedBili = nil
	a.browser.sharedYT = nil
	a.setVolume(a.volume, a.muted)
}

// --- Tab Lifecycle Operations ---

func (a *app) openNewBrowserTab() *browserTab {
	if !a.browser.on {
		a.setBrowserMode(true)
	}
	tab := &browserTab{
		id:        a.nextBrowserTabID(),
		kind:      browserTabNew,
		mode:      a.mode,
		focusOmni: true,
	}
	a.insertBrowserTabAfterActive(tab)
	a.activateBrowserTab(tab.id)
	return tab
}

func (a *app) insertBrowserTabAfterActive(tab *browserTab) {
	if tab == nil {
		return
	}
	idx := a.browserActiveIndex()
	pos := len(a.browser.tabs)
	if a.browserTabOpenPosition() == browserTabsAfterActive && idx >= 0 && idx < len(a.browser.tabs) {
		pos = idx + 1
	}
	if tab.pinned {
		pinEnd := 0
		for pinEnd < len(a.browser.tabs) && a.browser.tabs[pinEnd] != nil && a.browser.tabs[pinEnd].pinned {
			pinEnd++
		}
		if pos > pinEnd {
			pos = pinEnd
		}
	} else {
		for pos < len(a.browser.tabs) && a.browser.tabs[pos] != nil && a.browser.tabs[pos].pinned {
			pos++
		}
	}
	a.browser.tabs = append(a.browser.tabs, nil)
	copy(a.browser.tabs[pos+1:], a.browser.tabs[pos:])
	a.browser.tabs[pos] = tab
}

func (a *app) openModeBrowserTab(m appMode, background bool) *browserTab {
	if !m.valid() {
		m = modeHome // a removed mode's tab falls back to the aggregate home
	}
	if !a.browser.on {
		a.setBrowserMode(true)
	}
	tab := &browserTab{
		id:   a.nextBrowserTabID(),
		kind: browserTabMode,
		mode: m,
	}
	a.browserEnsureTabSession(tab)
	a.insertBrowserTabAfterActive(tab)
	if !background {
		a.activateBrowserTab(tab.id)
	} else {
		a.redraw()
	}
	return tab
}

func (a *app) activateBrowserTab(id uint64) {
	if !a.browser.on || a.browser.activeID == id {
		return
	}
	next := a.browserTabByID(id)
	if next == nil {
		return
	}
	if next.kind == browserTabMode && next.mode == modeTikTok && a.tt == nil {
		if a.ensureTikTokClient() == nil {
			return
		}
	}

	now := a.clockNow()
	cur := a.browserTabByID(a.browser.activeID)
	if cur != nil {
		cur.lastActiveAt = now
		if cur.kind == browserTabMode {
			a.browserCaptureStage(cur)
			if a.notes != nil || a.dms != nil { // which stay behind, the comments under them kept
				a.closeInbox()
			}
			a.browserCaptureCurrentIntoTab(cur)
			if a.browser.autoPip && a.browserModeSupportsPip(cur.mode) && a.browserTabPlaying(cur) {
				a.setPip(true)
				a.browser.autoPipTabID = cur.id
			}
			a.browserDetachTabVisuals(cur)
		}
	}

	if a.browser.autoPipTabID != 0 && next.id == a.browser.autoPipTabID {
		a.setPip(false)
		a.browser.autoPipTabID = 0
	}

	a.browserClearTransientUI()
	a.browser.activeID = next.id
	a.takeTabVolume(next)
	a.browserFollowBackground()

	if next.kind == browserTabNew {
		next.lastActiveAt = now
		a.applyModeStage(modeMemory{})
		if !a.browserHasModeTabs() {
			a.sheet = nil
			a.releaseIdleWebViews()
		}
		a.scheduleHeapTrim()
		a.syncNowPlaying()
		a.redraw()
		return
	}

	wasLive := a.browserTabHasSession(next) && !next.sleeping && !next.lastActiveAt.IsZero()
	if next.sleeping {
		next.sleeping = false
	}
	next.lastActiveAt = now

	a.browser.switching = true
	if wasLive {
		a.browserMountLiveTab(next)
	} else {
		a.browserMountTab(next, true)
	}
	a.browser.switching = false

	a.browserApplyTabVolume(next)

	if a.win != nil {
		a.win.SetTitle(a.osWindowTitle(tl(a.windowTitle())))
	}
	a.syncSplitWindowTitle()
	a.saveSettings()
	a.scheduleHeapTrim()
	a.syncNowPlaying()
	a.redraw()
}

func (a *app) closeBrowserTab(id uint64) {
	idx := -1
	for i, t := range a.browser.tabs {
		if t != nil && t.id == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return
	}
	closing := a.browser.tabs[idx]
	if closing.pinned {
		return
	}
	if closing.id == a.browser.autoPipTabID {
		a.setPip(false)
		a.browser.autoPipTabID = 0
	}
	wasActive := closing.id == a.browser.activeID
	if wasActive {
		if closing.kind == browserTabMode {
			a.browserCaptureStage(closing)
			a.browserCaptureCurrentIntoTab(closing)
			a.browserSuspendTabMedia(closing, false)
		}
	} else if closing.kind == browserTabMode {
		a.browserSuspendTabMedia(closing, true)
	}
	closingGroupID := closing.groupID
	if closing.kind == browserTabMode {
		closing.sleeping = false
		closing.lastActiveAt = time.Time{}
		a.browser.closed = append(a.browser.closed, closing)
		if len(a.browser.closed) > browserMaxClosedTabs {
			a.browser.closed = a.browser.closed[len(a.browser.closed)-browserMaxClosedTabs:]
		}
	}
	a.browser.tabs = append(a.browser.tabs[:idx], a.browser.tabs[idx+1:]...)
	if closingGroupID != 0 {
		a.browserPruneEmptyGroup(closingGroupID)
	}
	if len(a.browser.tabs) == 0 {
		if a.host != nil {
			a.closeWindow()
			return
		}
		if w := a.frontWindow(); w != nil {
			a.closeFirstWindow(w)
			return
		}
		nt := &browserTab{
			id:           a.nextBrowserTabID(),
			kind:         browserTabNew,
			mode:         a.mode,
			focusOmni:    true,
			lastActiveAt: a.clockNow(),
		}
		a.browser.tabs = []*browserTab{nt}
		a.browser.activeID = nt.id
		a.takeTabVolume(nt)
		a.sheet = nil
		a.applyModeStage(modeMemory{})
		a.releaseIdleWebViews()
		a.scheduleHeapTrim()
		a.syncNowPlaying()
		a.redraw()
		return
	}
	if wasActive {
		nextIdx := min(idx, len(a.browser.tabs)-1)
		a.browser.activeID = 0
		a.activateBrowserTab(a.browser.tabs[nextIdx].id)
	} else {
		if !a.browserHasModeTabs() {
			a.sheet = nil
			a.releaseIdleWebViews()
		}
		a.scheduleHeapTrim()
		a.redraw()
	}
}

func (a *app) reopenClosedBrowserTab() *browserTab {
	n := len(a.browser.closed)
	if n == 0 && a.host != nil { // closed with a window
		if n = len(a.host.browser.closed); n > 0 {
			tab := a.host.browser.closed[n-1]
			a.host.browser.closed = a.host.browser.closed[:n-1]
			query, target, _ := browserTakeRestoredContext(tab)
			tab.id = a.nextBrowserTabID()
			browserSetRestoredContext(a, tab, query, target)
			a.browser.closed = append(a.browser.closed, tab)
			n = 1
		}
	}
	if n == 0 {
		return nil
	}
	tab := a.browser.closed[n-1]
	a.browser.closed = a.browser.closed[:n-1]
	tab.pinned = false
	a.insertBrowserTabAfterActive(tab)
	a.activateBrowserTab(tab.id)
	return tab
}

func (a *app) cycleBrowserTab(delta int) {
	n := len(a.browser.tabs)
	if n <= 1 {
		return
	}
	idx := a.browserActiveIndex()
	if idx < 0 {
		idx = 0
	}
	next := ((idx+delta)%n + n) % n
	a.activateBrowserTab(a.browser.tabs[next].id)
}

func (a *app) jumpBrowserTabIndex(i int) {
	n := len(a.browser.tabs)
	if n == 0 || i < 0 {
		return
	}
	if i == 8 { // ⌘9 / Ctrl+9 selects the rightmost tab, matching browsers
		a.activateBrowserTab(a.browser.tabs[n-1].id)
		return
	}
	if i < n {
		a.activateBrowserTab(a.browser.tabs[i].id)
	}
}

// --- Dynamic Titles & Playback Status ---

func browserTabSnippet(s string, maxRunes int) string {
	s = strings.Join(strings.Fields(strings.TrimSpace(s)), " ")
	if s == "" || maxRunes <= 0 {
		return s
	}
	rs := []rune(s)
	if len(rs) <= maxRunes {
		return s
	}
	return string(rs[:maxRunes]) + "…"
}

func browserFirstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

func (a *app) browserTabTitle(t *browserTab) string {
	if t == nil || t.kind == browserTabNew {
		return tl("新标签页")
	}
	active := a.browser.activeID == t.id
	searchPrefix := tl("搜索") + ": "

	switch t.mode {
	case modeBili:
		b := t.bili
		if active && a.bili != nil {
			b = a.bili
		}
		if b != nil {
			if top := b.top(); top != nil {
				switch top.kind {
				case biliPagePlayer:
					var bpTitle string
					if b.player != nil {
						var pgcTitle string
						if b.player.pgc != nil {
							pgcTitle = b.player.pgc.Title
						}
						bpTitle = browserFirstNonEmpty(b.player.detail.Title, b.player.video.Title, pgcTitle)
					}
					if title := browserTabSnippet(browserFirstNonEmpty(bpTitle, top.video.Title, top.title), 28); title != "" {
						return title
					}
				case biliPageLive:
					var liveTitle string
					if b.live != nil {
						liveTitle = browserFirstNonEmpty(b.live.room.Title, b.live.room.UName)
					}
					if title := browserTabSnippet(browserFirstNonEmpty(liveTitle, top.live.Title, top.title), 28); title != "" {
						return title
					}
				case biliPageSpace:
					var spaceName string
					if top.space != nil {
						spaceName = browserFirstNonEmpty(top.space.profile.Name, top.space.fallbackName)
					}
					if title := browserTabSnippet(browserFirstNonEmpty(spaceName, top.title), 28); title != "" {
						return title
					}
				case biliPageSearch:
					if q := strings.TrimSpace(top.query); q != "" {
						return searchPrefix + browserTabSnippet(q, 24)
					}
				default:
					if title := browserTabSnippet(top.title, 28); title != "" {
						return title
					}
				}
			} else if b.player != nil {
				if title := browserTabSnippet(browserFirstNonEmpty(b.player.detail.Title, b.player.video.Title), 28); title != "" {
					return title
				}
			} else if b.root != biliRootHome {
				return tl(b.root.title()) + " · " + tl(a.modeAboutOf(modeBili).short)
			}
		}

	case modeYouTube:
		y := t.yt
		if active && a.yt != nil {
			y = a.yt
		}
		if y != nil {
			if top := y.top(); top != nil {
				switch top.kind {
				case ytPagePlayer:
					var ypTitle string
					if y.player != nil {
						ypTitle = browserFirstNonEmpty(y.player.detail.Title, y.player.video.Title)
					}
					if title := browserTabSnippet(browserFirstNonEmpty(ypTitle, top.video.Title, top.title), 28); title != "" {
						return title
					}
				case ytPageChannel:
					var chName string
					if top.channel != nil {
						chName = top.channel.info.Name
					}
					if title := browserTabSnippet(browserFirstNonEmpty(chName, top.title), 28); title != "" {
						return title
					}
				case ytPageSearch:
					if q := strings.TrimSpace(top.query); q != "" {
						return searchPrefix + browserTabSnippet(q, 24)
					}
				}
			} else if y.player != nil {
				if title := browserTabSnippet(browserFirstNonEmpty(y.player.detail.Title, y.player.video.Title), 28); title != "" {
					return title
				}
			} else if y.root != ytRootHome {
				return tl(y.root.title()) + " · " + tl(a.modeAboutOf(modeYouTube).short)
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
			cur := pages[len(pages)-1]
			if cur != nil {
				if q := strings.TrimSpace(cur.query); q != "" {
					return searchPrefix + browserTabSnippet(q, 24)
				}
				if cur.user != nil && strings.TrimSpace(cur.user.Name) != "" {
					return browserTabSnippet(cur.user.Name, 24)
				}
				if (!cur.grid || cur.playing) && cur.idx >= 0 && cur.idx < len(cur.list) && cur.list[cur.idx] != nil {
					v := cur.list[cur.idx].v
					if desc := browserTabSnippet(v.Desc, 24); desc != "" {
						return desc
					}
					if author := browserTabSnippet(v.Author, 24); author != "" {
						return author
					}
				}
				if len(pages) > 1 && strings.TrimSpace(cur.title) != "" {
					return browserTabSnippet(cur.title, 24)
				}
				if strings.TrimSpace(cur.title) != "" {
					return tl(cur.title) + " · " + tl(a.modeAboutOf(t.mode).short)
				}
			}
		}

	}

	if t.customTitle != "" {
		return t.customTitle
	}
	return tl(a.modeTitle(t.mode))
}

func (a *app) browserTabPlaying(t *browserTab) bool {
	if t == nil || t.kind == browserTabNew || t.sleeping {
		return false
	}
	active := a.browser.activeID == t.id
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
		if len(pages) == 0 || paused {
			return false
		}
		p := pages[len(pages)-1]
		if p == nil || (p.grid && !p.playing) || p.idx < 0 || p.idx >= len(p.list) {
			return false
		}
		s := p.list[p.idx]
		return s != nil && (s.vp != nil || s.live != nil || s.ap != nil || s.music != nil)
	case modeBili:
		b := t.bili
		if active && a.bili != nil {
			b = a.bili
		}
		if b == nil {
			return false
		}
		if lp := b.live; lp != nil && !lp.paused && (lp.pl.vp != nil || lp.pl.live != nil || lp.pl.ap != nil) {
			return true
		}
		if bp := b.player; bp != nil {
			return !bp.paused && !bp.finished && (bp.pl.vp != nil || bp.pl.live != nil || bp.pl.ap != nil)
		}
		return false
	case modeYouTube:
		y := t.yt
		if active && a.yt != nil {
			y = a.yt
		}
		if y == nil || y.player == nil {
			return false
		}
		yp := y.player
		return !yp.paused && !yp.finished && (yp.pl.vp != nil || yp.pl.live != nil || yp.pl.ap != nil)
	default:
		return false
	}
}

// --- Duplicate, Pin, Mute, Reorder & Bulk Close ---

func (a *app) duplicateBrowserTab(id uint64) *browserTab {
	src := a.browserTabByID(id)
	if src == nil {
		return nil
	}
	if src.kind == browserTabNew {
		dup := &browserTab{
			id:        a.nextBrowserTabID(),
			kind:      browserTabNew,
			mode:      src.mode,
			omnibox:   src.omnibox,
			focusOmni: true,
		}
		a.insertBrowserTabAfterActive(dup)
		a.activateBrowserTab(dup.id)
		return dup
	}
	if src.id == a.browser.activeID {
		a.browserCaptureCurrentIntoTab(src)
	}
	dup := a.openModeBrowserTab(src.mode, false)
	if dup == nil {
		return nil
	}
	dup.customTitle = src.customTitle
	a.browserCloneTabContext(src, dup)
	a.browserCaptureCurrentIntoTab(dup)
	a.redraw()
	return dup
}

func (a *app) browserCloneTabContext(src, dst *browserTab) {
	if src == nil || dst == nil || src.mode != dst.mode {
		return
	}
	switch src.mode {
	case modeBili:
		sb, db := src.bili, a.bili
		if sb == nil || db == nil {
			return
		}
		db.root = sb.root
		db.partitionID = sb.partitionID
		db.rankRID = sb.rankRID
		db.pgcType = sb.pgcType
		if top := sb.top(); top != nil {
			switch top.kind {
			case biliPageSearch:
				if q := strings.TrimSpace(top.query); q != "" {
					if db.svc != nil {
						a.biliSearch(q)
					} else {
						db.stack = append(db.stack, &biliPage{
							kind:         biliPageSearch,
							title:        top.title,
							query:        q,
							searchTab:    top.searchTab,
							searchFilter: top.searchFilter,
							results:      newBiliVideoList(),
							pgcResults:   newBiliPGCList(),
							liveResults:  newBiliLiveList(),
							userResults:  newBiliUserList(),
						})
					}
				}
			case biliPagePlayer:
				if sb.player != nil {
					if db.svc != nil {
						a.biliOpenVideo(sb.player.video)
					} else {
						bp := &biliPlayer{
							video:  sb.player.video,
							detail: sb.player.detail,
							resume: sb.player.currentPos(),
						}
						db.player = bp
						db.stack = append(db.stack, &biliPage{
							kind:  biliPagePlayer,
							title: top.title,
							video: sb.player.video,
						})
					}
				}
			case biliPageSpace:
				if top.space != nil && top.space.mid > 0 {
					if db.svc != nil {
						a.biliOpenSpace(top.space.mid, browserFirstNonEmpty(top.space.profile.Name, top.space.fallbackName), top.space.profile.Avatar)
					} else {
						db.stack = append(db.stack, &biliPage{
							kind:  biliPageSpace,
							title: top.title,
							space: &biliSpaceState{
								mid:          top.space.mid,
								fallbackName: top.space.fallbackName,
								profile:      top.space.profile,
							},
						})
					}
				}
			case biliPageLive:
				if sb.live != nil && sb.live.room.RoomID > 0 && db.svc != nil {
					a.biliOpenLive(sb.live.room)
				}
			}
		}

	case modeYouTube:
		sy, dyApp := src.yt, a.yt
		if sy == nil || dyApp == nil {
			return
		}
		dyApp.root = sy.root
		dyApp.exploreIdx = sy.exploreIdx
		dyApp.mineTab = sy.mineTab
		if top := sy.top(); top != nil {
			switch top.kind {
			case ytPageSearch:
				if q := strings.TrimSpace(top.query); q != "" {
					if dyApp.svc != nil {
						a.ytSearch(q)
					} else {
						dyApp.stack = append(dyApp.stack, &ytPage{
							kind:    ytPageSearch,
							title:   top.title,
							query:   q,
							filter:  top.filter,
							results: newYTVideoList(),
						})
					}
				}
			case ytPagePlayer:
				if sy.player != nil {
					if dyApp.svc != nil {
						a.ytOpenVideo(sy.player.video)
					} else {
						dyApp.player = &ytPlayer{
							video:  sy.player.video,
							detail: sy.player.detail,
							resume: sy.player.at(),
						}
						dyApp.stack = append(dyApp.stack, &ytPage{
							kind:  ytPagePlayer,
							title: top.title,
							video: sy.player.video,
						})
					}
				}
			case ytPageChannel:
				if top.channel != nil && top.channel.info.ID != "" && dyApp.svc != nil {
					a.ytOpenChannel(top.channel.info.ID, top.channel.info.Name, top.channel.info.Avatar)
				}
			}
		}

	case modeDouyin, modeTikTok:
		ss, ds := src.short, dst.short
		if ss == nil || ds == nil {
			return
		}
		a.query = ss.query
		ds.query = ss.query
		if len(ss.pages) == 0 {
			return
		}
		srcRoot := ss.pages[0]
		dstRoot := a.browserMatchShortRoot(ss, ds, srcRoot)
		if dstRoot != nil {
			a.pages = []*page{dstRoot}
		}
		srcCur := ss.pages[len(ss.pages)-1]
		if srcCur != nil && srcCur != srcRoot {
			if q := strings.TrimSpace(srcCur.query); q != "" {
				if src.mode == modeDouyin && a.c != nil {
					a.pages = append(a.pages, a.searchPage(q))
				} else {
					a.pages = append(a.pages, &page{title: srcCur.title, grid: true, query: q})
				}
			} else {
				cp := &page{
					title:    srcCur.title,
					grid:     srcCur.grid,
					authorID: srcCur.authorID,
					replays:  srcCur.replays,
				}
				if srcCur.user != nil {
					u := *srcCur.user
					cp.user = &u
				}
				a.pages = append(a.pages, cp)
			}
		}

	}
}

func (a *app) browserMatchShortRoot(src, dst *shortTabSession, r *page) *page {
	if src == nil || dst == nil || r == nil {
		return nil
	}
	switch r {
	case src.picks:
		return dst.picks
	case src.feed:
		return dst.feed
	case src.appFeed:
		return dst.appFeed
	case src.nearby:
		return dst.nearby
	case src.home:
		return dst.home
	case src.follow:
		return dst.follow
	case src.friends:
		return dst.friends
	case src.live:
		return dst.live
	case src.drama:
		return dst.drama
	}
	return nil
}

func (a *app) togglePinBrowserTab(id uint64) {
	idx := -1
	for i, t := range a.browser.tabs {
		if t != nil && t.id == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return
	}
	t := a.browser.tabs[idx]
	t.pinned = !t.pinned
	if t.pinned && t.groupID != 0 {
		oldGroupID := t.groupID
		t.groupID = 0
		a.browserPruneEmptyGroup(oldGroupID)
	}
	a.browser.tabs = append(a.browser.tabs[:idx], a.browser.tabs[idx+1:]...)
	insertAt := 0
	for insertAt < len(a.browser.tabs) && a.browser.tabs[insertAt] != nil && a.browser.tabs[insertAt].pinned {
		insertAt++
	}
	a.browser.tabs = append(a.browser.tabs, nil)
	copy(a.browser.tabs[insertAt+1:], a.browser.tabs[insertAt:])
	a.browser.tabs[insertAt] = t
	a.redraw()
}

func (a *app) toggleMuteBrowserTab(id uint64) {
	t := a.browserTabByID(id)
	if t == nil {
		return
	}
	t.muted = !t.muted
	a.browserApplyTabVolume(t)
	a.redraw()
}

func (a *app) closeOtherBrowserTabs(keepID uint64) {
	var ids []uint64
	for _, t := range a.browser.tabs {
		if t != nil && t.id != keepID && !t.pinned {
			ids = append(ids, t.id)
		}
	}
	for _, id := range ids {
		a.closeBrowserTab(id)
	}
}

func (a *app) closeBrowserTabsToRight(id uint64) {
	seen := false
	var ids []uint64
	for _, t := range a.browser.tabs {
		if t == nil {
			continue
		}
		if t.id == id {
			seen = true
			continue
		}
		if seen && !t.pinned {
			ids = append(ids, t.id)
		}
	}
	for _, rid := range ids {
		a.closeBrowserTab(rid)
	}
}

func (a *app) moveBrowserTab(fromIdx, toIdx int) {
	n := len(a.browser.tabs)
	if fromIdx < 0 || fromIdx >= n || toIdx < 0 || toIdx >= n || fromIdx == toIdx {
		return
	}
	if a.browser.tabs[fromIdx] == nil || a.browser.tabs[toIdx] == nil {
		return
	}
	if a.browser.tabs[fromIdx].pinned != a.browser.tabs[toIdx].pinned {
		return
	}
	t := a.browser.tabs[fromIdx]
	a.browser.tabs = append(a.browser.tabs[:fromIdx], a.browser.tabs[fromIdx+1:]...)
	a.browser.tabs = append(a.browser.tabs, nil)
	copy(a.browser.tabs[toIdx+1:], a.browser.tabs[toIdx:])
	a.browser.tabs[toIdx] = t
	a.redraw()
}

// --- Non-Disruptive Background Execution ---

// postTab posts fn, a player's callback, with its session s (a *ytApp or
// another mode's) in place though another tab of the mode shows by then: a
// video still loading as its tab goes to the background plays there (#1572).
// Of a tab closed or asleep, the callback finds its session gone.
func (a *app) postTab(s any, fn func()) {
	a.post(func() {
		t := a.browserBackgroundTabOf(s)
		if t == nil {
			fn()
			return
		}
		played := a.browserTabPlaying(t)
		a.browserWithTab(t, fn)
		if !played && a.browserTabPlaying(t) {
			a.browserApplyTabVolume(t) // silent while in the tray (trayHushed)
			a.browserFollowBackground()
		}
	})
}

func (a *app) browserBackgroundTabOf(s any) *browserTab {
	if !a.browser.on {
		return nil
	}
	for _, t := range a.browser.tabs {
		if t == nil || t.id == a.browser.activeID || t.kind != browserTabMode || t.sleeping {
			continue
		}
		switch s {
		case t.bili, t.yt:
			return t
		}
	}
	return nil
}

// browserWithTab runs fn, which moves background tab t's video on, with t's
// session in place and the shown tab's picture out of its reach. Unlike
// browserRunInTab, what fn opens plays on.
func (a *app) browserWithTab(t *browserTab, fn func()) {
	defer swapIn(&a.mainVideo, nativeSurface{})()
	defer swapIn(&a.slide, a.slide)()
	if a.tabsOwnVolume() {
		defer swapIn(&a.volume, a.ownTabVolume(t))()
		defer swapIn(&a.muted, t.muted)()
	}
	switch t.mode {
	case modeBili:
		defer swapIn(&a.bili, t.bili)()
	case modeYouTube:
		defer swapIn(&a.yt, t.yt)()
	}
	fn()
}

// swapIn sets *p to v until the func it returns runs.
func swapIn[T any](p *T, v T) func() {
	old := *p
	*p = v
	return func() { *p = old }
}

// browserRunInTab executes fn against tab t's isolated mode state. When t is a
// background tab, foreground state and active playback are never disrupted:
// only state pointers on app are temporarily swapped, any media decoder opened
// by fn on t is immediately suspended while preserving t's updated page stack
// and target video/query, and foreground pointers are restored verbatim.
func (a *app) browserRunInTab(t *browserTab, fn func()) {
	if t == nil || fn == nil {
		return
	}
	if !a.browser.on { // browserTargetTab's stand-in for the one window
		if a.mode == t.mode {
			fn()
			a.redraw()
		}
		return
	}
	if t.id == a.browser.activeID {
		if t.kind == browserTabMode && !a.browserTabHasSession(t) {
			a.browserEnsureTabSession(t)
			a.browserInstallTabPointers(t)
		}
		fn()
		a.browserCaptureCurrentIntoTab(t)
		a.redraw()
		return
	}
	if t.kind != browserTabMode {
		fn()
		a.redraw()
		return
	}

	a.browserEnsureTabSession(t)

	// Shallow snapshot of foreground pointers without suspending foreground playback.
	savedMode := a.mode
	savedQuery := a.query
	savedSwitching := a.browser.switching
	savedMainVideo := a.mainVideo
	savedBili := a.bili
	savedYT := a.yt

	// Snapshot foreground short-video fields when background tab uses short-video state.
	swappedShort := t.mode == modeDouyin || t.mode == modeTikTok
	savedPages := a.pages
	savedStacks := a.stacks
	savedPaused := a.paused
	savedHeld := a.held
	savedSheet := a.sheet
	savedPicks := a.picks
	savedFeed := a.feed
	savedAppFeed := a.appFeed
	savedNearby := a.nearby
	savedHome := a.home
	savedOrbitPicks := a.orbitPicks
	savedFollow := a.follow
	savedFriends := a.friends
	savedLive := a.live
	savedDrama := a.drama
	savedTTFeed := a.ttFeed
	savedTTFollow := a.ttFollow
	savedTTLive := a.ttLive
	savedMine := a.mine
	savedMineTab := a.mineTab
	savedMineFrom := a.mineFrom
	savedTab := a.tab
	savedTabPages := a.tabPages
	savedLiveChat := a.liveChat
	savedTheater := a.theater
	savedTheaterPrev := a.theaterPrev
	savedSearchInl := a.searchInline
	savedPreload := a.preload
	savedClipPreload := a.clipPreload
	savedMe := a.me
	savedSignedIn := a.signedIn
	savedDySnap := a.dySnap
	savedTTSnap := a.ttSnap
	savedSetLiked := a.setLiked
	savedSetSaved := a.setSaved
	savedSetFollowed := a.setFollowed
	savedLikeComment := a.likeComment
	savedPublishCmt := a.publishComment
	savedUploadImg := a.uploadCommentImage
	savedReplies := a.replies
	savedFetchLive := a.fetchLiveRoom
	savedSendDanmaku := a.sendDanmaku
	if swappedShort {
		a.searchInline = nil
		a.preload = nextVideo{}
		a.clipPreload = clipPreload{}
	}

	// Isolate native surface so background mutations never hide or retire foreground video.
	a.mainVideo = nativeSurface{}
	a.browser.switching = true

	// Install target tab pointers (without calling swapVideoState on live pages).
	a.mode = t.mode
	switch t.mode {
	case modeBili:
		a.bili = t.bili
	case modeYouTube:
		a.yt = t.yt
	case modeDouyin, modeTikTok:
		if (savedMode == modeTikTok) != (t.mode == modeTikTok) {
			a.browserSwapShortPlatform(t.mode == modeTikTok)
		}
		if s := t.short; s != nil {
			a.pages = s.pages
			a.stacks = s.stacks
			if a.stacks == nil {
				a.stacks = map[*page][]*page{}
			}
			a.query = s.query
			a.paused = s.paused
			a.held = s.held
			a.sheet = s.sheet
			a.liveChat = s.liveChat
			a.theater = s.theater
			a.theaterPrev = s.theaterPrev
			if s.mine != nil {
				a.mine = s.mine
			}
			a.mineTab = s.mineTab
			a.mineFrom = s.mineFrom
			if t.mode == modeTikTok {
				a.ttFeed = s.feed
				a.ttFollow = s.follow
				a.ttLive = s.live
			} else {
				a.picks = s.picks
				a.feed = s.feed
				a.appFeed = s.appFeed
				a.nearby = s.nearby
				a.home = s.home
				a.orbitPicks = s.orbitPicks
				a.follow = s.follow
				a.friends = s.friends
				a.live = s.live
				a.drama = s.drama
				a.tab = s.tab
				a.tabPages = s.tabPages
				if a.tabPages == nil {
					a.tabPages = map[int]*page{}
				}
			}
		}
	}

	defer func() {
		a.browserCaptureCurrentIntoTab(t)
		if swappedShort {
			a.preload.close()
			a.clipPreload.close()
		}
		a.browserSuspendTabMedia(t, true)

		a.mode = savedMode
		a.query = savedQuery
		a.browser.switching = savedSwitching
		a.mainVideo = savedMainVideo
		a.bili = savedBili
		a.yt = savedYT
		if swappedShort {
			a.pages = savedPages
			a.stacks = savedStacks
			a.paused = savedPaused
			a.held = savedHeld
			a.sheet = savedSheet
			a.picks = savedPicks
			a.feed = savedFeed
			a.appFeed = savedAppFeed
			a.nearby = savedNearby
			a.home = savedHome
			a.orbitPicks = savedOrbitPicks
			a.follow = savedFollow
			a.friends = savedFriends
			a.live = savedLive
			a.drama = savedDrama
			a.ttFeed = savedTTFeed
			a.ttFollow = savedTTFollow
			a.ttLive = savedTTLive
			a.mine = savedMine
			a.mineTab = savedMineTab
			a.mineFrom = savedMineFrom
			a.tab = savedTab
			a.tabPages = savedTabPages
			a.liveChat = savedLiveChat
			a.theater = savedTheater
			a.theaterPrev = savedTheaterPrev
			a.searchInline = savedSearchInl
			a.preload = savedPreload
			a.clipPreload = savedClipPreload
			a.me = savedMe
			a.signedIn = savedSignedIn
			a.dySnap = savedDySnap
			a.ttSnap = savedTTSnap
			a.setLiked = savedSetLiked
			a.setSaved = savedSetSaved
			a.setFollowed = savedSetFollowed
			a.likeComment = savedLikeComment
			a.publishComment = savedPublishCmt
			a.uploadCommentImage = savedUploadImg
			a.replies = savedReplies
			a.fetchLiveRoom = savedFetchLive
			a.sendDanmaku = savedSendDanmaku
		}
		a.redraw()
	}()

	fn()
}

// --- Mode Switching Inside Active Tab ---

// browserHandleModeSwitch intercepts changeMainMode while Browser Mode is active
// so switching platforms from the NavigationView or New Tab Page converts
// ONLY the active tab into a fresh isolated session of next without clobbering
// sibling tabs' instances.
func (a *app) browserHandleModeSwitch(next appMode, returning bool) bool {
	if !a.browser.on || a.browser.switching {
		return false
	}
	cur := a.browserActiveTab()
	if cur == nil {
		return false
	}
	if !next.valid() {
		next = modeHome
	}
	if cur.kind == browserTabMode && cur.mode == next && a.browserTabHasSession(cur) {
		if !returning {
			a.applyModeStage(modeMemory{})
		}
		return true
	}
	if next == modeTikTok && a.tt == nil && a.ensureTikTokClient() == nil {
		return true
	}
	if cur.kind == browserTabMode && a.browserTabHasSession(cur) {
		a.browserCaptureCurrentIntoTab(cur)
		a.browserSuspendTabMedia(cur, false)
		a.browserDetachTabSession(cur)
	}

	a.browserClearTransientUI()
	cur.kind = browserTabMode
	cur.mode = next
	cur.customTitle = ""
	cur.stage = modeMemory{}
	cur.forward = nil
	cur.sleeping = false
	cur.lastActiveAt = a.clockNow()

	a.browser.switching = true
	a.browserMountTab(cur, returning)
	a.browser.switching = false

	a.browserApplyTabVolume(cur)
	if a.win != nil {
		a.win.SetTitle(a.osWindowTitle(tl(a.windowTitle())))
	}
	a.syncSplitWindowTitle()
	a.saveSettings()
	a.scheduleHeapTrim()
	a.syncNowPlaying()
	a.redraw()
	return true
}
