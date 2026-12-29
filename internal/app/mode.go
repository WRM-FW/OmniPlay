package app

import (
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"douyin/internal/bili"
	"douyin/internal/yt"
)

// appMode selects which top-level surface is active in the window: the
// aggregate home, or one of the four platforms OmniPlay keeps.
type appMode uint16

const (
	modeHome appMode = iota
	modeBili
	modeYouTube
	modeDouyin
	modeTikTok
)

const modeCount = 5

// builtinModes is the NavigationView order: 主页 / 哔哩哔哩 / YouTube / 抖音 / TikTok,
// also Ctrl+1..Ctrl+5.
var builtinModes = []appMode{modeHome, modeBili, modeYouTube, modeDouyin, modeTikTok}

// platformModes are the four content platforms, without the aggregate home.
var platformModes = []appMode{modeBili, modeYouTube, modeDouyin, modeTikTok}

func (m appMode) valid() bool { return int(m) < modeCount }

// isPlugin is kept as a constant false so shared call sites read plainly;
// OmniPlay has no plugin modes.
func (m appMode) isPlugin() bool { return false }

func (m appMode) String() string {
	switch m {
	case modeBili:
		return "bilibili"
	case modeYouTube:
		return "youtube"
	case modeDouyin:
		return "douyin"
	case modeTikTok:
		return "tiktok"
	}
	return "home"
}

// parseBuiltinAppMode reads a saved or typed mode name. Names of modes
// OmniPlay removed (hongguo, renren, tvbox, fanqie, live, ximalaya, plugin
// ids) do not parse, so callers fall back to the aggregate home instead of
// opening a surface that no longer exists.
func parseBuiltinAppMode(s string) (appMode, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "home", "aggregate", "omniplay":
		return modeHome, true
	case "bilibili", "bili":
		return modeBili, true
	case "youtube", "yt":
		return modeYouTube, true
	case "douyin", "dy", "mydouyin":
		return modeDouyin, true
	case "tiktok":
		return modeTikTok, true
	}
	return modeHome, false
}

func parseAppMode(s string) appMode {
	m, _ := parseBuiltinAppMode(s)
	return m
}

func (a *app) parseMode(s string) appMode { return parseAppMode(s) }

// isShortVideo reports whether the shared Douyin/TikTok short-video surface
// owns the active window state.
func (a *app) isShortVideo() bool {
	return a.mode == modeDouyin || a.mode == modeTikTok
}

func (a *app) windowTitle() string { return a.modeTitle(a.mode) }

func (a *app) brandLogo() *ui.Bitmap { return a.modeLogo(a.mode) }

// modeTitle is m's name, as the window's title and the brand say it.
func modeTitle(m appMode) string {
	switch m {
	case modeBili:
		return "哔哩哔哩"
	case modeYouTube:
		return "YouTube"
	case modeDouyin:
		return "抖音"
	case modeTikTok:
		return "TikTok"
	}
	return "OmniPlay"
}

func (a *app) modeTitle(m appMode) string { return modeTitle(m) }

func modeLogo(m appMode) *ui.Bitmap {
	switch m {
	case modeBili:
		return biliLogo
	case modeYouTube:
		return youtubeLogo
	case modeTikTok:
		return tiktokLogo
	case modeDouyin:
		return douyinLogo
	}
	return omniLogo(pal.dark)
}

func (a *app) modeLogo(m appMode) *ui.Bitmap { return modeLogo(m) }

func (a *app) biliDir() string {
	if a.settingsFile == "" {
		return ""
	}
	return filepath.Dir(a.settingsFile)
}

func (a *app) biliConfig() bili.Config {
	return bili.Config{
		ProfileDir: a.biliDir(),
		Direct:     true,
		// mygo draws Windows video into 8-bit BGRA (mf_windows.go), so an HDR
		// tier only tone-maps to a darker SDR picture than 4K; the web player
		// hides it on SDR screens too.
		SDROnly: runtime.GOOS == "windows",
	}
}

// ensureBili lazily creates the MyBili state and pure-Go Bilibili client on
// first entry into MyBili mode.
func (a *app) ensureBili() *biliApp {
	if a.bili != nil {
		return a.bili
	}
	if a.host != nil {
		a.bili = a.browserNewBiliInstance()
		return a.bili
	}
	cfg := a.biliConfig()
	b := newBiliApp(cfg)
	b.root = a.biliStartRoot()
	newSvc := a.newBiliService
	if newSvc == nil {
		newSvc = func(c bili.Config) bili.Service {
			return bili.New(c)
		}
	}
	b.svc = newSvc(cfg)
	b.initImages(a)
	a.bili = b
	return b
}

