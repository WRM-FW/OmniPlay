package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseAndFilterChangelogFormats(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	sample := `# 更新说明

## [0.3.2] - 2026-12-10

- 播放器「隐身模式」与画面缩放：
  - **隐身模式自动暂停**：隐身模式隐藏窗口期间自动暂停播放
  - **画面比例缩放**：支持 7 档比例缩放
- 纯 Go 下载增强：
  - **封面与弹幕字幕**：保存 poster.jpg 与 .xml 弹幕

## 0.3.1

### 新增
- **单进程独立副窗口**：分屏栏新增「弹出独立窗口」按钮
- **无损倍速调节**：支持按模式记住播放倍速

## v0.2.97 (2026-10-01)

- 自定义下载位置与播放器「隐身模式」
`

	rels := parseChangelog(sample)
	if len(rels) != 3 {
		t.Fatalf("parsed %d releases, want 3: %+v", len(rels), rels)
	}
	if rels[0].Version != "0.3.2" || rels[0].Date != "2026-12-10" || len(rels[0].Items) != 2 {
		t.Fatalf("release 0 = %+v", rels[0])
	}
	if len(rels[0].Items[0].Details) != 2 {
		t.Fatalf("release 0 item 0 details = %+v", rels[0].Items[0].Details)
	}
	if rels[1].Version != "0.3.1" || rels[1].Date != "" || !strings.HasPrefix(rels[1].Items[0].Summary, "新增：") {
		t.Fatalf("release 1 = %+v", rels[1])
	}
	if rels[2].Version != "0.2.97" || rels[2].Date != "2026-10-01" {
		t.Fatalf("release 2 = %+v", rels[2])
	}

	// Keyword filter narrows across versions and trims non-matching sub-items.
	stealthRels, stealthHits := filterChangelog(rels, "", "隐身")
	if len(stealthRels) != 2 || stealthRels[0].Version != "0.3.2" || stealthRels[1].Version != "0.2.97" || stealthHits < 2 {
		t.Fatalf("filter 隐身 = %+v (hits=%d)", stealthRels, stealthHits)
	}

	splitRels, splitHits := filterChangelog(rels, "", "分屏")
	if len(splitRels) != 1 || splitRels[0].Version != "0.3.1" || splitHits != 1 {
		t.Fatalf("filter 分屏 = %+v (hits=%d)", splitRels, splitHits)
	}

	// Sub-item only match keeps parent summary + only the matching detail.
	subOnly, subHits := filterChangelog(rels, "", "poster.jpg")
	if len(subOnly) != 1 || len(subOnly[0].Items) != 1 || len(subOnly[0].Items[0].Details) != 1 || subHits != 1 {
		t.Fatalf("filter poster.jpg = %+v (hits=%d)", subOnly, subHits)
	}

	// Version filter combined with empty query returns only that release.
	only31, _ := filterChangelog(rels, "0.3.1", "")
	if len(only31) != 1 || only31[0].Version != "0.3.1" {
		t.Fatalf("filter version 0.3.1 = %+v", only31)
	}
}

func TestParseRealRepoChangelogAndSettingsUI(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	raw, err := os.ReadFile(filepath.Join("..", "..", "CHANGELOG.md"))
	if err != nil {
		t.Fatalf("read repo CHANGELOG.md: %v", err)
	}
	prev := embeddedChangelogStore.raw
	SetEmbeddedChangelog(string(raw))
	t.Cleanup(func() { SetEmbeddedChangelog(prev) })

	mygoRaw, err := os.ReadFile(filepath.Join("..", "..", "mygo.json"))
	if err != nil {
		t.Fatalf("read repo mygo.json: %v", err)
	}
	var mygoCfg struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(mygoRaw, &mygoCfg); err != nil || strings.TrimSpace(mygoCfg.Version) == "" {
		t.Fatalf("parse mygo.json version: err=%v ver=%q", err, mygoCfg.Version)
	}
	wantVer := strings.TrimSpace(mygoCfg.Version)

	rels := embeddedChangelogReleases()
	if len(rels) < 1 {
		t.Fatalf("expected many releases from real CHANGELOG.md, got %d", len(rels))
	}
	if rels[0].Version != wantVer {
		t.Fatalf("top release = %q, want %s", rels[0].Version, wantVer)
	}
	for _, kw := range []string{"聚合主页", "分屏", "下载", "弹幕"} {
		hits, count := filterChangelog(rels, "", kw)
		if len(hits) == 0 || count == 0 {
			t.Fatalf("real CHANGELOG.md keyword %q yielded no matches", kw)
		}
	}

	// The viewer is wired into Settings › 备份与关于 › 关于与更新.
	a := withRoots(&app{pages: []*page{stub("推荐", 1)}})
	a.openSettings(settingsAbout)
	tt := newTester(a)
	tt.Frame()
	if err := tt.Click("查看更新日志"); err != nil {
		t.Fatalf("click 查看更新日志: %v (%q)", err, tt.Texts())
	}
	tt.Frame()
	if !a.upd.changelogOpen || !tt.HasText("历史更新日志") || !tt.HasText("全部版本") {
		t.Fatalf("changelog viewer: open=%v %q", a.upd.changelogOpen, tt.Texts())
	}
	if err := tt.Click("返回设置"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.upd.changelogOpen {
		t.Fatal("返回设置 should close the changelog viewer")
	}
}
