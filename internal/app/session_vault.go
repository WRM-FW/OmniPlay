package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"douyin/internal/bili"
	"douyin/internal/davsync"
	"douyin/internal/dy"
	"douyin/internal/securestore"
	"douyin/internal/tiktok"
	"douyin/internal/yt"
)

const (
	sessionVaultFormat     = davsync.SessionVaultFormat
	sessionVaultVersion    = davsync.SessionVaultVersion
	sessionVaultKDF        = davsync.SessionVaultKDF
	sessionVaultIterations = davsync.SessionVaultIterations

	sessionVaultMinPass  = davsync.SessionVaultMinPass
	sessionVaultMaxBytes = davsync.SessionVaultMaxBytes
)

var (
	// The extension stays .mydouyin-sessions so files exported before the
	// OmniPlay rename still open.
	sessionVaultFilters = []mygo.FileFilter{{Name: "OmniPlay 加密登录会话", Extensions: []string{"mydouyin-sessions", "json"}}}
)

type sessionVaultEnvelope = davsync.SessionVaultEnvelope
type sessionVaultPlatform = davsync.SessionVaultPlatform
type sessionVaultPayload = davsync.SessionVaultPayload

type sessionVaultUIState struct {
	open, isImport, busy bool
	errText, fileName    string
	password, confirm    string
	passBox, confirmBox  ui.Handle
	rawFile              []byte
	decrypted            *sessionVaultPayload
	items                []sessionVaultPlatform
	selected             map[string]bool
}

func (a *app) sessionVaultState() *sessionVaultUIState {
	return &a.sessionVault
}

func (st *sessionVaultUIState) wipe() { *st = sessionVaultUIState{} }
func (st *sessionVaultUIState) selectAll(on bool) {
	st.selected = make(map[string]bool, len(st.items))
	for _, it := range st.items {
		st.selected[it.ID] = on
	}
}

// isSessionVaultAllowedPath reports whether rel is one of the four
// platforms' session files. A vault or backup from before the OmniPlay
// trim may carry other modes' sessions; those are not taken in.
func isSessionVaultAllowedPath(rel string) bool {
	switch rel {
	case "Douyin/cookies.json", "Douyin/" + dy.LoginsFile,
		"Douyin/bilibili-session.json", "Douyin/bilibili-device.json", "Douyin/" + bili.AccountsFile,
		"Douyin/youtube-session.json", "Douyin/" + yt.AccountsFile,
		"TikTok/cookies.json":
		return true
	}
	return false
}

func sealSessionVault(items []sessionVaultPlatform, password string, now time.Time) ([]byte, error) {
	return davsync.SealSessionVault(items, password, now, appVersion())
}

func openSessionVault(raw []byte, password string) (sessionVaultPayload, error) {
	return davsync.OpenSessionVault(raw, password)
}

// profileDir is where settings.json and the platforms' session files live;
// configRoot is its parent, which TikTok's folder sits beside.
func (a *app) profileDir() string {
	if a.settingsFile == "" {
		return ""
	}
	return filepath.Dir(a.settingsFile)
}

func (a *app) configRoot() string {
	if dir := a.profileDir(); dir != "" {
		return filepath.Dir(dir)
	}
	return ""
}

// collectSessionVaultPlatforms is each signed-in platform's session files,
// grouped for the encrypted export. Only 哔哩哔哩 / YouTube / 抖音 / TikTok.
func (a *app) collectSessionVaultPlatforms() []sessionVaultPlatform {
	profileDir := a.profileDir()
	if profileDir == "" {
		return nil
	}
	configRoot := filepath.Dir(profileDir)
	readNonEmpty := func(p string) []byte {
		b, _ := securestore.ReadFile(p)
		if s := string(bytes.TrimSpace(b)); s != "" && s != "{}" && s != "[]" && s != "null" {
			return b
		}
		return nil
	}
	collectLocal := func(rels ...string) (fs []davsync.File) {
		for _, rel := range rels {
			if b := readNonEmpty(filepath.Join(profileDir, filepath.FromSlash(rel))); len(b) > 0 {
				fs = append(fs, davsync.File{Path: "Douyin/" + rel, Data: b})
			}
		}
		return fs
	}
	var out []sessionVaultPlatform
	push := func(id, name string, files []davsync.File) {
		if len(files) > 0 {
			out = append(out, sessionVaultPlatform{ID: id, Name: name, Files: files})
		}
	}
	douyin := collectLocal("cookies.json")
	if len(douyin) > 0 {
		if raw := douyinLoginsExport(configRoot); len(raw) > 0 {
			douyin = append(douyin, davsync.File{Path: "Douyin/" + dy.LoginsFile, Data: raw})
		}
	}
	push("douyin", "抖音", douyin)
	if files := collectLocal("bilibili-session.json"); len(files) > 0 {
		push("bilibili", "哔哩哔哩", append(files, collectLocal("bilibili-device.json", bili.AccountsFile)...))
	}
	if files := collectLocal("youtube-session.json"); len(files) > 0 {
		push("youtube", "YouTube", append(files, collectLocal(yt.AccountsFile)...))
	}
	if b := readNonEmpty(filepath.Join(configRoot, "TikTok", "cookies.json")); len(b) > 0 {
		push("tiktok", "TikTok", []davsync.File{{Path: "TikTok/cookies.json", Data: b}})
	} else if sysRoot, err := appUserConfigDir(); err == nil && filepath.Clean(sysRoot) == filepath.Clean(configRoot) {
		if raw, err := tiktok.ExportPersistedCookiesJSON(); err == nil && len(bytes.TrimSpace(raw)) > 0 {
			push("tiktok", "TikTok", []davsync.File{{Path: "TikTok/cookies.json", Data: raw}})
		}
	}
	return out
}

