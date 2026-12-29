package app

import (
	"context"
	"fmt"
	"log"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"douyin/internal/hub"
)

// OmniPlay has no automatic updates yet: nothing here asks a server whether
// a newer version exists, and no build downloads or installs one. The state
// and entry points below stay so settings, the title bar and the dialog keep
// their shapes; a new version is fetched by hand from GitHub Releases and
// installed over this one, keeping settings and logins.

// updateStaleAfter is kept for the dialog's refresh bookkeeping; with no
// update feed it only records when the (empty) check last ran.
const updateStaleAfter = 2 * time.Minute

// release is a newer version and its notes. Nothing produces one while
// automatic updates are off; the dialog still renders one if set.
type release struct {
	Version string
	Notes   string
	install func(ctx context.Context, progress func(done, total int64)) error
}

// updates is where updating is at, on the main thread like the rest of app.
// The auto/autoDownload/source fields round-trip through the settings file
// for compatibility, but nothing acts on them.
type updates struct {
	check            func(context.Context) (*release, error) // always nil: no update feed
	auto             bool                                    // kept for settings round-trip
	source           string                                  // kept for settings round-trip
	autoDownload     bool                                    // kept for settings round-trip
	autoTried        string
	checking         bool
	latest           bool   // the last check found nothing newer
	checkErr         string // why the last check asked for in the settings failed
	found            *release
	checkedAt        time.Time
	dialogOpen       bool // the release notes dialog is open
	dismissed        bool // user clicked 稍后再说 for the current found version
	busy             bool // downloading and installing found (never, for now)
	ready            bool // found is installed, and runs once the app relaunches
	progress         float64
	err              string // why installing failed
	changelogOpen    bool   // historical changelog viewer open inside Settings (#474)
	changelogQuery   string
	changelogBox     ui.Handle
	changelogVersion string
}

// watchUpdates is a no-op: OmniPlay does not check for updates by itself.
func (a *app) watchUpdates() {}

// checkUpdate reports that there is no automatic update to check for. A
// manual ask is told so; the app's own (never scheduled) check stays quiet.
func (a *app) checkUpdate(manual bool) {
	u := &a.upd
	u.checking, u.checkErr = false, ""
	u.checkedAt = time.Now()
	u.found, u.ready, u.err, u.latest, u.dialogOpen = nil, false, "", true, false
	if manual {
		a.toast = "OmniPlay 暂无自动更新，新版本请到 GitHub 手动下载安装"
	}
}

// autoDownloadUpdate is a no-op while automatic updates are off.
func (a *app) autoDownloadUpdate() {}

// setReleaseSource only remembers the saved value so an old settings file
// round-trips; no download follows it.
func (a *app) setReleaseSource(host string) {
	a.upd.source = host
}

func releaseSourceLabel(host string) string {
	switch host {
	case "":
		return "自动"
	case "github.com":
		return "GitHub 直连"
	}
	return host
}

// installerName is the file a user on this system installs version from, ""
// where a release has none. OmniPlay ships Windows only.
func installerName(goos, arch, version string) string {
	if version == "" || goos != "windows" {
		return ""
	}
	return "OmniPlay-" + version + "-" + arch + ".exe"
}

// manualUpdateButtons is the way to a newer version by hand: the GitHub
// Releases page.
func (a *app) manualUpdateButtons(c *ui.Context) {
	ui.Row(c.Key("manual-update")).Gap(8).AlignItems(ui.Center).Children(func() {
		if ui.Button(c.Key("open-page"), tl("打开下载页")).Clicked() {
			a.openInBrowser(githubRepoURL + "/releases")
		}
	})
}

func (a *app) openUpdateDialog() {
	if a.upd.found == nil {
		a.toast = "OmniPlay 暂无自动更新，新版本请到 GitHub 手动下载安装"
		return
	}
	a.upd.dialogOpen = true
}

// percent is a share from 0 to 1 as people read it.
func percent(f float64) string { return fmt.Sprintf("%d%%", int(f*100)) }

