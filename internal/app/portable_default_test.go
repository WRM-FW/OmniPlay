package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo"
)

// Data lives in data/ beside the exe by default: no portable.flag, and a
// legacy system-directory profile is copied over (not moved) on first run.
func TestPortableByDefaultMigratesLegacyProfile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("AppData", filepath.Join(home, "AppData"))
	t.Setenv("LocalAppData", filepath.Join(home, "LocalAppData"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "cache"))
	t.Setenv("WEBVIEW2_USER_DATA_FOLDER", "")

	// Legacy profile in the system config directory.
	cfgRoot, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	legacySettings := filepath.Join(cfgRoot, "Douyin", "settings.json")
	writeTestFile(t, legacySettings, `{"volume":0.5}`)
	writeTestFile(t, filepath.Join(cfgRoot, "Douyin", "bili", "session.json"), `{"sessdata":"ok"}`)

	exeDir := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(exeDir); err == nil {
		exeDir = resolved
	}
	fakeExe := filepath.Join(exeDir, "OmniPlay.exe")
	writeTestFile(t, fakeExe, "bin")

	origExe, origSet := portableExecutablePath, portableSetMygoPath
	origPortable, origDev := portableState.Load(), devProfileState.Load()
	origIsDev, origVer := devBuildIsDev, devBuildVersion
	t.Cleanup(func() {
		portableExecutablePath, portableSetMygoPath = origExe, origSet
		portableState.Store(origPortable)
		devProfileState.Store(origDev)
		devBuildIsDev, devBuildVersion = origIsDev, origVer
	})
	portableExecutablePath = func() (string, error) { return fakeExe, nil }
	setPaths := map[mygo.PathName]string{}
	portableSetMygoPath = func(name mygo.PathName, path string) { setPaths[name] = path }
	portableState.Store(nil)
	devProfileState.Store(nil)
	devBuildIsDev = func() bool { return false }
	devBuildVersion = func() string { return "0.1.1" }

	st := initPortablePaths()
	if !st.active {
		t.Fatalf("expected portable-by-default active, got %+v", st)
	}
	data := filepath.Join(exeDir, "data")
	if st.dataDir != data || st.configRoot != filepath.Join(data, "config") ||
		st.cacheRoot != filepath.Join(data, "cache") ||
		st.webviewDir != filepath.Join(data, "cache", mygo.App.Name(), "WebView2") {
		t.Fatalf("paths not under data/: %+v", st)
	}
	if setPaths[mygo.PathUserData] != filepath.Join(data, "userdata") ||
		setPaths[mygo.PathCache] != filepath.Join(data, "cache") ||
		setPaths[mygo.PathLogs] != filepath.Join(data, "logs") {
		t.Fatalf("mygo paths not under data/: %v", setPaths)
	}
	if got := settingsFile(); got != filepath.Join(data, "config", "Douyin", "settings.json") {
		t.Fatalf("settingsFile() = %q", got)
	}
	for rel, want := range map[string]string{
		"settings.json":     `{"volume":0.5}`,
		"bili/session.json": `{"sessdata":"ok"}`,
	} {
		got, err := os.ReadFile(filepath.Join(data, "config", "Douyin", filepath.FromSlash(rel)))
		if err != nil || string(got) != want {
			t.Fatalf("migrated %s = %q, err=%v", rel, got, err)
		}
	}
	if _, err := os.Stat(legacySettings); err != nil {
		t.Fatalf("legacy settings must be kept, stat err=%v", err)
	}
	if onDiskFile(filepath.Join(exeDir, portableFlagFileName)) {
		t.Fatal("portable.flag must not be created")
	}
	for _, sub := range []string{"config", "cache", "userdata", "logs"} {
		if !isDir(filepath.Join(data, sub)) {
			t.Fatalf("data/%s not created", sub)
		}
	}
}

// A read-only install directory falls back to the system directories and
// says so.
func TestPortableByDefaultReadOnlyFallback(t *testing.T) {
	origExe := portableExecutablePath
	origPortable := portableState.Load()
	origIsDev, origVer := devBuildIsDev, devBuildVersion
	t.Cleanup(func() {
		portableExecutablePath = origExe
		portableState.Store(origPortable)
		devBuildIsDev, devBuildVersion = origIsDev, origVer
	})
	portableExecutablePath = func() (string, error) {
		return "/Applications/OmniPlay.app/Contents/MacOS/OmniPlay", nil
	}
	portableState.Store(nil)
	devBuildIsDev = func() bool { return false }
	devBuildVersion = func() string { return "0.1.1" }
	st := initPortablePaths()
	if st.active || !strings.Contains(st.fallback, "回退到系统数据目录") {
		t.Fatalf("expected read-only fallback, got %+v", st)
	}
}
