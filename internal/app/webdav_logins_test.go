package app

import (
	"bytes"
	"douyin/internal/davsync"
	"douyin/internal/davsync/davtest"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// 上传备份 with an account passphrase seals this computer's logins beside
// its settings; another computer, or one whose settings were lost, restores
// them with the logins a phone added, platform by platform (#779). The
// passphrase stays in webdav.json.
func TestWebDAVLoginsRoundTrip(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	root, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "Douyin")
	for name, data := range map[string]string{
		"settings.json":         `{"autoNext":true}`,
		"bilibili-session.json": "bili-desktop",
		"cookies.json":          "dy-desktop",
	} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	dav := davtest.New("/dav/")
	srv := httptest.NewServer(dav)
	defer srv.Close()
	const pass = "correct horse"
	cfg := webdavConfig{URL: srv.URL + "/dav/", Dir: "home", User: davtest.User, Password: davtest.Password, Passphrase: pass}

	from := withRoots(&app{pages: []*page{stub("推荐", 1)}})
	from.loadSettings(filepath.Join(dir, "settings.json"))
	from.backup.dav = cfg
	from.posted = make(chan func(), 1)
	from.webdavUpload()
	select {
	case done := <-from.posted:
		done()
	case <-time.After(30 * time.Second):
		t.Fatal("the upload never finished")
	}
	if !strings.Contains(from.toast, "登录账号已加密上传") {
		t.Fatalf("upload toast %q", from.toast)
	}
	sealed, ok := dav.File("/dav/home/" + davsync.AccountsName)
	backup, _ := dav.File("/dav/home/" + webdavBackupName)
	saved, _ := os.ReadFile(from.settingsFile)
	if !ok || bytes.Contains(sealed, []byte("bili-desktop")) {
		t.Fatalf("the logins went up in the clear, or not at all: %q", sealed)
	}
	for _, b := range [][]byte{sealed, backup, saved} {
		if bytes.Contains(b, []byte(pass)) {
			t.Fatalf("the passphrase left webdav.json: %q", b)
		}
	}

	// The phone uploads a login for the removed TikTok mode and a newer
	// Douyin one; the TikTok login is ignored, not restored.
	phone := davsync.Client{Config: davsync.Config{URL: cfg.URL, Dir: cfg.Dir, User: cfg.User, Password: cfg.Password}, HTTP: srv.Client()}
	if _, err := phone.UploadAccounts(t.Context(), []davsync.File{
		{Path: "TikTok/cookies.json", Data: []byte("tt-phone")},
		{Path: "Douyin/cookies.json", Data: []byte("dy-phone")},
	}, "android", pass, time.Now()); err != nil {
		t.Fatal(err)
	}

	to := settingsApp(t, `{"autoNext":false}`)
	toDir := filepath.Dir(to.settingsFile)
	os.WriteFile(filepath.Join(toDir, "youtube-session.json"), []byte("yt-own"), 0o600)
	got, err := davClient{cfg: cfg, http: srv.Client()}.downloadAll(t.Context(), pass)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := to.restoreWebDAVBundle(got); err != nil {
		t.Fatal(err)
	}
	if !to.current().AutoNext {
		t.Fatal("the settings were not restored")
	}
	for name, want := range map[string]string{
		"bilibili-session.json": "bili-desktop",
		"cookies.json":          "dy-phone",
		"youtube-session.json":  "yt-own", // not in the backup: this computer's stays
	} {
		if b, _ := os.ReadFile(filepath.Join(toDir, name)); string(b) != want {
			t.Errorf("%s = %q, want %q", name, b, want)
		}
	}

	// Without the passphrase the settings come back and the logins wait.
	locked, err := davClient{cfg: webdavConfig{URL: cfg.URL, Dir: cfg.Dir, User: cfg.User, Password: cfg.Password}, http: srv.Client()}.downloadAll(t.Context(), "")
	if err != nil || !locked.loginsLocked || len(locked.logins) > 0 || len(locked.settings) == 0 {
		t.Fatalf("without a passphrase: locked=%v logins=%d settings=%d err=%v", locked.loginsLocked, len(locked.logins), len(locked.settings), err)
	}

	if b, err := os.ReadFile(filepath.Join(filepath.Dir(toDir), "TikTok", "cookies.json")); !os.IsNotExist(err) {
		t.Errorf("TikTok cookies restored = %q (err %v), want none: the mode is removed", b, err)
	}

	// A folder only a phone uploaded to restores its logins alone.
	phone.Dir = "phone"
	if _, err := phone.UploadAccounts(t.Context(), []davsync.File{{Path: "Douyin/bilibili-session.json", Data: []byte("bili-phone")}}, "android", pass, time.Now()); err != nil {
		t.Fatal(err)
	}
	only := cfg
	only.Dir = "phone"
	got, err = davClient{cfg: only, http: srv.Client()}.downloadAll(t.Context(), pass)
	if err != nil || len(got.settings) != 0 {
		t.Fatalf("logins alone: settings=%d err=%v", len(got.settings), err)
	}
	if _, _, err := to.restoreWebDAVBundle(got); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(toDir, "bilibili-session.json")); string(b) != "bili-phone" || !to.current().AutoNext {
		t.Fatalf("logins-only restore: %q autoNext=%v", b, to.current().AutoNext)
	}
}