// installUpdate and downloadUpdate do not install anything: OmniPlay has
// no automatic updates yet, so the user is pointed at GitHub Releases.
func (a *app) installUpdate() { a.downloadUpdate(false) }

func (a *app) downloadUpdate(silent bool) {
	a.upd.busy = false
	if !silent {
		a.toast = "OmniPlay 暂无自动更新，新版本请到 GitHub 手动下载安装"
	}
}

// resumeFlag is the argument that has a relaunched app open an item of the
// hub's timeline, by its Key, at where it stopped.
const resumeFlag = "--resume="

// relaunchApp starts the app again; tests may replace it to observe
// pre-relaunch flushing without spawning a subprocess.
var relaunchApp = mygo.App.Relaunch

// relaunchUpdated starts the app again, which opens the video the window
// plays again. Flush pending debounced settings before relaunching so a
// quick exit or stopGrace timeout cannot drop recent changes (#504).
func (a *app) relaunchUpdated() {
	if err := a.flushSettings(); err != nil {
		log.Printf("settings: flush before relaunch: %v", err)
	}
	relaunchApp(a.resumeArgs(os.Args[1:])...)
}

// resumeArgs are the arguments args become for a relaunch: with resumeFlag
// naming the video the window plays, a long video's player, whose position
// the hub keeps. A short-video feed or a live room comes back as its mode only.
func (a *app) resumeArgs(args []string) []string {
	args = slices.DeleteFunc(slices.Clone(args), func(s string) bool { return strings.HasPrefix(s, resumeFlag) })
	if !a.isShortVideo() && a.showsPlayer() && !a.biliLivePlaying() {
		a.hubCheckpointActive()
		if it := a.hubLast; it.ID != "" && !it.Live && it.Source == a.currentHubSource() {
			args = append(args, resumeFlag+it.Key())
		}
	}
	if a.hub != nil {
		_ = a.hub.Flush()
	}
	return args
}

// resumeLaunch opens the item that args name with resumeFlag, as a relaunch
// passes it, where the hub's timeline has it.
func (a *app) resumeLaunch(args []string) {
	for _, arg := range args {
		key, ok := strings.CutPrefix(arg, resumeFlag)
		src, id, ok2 := strings.Cut(key, ":")
		if !ok || !ok2 || a.hub == nil {
			continue
		}
		if it, found := a.hub.Get(hub.Source(src), id); found {
			a.hubOpenItem(it)
		}
		return
	}
}

const githubRepoURL = "https://github.com/WRM-FW/OmniPlay"

var iconGitHub = fillIcon(`<path d="M12 .5C5.65.5.5 5.65.5 12c0 5.08 3.29 9.39 7.86 10.91.57.1.78-.25.78-.55v-2.16c-3.2.7-3.87-1.36-3.87-1.36-.52-1.33-1.28-1.68-1.28-1.68-1.05-.72.08-.7.08-.7 1.16.08 1.77 1.19 1.77 1.19 1.03 1.76 2.7 1.25 3.36.96.1-.75.4-1.25.73-1.54-2.55-.29-5.23-1.28-5.23-5.68 0-1.25.45-2.28 1.18-3.08-.12-.29-.51-1.46.11-3.04 0 0 .97-.31 3.16 1.18a10.9 10.9 0 0 1 5.76 0c2.19-1.49 3.16-1.18 3.16-1.18.62 1.58.23 2.75.11 3.04.74.8 1.18 1.83 1.18 3.08 0 4.41-2.69 5.38-5.25 5.67.42.36.79 1.07.79 2.15v3.19c0 .31.21.66.79.55A11.51 11.51 0 0 0 23.5 12C23.5 5.65 18.35.5 12 .5z"/>`)

func (a *app) showUpdatePill() bool {
	u := &a.upd
	return u.found != nil && (!u.dismissed || u.busy || u.ready || u.err != "")
}