// biliSuspend releases active Bilibili media playback when leaving MyBili mode,
// keeping the player page on the stack so returning resumes cleanly.
func (a *app) biliSuspend() {
	if a.bili != nil {
		a.bili.stopPreview()
		a.biliCloseLogin()
		a.bili.accountOpen = false
		if a.bili.player != nil {
			bp := a.bili.player
			if bp.pl.vp != nil && !bp.finished {
				bp.resume = bp.currentPos()
				a.biliReportProgress(bp, bp.resume, true)
			}
			bp.releasePlayer()
		}
		if a.bili.live != nil {
			a.bili.live.closeAll()
		}
		if !a.biliHasWindows() {
			a.bili.img.clear()
		}
	}
	a.dropPicture(modeBili)
}

// biliClose cleans up Bilibili resources on window close.
func (a *app) biliClose() {
	if a.biliCDN.cancel != nil {
		a.biliCDN.cancel()
	}
	a.biliCloseAllWindows()
	a.biliSuspend()
	a.bili = nil
}

func (a *app) ytDir() string {
	if a.settingsFile == "" {
		return ""
	}
	return filepath.Dir(a.settingsFile)
}

func (a *app) ytConfig() yt.Config {
	return yt.Config{
		ProfileDir: a.ytDir(),
		ProxyURL:   strings.TrimSpace(a.proxyURL),
		AllowAV1:   ytSupportsAV1Hardware(),
		PreferH264: !ytSupportsAV1Hardware(),
		WebCookies: a.ytWebSignIn,

		AnonymousFirst: a.ytAnonymous.Load,
	}
}

// ensureYT lazily creates the MyYouTube state and pure-Go YouTube client on
// first entry into MyYouTube mode.
func (a *app) ensureYT() *ytApp {
	if a.yt != nil {
		return a.yt
	}
	if a.host != nil {
		a.yt = a.browserNewYTInstance()
		a.ytWeb.seedSigning(a.yt.svc)
		return a.yt
	}
	cfg := a.ytConfig()
	y := newYTApp(cfg)
	a.startInstance(y)
	cfg.OnSessionExpired = func() {
		a.post(func() {
			if a.yt == y && !y.logoutBusy && !y.svc.HasSession() {
				a.ytSyncSession()
			}
		})
	}
	newSvc := a.newYTService
	if newSvc == nil {
		newSvc = func(c yt.Config) yt.Service {
			return yt.New(c)
		}
	}
	y.svc = newSvc(cfg)
	if a.ytWeb.a == nil {
		a.ytWeb.a = a
	}
	a.ytWeb.seedSigning(y.svc)
	y.initImages(a)
	y.loadDownloads()
	a.yt = y
	return y
}

// ytSuspend releases active YouTube media playback when leaving MyYouTube mode,
// keeping the player page on the stack so returning resumes cleanly.
func (a *app) ytSuspend() {
	if a.yt != nil {
		a.yt.prefetch.close()
		a.ytCloseLogin()
		a.ytCloseVerify()
		a.yt.accountOpen = false
		a.yt.downloadsOpen, a.yt.downloadOptionsOpen = false, false
		a.yt.downloadOptions = nil
		a.ytCheckpoint()
		if a.yt.player != nil {
			yp := a.yt.player
			if yp.pl.vp != nil && !yp.finished {
				yp.resume = yp.at()
			}
			yp.releasePlayer()
		}
		a.yt.img.clear()
	}
	a.dropPicture(modeYouTube)
}

// ytClose cleans up YouTube resources on window close.
func (a *app) ytClose() {
	a.ytSuspend()
	if a.yt != nil {
		for _, job := range a.yt.downloads {
			if job.cancel != nil {
				job.cancel()
			}
		}
	}
	a.yt = nil
}

// modeAutoPlaysOnEnter reports whether entering m immediately starts playing
// feed video without the user picking a card first.
func modeAutoPlaysOnEnter(m appMode) bool {
	return m == modeDouyin || m == modeTikTok
}

// refreshesOnEnter is whether 进入时刷新 has m load anew as it is switched to.
func refreshesOnEnter(m appMode) bool {
	return m == modeDouyin || m == modeTikTok
}

