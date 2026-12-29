package app

import (
	_ "embed"

	"github.com/egoist/mygo/ui"
)

// OmniPlay's scheme-B logo (superellipse, stacked frames, play triangle) in
// its two appearances: logo_light.png is the white-ground/black-frame cut
// for light surfaces, logo_dark.png the black-ground/white-frame cut for
// dark ones. logo.png is the dark cut, also the exe/tray static icon.
var (
	//go:embed logo.png
	logoPNG []byte
	//go:embed logo_light.png
	logoLightPNG []byte
	//go:embed logo_dark.png
	logoDarkPNG []byte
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
	logoDark    = mustDecodeBitmap(logoDarkPNG)
	logo        = logoDark
	douyinLogo  = mustDecodeBitmap(douyinLogoPNG)
	biliLogo    = mustDecodeBitmap(biliLogoPNG)
	youtubeLogo = mustDecodeBitmap(youtubeLogoPNG)
	tiktokLogo  = mustDecodeBitmap(tiktokLogoPNG)

	platBiliLogo   = mustDecodeBitmap(platBiliPNG)
	platDouyinLogo = mustDecodeBitmap(platDouyinPNG)
)

// omniLogo is the scheme-B logo for the current appearance: the light cut
// on light surfaces, the dark cut on dark ones.
func omniLogo(dark bool) *ui.Bitmap {
	if dark {
		return logoDark
	}
	return logoLight
}
