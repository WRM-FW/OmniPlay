package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	mygonetproxy "github.com/egoist/mygo/netproxy"
	"github.com/egoist/mygo/ui"

	"douyin/internal/aisub"
	"douyin/internal/davsync"
	"douyin/internal/securestore"
)

// A settings backup (#189) is settings.json in an envelope that says what it
// is, so 导入设置 and 从云端恢复 refuse any other file and a newer format.
// OmniPlay on Windows writes and reads it.
const (
	settingsBackupFormat  = "mydouyin-settings"
	settingsBackupVersion = 1
	// The cloud file names keep their mydouyin- prefix so a folder backed
	// up before the OmniPlay rename still restores.
	webdavBackupName = "mydouyin-settings.json"
	webdavProbeName  = "mydouyin-test.json" // 测试连接 puts it and takes it away
	webdavTimeout    = 30 * time.Second
)

type backupFile struct {
	Format     string          `json:"format"`
	Version    int             `json:"version"`
	ExportedAt time.Time       `json:"exportedAt"`
	Platform   string          `json:"platform"` // GOOS/GOARCH of the computer it came from
	AppVersion string          `json:"appVersion"`
	Settings   json.RawMessage `json:"settings"`
	BiliFilter json.RawMessage `json:"biliFilter,omitempty"` // B 站's 屏蔽管理, kept in a file of its own (#1678)
}

// keepLocal puts into s from's fields that belong to one computer: secrets,
// the mode it is in, and what fits only its network, GPU and LAN. A backup
// takes them from the zero settings, so it carries none of them; a restore
// takes them from this computer's, so it changes none of them.
func (s *settings) keepLocal(from settings) {
	s.Mode = from.Mode
	s.ExtPlayerPath = from.ExtPlayerPath
	s.DownloadDir = from.DownloadDir
	s.ProxyURL = from.ProxyURL
	s.TaskMgrName = from.TaskMgrName
	s.TaskMgrBranchName = from.TaskMgrBranchName
	var cfg, local aisub.Config
	if s.AISub != nil {
		cfg = *s.AISub
	}
	if from.AISub != nil {
		local = *from.AISub
	}
	cfg.APIKey, cfg.LLMAPIKey = local.APIKey, local.LLMAPIKey
	cfg.DownloadDir = local.DownloadDir
	s.AISub = nil
	if !cfg.IsZero() {
		s.AISub = &cfg
	}
}

// settingsBackupJSON is the settings as they are now, as a backup.
func (a *app) settingsBackupJSON(now time.Time) ([]byte, error) {
	s := a.current()
	s.keepLocal(settings{})
	raw, err := json.Marshal(s)
	if err != nil {
		return nil, err
	}
	return json.MarshalIndent(backupFile{
		Format:     settingsBackupFormat,
		Version:    settingsBackupVersion,
		ExportedAt: now,
		Platform:   runtime.GOOS + "/" + runtime.GOARCH,
		AppVersion: appVersion(),
		Settings:   raw,
		BiliFilter: a.biliFilterBackup(),
	}, "", "  ")
}

// parseSettingsBackup reads a backup: its settings over the defaults, so a
// setting newer than the backup starts as on a first launch.
func parseSettingsBackup(b []byte) (backupFile, settings, error) {
	var bk backupFile
	if err := json.Unmarshal(b, &bk); err != nil || bk.Format != settingsBackupFormat || bk.Version < 1 {
		return bk, settings{}, errors.New("这不是 OmniPlay 的设置备份")
	}
	if bk.Version > settingsBackupVersion {
		return bk, settings{}, errors.New("备份来自更新版本的 OmniPlay，请先更新再恢复")
	}
	s := defaultSettings
	if len(bk.Settings) == 0 || string(bk.Settings) == "null" || json.Unmarshal(bk.Settings, &s) != nil {
		return bk, settings{}, errors.New("备份里的设置读不出来，文件可能损坏了")
	}
	return bk, s, nil
}