func (a *app) switchMode(next appMode) {
	returningToBili := next == modeBili && a.mode != modeBili
	a.changeMainMode(next, true)
	if returningToBili && a.biliMultiWindow() && !a.settingsSave.biliFocusMainOnReturn {
		if bw := a.bili.recentWindow(); bw != nil {
			focusBiliOSWindow(bw)
		}
	}
}

// Explicit navigation (browse, search, downloads) keeps the main window in front.
func (a *app) switchMainMode(next appMode) {
	a.changeMainMode(next, false)
}

func (a *app) changeMainMode(next appMode, returning bool) {
	if !next.valid() {
		next = modeHome
	}
	a.stopHoverPreview()
	a.brandMenuOpen = false
	if a.browserHandleModeSwitch(next, returning) {
		return
	}
	if next == a.mode {
		if !returning {
			a.applyModeStage(modeMemory{})
		}
		return
	}
	if next == modeTikTok && a.ensureTikTokClient() == nil {
		return
	}
	a.closeAISubSession()
	a.sheet, a.notes, a.dms = nil, nil, nil
	a.cancelSuggestions()
	a.ttWeb.layout = false
	a.shareOpen, a.moreOpen, a.qualityOpen, a.speedOpen, a.volumeOpen, a.dmSettingsOpen = false, false, false, false, false, false
	a.orbit.hotOpen = false
	a.group.open, a.cmShare = false, nil
	a.picViewer.open = false
	if a.liveChat != nil {
		a.liveChat.gifts.open = false
	}
	a.rememberModeStage()

	out := a.mode
	if a.split.on && next == a.split.side {
		a.moveMainToSide(next)
		a.muted, a.split.sideMuted = a.split.sideMuted, a.muted
		a.volume, a.split.sideVolume, a.split.sideVolumeSet = a.sideVolume(), a.volume, true
	}
	if !a.split.on || out != a.split.side {
		a.suspendMode(out)
	}
	if a.split.on {
		if a.split.detached {
			a.mainVideo.hide()
			a.splitVideo.hide()
		}
		a.mainVideo.player, a.splitVideo.player = nil, nil
	}
	a.clearDanmakuCanvases()

	if (a.mode == modeTikTok) != (next == modeTikTok) {
		a.swapVideoState(next == modeTikTok)
	}
	leftYouTube := a.mode == modeYouTube && next != modeYouTube && !(a.split.on && a.split.side == modeYouTube)
	a.split.prev = a.mode
	a.mode = next
	a.restorePlatformVolume(next)
	a.syncThemeSource()
	if leftYouTube {
		a.ytWeb.touch()
	}
	if a.win != nil {
		a.win.SetTitle(a.osWindowTitle(tl(a.windowTitle())))
	}
	a.syncSplitWindowTitle()
	fresh := a.refreshOnEnter && refreshesOnEnter(next)
	a.resumeMainMode(next, returning)
	if a.isShortVideo() && len(a.pages) > 0 {
		a.paused = a.cur().paused
		switch {
		case len(a.pages) > 1:
		case fresh:
			a.refreshKey()
		default:
			a.refreshStale(a.cur())
		}
		a.fill()
	}
	a.applyRate()
	if a.split.on {
		a.setVolume(a.volume, a.muted)
		a.redrawerMode(next)
	}
	a.saveSettings()
	a.scheduleHeapTrim()
	a.syncNowPlaying()
	a.redraw()
}

// releaseIdleWebViews destroys background WebViews that have no active eval,
// login modal, or pinned layout so hidden windows do not keep WebContent alive.
func (a *app) releaseIdleWebViews() {
	if a.web.warmIdle() && !a.commentsOnPage() {
		a.web.destroy()
	}
	if a.ttWeb.warmIdle() {
		a.ttWeb.destroy()
	}
	if a.ytWeb.warmIdle() {
		a.ytWeb.destroy()
	}
}

// scheduleHeapTrim coalesces an asynchronous FreeOSMemory pass after dropping
// an outgoing mode's bitmaps or hiding the window to the tray.
func (a *app) scheduleHeapTrim() {
	fn := a.heapTrimFn
	if fn == nil {
		if a.win == nil {
			return
		}
		fn = debug.FreeOSMemory
	}
	if !a.heapTrimBusy.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer a.heapTrimBusy.Store(false)
		fn()
	}()
}

// modeGroupID identifies one NavigationView entry. OmniPlay lists 主页 and
// each platform by itself, so a group holds exactly one mode; the type is
// kept so settings and shortcut code keep their shape.
type modeGroupID uint8