// collectSessionFiles is every platform's session files flat, as the
// WebDAV account backup and auto-sync carry them.
func (a *app) collectSessionFiles() []davsync.File {
	var out []davsync.File
	for _, p := range a.collectSessionVaultPlatforms() {
		out = append(out, p.Files...)
	}
	return out
}

// importSessionFiles puts session files from a vault, a WebDAV backup or
// auto-sync in place. Only the four platforms' paths are taken; account
// lists merge with this computer's, so no login here is dropped. A
// platform taken in has its in-memory state dropped or reloaded, so the
// next visit reads the imported session.
func (a *app) importSessionFiles(files []davsync.File) error {
	configRoot := a.configRoot()
	if configRoot == "" {
		return errors.New("找不到设置文件夹")
	}
	for _, f := range files {
		if !isSessionVaultAllowedPath(f.Path) || len(bytes.TrimSpace(f.Data)) == 0 {
			return errors.New("登录会话包含无效路径，已取消导入")
		}
	}
	files = davsync.MergeAccountLists(files, func(rel string) []byte {
		b, _ := securestore.ReadFile(filepath.Join(configRoot, filepath.FromSlash(rel)))
		return b
	})
	touched := map[string]bool{}
	for _, f := range files {
		if err := securestore.WriteFile(filepath.Join(configRoot, filepath.FromSlash(f.Path)), f.Data); err != nil {
			return err
		}
		touched[f.Path] = true
	}
	if touched["Douyin/cookies.json"] && a.c != nil {
		for _, f := range files {
			if f.Path != "Douyin/cookies.json" {
				continue
			}
			var cs []dy.Cookie
			if json.Unmarshal(f.Data, &cs) == nil {
				_ = a.c.SaveCookies(cs)
			}
		}
	}
	if touched["TikTok/cookies.json"] && a.tt != nil {
		_ = a.tt.ReloadCookies()
	}
	if (touched["Douyin/bilibili-session.json"] || touched["Douyin/"+bili.AccountsFile]) && a.bili != nil {
		a.biliClose()
	}
	if (touched["Douyin/youtube-session.json"] || touched["Douyin/"+yt.AccountsFile]) && a.yt != nil {
		a.ytClose()
	}
	return nil
}

// filterSessionVaultItems keeps only the four platforms' files, so a vault
// exported before the trim offers just what OmniPlay can take in.
func filterSessionVaultItems(items []sessionVaultPlatform) []sessionVaultPlatform {
	var out []sessionVaultPlatform
	for _, it := range items {
		var files []davsync.File
		for _, f := range it.Files {
			if isSessionVaultAllowedPath(f.Path) && len(bytes.TrimSpace(f.Data)) > 0 {
				files = append(files, f)
			}
		}
		if len(files) > 0 {
			out = append(out, sessionVaultPlatform{ID: it.ID, Name: it.Name, Files: files})
		}
	}
	return out
}

func (a *app) restoreSessionVaultPlatforms(items []sessionVaultPlatform, selected map[string]bool) (int, error) {
	var files []davsync.File
	chosen := 0
	for _, it := range filterSessionVaultItems(items) {
		if !selected[it.ID] {
			continue
		}
		files = append(files, it.Files...)
		chosen++
	}
	if chosen == 0 {
		return 0, errors.New("请至少选择一个平台")
	}
	if err := a.importSessionFiles(files); err != nil {
		return 0, err
	}
	return chosen, nil
}

