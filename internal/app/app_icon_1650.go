package app

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"sync"

	"github.com/egoist/mygo/ui"
)

// appIcons are the icons 应用图标 offers (#1650): OmniPlay's scheme-B logo
// in its dark cut (the exe's own, first and default) and light cut, then
// the four platforms. The bytes are the PNG cuts logo.go embeds beside
// logoLight/logoDark and the platform bitmaps.
var appIcons = []struct {
	name string
	logo []byte
}{
	{"OmniPlay 深色", logoDarkPNG},
	{"OmniPlay 浅色", logoLightPNG},
	{"哔哩哔哩", biliLogoPNG},
	{"YouTube", youtubeLogoPNG},
	{"抖音", douyinLogoPNG},
	{"TikTok", tiktokLogoPNG},
}

// appIconPresets are appIcons at taskMgrIconSize, and appIconBitmaps as the
// settings show them.
var (
	appIconPresets = sync.OnceValue(func() []*image.NRGBA {
		presets := make([]*image.NRGBA, len(appIcons))
		for i, icon := range appIcons {
			img, err := png.Decode(bytes.NewReader(icon.logo))
			if err != nil {
				panic(err)
			}
			presets[i] = squareIcon(img, taskMgrIconSize)
		}
		return presets
	})
	appIconBitmaps = sync.OnceValue(func() []*ui.Bitmap {
		bitmaps := make([]*ui.Bitmap, len(appIcons))
		for i, icon := range appIcons {
			bitmaps[i] = mustDecodeBitmap(icon.logo)
		}
		return bitmaps
	})
)

// appIconPresetOf finds a saved icon among the presets by its pixels: another
// version of the app may compress the same PNG otherwise.
func appIconPresetOf(img image.Image) int {
	saved, ok := img.(*image.NRGBA)
	if !ok {
		return 0
	}
	for i, preset := range appIconPresets() {
		if i > 0 && bytes.Equal(saved.Pix, preset.Pix) {
			return i
		}
	}
	return 0
}

// pickAppIcon makes preset i the app's icon.
func (a *app) pickAppIcon(i int) {
	var data []byte
	var err error
	if i > 0 {
		var buf bytes.Buffer
		err = png.Encode(&buf, appIconPresets()[i])
		data = buf.Bytes()
	}
	if err == nil {
		err = a.setTaskMgrIcon(data)
	}
	if err != nil {
		a.toast = fmt.Sprintf(tl("更换图标失败：%s"), err.Error())
	}
}

func (a *app) appIconRow(s *settingsUI) {
	icon := a.hostApp().taskMgrIcon
	note := "使用 OmniPlay 或四个平台的图标。窗口、任务栏和托盘立即更换，任务管理器在重启应用后更换"
	s.row("应用图标", note, func() {
		ui.Row(s.c.Key("appIcons")).Width(5 * 64).Shrink(0).Wrap().Children(func() {
			for i, preset := range appIcons {
				current := icon == nil && i == 0 || icon != nil && i > 0 && icon.preset == i
				label := fmt.Sprintf(tl(onOff(current, "%s图标（当前）", "%s图标")), tl(preset.name))
				b := ui.ButtonBase(s.c.Key(fmt.Sprintf("appIcon%d", i))).Column().Size(64, 62).Gap(4).Radius(10).
					AlignItems(ui.Center).Justify(ui.Center).Label(rawStr(label))
				switch {
				case current:
					b.Background(pal.accent.Alpha(0.14)).Border(1.5, pal.accent)
				case b.Hovered() || b.FocusVisible():
					b.Background(pal.press)
				}
				b.Children(func() {
					ui.Image(s.c, appIconBitmaps()[i]).Size(32, 32).Fit(ui.Contain)
					ui.Text(s.c, tl(preset.name)).FontSize(11).SingleLine().TextColor(onOff(current, pal.text, pal.muted))
				})
				if b.Clicked() && !current {
					a.pickAppIcon(i)
				}
			}
		})
	})
}

// syncDockIcon is kept for its callers; OmniPlay is Windows-only, where
// windows and the tray carry the icon and there is no Dock to sync.
func (a *app) syncDockIcon() {}