const (
	modeGroupHome modeGroupID = iota
	modeGroupBili
	modeGroupYouTube
	modeGroupDouyin
	modeGroupTikTok
	modeGroupCount
)

func (id modeGroupID) String() string {
	if int(id) < len(builtinModes) {
		return builtinModes[id].String()
	}
	return "home"
}

type modeGroup struct {
	key   string
	name  string
	short string
	own   bool
	modes []appMode
}

func (g modeGroup) inGrid() bool { return false }

func modeGroupOf(m appMode) modeGroupID {
	if m.valid() {
		return modeGroupID(m)
	}
	return modeGroupHome
}

// modeLayout is the order the modes are listed in and the ones the lists
// leave out, stored by string ID. Only the five OmniPlay modes can appear;
// names saved by the ten-mode original are dropped on parse.
type modeLayout struct {
	order  []string
	hidden map[string]bool
	placed map[string]string
}

func (l modeLayout) availableModes() []appMode {
	return slices.Clone(builtinModes)
}

func (l modeLayout) groupModes(gid modeGroupID) []appMode {
	if int(gid) < len(builtinModes) {
		return []appMode{builtinModes[gid]}
	}
	return nil
}

func (a *app) groupModes(gid modeGroupID) []appMode {
	return a.modes.groupModes(gid)
}

func (l modeLayout) groupOf(m appMode) modeGroup {
	return modeGroup{key: m.String(), modes: []appMode{m}}
}

func (l modeLayout) grouped(ms []appMode) []modeGroup {
	out := make([]modeGroup, 0, len(ms))
	for _, m := range ms {
		out = append(out, l.groupOf(m))
	}
	return out
}

func (l modeLayout) groups() []modeGroup  { return l.grouped(l.shown()) }
func (l modeLayout) entries() []modeGroup { return l.grouped(l.ordered()) }

func (a *app) visibleModeGroups() []modeGroup { return a.modes.groups() }

func (a *app) visibleModeGroupOf(m appMode) (modeGroup, bool) {
	for _, g := range a.visibleModeGroups() {
		if slices.Contains(g.modes, m) {
			return g, true
		}
	}
	return modeGroup{}, false
}

func (a *app) recordGroupMode(m appMode) {}

func (a *app) groupPrimary(g modeGroup) appMode {
	if len(g.modes) == 0 {
		return a.mode
	}
	return g.modes[0]
}

// triggerModeGroupKey handles Ctrl+1..Ctrl+4: 主页 / 哔哩哔哩 / YouTube /
// 抖音·TikTok (the merged entry, opened as the user picked it).
func (a *app) triggerModeGroupKey(idx int) {
	switch idx {
	case 0, 1, 2:
		a.shortAgg = false
		a.switchMode(builtinModes[idx])
	case 3, 4: // Ctrl+5 was TikTok's; it lands on the merged entry too
		a.openShortEntry()
	}
}

func (l modeLayout) ordered() []appMode {
	avail := l.availableModes()
	if len(l.order) == 0 {
		return avail
	}
	byID := make(map[string]appMode, len(avail))
	for _, m := range avail {
		byID[m.String()] = m
	}
	out := make([]appMode, 0, len(avail))
	seen := make(map[appMode]bool, len(avail))
	for _, id := range l.order {
		if m, ok := byID[id]; ok && !seen[m] {
			seen[m] = true
			out = append(out, m)
		}
	}
	for _, m := range avail {
		if !seen[m] {
			out = append(out, m)
		}
	}
	return out
}

func (l modeLayout) isHidden(m appMode) bool {
	if m == modeHome || len(l.hidden) == 0 || !l.hidden[m.String()] {
		return false
	}
	ord := l.ordered()
	for _, x := range ord {
		if !l.hidden[x.String()] {
			return true
		}
	}
	return len(ord) > 0 && ord[0] != m
}

func (l modeLayout) shown() []appMode {
	ord := l.ordered()
	return slices.DeleteFunc(ord, func(m appMode) bool { return l.isHidden(m) })
}

func (l *modeLayout) arrange(gs []modeGroup) {
	var ids []string
	for _, g := range gs {
		for _, m := range g.modes {
			ids = append(ids, m.String())
		}
	}
	l.order = ids
	if slices.Equal(ids, modeLayout{}.namesOrder()) {
		l.order = nil
	}
}

func (l modeLayout) namesOrder() []string {
	ms := l.ordered()
	ids := make([]string, len(ms))
	for i, m := range ms {
		ids[i] = m.String()
	}
	return ids
}