func (a *app) openSessionVaultExport() {
	st := a.sessionVaultState()
	st.wipe()
	st.open, st.items = true, a.collectSessionVaultPlatforms()
	st.selectAll(true)
}
func (a *app) openSessionVaultImportPicker() {
	win := a.win
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: win, Title: tl("选择加密登录会话文件"), Filters: sessionVaultFilters})
		if err == nil && len(paths) == 0 {
			return
		}
		var raw []byte
		var name string
		if err == nil {
			name = filepath.Base(paths[0])
			if info, statErr := os.Stat(paths[0]); statErr == nil && info.Size() > sessionVaultMaxBytes {
				err = errors.New("这不是有效的 OmniPlay 加密登录会话文件")
			} else {
				raw, err = os.ReadFile(paths[0])
			}
		}
		a.post(func() {
			if err != nil {
				a.toast = "导入失败：" + err.Error()
			} else {
				st := a.sessionVaultState()
				st.wipe()
				st.open, st.isImport, st.fileName, st.rawFile = true, true, name, raw
			}
		})
	}()
}

func (a *app) runSessionVaultExport() {
	st := a.sessionVaultState()
	var picked []sessionVaultPlatform
	for _, it := range st.items {
		if st.selected[it.ID] {
			picked = append(picked, it)
		}
	}
	switch {
	case len(picked) == 0:
		st.errText = "请至少选择一个平台"
		return
	case len([]rune(st.password)) < sessionVaultMinPass:
		st.errText = fmt.Sprintf("加密密码至少需要 %d 位字符", sessionVaultMinPass)
		return
	case st.password != st.confirm:
		st.errText = "两次输入的密码不一致"
		return
	}
	st.busy, st.errText = true, ""
	pass, count, win, now := st.password, len(picked), a.win, time.Now()
	go func() {
		sealed, err := sealSessionVault(picked, pass, now)
		var dest string
		if err == nil {
			dest, err = mygo.Dialog.Save(mygo.SaveDialogOptions{
				Parent: win, Title: tl("导出加密登录会话"), Filters: sessionVaultFilters,
				DefaultPath: "OmniPlay-加密会话-" + now.Format("20060102-1504") + ".mydouyin-sessions",
			})
			if err == nil && dest != "" {
				err = os.WriteFile(dest, sealed, 0o600)
			}
		}
		a.post(func() {
			cur := a.sessionVaultState()
			cur.busy = false
			if err != nil {
				cur.errText = "导出失败：" + err.Error()
			} else if dest != "" {
				cur.wipe()
				a.toast = fmt.Sprintf("已加密导出 %d 个平台的登录会话", count)
			}
		})
	}()
}

func (a *app) sessionVaultSettingsRow(c *ui.Context, row func(string, string, func())) {
	row("加密登录会话", "独立于普通设置备份，强制密码加密导出或导入已选平台的登录会话（Cookies / Token），用于换机或重装迁移", func() {
		ui.Row(c).Gap(8).Children(func() {
			if ui.Button(c.Key("session-vault-export"), tl("导出加密登录会话")).Clicked() {
				a.openSessionVaultExport()
			}
			if ui.Button(c.Key("session-vault-import"), tl("导入加密登录会话")).Clicked() {
				a.openSessionVaultImportPicker()
			}
		})
	})
}