// restoreSettings replaces the settings with backup b's, but for this
// computer's own (keepLocal), and puts them in place.
func (a *app) restoreSettings(b []byte) (backupFile, error) {
	bk, s, err := parseSettingsBackup(b)
	if err != nil {
		return bk, err
	}
	if a.settingsFile == "" {
		return bk, errors.New("找不到设置文件夹")
	}
	s.keepLocal(a.current())
	// A write queued for the settings before must not land over the restored.
	if err := a.flushSettings(); err != nil {
		return bk, err
	}
	if err := writeSettings(a.settingsFile, &s); err != nil {
		return bk, err
	}
	page := a.backup // the WebDAV fields as typed, not as last saved
	a.loadSettings(a.settingsFile)
	a.backup = page
	if len(bk.BiliFilter) > 0 {
		return bk, a.restoreBiliFilter(bk.BiliFilter)
	}
	return bk, nil
}

// webdavConfig is the WebDAV folder 云备份 goes to and its account. It is
// kept in a file of its own, readable by this user only, and never in
// settings.json, so no backup carries it.
type webdavConfig struct {
	URL string `json:"url"` // the folder, as https://dav.jianguoyun.com/dav/OmniPlay/
	// Dir is a folder under URL, as home or omniplay/office, so each
	// computer can keep its own backup (#292); "" backs up into URL itself.
	Dir      string `json:"dir,omitempty"`
	User     string `json:"user"`
	Password string `json:"password"`
	// Passphrase seals the logins into davsync.AccountsName (#779); ""
	// keeps them off the server.
	Passphrase string `json:"passphrase,omitempty"`
	AutoSync   bool   `json:"autoSync,omitempty"` // webdavSync
}

func webdavFile(settingsFile string) string {
	if settingsFile == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(settingsFile), "webdav.json")
}

func loadWebDAV(path string) webdavConfig {
	var cfg webdavConfig
	if b, err := securestore.ReadFile(path); err == nil {
		json.Unmarshal(b, &cfg) // a damaged file leaves the fields empty
	}
	return cfg
}

func saveWebDAV(path string, cfg webdavConfig) error {
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return securestore.WriteFile(path, b)
}

// davClient talks to the WebDAV folder of cfg; http nil uses the system proxy.
type davClient struct {
	cfg  webdavConfig
	http *http.Client
}

func (d davClient) dav() davsync.Client {
	client := d.http
	if client == nil {
		client = &http.Client{Transport: mygonetproxy.Transport().Clone()}
	}
	return davsync.Client{Config: davsync.Config{URL: d.cfg.URL, Dir: d.cfg.Dir, User: d.cfg.User, Password: d.cfg.Password}, HTTP: client}
}

type davBackupBundle struct {
	logins       []davsync.File // opened from davsync.AccountsName
	loginsLocked bool           // the folder has sealed logins, and no passphrase was given
	settings     []byte
}

func (d davClient) upload(ctx context.Context, data []byte) error {
	return d.uploadBundle(ctx, davBackupBundle{settings: data})
}

func (d davClient) uploadBundle(ctx context.Context, bundle davBackupBundle) error {
	dav := d.dav()
	dir, err := dav.Collection(ctx, true)
	if err != nil {
		return err
	}
	return dav.Put(ctx, dir.JoinPath(webdavBackupName), bundle.settings)
}

func (d davClient) download(ctx context.Context) ([]byte, error) {
	bundle, err := d.downloadBundle(ctx)
	if err != nil {
		return nil, err
	}
	return bundle.settings, nil
}

func (d davClient) downloadBundle(ctx context.Context) (davBackupBundle, error) {
	dav := d.dav()
	dir, err := dav.Collection(ctx, false)
	if err != nil {
		return davBackupBundle{}, err
	}
	settingsData, ok, err := dav.GetOptional(ctx, dir.JoinPath(webdavBackupName), 1<<20)
	if err != nil {
		return davBackupBundle{}, err
	}
	if !ok {
		return davBackupBundle{}, davsync.ErrNoBackup
	}
	return davBackupBundle{settings: settingsData}, nil
}

