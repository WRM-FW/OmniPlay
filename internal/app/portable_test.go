package app

import (
	"encoding/json"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestPortablePathsBootstrapAndRedirects(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	external := t.TempDir()
	t.Setenv("WEBVIEW2_USER_DATA_FOLDER", external)
	defer mygo.App.SetName(mygo.App.Name())
	mygo.App.SetName("MyDouyin")

	exeDir := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(exeDir); err == nil {
		exeDir = resolved
	}
	fakeExe := filepath.Join(exeDir, "MyDouyin")
	if err := os.WriteFile(fakeExe, []byte("bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	flagPath := filepath.Join(exeDir, portableFlagFileName)
	if err := os.WriteFile(flagPath, []byte("portable=1\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	origExe := portableExecutablePath
	origSetPath := portableSetMygoPath
	origState := portableState.Load()
	t.Cleanup(func() {
		portableExecutablePath = origExe
		portableSetMygoPath = origSetPath
		portableState.Store(origState)
	})

	portableExecutablePath = func() (string, error) { return fakeExe, nil }
	setPaths := map[mygo.PathName]string{}
	portableSetMygoPath = func(name mygo.PathName, path string) {
		setPaths[name] = path
	}

	wantData := filepath.Join(exeDir, portableDataDirName)
	if got := detectSourceWebViewDir(portablePaths{dataDir: wantData}, ""); got != external {
		t.Fatalf("migration source before redirect = %q, want %q", got, external)
	}
	legacy := filepath.Join(wantData, "WebView2", "EBWebView", "Default")
	writeTestFile(t, filepath.Join(legacy, "Network", "Cookies"), "old-login")
	writeTestFile(t, filepath.Join(legacy, "Local Storage", "leveldb", "000005.ldb"), "local-data")
	st := initPortablePaths()
	if !st.active {
		t.Fatalf("expected portable mode active, got %+v", st)
	}
	if st.dataDir != wantData {
		t.Fatalf("dataDir = %q, want %q", st.dataDir, wantData)
	}
	if got := settingsFile(); got != filepath.Join(wantData, "config", "Douyin", "settings.json") {
		t.Fatalf("settingsFile() = %q", got)
	}
	if got, err := appUserCacheDir(); err != nil || got != filepath.Join(wantData, "cache") {
		t.Fatalf("appUserCacheDir() = %q, %v", got, err)
	}
	if setPaths[mygo.PathUserData] != filepath.Join(wantData, "userdata") {
		t.Fatalf("PathUserData = %q", setPaths[mygo.PathUserData])
	}
	if setPaths[mygo.PathCache] != filepath.Join(wantData, "cache") {
		t.Fatalf("PathCache = %q", setPaths[mygo.PathCache])
	}
	if setPaths[mygo.PathLogs] != filepath.Join(wantData, "logs") {
		t.Fatalf("PathLogs = %q", setPaths[mygo.PathLogs])
	}
	if _, set := os.LookupEnv("WEBVIEW2_USER_DATA_FOLDER"); set {
		t.Fatal("portable mode retained the global WebView2 override")
	}
	dst := filepath.Join(wantData, "cache", "MyDouyin", "WebView2", "EBWebView", "Default")
	cookies := filepath.Join(dst, "Network", "Cookies")
	if got, err := os.ReadFile(cookies); err != nil || string(got) != "old-login" {
		t.Fatalf("migrated cookies = %q, err=%v", got, err)
	}
	if got, err := os.ReadFile(filepath.Join(dst, "Local Storage", "leveldb", "000005.ldb")); err != nil || string(got) != "local-data" {
		t.Fatalf("migrated local storage = %q, err=%v", got, err)
	}
	writeTestFile(t, cookies, "new-login")
	initPortablePaths()
	if got, err := os.ReadFile(cookies); err != nil || string(got) != "new-login" {
		t.Fatalf("cookies after restart = %q, err=%v", got, err)
	}
}

func TestPortableMacAppBundleAnchorAndReadOnlyGuard(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	parent := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(parent); err == nil {
		parent = resolved
	}
	bundleExe := filepath.Join(parent, "MyDouyin.app", "Contents", "MacOS", "MyDouyin")
	if err := os.MkdirAll(filepath.Dir(bundleExe), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bundleExe, []byte("bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := portableAnchorDir(bundleExe); got != parent {
		t.Fatalf("portableAnchorDir(macOS bundle) = %q, want %q", got, parent)
	}

	for _, ro := range []string{
		"/Applications",
		"/Applications/MyDouyin",
		"/usr/local/bin",
		`C:\Program Files\MyDouyin`,
		`C:\Program Files (x86)\MyDouyin`,
	} {
		if !isReadOnlyInstallDir(ro) {
			t.Fatalf("expected %q to be treated as read-only install dir", ro)
		}
	}

	origExe := portableExecutablePath
	origState := portableState.Load()
	t.Cleanup(func() {
		portableExecutablePath = origExe
		portableState.Store(origState)
	})
	portableExecutablePath = func() (string, error) {
		return "/Applications/MyDouyin.app/Contents/MacOS/MyDouyin", nil
	}
	if st := initPortablePaths(); st.active {
		t.Fatalf("portable mode must not activate under /Applications: %+v", st)
	}
	if st := initPortablePaths(); st.fallback == "" || !strings.Contains(st.fallback, "只读目录") {
		t.Fatalf("expected read-only fallback reason, got %+v", st)
	}
}

func TestDevProfileIsolationDoesNotModifyReleaseConfig(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("AppData", filepath.Join(home, "AppData"))
	t.Setenv("LocalAppData", filepath.Join(home, "LocalAppData"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "cache"))
	t.Setenv("MYGO_DEV", "")

	baseConfig, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	baseCache, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	releaseSettingsPath := filepath.Join(baseConfig, "Douyin", "settings.json")
	if err := os.MkdirAll(filepath.Dir(releaseSettingsPath), 0o755); err != nil {
		t.Fatal(err)
	}
	releaseOrig := `{"autoNext": true, "volume": 0.42}`
	if err := os.WriteFile(releaseSettingsPath, []byte(releaseOrig), 0o644); err != nil {
		t.Fatal(err)
	}

	exeDir := t.TempDir()
	fakeExe := filepath.Join(exeDir, "MyDouyin")
	if err := os.WriteFile(fakeExe, []byte("bin"), 0o755); err != nil {
		t.Fatal(err)
	}

	origExe := portableExecutablePath
	origSetPath := portableSetMygoPath
	origPortable := portableState.Load()
	origDev := devProfileState.Load()
	origIsDev := devBuildIsDev
	origVer := devBuildVersion
	t.Cleanup(func() {
		portableExecutablePath = origExe
		portableSetMygoPath = origSetPath
		portableState.Store(origPortable)
		devProfileState.Store(origDev)
		devBuildIsDev = origIsDev
		devBuildVersion = origVer
	})

	portableExecutablePath = func() (string, error) { return fakeExe, nil }
	setPaths := map[mygo.PathName]string{}
	portableSetMygoPath = func(name mygo.PathName, path string) {
		setPaths[name] = path
	}
	devBuildIsDev = func() bool { return true }
	devBuildVersion = func() string { return "" }
	portableState.Store(nil)
	devProfileState.Store(nil)

	wantCfgRoot := filepath.Join(baseConfig, devProfileDirName)
	wantCacheRoot := filepath.Join(baseCache, devProfileDirName)
	legacy := filepath.Join(wantCacheRoot, "WebView2")
	writeTestFile(t, filepath.Join(legacy, "Local State"), "dev-state")
	t.Setenv("WEBVIEW2_USER_DATA_FOLDER", legacy)
	initRuntimePaths()

	wantSettings := filepath.Join(wantCfgRoot, "Douyin", "settings.json")
	if got := settingsFile(); got != wantSettings {
		t.Fatalf("settingsFile() = %q, want %q", got, wantSettings)
	}
	if got, err := appUserCacheDir(); err != nil || got != wantCacheRoot {
		t.Fatalf("appUserCacheDir() = %q, %v; want %q", got, err, wantCacheRoot)
	}
	if setPaths[mygo.PathUserData] != filepath.Join(wantCfgRoot, "userdata") {
		t.Fatalf("PathUserData = %q", setPaths[mygo.PathUserData])
	}
	if setPaths[mygo.PathCache] != wantCacheRoot {
		t.Fatalf("PathCache = %q", setPaths[mygo.PathCache])
	}
	if setPaths[mygo.PathLogs] != filepath.Join(wantCfgRoot, "logs") {
		t.Fatalf("PathLogs = %q", setPaths[mygo.PathLogs])
	}
	if _, set := os.LookupEnv("WEBVIEW2_USER_DATA_FOLDER"); set {
		t.Fatal("dev profile retained the global WebView2 override")
	}
	state := filepath.Join(wantCacheRoot, mygo.App.Name(), "WebView2", "Local State")
	if got, err := os.ReadFile(state); err != nil || string(got) != "dev-state" {
		t.Fatalf("migrated dev state = %q, err=%v", got, err)
	}

	// Idempotent re-init does not nest Douyin-dev/Douyin-dev.
	st2 := initDevProfilePaths()
	if st2.configRoot != wantCfgRoot || st2.cacheRoot != wantCacheRoot {
		t.Fatalf("re-init nested dev profile: %+v", st2)
	}

	// Running and saving settings in the debug build leaves the release settings untouched.
	a := withRoots(&app{pages: []*page{stub("推荐", 1)}})
	a.loadSettings(settingsFile())
	a.autoNext = false
	a.setVolume(0.85, false)
	if err := a.flushSettings(); err != nil {
		t.Fatalf("flushSettings: %v", err)
	}
	gotRelease, err := os.ReadFile(releaseSettingsPath)
	if err != nil {
		t.Fatalf("read release settings: %v", err)
	}
	if string(gotRelease) != releaseOrig {
		t.Fatalf("release settings modified by debug build:\ngot:  %s\nwant: %s", gotRelease, releaseOrig)
	}
	if !onDiskFile(wantSettings) {
		t.Fatalf("expected dev settings file created at %s", wantSettings)
	}
}

func TestDevProfileDetectionAndPortablePrecedence(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("AppData", filepath.Join(home, "AppData"))
	t.Setenv("LocalAppData", filepath.Join(home, "LocalAppData"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "cache"))
	t.Setenv("WEBVIEW2_USER_DATA_FOLDER", "")
	t.Setenv("MYGO_DEV", "")

	exeDir := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(exeDir); err == nil {
		exeDir = resolved
	}
	fakeExe := filepath.Join(exeDir, "MyDouyin")
	if err := os.WriteFile(fakeExe, []byte("bin"), 0o755); err != nil {
		t.Fatal(err)
	}

	origExe := portableExecutablePath
	origSetPath := portableSetMygoPath
	origPortable := portableState.Load()
	origDev := devProfileState.Load()
	origIsDev := devBuildIsDev
	origVer := devBuildVersion
	t.Cleanup(func() {
		portableExecutablePath = origExe
		portableSetMygoPath = origSetPath
		portableState.Store(origPortable)
		devProfileState.Store(origDev)
		devBuildIsDev = origIsDev
		devBuildVersion = origVer
	})

	portableExecutablePath = func() (string, error) { return fakeExe, nil }
	portableSetMygoPath = func(mygo.PathName, string) {}

	// Packaged production release keeps data in data/ beside the exe.
	devBuildIsDev = func() bool { return false }
	devBuildVersion = func() string { return "0.3.4" }
	portableState.Store(nil)
	devProfileState.Store(nil)
	if isDevBuild() {
		t.Fatal("packaged release 0.3.4 should not be detected as dev build")
	}
	initRuntimePaths()
	if got, want := settingsFile(), filepath.Join(exeDir, portableDataDirName, "config", "Douyin", "settings.json"); got != want {
		t.Fatalf("release settingsFile() = %q, want %q", got, want)
	}

	// -dev prerelease tag triggers dev build detection.
	devBuildVersion = func() string { return "0.3.5-dev" }
	if !isDevBuild() {
		t.Fatal("0.3.5-dev version should be detected as dev build")
	}

	// MYGO_DEV env triggers dev build detection.
	devBuildVersion = func() string { return "0.3.4" }
	t.Setenv("MYGO_DEV", "1")
	if !isDevBuild() {
		t.Fatal("MYGO_DEV=1 should be detected as dev build")
	}
	t.Setenv("MYGO_DEV", "")

	// mygo dev (IsDev() == true even with package version) triggers dev build detection.
	devBuildIsDev = func() bool { return true }
	if !isDevBuild() {
		t.Fatal("mygo.IsDev() == true should be detected as dev build")
	}

	// Portable mode takes precedence over dev profile isolation when portable.flag is present.
	if err := os.WriteFile(filepath.Join(exeDir, portableFlagFileName), []byte("portable=1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	portableState.Store(nil)
	devProfileState.Store(nil)
	initRuntimePaths()
	wantPortableSettings := filepath.Join(exeDir, portableDataDirName, "config", "Douyin", "settings.json")
	if got := settingsFile(); got != wantPortableSettings {
		t.Fatalf("portable precedence settingsFile() = %q, want %q", got, wantPortableSettings)
	}
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestPortableEnableMigratesConfigSessionsUserDataAndFiltersElectron(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("AppData", filepath.Join(home, "AppData"))
	t.Setenv("APPDATA", filepath.Join(home, "AppData"))
	t.Setenv("LocalAppData", filepath.Join(home, "LocalAppData"))
	t.Setenv("LOCALAPPDATA", filepath.Join(home, "LocalAppData"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "cache"))
	t.Setenv("WEBVIEW2_USER_DATA_FOLDER", "")

	baseConfig, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	srcCfg := filepath.Join(baseConfig, "Douyin")
	// MyDouyin files that MUST be migrated.
	writeTestFile(t, filepath.Join(srcCfg, "settings.json"), `{"volume":0.66}`)
	writeTestFile(t, filepath.Join(srcCfg, "watched.json"), `["aweme-1"]`)
	writeTestFile(t, filepath.Join(srcCfg, "bili", "session.json"), `{"sessdata":"bili-ok"}`)
	writeTestFile(t, filepath.Join(srcCfg, "hongguo", "account.json"), `{"token":"hg-ok"}`)
	writeTestFile(t, filepath.Join(srcCfg, "fanqie", "reader.json"), `{"book":"fq-ok"}`)
	writeTestFile(t, filepath.Join(srcCfg, "logs", "app.log"), "hello log\n")

	// ByteDance official Electron client noise that MUST be excluded.
	writeTestFile(t, filepath.Join(srcCfg, "GPUCache", "data_0"), "gpu-junk")
	writeTestFile(t, filepath.Join(srcCfg, "Code Cache", "js", "chunk.bin"), "js-junk")
	writeTestFile(t, filepath.Join(srcCfg, "DawnGraphiteCache", "blob"), "dawn-junk")
	writeTestFile(t, filepath.Join(srcCfg, "Crashpad", "reports", "a.dmp"), "dmp-junk")
	writeTestFile(t, filepath.Join(srcCfg, "Local Storage", "leveldb", "000003.log"), "electron-ls")
	writeTestFile(t, filepath.Join(srcCfg, "Network", "Cookies"), "electron-cookies")
	writeTestFile(t, filepath.Join(srcCfg, "ffmpeg.dll"), "dll-binary")
	writeTestFile(t, filepath.Join(srcCfg, "tools", "updater.exe"), "exe-binary")

	srcUserData := filepath.Join(home, "mygo-userdata")
	writeTestFile(t, filepath.Join(srcUserData, "window-state.json"), `{"w":1280}`)
	writeTestFile(t, filepath.Join(srcUserData, "updater.json"), `{"auto":true}`)

	srcWV := filepath.Join(home, "LocalAppData", "MyDouyin", "WebView2")
	writeTestFile(t, filepath.Join(srcWV, "EBWebView", "Local State"), `{"os_crypt":{}}`)

	exeDir := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(exeDir); err == nil {
		exeDir = resolved
	}
	fakeExe := filepath.Join(exeDir, "MyDouyin")
	writeTestFile(t, fakeExe, "bin")

	origExe := portableExecutablePath
	origGetPath := portableGetMygoPath
	origSetPath := portableSetMygoPath
	origPortable := portableState.Load()
	origDev := devProfileState.Load()
	t.Cleanup(func() {
		portableExecutablePath = origExe
		portableGetMygoPath = origGetPath
		portableSetMygoPath = origSetPath
		portableState.Store(origPortable)
		devProfileState.Store(origDev)
	})

	portableExecutablePath = func() (string, error) { return fakeExe, nil }
	portableGetMygoPath = func(name mygo.PathName) (string, error) {
		if name == mygo.PathUserData {
			return srcUserData, nil
		}
		return "", os.ErrNotExist
	}
	portableSetMygoPath = func(mygo.PathName, string) {}
	portableState.Store(nil)
	devProfileState.Store(nil)

	origIsDev, origVer := devBuildIsDev, devBuildVersion
	t.Cleanup(func() { devBuildIsDev, devBuildVersion = origIsDev, origVer })
	devBuildIsDev = func() bool { return false }
	devBuildVersion = func() string { return "0.1.1" }
	if st := initPortablePaths(); !st.active {
		t.Fatalf("expected portable-by-default active, got %+v", st)
	}
	if onDiskFile(filepath.Join(exeDir, portableFlagFileName)) {
		t.Fatal("portable.flag must not be needed or created")
	}

	dataDir := filepath.Join(exeDir, portableDataDirName)
	dstCfg := filepath.Join(dataDir, "config", "Douyin")
	for rel, want := range map[string]string{
		"settings.json":        `{"volume":0.66}`,
		"watched.json":         `["aweme-1"]`,
		"bili/session.json":    `{"sessdata":"bili-ok"}`,
		"hongguo/account.json": `{"token":"hg-ok"}`,
		"fanqie/reader.json":   `{"book":"fq-ok"}`,
		"logs/app.log":         "hello log\n",
	} {
		got, err := os.ReadFile(filepath.Join(dstCfg, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("expected migrated config file %s: %v", rel, err)
		}
		if string(got) != want {
			t.Fatalf("migrated %s = %q, want %q", rel, got, want)
		}
	}

	for _, excluded := range []string{
		"GPUCache",
		"Code Cache",
		"DawnGraphiteCache",
		"Crashpad",
		"Local Storage",
		"Network",
		"ffmpeg.dll",
		"tools/updater.exe",
	} {
		if _, err := os.Stat(filepath.Join(dstCfg, filepath.FromSlash(excluded))); !os.IsNotExist(err) {
			t.Fatalf("expected %s to be excluded from config migration, stat err=%v", excluded, err)
		}
	}

	dstUD := filepath.Join(dataDir, "userdata")
	for rel, want := range map[string]string{
		"window-state.json": `{"w":1280}`,
		"updater.json":      `{"auto":true}`,
	} {
		got, err := os.ReadFile(filepath.Join(dstUD, rel))
		if err != nil {
			t.Fatalf("expected migrated userdata file %s: %v", rel, err)
		}
		if string(got) != want {
			t.Fatalf("migrated userdata %s = %q, want %q", rel, got, want)
		}
	}

}

func TestPortablePhase2StartupMigrationWebViewAndIdempotency(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("WEBVIEW2_USER_DATA_FOLDER", "")

	exeDir := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(exeDir); err == nil {
		exeDir = resolved
	}
	fakeExe := filepath.Join(exeDir, "MyDouyin")
	writeTestFile(t, fakeExe, "bin")
	writeTestFile(t, filepath.Join(exeDir, portableFlagFileName), "portable=1\n")

	srcRoot := t.TempDir()
	srcCfg := filepath.Join(srcRoot, "Douyin")
	srcWV := filepath.Join(srcRoot, "WebView2")

	// Simulate an older Phase-1 settings.json already in portable/data, and a newer update in srcCfg before restart.
	dataDir := filepath.Join(exeDir, portableDataDirName)
	dstSettings := filepath.Join(dataDir, "config", "Douyin", "settings.json")
	writeTestFile(t, dstSettings, `{"volume":0.5}`)
	oldTime := time.Now().Add(-5 * time.Minute)
	if err := os.Chtimes(dstSettings, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}
	srcSettings := filepath.Join(srcCfg, "settings.json")
	writeTestFile(t, srcSettings, `{"volume":0.88}`)

	// WebView2 files that MUST be migrated.
	writeTestFile(t, filepath.Join(srcWV, "Local State"), `{"os_crypt":{"encrypted_key":"abc"}}`)
	writeTestFile(t, filepath.Join(srcWV, "Default", "Network", "Cookies"), "sqlite-cookies-data")
	writeTestFile(t, filepath.Join(srcWV, "Default", "Local Storage", "leveldb", "000005.ldb"), "ls-data")
	writeTestFile(t, filepath.Join(srcWV, "Default", "Preferences"), `{"profile":{}}`)

	// Chromium cache directories that MUST be skipped.
	writeTestFile(t, filepath.Join(srcWV, "Default", "Code Cache", "js", "x"), "skip")
	writeTestFile(t, filepath.Join(srcWV, "Default", "GPUCache", "data_0"), "skip")
	writeTestFile(t, filepath.Join(srcWV, "Default", "DawnCache", "entry"), "skip")
	writeTestFile(t, filepath.Join(srcWV, "Default", "DawnGraphiteCache", "entry"), "skip")
	writeTestFile(t, filepath.Join(srcWV, "Default", "ShaderCache", "entry"), "skip")
	writeTestFile(t, filepath.Join(srcWV, "Default", "GrShaderCache", "entry"), "skip")
	writeTestFile(t, filepath.Join(srcWV, "Crashpad", "metrics.pma"), "skip")
	writeTestFile(t, filepath.Join(srcWV, "BrowserMetrics", "m.pma"), "skip")
	writeTestFile(t, filepath.Join(srcWV, "Default", "Service Worker", "CacheStorage", "blob"), "skip")

	markerPath := filepath.Join(dataDir, portableMigrateFileName)
	manifestRaw, err := json.Marshal(portableMigrateManifest{
		ConfigDir:  srcCfg,
		WebViewDir: srcWV,
	})
	if err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, markerPath, string(manifestRaw))

	origExe := portableExecutablePath
	origSetPath := portableSetMygoPath
	origPortable := portableState.Load()
	t.Cleanup(func() {
		portableExecutablePath = origExe
		portableSetMygoPath = origSetPath
		portableState.Store(origPortable)
	})
	portableExecutablePath = func() (string, error) { return fakeExe, nil }
	portableSetMygoPath = func(mygo.PathName, string) {}
	portableState.Store(nil)

	st := initPortablePaths()
	if !st.active {
		t.Fatalf("expected portable active, got %+v", st)
	}
	if _, err := os.Stat(markerPath); !os.IsNotExist(err) {
		t.Fatalf("expected %s removed after Phase-2 migration, err=%v", markerPath, err)
	}

	gotSettings, err := os.ReadFile(dstSettings)
	if err != nil || string(gotSettings) != `{"volume":0.88}` {
		t.Fatalf("late settings update not migrated: %q, err=%v", gotSettings, err)
	}

	dstWV := filepath.Join(dataDir, "cache", mygo.App.Name(), "WebView2")
	for rel, want := range map[string]string{
		"Local State":                              `{"os_crypt":{"encrypted_key":"abc"}}`,
		"Default/Network/Cookies":                  "sqlite-cookies-data",
		"Default/Local Storage/leveldb/000005.ldb": "ls-data",
		"Default/Preferences":                      `{"profile":{}}`,
	} {
		got, err := os.ReadFile(filepath.Join(dstWV, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("expected migrated WebView2 file %s: %v", rel, err)
		}
		if string(got) != want {
			t.Fatalf("WebView2 %s = %q, want %q", rel, got, want)
		}
	}

	for _, skipped := range []string{
		"Default/Code Cache",
		"Default/GPUCache",
		"Default/DawnCache",
		"Default/DawnGraphiteCache",
		"Default/ShaderCache",
		"Default/GrShaderCache",
		"Crashpad",
		"BrowserMetrics",
		"Default/Service Worker/CacheStorage",
	} {
		if _, err := os.Stat(filepath.Join(dstWV, filepath.FromSlash(skipped))); !os.IsNotExist(err) {
			t.Fatalf("expected Chromium cache %s skipped, stat err=%v", skipped, err)
		}
	}

	// Idempotency across subsequent restarts: modifying portable cookies and re-running initPortablePaths keeps them intact.
	dstCookies := filepath.Join(dstWV, "Default", "Network", "Cookies")
	writeTestFile(t, dstCookies, "fresh-portable-session")
	t.Setenv("WEBVIEW2_USER_DATA_FOLDER", "")
	if st2 := initPortablePaths(); !st2.active {
		t.Fatalf("expected portable still active on restart: %+v", st2)
	}
	gotCookies, err := os.ReadFile(dstCookies)
	if err != nil || string(gotCookies) != "fresh-portable-session" {
		t.Fatalf("subsequent restart overwrote portable cookies: %q, err=%v", gotCookies, err)
	}

	// Legacy EBWebView-named source dir nests under WebView2/EBWebView.
	legacyEB := filepath.Join(t.TempDir(), "MyDouyin", "EBWebView")
	writeTestFile(t, filepath.Join(legacyEB, "Local State"), `{"legacy":true}`)
	writeTestFile(t, filepath.Join(legacyEB, "Default", "GPUCache", "junk"), "skip")
	if n := copyPortableWebViewDir(legacyEB, dstWV); n != 1 {
		t.Fatalf("copyPortableWebViewDir(EBWebView) copied %d files, want 1", n)
	}
	gotLegacy, err := os.ReadFile(filepath.Join(dstWV, "EBWebView", "Local State"))
	if err != nil || string(gotLegacy) != `{"legacy":true}` {
		t.Fatalf("legacy EBWebView Local State = %q, err=%v", gotLegacy, err)
	}
	if _, err := os.Stat(filepath.Join(dstWV, "EBWebView", "Default", "GPUCache")); !os.IsNotExist(err) {
		t.Fatalf("expected legacy EBWebView GPUCache skipped, stat err=%v", err)
	}
}

func TestPortableModeRowDisplaysDataDirAndOpensFolder(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("AppData", filepath.Join(home, "AppData"))
	t.Setenv("LocalAppData", filepath.Join(home, "LocalAppData"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "cache"))
	t.Setenv("WEBVIEW2_USER_DATA_FOLDER", "")

	exeDir := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(exeDir); err == nil {
		exeDir = resolved
	}
	fakeExe := filepath.Join(exeDir, "OmniPlay.exe")
	writeTestFile(t, fakeExe, "bin")

	origExe := portableExecutablePath
	origGetPath := portableGetMygoPath
	origOpen := portableOpenPath
	origPortable := portableState.Load()
	origDev := devProfileState.Load()
	origIsDev, origVer := devBuildIsDev, devBuildVersion
	t.Cleanup(func() {
		portableExecutablePath = origExe
		portableGetMygoPath = origGetPath
		portableOpenPath = origOpen
		portableState.Store(origPortable)
		devProfileState.Store(origDev)
		devBuildIsDev, devBuildVersion = origIsDev, origVer
		setUILang("")
	})

	portableExecutablePath = func() (string, error) { return fakeExe, nil }
	portableGetMygoPath = func(mygo.PathName) (string, error) { return "", os.ErrNotExist }
	portableState.Store(nil)
	devProfileState.Store(nil)
	devBuildIsDev = func() bool { return false }
	devBuildVersion = func() string { return "0.1.1" }

	var opened []string
	portableOpenPath = func(path string) error {
		opened = append(opened, path)
		return nil
	}

	if st := initPortablePaths(); !st.active {
		t.Fatalf("expected data/ beside exe active by default, got %+v", st)
	}
	wantData := filepath.Join(exeDir, portableDataDirName)

	a := withRoots(&app{pages: []*page{stub("推荐", 1)}, posted: make(chan func(), 8)})
	var lastSub string
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Padding(16).Children(func() {
			a.portableModeRow(c, func(label, note string, control func()) {
				lastSub = note
				ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
					ui.Column(c).Grow(1).Children(func() {
						ui.Text(c, tl(label))
						ui.Text(c, tl(note))
					})
					if control != nil {
						control()
					}
				})
			})
		})
	}, 900, 140)

	setUILang("")
	tt.Frame()
	if !strings.Contains(lastSub, wantData) {
		t.Fatalf("portableModeRow subtitle = %q, want it to contain data dir %q", lastSub, wantData)
	}
	if err := tt.Click("打开数据目录"); err != nil {
		t.Fatalf("click 打开数据目录: %v", err)
	}
	tt.Frame()
	if len(opened) != 1 || opened[0] != wantData {
		t.Fatalf("opened dirs = %q, want [%q]", opened, wantData)
	}

	setUILang(langEnglish)
	tt.Frame()
	if !tt.HasText("Open Data Folder") {
		t.Fatalf("expected English Open Data Folder button, texts=%q", tt.Texts())
	}
	if stray := han(tt.Texts()); len(stray) > 0 {
		t.Fatalf("portableModeRow in English still contains Chinese: %q", stray)
	}
	setUILang("")
}

func TestReleaseSanitizesInheritedDevProfileEnv(t *testing.T) {
	home := t.TempDir()
	baseAppData := filepath.Join(home, "AppData")
	baseLocalAppData := filepath.Join(home, "LocalAppData")
	baseXDGConfig := filepath.Join(home, "config")
	baseXDGCache := filepath.Join(home, "cache")

	// Simulate environment inherited from a prior debug/dev build session (#504).
	t.Setenv("HOME", home)
	t.Setenv("AppData", filepath.Join(baseAppData, devProfileDirName))
	t.Setenv("LocalAppData", filepath.Join(baseLocalAppData, devProfileDirName))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(baseXDGConfig, devProfileDirName))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(baseXDGCache, devProfileDirName))
	t.Setenv("WEBVIEW2_USER_DATA_FOLDER", filepath.Join(baseLocalAppData, devProfileDirName, "WebView2"))
	t.Setenv("MYGO_DEV", "")

	exeDir := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(exeDir); err == nil {
		exeDir = resolved
	}
	fakeExe := filepath.Join(exeDir, "MyDouyin")
	if err := os.WriteFile(fakeExe, []byte("bin"), 0o755); err != nil {
		t.Fatal(err)
	}

	origExe := portableExecutablePath
	origSetPath := portableSetMygoPath
	origPortable := portableState.Load()
	origDev := devProfileState.Load()
	origIsDev := devBuildIsDev
	origVer := devBuildVersion
	t.Cleanup(func() {
		portableExecutablePath = origExe
		portableSetMygoPath = origSetPath
		portableState.Store(origPortable)
		devProfileState.Store(origDev)
		devBuildIsDev = origIsDev
		devBuildVersion = origVer
	})

	portableExecutablePath = func() (string, error) { return fakeExe, nil }
	portableSetMygoPath = func(mygo.PathName, string) {}
	devBuildIsDev = func() bool { return false }
	devBuildVersion = func() string { return "0.3.7" }
	portableState.Store(nil)
	devProfileState.Store(nil)

	initRuntimePaths()

	// Release data lives in data/ beside the exe; the inherited dev
	// redirections are replaced, not restored.
	wantCfg := filepath.Join(exeDir, portableDataDirName, "config")
	wantCache := filepath.Join(exeDir, portableDataDirName, "cache")
	if runtime.GOOS == "windows" {
		if got := os.Getenv("AppData"); got != wantCfg {
			t.Fatalf("AppData = %q, want %q", got, wantCfg)
		}
		if got := os.Getenv("LocalAppData"); got != wantCache {
			t.Fatalf("LocalAppData = %q, want %q", got, wantCache)
		}
	}
	if got := os.Getenv("XDG_CONFIG_HOME"); got != wantCfg {
		t.Fatalf("XDG_CONFIG_HOME = %q, want %q", got, wantCfg)
	}
	if got := os.Getenv("XDG_CACHE_HOME"); got != wantCache {
		t.Fatalf("XDG_CACHE_HOME = %q, want %q", got, wantCache)
	}
	if got := os.Getenv("WEBVIEW2_USER_DATA_FOLDER"); got != "" {
		t.Fatalf("WEBVIEW2_USER_DATA_FOLDER = %q, want empty", got)
	}
	if got := runtimeProfileMode(); got != "portable" {
		t.Fatalf("runtimeProfileMode() = %q, want portable", got)
	}
	if got, want := settingsFile(), filepath.Join(wantCfg, "Douyin", "settings.json"); got != want {
		t.Fatalf("release settingsFile() = %q, want %q", got, want)
	}
}