func (l *modeLayout) place(m appMode, group string) {}

func (l *modeLayout) move(m appMode, d int) {
	ms := l.ordered()
	i := slices.Index(ms, m)
	if i < 0 || i+d < 0 || i+d >= len(ms) {
		return
	}
	ms[i], ms[i+d] = ms[i+d], ms[i]
	l.arrange(l.grouped(ms))
}

func (l *modeLayout) moveGroup(key string, d int) {
	m, ok := parseBuiltinAppMode(key)
	if ok {
		l.move(m, d)
	}
}

func (l *modeLayout) regroup(m appMode, group *string) {}
func (l *modeLayout) renameGroup(from, to string)      {}

func (l *modeLayout) hide(m appMode, hidden bool) {
	if m == modeHome {
		return // 主页 always shows: it is the default surface
	}
	if l.hidden == nil {
		if !hidden {
			return
		}
		l.hidden = map[string]bool{}
	}
	if hidden && !l.isHidden(m) && len(l.shown()) <= 1 {
		return
	}
	if hidden {
		l.hidden[m.String()] = true
	} else {
		delete(l.hidden, m.String())
	}
}

func (l *modeLayout) reset() {
	l.order = nil
	l.hidden = nil
	l.placed = nil
}

func (l modeLayout) equal(other modeLayout) bool {
	o1, h1 := l.names()
	o2, h2 := other.names()
	return slices.Equal(o1, o2) && slices.Equal(h1, h2)
}

func (l modeLayout) names() (order, hidden []string) {
	ms := l.ordered()
	if !slices.Equal(ms, l.availableModes()) {
		order = l.namesOrder()
	}
	for _, m := range ms {
		if l.isHidden(m) {
			hidden = append(hidden, m.String())
		}
	}
	return order, hidden
}

// parseModeLayout reads a saved layout, dropping every name that is not one
// of the five OmniPlay modes (the ten-mode original saved hongguo, fanqie,
// plugin ids and the like), so an old settings file falls back cleanly.
func parseModeLayout(order, hidden []string, placed map[string]string) modeLayout {
	var l modeLayout
	seen := map[string]bool{}
	for _, raw := range order {
		if m, ok := parseBuiltinAppMode(raw); ok && !seen[m.String()] {
			seen[m.String()] = true
			l.order = append(l.order, m.String())
		}
	}
	if slices.Equal(l.order, modeLayout{}.namesOrder()) {
		l.order = nil
	}
	for _, raw := range hidden {
		if m, ok := parseBuiltinAppMode(raw); ok && m != modeHome {
			if l.hidden == nil {
				l.hidden = map[string]bool{}
			}
			l.hidden[m.String()] = true
		}
	}
	return l
}

// cycleMode switches to the next shown mode, past the split side.
func (a *app) cycleMode() {
	ms := a.modes.shown()
	i := slices.Index(ms, a.mode)
	for n := 1; n <= len(ms); n++ {
		next := ms[(i+n)%len(ms)]
		if a.split.on && next == a.split.side {
			continue
		}
		if a.switchMode(next); a.mode == next {
			return
		}
	}
}

// suspendMode lets m's players and streams go as it leaves the window.
func (a *app) suspendMode(m appMode) {
	switch m {
	case modeDouyin, modeTikTok:
		if len(a.pages) > 0 {
			a.cur().paused = a.paused
		}
		a.setPip(false)
		a.preload.close()
		a.clipPreload.close()
		a.closeLiveRoom()
		if a.held != nil {
			a.release(a.held)
		}
		for _, p := range a.pages {
			for _, s := range p.list {
				a.release(s)
			}
		}
		a.img.clear()
		a.photos.clear()
		a.mainVideo.hide()
		a.mainVideo.player = nil
	case modeBili:
		a.setPip(false)
		a.biliSuspend()
	case modeYouTube:
		a.ytSuspend()
	}
}

// enterMode makes m ready to show.
func (a *app) enterMode(m appMode) {
	switch m {
	case modeHome:
		a.homeEnsureLoaded()
	case modeBili:
		a.ensureBili()
		a.biliEnsureActiveLoaded()
		if lp := a.bili.live; a.biliLivePlaying() && lp != nil && lp.pl.vp == nil && !lp.loading {
			a.biliLoadLiveStream(lp)
			a.biliConnectLiveWS(lp)
		}
	case modeYouTube:
		a.ensureYT()
		a.ytRefreshStale()
		a.ytEnsureActiveLoaded()
		a.ytPrewarm()
	case modeTikTok:
		if a.win != nil && (!a.signedIn || a.me.ID == "") {
			a.startTikTokLogin()
		}
	case modeDouyin:
		a.startDouyinServices()
	}
}