// downloadAll is 从云端恢复's download: the settings bundle, and the
// logins pass opens. Either alone is a backup to restore.
func (d davClient) downloadAll(ctx context.Context, pass string) (davBackupBundle, error) {
	bundle, err := d.downloadBundle(ctx)
	if err != nil && !errors.Is(err, davsync.ErrNoBackup) {
		return davBackupBundle{}, err
	}
	acc, ok, accErr := d.dav().DownloadAccounts(ctx, pass)
	switch {
	case errors.Is(accErr, davsync.ErrNeedPassphrase) && err == nil:
		bundle.loginsLocked = true
	case accErr != nil:
		return davBackupBundle{}, accErr
	case ok:
		bundle.logins = acc.Files
	}
	if err != nil && len(bundle.logins) == 0 {
		return davBackupBundle{}, err
	}
	return bundle, nil
}

func localFileExists(path string) bool {
	if path == "" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func (a *app) webdavBackupBundle(now time.Time) (davBackupBundle, error) {
	data, err := a.settingsBackupJSON(now)
	if err != nil {
		return davBackupBundle{}, err
	}
	return davBackupBundle{settings: data}, nil
}

// restoreWebDAVBundle puts what the folder held in place: the settings,
// then the logins, platform by platform, a platform they lack keeping
// this computer's own. The bool says logins came with it.
func (a *app) restoreWebDAVBundle(bundle davBackupBundle) (backupFile, bool, error) {
	var bk backupFile
	if len(bundle.settings) > 0 {
		var err error
		if bk, err = a.restoreSettings(bundle.settings); err != nil {
			return bk, false, err
		}
	}
	if len(bundle.logins) > 0 {
		if err := a.importSessionFiles(bundle.logins); err != nil {
			return bk, false, err
		}
	}
	return bk, len(bundle.logins) > 0, nil
}

// backupState is the settings' 备份 page: the WebDAV fields being edited,
// and the action running.
type backupState struct {
	dav, saved                       webdavConfig
	urlBox, dirBox, userBox, passBox ui.Handle
	phraseBox                        ui.Handle
	busy                             string // the key of the action running; "" for none
}

// saveWebDAV keeps the WebDAV fields as typed, when they changed.
func (a *app) saveWebDAV() error {
	b := &a.backup
	path := webdavFile(a.settingsFile)
	if path == "" || b.dav == b.saved {
		return nil
	}
	if err := saveWebDAV(path, b.dav); err != nil {
		return fmt.Errorf("WebDAV 设置没存上：%w", err)
	}
	b.saved = b.dav
	return nil
}

func restoredNote(bk backupFile) string {
	return fmt.Sprintf("（备份于 %s，来自 %s）", bk.ExportedAt.Local().Format("2006-01-02 15:04"), bk.Platform)
}

var backupFilters = []mygo.FileFilter{{Name: "OmniPlay 设置备份", Extensions: []string{"json"}}}

func (a *app) exportSettings() {
	now := time.Now()
	data, err := a.settingsBackupJSON(now)
	if err != nil {
		a.backup.busy, a.toast = "", "导出失败："+err.Error()
		return
	}
	win := a.win
	go func() {
		dest, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      win,
			Title:       tl("导出设置"),
			DefaultPath: "OmniPlay-设置备份-" + now.Format("20060102-1504") + ".json",
			Filters:     backupFilters,
		})
		if err == nil && dest != "" {
			err = os.WriteFile(dest, data, 0o644)
		}
		a.post(func() {
			a.backup.busy = ""
			switch {
			case err != nil:
				a.toast = "导出失败：" + err.Error()
			case dest != "":
				a.toast = "已导出设置"
			}
		})
	}()
}

