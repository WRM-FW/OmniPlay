package app

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"douyin/internal/aisub"
	"douyin/internal/davsync"
)

func writeVaultKV(t *testing.T, dir string, kv ...string) {
	t.Helper()
	_ = os.MkdirAll(dir, 0o700)
	for i := 0; i < len(kv); i += 2 {
		if err := os.WriteFile(filepath.Join(dir, kv[i]), []byte(kv[i+1]), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSessionVaultRoundTripAndSelectiveImport(t *testing.T) {
	t.Parallel()
	srcDir := filepath.Join(t.TempDir(), "Douyin")
	src := settingsApp(t, `{"autoNext":true}`)
	src.settingsFile = filepath.Join(srcDir, "settings.json")
	writeVaultKV(t, srcDir,
		"settings.json", `{"autoNext":true}`, "cookies.json", `[{"name":"sid","value":"dy-secret"}]`,
		"bilibili-session.json", `{"sess":"bili-secret"}`, "bilibili-device.json", `{"buvid":"bili-dev"}`,
		"youtube-session.json", `{"sess":"yt-secret"}`,
		// Leftovers from before the OmniPlay trim are not collected.
		"hongguo-session.json", `{"token":"hg-secret"}`, "renren-session.json", `{"token":"rr-secret"}`,
		"myplug-session.json", `{"token":"plug-secret"}`, "webdav.json", `{"password":"webdav-secret"}`,
	)
	writeVaultKV(t, filepath.Join(filepath.Dir(srcDir), "TikTok"),
		"cookies.json", `[{"name":"sid","value":"tt-secret"}]`,
	)
	items := src.collectSessionVaultPlatforms()
	byID := map[string]bool{}
	for _, it := range items {
		byID[it.ID] = true
	}
	for _, want := range []string{"douyin", "bilibili", "youtube", "tiktok"} {
		if !byID[want] {
			t.Fatalf("missing discovered platform %q", want)
		}
	}
	const password = "StrongPass#2026!"
	for _, pass := range []string{"", "short7!"} {
		if _, err := sealSessionVault(items, pass, time.Now()); err == nil {
			t.Fatalf("expected weak password error for %q", pass)
		}
	}
	if _, err := sealSessionVault(nil, password, time.Now()); err == nil {
		t.Fatal("expected empty selection error")
	}
	sealed, err := sealSessionVault(items, password, time.Date(2026, 12, 21, 9, 30, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("sealSessionVault: %v", err)
	}
	var env sessionVaultEnvelope
	if err := json.Unmarshal(sealed, &env); err != nil || env.Format != sessionVaultFormat || env.Version != sessionVaultVersion || env.KDF != sessionVaultKDF || env.Iterations != sessionVaultIterations {
		t.Fatalf("unexpected envelope: %+v err=%v", env, err)
	}
	for _, s := range []string{password, "dy-secret", "bili-secret", "yt-secret", "tt-secret", "hg-secret", "rr-secret", "plug-secret", "webdav-secret", "bilibili"} {
		if bytes.Contains(sealed, []byte(s)) {
			t.Fatalf("sealed vault leaked %q", s)
		}
	}
	tampered, aadBad := env, env
	tampered.Ciphertext = append([]byte(nil), env.Ciphertext...)
	tampered.Ciphertext[0] ^= 0xff
	aadBad.Iterations++
	tRaw, _ := json.Marshal(tampered)
	aRaw, _ := json.Marshal(aadBad)
	for _, c := range []struct {
		raw  []byte
		pass string
	}{{sealed, "WrongPass#2026!"}, {tRaw, password}, {aRaw, password}} {
		if _, err := openSessionVault(c.raw, c.pass); err == nil {
			t.Fatal("expected openSessionVault error")
		}
	}
	payload, err := openSessionVault(sealed, password)
	if err != nil || len(payload.Items) != len(items) {
		t.Fatalf("openSessionVault: items=%d want=%d err=%v", len(payload.Items), len(items), err)
	}

	dstDir := filepath.Join(t.TempDir(), "Douyin")
	dst := settingsApp(t, `{"autoNext":false}`)
	dst.settingsFile = filepath.Join(dstDir, "settings.json")
	writeVaultKV(t, dstDir, "settings.json", `{"autoNext":false}`, "cookies.json", `[{"name":"sid","value":"dst-dy"}]`, "renren-session.json", `{"token":"dst-rr"}`)
	if n, err := dst.restoreSessionVaultPlatforms(payload.Items, map[string]bool{"bilibili": true, "youtube": true, "tiktok": true}); err != nil || n != 3 {
		t.Fatalf("restoreSessionVaultPlatforms: n=%d err=%v", n, err)
	}
	for _, p := range [][2]string{{"bilibili-session.json", "bili-secret"}, {"bilibili-device.json", "bili-dev"}, {"youtube-session.json", "yt-secret"}, {"cookies.json", "dst-dy"}, {"renren-session.json", "dst-rr"}} {
		if got, err := os.ReadFile(filepath.Join(dstDir, p[0])); err != nil || !strings.Contains(string(got), p[1]) {
			t.Errorf("%s = %q (err=%v), want %q", p[0], got, err, p[1])
		}
	}
	if got, err := os.ReadFile(filepath.Join(filepath.Dir(dstDir), "TikTok", "cookies.json")); err != nil || !strings.Contains(string(got), "tt-secret") {
		t.Errorf("TikTok cookies = %q (err=%v), want tt-secret", got, err)
	}
	if _, err := os.Stat(filepath.Join(dstDir, "hongguo-session.json")); !os.IsNotExist(err) {
		t.Errorf("unselected hongguo session should not be written")
	}
}

func TestSessionVaultRejectsNonSessionPathsAndPlainBackupStaysClean(t *testing.T) {
	t.Parallel()
	for _, bad := range []string{"Douyin/settings.json", "Douyin/webdav.json", "../secret.json", "/etc/passwd", "Douyin/-session.json", "Douyin/hongguo-session.json", "Douyin/renren-session.json"} {
		if isSessionVaultAllowedPath(bad) {
			t.Errorf("isSessionVaultAllowedPath(%q) = true, want false", bad)
		}
	}
	a := settingsApp(t, `{"autoNext":true}`)
	a.aiSub.cfg = aisub.Config{APIKey: "asr-secret", LLMAPIKey: "llm-secret"}
	writeVaultKV(t, filepath.Dir(a.settingsFile), "cookies.json", `[{"name":"sid","value":"dy-cookie"}]`, "bilibili-session.json", `{"sess":"bili-cookie"}`)
	if _, err := a.restoreSessionVaultPlatforms([]sessionVaultPlatform{{ID: "evil", Name: "Evil", Files: []davsync.File{{Path: "Douyin/settings.json", Data: []byte(`{}`)}}}}, map[string]bool{"evil": true}); err == nil {
		t.Fatal("expected settings.json import rejection")
	}
	plain, err := a.settingsBackupJSON(time.Now())
	if err != nil {
		t.Fatalf("settingsBackupJSON: %v", err)
	}
	for _, s := range []string{"asr-secret", "llm-secret", "dy-cookie", "bili-cookie"} {
		if bytes.Contains(plain, []byte(s)) {
			t.Fatalf("plain settings backup leaked %q", s)
		}
	}
	a.openSessionVaultExport()
	st := a.sessionVaultState()
	st.password, st.confirm = "StrongPass#1", "Mismatch#2"
	if a.runSessionVaultExport(); st.errText != "两次输入的密码不一致" {
		t.Fatalf("errText = %q, want mismatch", st.errText)
	}
	if st.wipe(); st.open || st.password != "" || st.confirm != "" || st.rawFile != nil || st.decrypted != nil {
		t.Fatalf("wipe left sensitive fields: %+v", st)
	}
}
