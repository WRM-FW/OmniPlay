# OmniPlay

Windows-only Go desktop app: aggregate home + 哔哩哔哩 / YouTube / 抖音 / TikTok.
Derived from margbug01/MyDouyin (Apache-2.0, see NOTICE); other modes and
platforms were removed — do not re-add them.

## Facts

- Name/identifier/version: `mygo.json` — OmniPlay, `dev.wrmfw.omniplay`, 0.1.2.
- No automatic updates and no sponsor links; new versions are manual downloads
  from GitHub Releases (WRM-FW/OmniPlay).
- Logo is scheme B (superellipse stacked frames + play triangle), light cut
  only: `resources/icon.{svg,png,ico}` and `icon-light.{png,ico}`; it is the
  exe/tray static icon and the in-app logo.
- UI: Windows 11 Fluent (Mica/Acrylic, Segoe UI Variable, system accent and
  light/dark), NavigationView-style left rail: 主页 / 哔哩哔哩 / YouTube /
  抖音 / TikTok.

## Build & verify

- Go 1.27.3. Cross-compile check: `GOOS=windows GOARCH=amd64 go build -o OmniPlay.exe .`
- Packaged build with embedded icon: `scripts/build-windows.ps1` (MyGo).
- Run targeted tests for touched packages; before merging shared
  `internal/app` changes run `go test -short . ./internal/...` and
  `GOOS=windows GOARCH=amd64 go vet` on touched packages.