func (a *app) importSettings() {
	win := a.win
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: win, Title: tl("导入设置"), Filters: backupFilters})
		var data []byte
		if err == nil && len(paths) > 0 {
			data, err = os.ReadFile(paths[0])
		}
		a.post(func() {
			a.backup.busy = ""
			if err == nil && data != nil {
				var bk backupFile
				if bk, err = a.restoreSettings(data); err == nil {
					a.toast = "已导入设置" + restoredNote(bk)
				}
			}
			if err != nil {
				a.toast = "导入失败：" + err.Error()
			}
		})
	}()
}

// webdavRun saves the WebDAV fields and runs work on the folder off the UI
// goroutine, then done with its outcome on it.
func (a *app) webdavRun(work func(context.Context, davClient) (davBackupBundle, error), done func(davBackupBundle, error)) {
	if err := a.saveWebDAV(); err != nil {
		a.backup.busy, a.toast = "", err.Error()
		return
	}
	d := davClient{cfg: a.backup.dav}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), webdavTimeout)
		b, err := work(ctx, d)
		cancel()
		a.post(func() {
			a.backup.busy = ""
			done(b, err)
		})
	}()
}

func (a *app) webdavTest() {
	a.webdavRun(func(ctx context.Context, d davClient) (davBackupBundle, error) {
		return davBackupBundle{}, d.dav().Check(ctx)
	}, func(_ davBackupBundle, err error) {
		a.toast = "WebDAV 连接正常"
		if err != nil {
			a.toast = "连接失败：" + err.Error()
		}
	})
}

func (a *app) webdavUpload() {
	bundle, err := a.webdavBackupBundle(time.Now())
	if err != nil {
		a.backup.busy, a.toast = "", "上传失败："+err.Error()
		return
	}
	pass := a.backup.dav.Passphrase
	sessions := a.collectSessionFiles()
	if pass != "" && len([]rune(pass)) < davsync.MinPassphrase {
		a.backup.busy, a.toast = "", fmt.Sprintf("上传失败：账号口令至少 %d 个字符", davsync.MinPassphrase)
		return
	}
	var logins int
	a.webdavRun(func(ctx context.Context, d davClient) (davBackupBundle, error) {
		if err := d.uploadBundle(ctx, bundle); err != nil || pass == "" {
			return davBackupBundle{}, err
		}
		logins, err = d.dav().UploadAccounts(ctx, sessions, runtime.GOOS+"/"+runtime.GOARCH, pass, time.Now())
		return davBackupBundle{}, err
	}, func(_ davBackupBundle, err error) {
		switch {
		case err != nil:
			a.toast = "上传失败：" + err.Error()
		case logins > 0:
			a.toast = "已上传设置备份，登录账号已加密上传"
		default:
			a.toast = "已上传设置备份到 WebDAV"
		}
	})
}

func (a *app) webdavRestore() {
	win := a.win
	pass := a.backup.dav.Passphrase
	detail := "登录信息、密钥、代理和这台电脑专属的设置不会变。"
	if pass != "" {
		detail = "云端加密备份里的登录账号会按平台替换这里的，备份里没有的平台保持不变；密钥、代理和这台电脑专属的设置不会变。"
	}
	go func() {
		r, err := mygo.Dialog.Message(mygo.MessageOptions{
			Parent:       win,
			Type:         mygo.MessageWarning,
			Message:      tl("用云端的备份替换现在的设置？"),
			Detail:       tl(detail),
			Buttons:      []string{"恢复", "取消"},
			CancelButton: 1,
		})
		a.post(func() {
			if err != nil || r.Button != 0 {
				a.backup.busy = ""
				return
			}
			a.webdavRun(func(ctx context.Context, d davClient) (davBackupBundle, error) {
				return d.downloadAll(ctx, pass)
			}, func(b davBackupBundle, err error) {
				var bk backupFile
				if err == nil {
					bk, _, err = a.restoreWebDAVBundle(b)
				}
				if err != nil {
					a.toast = "恢复失败：" + err.Error()
					return
				}
				switch {
				case len(b.settings) == 0:
					a.toast = "已从云端恢复登录账号"
				case len(b.logins) > 0:
					a.toast = "已从云端恢复设置和登录账号" + restoredNote(bk)
				case b.loginsLocked:
					a.toast = "已从云端恢复设置；云端还有加密的登录账号，填上账号口令再恢复一次即可"
				default:
					a.toast = "已从云端恢复设置" + restoredNote(bk)
				}
			})
		})
	}()
}

