package app

import (
	"github.com/egoist/mygo/ui"
)

// modeSettings is 设置 → 频道与账号's list of OmniPlay's five modes: their
// order in the navigation, and which of them show. The aggregate home
// always shows. There are no groups: each mode stands by itself, and
// Ctrl+1..Ctrl+5 keep the fixed builtinModes order whatever this list says.
func (a *app) modeSettings(s *settingsUI) {
	s.group("频道顺序与显示", func() {
		modes := a.modes.ordered()
		for i, m := range modes {
			a.modeOrderRow(s, m, i == 0, i == len(modes)-1)
		}
		s.row("恢复默认", "顺序和显示用于左侧导航和「循环切换模式」快捷键。主页始终显示。Ctrl+1～Ctrl+5 固定为主页、哔哩哔哩、YouTube、抖音、TikTok，不随这里的顺序变", func() {
			if ui.Button(s.c.Key("modes-reset"), tl("恢复默认")).Disabled(a.modes.equal(modeLayout{})).Clicked() {
				a.modes.reset()
			}
		})
	})
}

// modeOrderRow is one mode: a step up or down, and whether it shows. The
// home's switch is locked on.
func (a *app) modeOrderRow(s *settingsUI, m appMode, first, last bool) {
	c := s.c
	title, id := a.modeAboutOf(m).short, m.String()
	s.row(title, a.modeAboutOf(m).sub, func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Shrink(0).Children(func() {
			if orderButton(c, "mode-up:"+id, iconChevronUp, title+" 上移", first) {
				a.modes.move(m, -1)
			}
			if orderButton(c, "mode-down:"+id, iconChevronDown, title+" 下移", last) {
				a.modes.move(m, 1)
			}
			shown := !a.modes.isHidden(m)
			sw := ui.Switch(c.Key("mode-shown:"+id), &shown).Label(tl("显示 " + title)).Disabled(m == modeHome)
			if sw.Changed() {
				a.modes.hide(m, !shown)
			}
		})
	})
}

func orderButton(c *ui.Context, key string, icon *ui.SVG, label string, disabled bool) bool {
	b := ui.ButtonBase(c.Key(key)).Size(26, 26).Radius(6).Center().FocusRing(false).
		Disabled(disabled).Label(tl(label)).Tooltip(tl(label)).Border(1, pal.hairline)
	if disabled {
		b.Opacity(0.32)
	} else if b.Hovered() || b.FocusVisible() {
		b.Background(pal.press)
	} else {
		b.Background(pal.pillBg)
	}
	b.Children(func() {
		ui.Icon(c, icon).Size(13, 13).TextColor(onOff(b.Hovered() && !disabled, pal.strong, pal.muted))
	})
	return !disabled && b.Clicked()
}