func brandBarLeft() float32 { return 20 }

// windowButtonsInset is how far in from the left and right edges a strip
// along a player's top edge keeps, clear of the window's own buttons.
func (a *app) windowButtonsInset(c *ui.Context, pad float32) (left, right float32) {
	if !a.theater {
		// Title-bar rows always keep clear of the caption buttons; only
		// the theater stage additionally insets for its own chrome.
		return pad, captionInsetRight(c) + pad
	}
	bar := c.TitleBar()
	rightInset := bar.Right
	if a.splitHorizontal() {
		rightInset = 0
	}
	return bar.Left + pad, rightInset + pad
}

func (a *app) brandMenuLeft() float32 { return brandBarLeft() }

const brandHoverLinger = 220 * time.Millisecond

type modeAboutInfo struct {
	short, sub string
}

var builtinModeAbout = [modeCount]modeAboutInfo{
	modeHome:    {"主页", "四平台聚合推荐 · 搜索 · 继续观看"},
	modeBili:    {"哔哩哔哩", "首页 · 热门 · 弹幕 · 直播"},
	modeYouTube: {"YouTube", "双语字幕 · 订阅 · 直播"},
	modeDouyin:  {"抖音", "推荐 · 精选 · 直播"},
	modeTikTok:  {"TikTok", "For You · 字幕翻译 · 直播"},
}

func modeAboutOf(m appMode) modeAboutInfo {
	if m.valid() {
		return builtinModeAbout[m]
	}
	return builtinModeAbout[modeHome]
}

func (a *app) modeAboutOf(m appMode) modeAboutInfo { return modeAboutOf(m) }

func modeGroupKeyName(idx int) string {
	if idx < 0 || idx >= len(builtinModes) {
		return ""
	}
	return "Ctrl+" + strconv.Itoa(idx+1)
}

func keyNote(key string) string {
	if key == "" {
		return ""
	}
	return "（" + key + "）"
}

func (l modeLayout) modeKeyName(m appMode) string {
	if i := slices.Index(builtinModes, m); i >= 0 {
		return modeGroupKeyName(i)
	}
	return ""
}

func (a *app) modeKeyName(m appMode) string {
	i := slices.Index(builtinModes, m)
	if i < 0 {
		return ""
	}
	if i < len(modeGroupActionIDs) {
		if combos := a.bound(modeGroupActionIDs[i]).combos; !slices.Equal(combos, keyActions[modeGroupActionIDs[i]].keys) {
			if len(combos) == 0 {
				return ""
			}
			return combos[0].label()
		}
	}
	return modeGroupKeyName(i)
}

func modeKeyName(m appMode) string { return (modeLayout{}).modeKeyName(m) }

// brandSwitcher is the OmniPlay brand at a top bar's left: scheme-B logo and
// name. Switching platforms is the NavigationView's job now.
func (a *app) brandSwitcher(c *ui.Context) {
	ui.Row(c.Key("brand")).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Image(c, omniLogo(pal.dark)).Size(24, 24)
		ui.Text(c, "OmniPlay").FontSize(14).FontWeight(boldWeight(600)).TextColor(pal.strong).SingleLine()
	})
}

var _ = runtime.GOOS

func (a *app) quitConfirmDialog(c *ui.Context) {
	width, _ := c.Size()
	ui.DialogBase(c.Key("quit-confirm"), &a.quitConfirmOpen, func(back, panel ui.Element) {
		back.Background(ui.RGBA(0, 0, 0, 0.5))
		panel.Width(min(360, width-32)).Radius(8).Padding(20).Gap(12).Background(pal.popover).Label(tl("确定退出 OmniPlay？"))
		ui.Text(c, tl("确定退出 OmniPlay？")).FontSize(17).FontWeight(boldWeight(700)).TextColor(pal.strong)
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if ui.Button(c.Key("cancel"), tl("取消")).Clicked() {
				a.quitConfirmOpen = false
			}
			if ui.Button(c.Key("confirm"), tl("退出")).Clicked() && a.quitConfirmOpen {
				a.quitConfirmOpen = false
				a.quit()
			}
		})
	})
}
