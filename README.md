<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="resources/icon-dark.png">
    <source media="(prefers-color-scheme: light)" srcset="resources/icon-light.png">
    <img src="resources/icon-dark.png" width="160" alt="OmniPlay">
  </picture>
</p>

<h1 align="center">OmniPlay</h1>

<p align="center">Windows 11 原生四平台聚合客户端：哔哩哔哩 · YouTube · 抖音 · TikTok</p>

左侧 NavigationView 依次是主页、哔哩哔哩、YouTube、抖音、TikTok、设置。界面为 Windows 11 Fluent 风格：Mica 材质、Segoe UI Variable 字体、跟随系统深浅色与强调色。

## 功能

- **聚合主页**（默认启动页）：四平台推荐混合信息流、聚合搜索、来源筛选、继续观看；某平台未登录或请求失败时只缺该平台。点卡片进入对应平台播放，返回保留滚动位置与筛选。
- **哔哩哔哩**：推荐/动态/热门/排行榜/番剧/直播，弹幕、评论、收藏与稍后再看、多账号、下载。见[哔哩哔哩指南](guides/bilibili.md)。
- **YouTube**：首页/探索/订阅/直播/我的，字幕与多语言音轨、频道订阅。见 [YouTube 指南](guides/youtube.md)。
- **抖音 / TikTok**：原生短视频流、直播、评论，两个平台会话与代理隔离。见[抖音与 TikTok 指南](guides/douyin-tiktok.md)。
- **通用**：四平台间分屏与独立副窗口、小窗播放、托盘、AI 字幕、下载管理、外部播放器。见[全局功能与快捷键](guides/global-and-shortcuts.md)。

单平台页保持各平台完整体验，聚合主页不替代它们；设置里可改默认启动页。

## 系统要求

Windows 11（64 位）。Mica 材质需要 Windows 11 22H2 或更高版本，低版本自动降级为纯色背景。

## 快捷键

| 快捷键 | 页面 |
| --- | --- |
| `Ctrl+1` | 主页（聚合） |
| `Ctrl+2` | 哔哩哔哩 |
| `Ctrl+3` | YouTube |
| `Ctrl+4` | 抖音 |
| `Ctrl+5` | TikTok |

其余快捷键见[全局功能与快捷键](guides/global-and-shortcuts.md)，均可在设置中改绑。

## 构建

需要 Go 1.27.3。在 Windows 上构建，或交叉编译：

```powershell
$env:GOOS = "windows"; $env:GOARCH = "amd64"
go build -o OmniPlay.exe .
```

产物为当前目录下的 `OmniPlay.exe`。带嵌入图标的打包构建（读取 `mygo.json` 与 `resources/` 下的方案 B 图标）：

```powershell
./scripts/build-windows.ps1 -Arch amd64
```

## 数据与隐私

设置、登录会话、观看历史与下载只保存在本机，不上传。OmniPlay 无遥测、无统计上报；网络请求只发往四个平台本身、你配置的代理，以及你主动启用的 WebDAV 同步与 AI 字幕接口。暂无自动更新，新版本请到 [GitHub Releases](https://github.com/WRM-FW/OmniPlay/releases) 手动下载，覆盖安装保留设置和登录。

## 来源与致谢

OmniPlay 是在原项目 [margbug01/MyDouyin](https://github.com/margbug01/MyDouyin) 的 Apache-2.0 代码基础上的精简复刻：只保留 Windows 桌面端与哔哩哔哩、YouTube、抖音、TikTok 四个平台，删除其余模式与非 Windows 端，新增聚合主页与 Windows 11 Fluent UI。原作者与第三方组件的归属见 [NOTICE](NOTICE)，许可见 [LICENSE](LICENSE)（Apache License 2.0）。

OmniPlay 与哔哩哔哩、YouTube、抖音、TikTok 及其运营方无官方关联；各平台名称与商标归其权利人所有。账号与内容的使用须遵守各平台服务条款。