// updatePill sits in the top-right title bar when a newer version is available
// so it never overlaps the video player or its bottom controls.
func (a *app) updatePill(c *ui.Context) {
	if !a.showUpdatePill() {
		return
	}
	u := &a.upd
	w, _ := c.Size()
	compact := w > 0 && w < 1200
	text := "新版本 v" + u.found.Version
	if compact {
		text = "新版本"
	}
	switch {
	case u.busy && u.progress < 1:
		text = "下载 " + percent(u.progress)
	case u.busy:
		text = "安装中…"
	case u.ready:
		text = "重启更新"
	case u.err != "":
		text = "更新失败"
	}

	b := ui.ButtonBase(c.Key("update-pill")).Height(32).Padding(0, 11, 0, 9).Gap(6).Radius(fluentRadiusCard).
		AlignItems(ui.Center).FocusRing(false).Label(tl("有新版本 v" + u.found.Version))
	bg := onOff(b.Hovered() || u.dialogOpen, pal.pillHoverBg, pal.pillBg)
	bd := pal.accent.Alpha(onOff(b.Hovered() || u.dialogOpen, float32(0.75), float32(0.45)))
	b.Background(bg).Border(1, bd).Children(func() {
		ui.Box(c).Size(7, 7).Radius(4).Background(pal.accent)
		ui.Text(c, tl(text)).FontSize(12).FontWeight(boldWeight(600)).TextColor(pal.strong).SingleLine()
	})
	if b.Clicked() {
		if u.dialogOpen {
			u.dialogOpen = false
		} else {
			a.openUpdateDialog()
		}
	}
}

