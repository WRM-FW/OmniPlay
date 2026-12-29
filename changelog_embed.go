package main

import "douyin/internal/app"

// OmniPlay keeps no CHANGELOG.md yet; the in-app 历史更新日志 viewer shows
// this short note for the first release instead.
const embeddedChangelog = `## 0.1.0

- OmniPlay 首个版本：Windows 桌面端，聚合主页加哔哩哔哩、YouTube、抖音、TikTok 四个平台。
- 暂无自动更新，新版本请到 GitHub 手动下载安装；设置和登录都会保留。
`

func init() {
	app.SetEmbeddedChangelog(embeddedChangelog)
}