func (a *app) sessionVaultDialog(c *ui.Context) {
	st := a.sessionVaultState()
	if !st.open {
		return
	}
	width, _ := c.Size()
	title := onOff(st.isImport, "导入加密登录会话", "导出加密登录会话")
	ui.DialogBase(c.Key("session-vault-dialog"), &st.open, func(back, panel ui.Element) {
		back.Background(ui.RGBA(0, 0, 0, 0.5))
		panel.Width(min(440, width-32)).Padding(18, 20, 20, 20).Gap(10).Radius(fluentRadiusCard).Background(pal.popover).
			Border(1, pal.popoverBd).Shadow(0, 10, 30, -6, pal.cardShadow).Label(tl(title))
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, tl(title)).FontSize(16).FontWeight(boldWeight(700)).TextColor(pal.strong).Grow(1)
			if iconButton(c.Key("close-session-vault"), iconClose, 16, pal.muted, "关闭加密会话窗口").Clicked() {
				st.wipe()
			}
		})
		notice := func(msg string) {
			ui.Box(c).Padding(10, 12).Radius(fluentRadiusCard).Background(pal.hover).Border(1, pal.hairline).Children(func() { ui.Text(c, tl(msg)).FontSize(12).TextColor(pal.accent) })
		}
		passInput := func(key string, box *ui.Handle, val *string, placeholder, label string) {
			ui.Text(c, tl(label)).FontSize(12).FontWeight(boldWeight(600)).TextColor(pal.text)
			ui.Row(c.Key(key+"-wrap")).Height(34).PaddingX(10).Radius(8).AlignItems(ui.Center).Background(pal.searchTint).
				Border(1, onOff(c.Focused(*box), pal.focusBorder, pal.searchBorder)).Children(func() {
				ui.TextInputBase(c.Key(key), val).Bind(box).Grow(1).Password().Placeholder(tl(placeholder)).FontSize(12.5).Label(tl(label))
			})
		}
		checklist := func(header string) {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, tl(header)).FontSize(12.5).FontWeight(boldWeight(600)).TextColor(pal.text).Grow(1)
				if len(st.items) > 1 {
					if ui.Button(c.Key("sv-all"), tl("全选")).Clicked() {
						st.selectAll(true)
					}
					if ui.Button(c.Key("sv-none"), tl("取消全选")).Clicked() {
						st.selectAll(false)
					}
				}
			})
			if len(st.items) == 0 {
				ui.Text(c, tl("当前未检测到已登录的平台会话")).FontSize(12.5).TextColor(pal.muted)
			} else {
				ui.Scroll(c.Key("sv-platforms")).MaxHeight(170).Gap(6).Children(func() {
					for _, it := range st.items {
						checked := st.selected[it.ID]
						ui.Checkbox(c.Key("sv-item-"+it.ID), &checked, tl(it.Name))
						st.selected[it.ID] = checked
					}
				})
			}
		}
		footer := func(key, label string, disabled bool, onClick func()) {
			if st.errText != "" {
				ui.Text(c, tl(st.errText)).FontSize(12).TextColor(pal.accent).MaxLines(3)
			}
			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				if ui.Button(c.Key("sv-cancel"), tl("取消")).Clicked() {
					st.wipe()
				}
				if btn := ui.Button(c.Key(key), tl(label)); disabled {
					btn.Disabled(true)
				} else if btn.Clicked() {
					onClick()
				}
			})
		}
		if !st.isImport {
			notice("安全提示：登录会话等同于账号完整访问权限，请设置高强度密码并妥善保管导出文件，切勿分享给他人。")
			checklist("选择要导出的平台")
			passInput("sv-pass", &st.passBox, &st.password, "至少 8 位字符，用于加密会话包", "加密密码")
			passInput("sv-confirm", &st.confirmBox, &st.confirm, "再次输入密码确认", "确认密码")
			footer("sv-do-export", onOff(st.busy, "加密中…", "导出加密文件"), st.busy || len(st.items) == 0, a.runSessionVaultExport)
			return
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, rawStr(st.fileName)).FontSize(12.5).TextColor(pal.muted).SingleLine().Grow(1).Shrink(1).MinWidth(0)
			if !st.busy && ui.Button(c.Key("sv-repick"), tl("重新选择")).Clicked() {
				a.openSessionVaultImportPicker()
			}
		})
		notice("安全提示：仅导入你本人创建的加密会话文件；导入将替换所选平台当前的本地登录状态。")
		if st.decrypted == nil {
			passInput("sv-dec-pass", &st.passBox, &st.password, "输入导出时设置的密码", "解密密码")
			footer("sv-do-decrypt", onOff(st.busy, "解密中…", "解密查看"), st.busy, func() {
				if st.password == "" {
					st.errText = "请输入解密密码"
					return
				}
				st.busy, st.errText = true, ""
				raw, pass := st.rawFile, st.password
				go func() {
					payload, err := openSessionVault(raw, pass)
					a.post(func() {
						cur := a.sessionVaultState()
						cur.busy = false
						if err != nil {
							cur.errText = err.Error()
						} else {
							payload.Items = filterSessionVaultItems(payload.Items)
							cur.password, cur.decrypted, cur.items = "", &payload, payload.Items
							cur.selectAll(true)
						}
					})
				}()
			})
			return
		}
		ui.Text(c, tl(fmt.Sprintf("导出于 %s（%s）", st.decrypted.ExportedAt.Local().Format("2006-01-02 15:04"), st.decrypted.Platform))).FontSize(12).TextColor(pal.muted)
		checklist("选择要导入的平台")
		footer("sv-do-import", "导入所选平台", false, func() {
			if n, err := a.restoreSessionVaultPlatforms(st.items, st.selected); err != nil {
				st.errText = err.Error()
			} else {
				st.wipe()
				a.toast = fmt.Sprintf("已导入 %d 个平台的登录会话", n)
			}
		})
	})
	if !st.open {
		st.wipe()
	}
}