// updateDialog shows the found release's version, release notes, download
// progress, and install / dismiss controls over the window.
func (a *app) updateDialog(c *ui.Context) {
	u := &a.upd
	if !u.dialogOpen || u.found == nil {
		u.dialogOpen = false
		return
	}
	r := u.found
	ui.DialogBase(c.Key("update-dialog"), &u.dialogOpen, func(back, panel ui.Element) {
		back.Background(ui.RGBA(0, 0, 0, 0.45))
		panel.Width(400).Padding(18, 20, 20, 20).Gap(12).Radius(fluentRadiusCard).Background(pal.popover).
			Border(1, pal.popoverBd).Shadow(0, 10, 30, -6, pal.cardShadow).Label(tl("发现新版本"))

		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(9, 9).Radius(5).Background(pal.accent)
			title := "发现新版本 v" + r.Version
			switch {
			case u.busy && u.progress < 1:
				title = "正在下载 v" + r.Version
			case u.busy:
				title = "正在安装 v" + r.Version
			case u.ready:
				title = "v" + r.Version + " 已下载好"
			}
			ui.Text(c, tl(title)).FontSize(16).FontWeight(boldWeight(700)).TextColor(pal.strong).Grow(1)
			if cur := mygo.App.Version(); cur != "" {
				ui.Text(c, tl("当前 v"+cur)).FontSize(11.5).TextColor(pal.faint)
			}
			if iconButton(c.Key("close-update"), iconClose, 16, pal.muted, "关闭更新窗口").Clicked() {
				u.dialogOpen = false
			}
		})

		lines := parseReleaseNotes(r.Notes)
		if len(lines) > 0 {
			ui.Column(c).Gap(6).Padding(10, 12).Radius(fluentRadiusCard).Background(pal.hover).Children(func() {
				ui.Text(c, tl("更新内容")).FontSize(12).FontWeight(boldWeight(600)).TextColor(pal.muted)
				ui.Scroll(c.Key("update-notes")).MaxHeight(180).Gap(6).Children(func() {
					for i, line := range lines {
						ui.Row(c.Key(i)).Gap(8).AlignItems(ui.Start).Children(func() {
							ui.Box(c).Size(5, 5).Radius(3).Background(pal.accent).Margin(6, 0, 0, 0)
							ui.Text(c, tl(line)).FontSize(12.5).TextColor(pal.text).Grow(1).Shrink(1).MinWidth(0)
						})
					}
				})
			})
		} else {
			ui.Text(c, tl("包含最新功能改进与问题修复，点击下方按钮下载并重启应用。")).FontSize(13).TextColor(pal.muted)
		}

		if u.ready {
			ui.Text(c, tl("重启后生效，正在播的长视频会从当前位置接着播；不重启就在下次打开时生效。")).FontSize(12).TextColor(pal.muted)
		} else if u.busy {
			ui.Column(c).Gap(6).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Children(func() {
					status := "正在下载更新，可以放到后台继续看视频"
					right := percent(u.progress)
					if u.progress >= 1 {
						status = "正在安装更新"
						right = ""
					}
					ui.Text(c, tl(status)).FontSize(12).TextColor(pal.muted).Grow(1)
					if right != "" {
						ui.Text(c, tl(right)).FontSize(12).FontWeight(boldWeight(600)).TextColor(pal.strong)
					}
				})
				const trackW = float32(360)
				fillW := max(float32(0), min(trackW, trackW*float32(u.progress)))
				ui.Box(c).Width(trackW).Height(6).Radius(3).Clip().Background(pal.hover).Children(func() {
					if fillW > 0 {
						ui.Box(c).Width(fillW).Height(6).Radius(3).Background(pal.accent)
					}
				})
			})
		} else if u.err != "" {
			ui.Text(c, tl(u.err)).FontSize(12).TextColor(pal.accent).MaxLines(3)
			a.manualUpdateButtons(c)
		}

		ui.Row(c).Gap(8).Justify(ui.End).AlignItems(ui.Center).Margin(4, 0, 0, 0).Children(func() {
			if len(embeddedChangelogReleases()) > 0 {
				histBtn := ui.ButtonBase(c.Key("update-changelog")).Height(32).PaddingX(10).Radius(8).Center().FocusRing(false).Label(tl("历史更新日志"))
				histBtn.Background(onOff(histBtn.Hovered(), pal.hover, ui.Color{})).Children(func() {
					ui.Text(c, tl("历史日志")).FontSize(12.5).TextColor(pal.muted)
				})
				if histBtn.Clicked() {
					a.openChangelog()
				}
			}
			ui.Spacer(c)
			// The second button: put off, or sent behind the video while it downloads.
			laterText := "稍后再说"
			switch {
			case u.busy:
				laterText = "后台下载"
			case u.ready:
				laterText = "稍后重启"
			}
			later := ui.ButtonBase(c.Key("update-later")).Height(32).PaddingX(14).Radius(8).Center().FocusRing(false).Label(tl(laterText))
			later.Background(onOff(later.Hovered(), pal.hover, ui.Color{})).Children(func() {
				ui.Text(c, tl(laterText)).FontSize(13).TextColor(pal.muted)
			})
			if later.Clicked() {
				u.dialogOpen = false
				u.dismissed = !u.busy && !u.ready
			}
			btnText := "更新并重启"
			switch {
			case u.busy && u.progress < 1:
				btnText = "下载中…"
			case u.busy:
				btnText = "安装中…"
			case u.ready:
				btnText = "立即重启"
			case u.err != "":
				btnText = "重试更新"
			}
			primary := ui.ButtonBase(c.Key("update-install")).Height(32).PaddingX(16).Radius(8).Center().FocusRing(false).
				Label(tl(btnText)).Disabled(u.busy)
			primary.Background(onOff(u.busy, pal.hover, onOff(primary.Hovered(), pal.accent.Alpha(0.9), pal.accent))).Children(func() {
				ui.Text(c, tl(btnText)).FontSize(13).FontWeight(boldWeight(600)).TextColor(onOff(u.busy, pal.faint, white))
			})
			if primary.Clicked() {
				if u.ready {
					a.relaunchUpdated()
				} else {
					a.installUpdate()
				}
			}
		})
	})
}

func parseReleaseNotes(raw string) []string {
	var out []string
	for _, line := range strings.Split(raw, "\n") {
		s := strings.TrimSpace(line)
		if s == "" || strings.HasPrefix(s, "#") {
			continue
		}
		s = strings.TrimLeft(s, "-*• ")
		s = strings.TrimSpace(s)
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}
