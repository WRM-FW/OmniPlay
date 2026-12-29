package app

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// Close behavior: the first time the main window is closed, OmniPlay asks
// — 完全退出 or 保留系统托盘 — with a 记住选择 checkbox. The choice
// persists (settings closeBehavior: "quit" / "tray"); unset means ask.
// Settings can change it any time, including back to 每次询问. The legacy
// closeToTray bool stays in sync for the tray machinery.

func normalizeCloseBehavior(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "quit", "exit":
		return "quit"
	case "tray", "minimize":
		return "tray"
	}
	return ""
}

// setCloseBehavior records the choice ("" = ask on close) and syncs the
// legacy closeToTray flag the tray paths read.
func (a *app) setCloseBehavior(v string) {
	a.closeBehavior = normalizeCloseBehavior(v)
	a.closeToTray = a.closeBehavior == "tray"
	a.saveSettings()
}

// closeChoiceDialog is the first-close Win11-style dialog.
func (a *app) closeChoiceDialog(c *ui.Context) {
	width, _ := c.Size()
	ui.DialogBase(c.Key("close-choice"), &a.closeChoiceOpen, func(back, panel ui.Element) {
		back.Background(ui.RGBA(0, 0, 0, 0.5))
		panel.Width(min(420, width-32)).Radius(8).Padding(24).Gap(14).Background(pal.popover).
			Border(1, pal.hairline).Label(tl("关闭 OmniPlay"))
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Image(c, omniLogo(pal.dark)).Size(32, 32).Radius(8)
			ui.Text(c, tl("关闭 OmniPlay")).FontSize(17).FontWeight(boldWeight(600)).TextColor(pal.strong)
		})
		ui.Text(c, tl("关闭窗口后，要完全退出，还是保留在系统托盘继续运行？保留托盘时，双击托盘图标可恢复窗口。")).
			FontSize(13).TextColor(pal.muted)
		ui.Checkbox(c.Key("close-remember"), &a.closeRemember, tl("记住我的选择"))
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if ui.Button(c.Key("close-cancel"), tl("取消")).Clicked() {
				a.closeChoiceOpen = false
			}
			if ui.Button(c.Key("close-tray"), tl("保留托盘")).Clicked() && a.closeChoiceOpen {
				a.closeChoiceOpen = false
				if a.closeRemember {
					a.setCloseBehavior("tray")
				}
				a.closeToTray = true
				if a.keepInTray() {
					a.hideToTray()
				}
			}
			quit := ui.Button(c.Key("close-quit"), tl("完全退出"))
			if quit.Clicked() && a.closeChoiceOpen {
				a.closeChoiceOpen = false
				if a.closeRemember {
					a.setCloseBehavior("quit")
				}
				if a.quit != nil {
					a.quit()
				}
			}
		})
	})
}