// backupInlineRows renders the compact backup & WebDAV rows in 设置 → 通用 (#189).
func (a *app) backupInlineRows(c *ui.Context, row func(string, string, func()), disclosure func(string, string, string, string, bool, *bool, func())) {
	b := &a.backup
	button := func(key, label, doing string, run func()) {
		btn := ui.Button(c.Key(key), tl(onOff(b.busy == key, doing, label)))
		if b.busy != "" {
			btn.Disabled(true)
		} else if btn.Clicked() {
			b.busy = key
			run()
		}
	}
	input := func(key string, box *ui.Handle, text *string, placeholder, label string, password bool) {
		ui.Row(c.Key(key+"-wrap")).Width(220).Height(32).PaddingX(10).Radius(8).AlignItems(ui.Center).
			Background(pal.searchTint).Border(1, onOff(c.Focused(*box), pal.focusBorder, pal.searchBorder)).Children(func() {
			in := ui.TextInputBase(c.Key(key), text).Bind(box).Grow(1).Placeholder(tl(placeholder)).FontSize(12.5).Label(tl(label))
			if password {
				in.Password()
			}
		})
	}
	row("本地设置文件", "跨平台导出或导入配置（不含登录信息、密钥和代理）", func() {
		ui.Row(c).Gap(8).Children(func() {
			button("export", "导出", "导出中…", a.exportSettings)
			button("import", "导入", "导入中…", a.importSettings)
		})
	})
	davReady := strings.TrimSpace(b.dav.URL) != ""
	segs, _ := davsync.DirSegments(b.dav.Dir)
	davPill := onOff(davReady, "已配置", "未配置")
	disclosure("webdav", "WebDAV 云同步", "通过坚果云等网盘在电脑间同步设置与登录账号", davPill, davReady, &a.settingsDAVOpen, func() {
		a.webdavPresetRow(c, row)
		row("地址", "网盘里的文件夹，如坚果云 https://dav.jianguoyun.com/dav/OmniPlay/", func() {
			input("davURL", &b.urlBox, &b.dav.URL, "https://...", "WebDAV 地址", false)
		})
		row("目录", "地址下的子文件夹，如 home、omniplay/office；自动同步的设备要填同一个，留空就存在地址里", func() {
			input("davDir", &b.dirBox, &b.dav.Dir, "留空", "WebDAV 目录", false)
		})
		row("用户名", "", func() {
			input("davUser", &b.userBox, &b.dav.User, "用户名", "WebDAV 用户名", false)
		})
		row("密码", "坚果云填第三方应用密码；只存在这台电脑上，不进备份", func() {
			input("davPass", &b.passBox, &b.dav.Password, "密码", "WebDAV 密码", true)
		})
		row("账号口令", "填了才会把登录账号加密（AES-256-GCM）后一起上传和恢复，其他电脑填同一个口令就能互相恢复；只存在这台电脑上，不进备份，忘了就解不开", func() {
			input("davPassphrase", &b.phraseBox, &b.dav.Passphrase, "留空不同步账号", "账号口令", true)
		})
		a.webdavSyncRows(c, row, button)
		row("手动备份", strings.Join(append(segs, webdavBackupName), "/"), func() {
			ui.Row(c).Gap(8).Children(func() {
				button("davTest", "测试连接", "连接中…", a.webdavTest)
				button("davUpload", "上传备份", "上传中…", a.webdavUpload)
				button("davRestore", "从云端恢复", "恢复中…", a.webdavRestore)
			})
		})
	})
}
