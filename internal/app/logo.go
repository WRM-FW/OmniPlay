package app

import (
	_ "embed"

	"github.com/egoist/mygo/ui"
)

// OmniPlay's scheme-B logo (superellipse, stacked frames, play triangle),
// light cut only (white ground, black frame) — the exe/tray static icon and
// the in-app logo in both appearances. Platform logos are the official
// app icons.
var (
	//go:embed logo.png
	logoPNG []byte
	//go:embed logo_light.png
	logoLightPNG []byte
	//go:embed douyin_logo.png
	douyinLogoPNG []byte
	//go:embed bili_logo.png
	biliLogoPNG []byte
	//go:embed youtube_logo.png
	youtubeLogoPNG []byte
	//go:embed tiktok_logo.png
	tiktokLogoPNG []byte
	//go:embed plat_bili.png
	platBiliPNG []byte
	//go:embed plat_douyin.png
	platDouyinPNG []byte
)

func mustDecodeBitmap(data []byte) *ui.Bitmap {
	b, err := ui.DecodeBitmap(data)
	if err != nil {
		panic(err)
	}
	return b
}

var (
	logoLight   = mustDecodeBitmap(logoLightPNG)
	logo        = logoLight
	douyinLogo  = mustDecodeBitmap(douyinLogoPNG)
	biliLogo    = mustDecodeBitmap(biliLogoPNG)
	youtubeLogo = mustDecodeBitmap(youtubeLogoPNG)
	tiktokLogo  = mustDecodeBitmap(tiktokLogoPNG)

	platBiliLogo   = mustDecodeBitmap(platBiliPNG)
	platDouyinLogo = mustDecodeBitmap(platDouyinPNG)
)

// omniLogo is the scheme-B light-cut logo, used on every surface.
func omniLogo(dark bool) *ui.Bitmap { return logoLight }
